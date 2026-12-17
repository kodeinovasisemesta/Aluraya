-- Review creates an internal settlement for each document. Billing invoices
-- and patient payments remain independent, with their original checks.
CREATE OR REPLACE FUNCTION finance.coa_matches_dimension(dim text, category text, normal text)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN dim IN ('patient_ar','payer_ar','cash','bank','inventory') THEN category='asset' AND normal='debit'
    WHEN dim='unbilled_revenue' THEN category='revenue' AND normal='credit'
    WHEN dim IN ('deposit_liability','purchase_clearing','supplier_payable') THEN category='liability' AND normal='credit'
    WHEN dim='inventory_opening' THEN category='equity' AND normal='credit'
    WHEN dim IN ('discount','provider_fee','cogs','unit_expense','stock_variance','stock_loss')
      THEN category='expense' AND normal='debit'
    ELSE false
  END
$$;

ALTER TABLE finance.settlement_intents
  DROP CONSTRAINT settlement_intents_kind_check,
  ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN (
    'cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund',
    'deposit_refund','package_adjustment','bank_receipt','provider_fee','inventory_cost',
    'price_correction','supplier_invoice','supplier_payment')),
  DROP CONSTRAINT settlement_source_shape,
  ADD CONSTRAINT settlement_source_shape CHECK (
    total_dr=total_cr AND total_dr>0 AND
    CASE WHEN kind IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment') THEN
      method='internal' AND party='facility'
      AND patient_id IS NULL AND payment_id IS NULL AND invoice_id IS NULL
      AND cash_mapping_id IS NULL AND ar_mapping_id IS NULL AND deposit_mapping_id IS NULL
      AND verified_provider='' AND provider_event_id='' AND reversal_of_intent_id IS NULL
      AND amount=total_dr AND patient_amount=0 AND payer_amount=0
      AND CASE kind
        WHEN 'provider_fee' THEN status IN ('native_pending','voided') AND source_key='bank:provider_fee:'||source_id::text
        WHEN 'inventory_cost' THEN status='native_pending' AND source_key='supply:inventory_cost:'||source_id::text
        ELSE status='native_pending' AND source_key='supplier:'||kind||':'||source_id::text
      END
    ELSE
      status='native_pending' AND patient_id IS NOT NULL
      AND cash_mapping_id IS NOT NULL AND ar_mapping_id IS NOT NULL AND deposit_mapping_id IS NOT NULL
      AND patient_amount+payer_amount=amount AND amount=trunc(amount)
      AND patient_amount=trunc(patient_amount) AND payer_amount=trunc(payer_amount)
      AND NOT starts_with(source_key,'bank:provider_fee:')
      AND NOT starts_with(source_key,'supply:inventory_cost:')
      AND NOT starts_with(source_key,'supplier:')
    END
  );
CREATE UNIQUE INDEX supplier_source_per_document ON finance.settlement_intents(facility_id,source_id)
  WHERE kind IN ('price_correction','supplier_invoice','supplier_payment');
CREATE INDEX supplier_payment_coverage ON finance.settlement_intents
  (facility_id,(mapping_snapshot->>'credit_account_id'),occurred_at DESC,id DESC)
  WHERE kind='supplier_payment';

CREATE INDEX supplier_payment_activity ON finance.supplier_documents(facility_id,cash_account_id,occurred_at DESC,id DESC)
  WHERE kind='supplier_payment' AND status='approved';

-- Coverage, linked activity and statement reconciliation share one definition
-- of a valid payment. Sharing a COA never changes the selected funding master.
CREATE FUNCTION finance.supplier_payment_source_valid(fac uuid, sid uuid, funding uuid)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
  SELECT EXISTS (
    SELECT FROM finance.settlement_intents s
    JOIN finance.supplier_documents d ON d.facility_id=s.facility_id AND d.id=s.source_id AND d.kind=s.kind
    JOIN finance.cash_bank_accounts cb ON cb.facility_id=d.facility_id AND cb.id=d.cash_account_id
    JOIN finance.accounts a ON a.facility_id=cb.facility_id AND a.id=cb.coa_account_id
    LEFT JOIN finance.bank_statement_lines l ON l.facility_id=d.facility_id AND l.id=d.statement_id
    WHERE s.facility_id=fac AND s.id=sid AND s.kind='supplier_payment'
      AND d.status='approved' AND d.amount=s.amount AND d.occurred_at=s.occurred_at
      AND d.cash_account_id=funding AND d.cash_account_id::text=s.mapping_snapshot->>'cash_account_id'
      AND d.credit_account_id=a.id AND d.credit_dimension=cb.kind
      AND a.code=s.mapping_snapshot->>'credit_account' AND a.id::text=s.mapping_snapshot->>'credit_account_id'
      AND cb.kind=s.mapping_snapshot->>'credit_dimension'
      AND ((cb.kind='cash' AND d.statement_id IS NULL)
        OR (cb.kind='bank' AND l.account_id=cb.id AND l.status='approved' AND l.binding_kind='none'
          AND l.direction='out' AND l.amount=s.amount AND l.reference=d.reference
          AND l.id::text=s.mapping_snapshot->>'statement_id'
          AND l.booked_date::date=(d.occurred_at AT TIME ZONE 'Asia/Jakarta')::date))
  )
$$;
GRANT EXECUTE ON FUNCTION finance.supplier_payment_source_valid(uuid,uuid,uuid) TO aluraya_runtime;

DROP TRIGGER settlement_lines_guard ON finance.settlement_intents;
CREATE TRIGGER settlement_lines_guard BEFORE INSERT ON finance.settlement_intents
  FOR EACH ROW WHEN (NEW.kind NOT IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment'))
  EXECUTE FUNCTION finance.validate_settlement_lines();

-- Only the owner trigger below may produce a supplier settlement.
CREATE FUNCTION finance.supplier_writer_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
  IF current_user<>pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid=TG_RELID)) THEN
    RAISE EXCEPTION 'supplier source requires approval' USING ERRCODE='23514',CONSTRAINT='supplier_source_requires_approval';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER supplier_writer_guard BEFORE INSERT ON finance.settlement_intents
  FOR EACH ROW WHEN (NEW.kind IN ('price_correction','supplier_invoice','supplier_payment'))
  EXECUTE FUNCTION finance.supplier_writer_guard();

CREATE FUNCTION finance.create_supplier_settlement() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
  dr_code text;
  cr_code text;
  snapshot jsonb;
  entries jsonb;
BEGIN
  -- The document guard resolves the original receipt accounts, historical
  -- invoice liability and funding master. The universal COA trigger checks
  -- the active codes again and holds their locks through this transaction.
  SELECT dr.code,cr.code INTO STRICT dr_code,cr_code
    FROM finance.accounts dr JOIN finance.accounts cr ON cr.facility_id=dr.facility_id
   WHERE dr.facility_id=NEW.facility_id AND dr.id=NEW.debit_account_id AND cr.id=NEW.credit_account_id
     AND dr.id<>cr.id;
  snapshot:=jsonb_build_object(
    'document_id',NEW.id,'document_version',NEW.version,'document_kind',NEW.kind,'reference',NEW.reference,
    'supplier_code',NEW.supplier_code,'supplier_name',NEW.supplier_name,'invoice_id',NEW.invoice_id,
    'movement_ids',NEW.movement_ids,'previous_amount',NEW.previous_amount::text,'corrected_amount',NEW.corrected_amount::text,
    'cash_account_id',NEW.cash_account_id,'statement_id',NEW.statement_id,
    'debit_account_id',NEW.debit_account_id,'credit_account_id',NEW.credit_account_id,
    'debit_account',dr_code,'credit_account',cr_code,
    'debit_dimension',NEW.debit_dimension,'credit_dimension',NEW.credit_dimension);
  entries:=jsonb_build_array(
    jsonb_build_object('account_code',dr_code,'dimension',NEW.debit_dimension,'dr',NEW.amount::numeric(20,4)::text,'cr','0.0000'),
    jsonb_build_object('account_code',cr_code,'dimension',NEW.credit_dimension,'dr','0.0000','cr',NEW.amount::numeric(20,4)::text));
  INSERT INTO finance.settlement_intents
    (id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,patient_amount,payer_amount,
     currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
  VALUES (gen_random_uuid(),NEW.facility_id,'supplier:'||NEW.kind||':'||NEW.id::text,NEW.id,
    encode(sha256(convert_to(jsonb_build_array(NEW.facility_id,NEW.occurred_at,snapshot,entries)::text,'UTF8')),'hex'),
    NEW.kind,'internal','facility',NEW.amount,0,0,'IDR','native_pending',
    NEW.amount,NEW.amount,snapshot,entries,NEW.occurred_at,now());
  RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.create_supplier_settlement() FROM PUBLIC,aluraya_runtime;
CREATE TRIGGER create_supplier_settlement AFTER UPDATE ON finance.supplier_documents
  FOR EACH ROW WHEN (OLD.status='submitted' AND NEW.status='approved')
  EXECUTE FUNCTION finance.create_supplier_settlement();

-- Unposted sources are already guarded. A posted receipt still needs its
-- clearing account until invoiced, and a posted invoice may still need payment.
CREATE FUNCTION finance.guard_supplier_retirement() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM finance.supplier_documents d WHERE d.facility_id=OLD.facility_id
      AND d.status='submitted' AND OLD.id IN (d.debit_account_id,d.credit_account_id)
  ) OR EXISTS (
    SELECT 1 FROM finance.inventory_valuations v
    WHERE v.facility_id=OLD.facility_id AND v.offset_account_id=OLD.id AND v.kind='receipt' AND v.status='approved'
      AND NOT EXISTS (
        SELECT 1 FROM finance.supplier_documents d WHERE d.facility_id=v.facility_id
          AND d.kind='supplier_invoice' AND d.status='approved' AND d.movement_ids @> ARRAY[v.movement_id]
      )
  ) OR EXISTS (
    SELECT 1 FROM finance.supplier_documents i
    WHERE i.facility_id=OLD.facility_id AND i.credit_account_id=OLD.id
      AND i.kind='supplier_invoice' AND i.status='approved' AND i.amount<>(
        SELECT COALESCE(sum(p.amount),0) FROM finance.supplier_documents p
         WHERE p.facility_id=i.facility_id AND p.invoice_id=i.id AND p.kind='supplier_payment' AND p.status='approved'
      )
  ) THEN
    RAISE EXCEPTION 'supplier account in use' USING ERRCODE='23514',CONSTRAINT='supplier_account_in_use';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER guard_supplier_retirement BEFORE UPDATE ON finance.accounts
  FOR EACH ROW WHEN (OLD.status='active' AND NEW.status='retired') EXECUTE FUNCTION finance.guard_supplier_retirement();

-- Retain the inventory guard on both reversal proposals and execution.
-- Independent reversals must not orphan a supplier or inventory balance.
CREATE OR REPLACE FUNCTION finance.guard_inventory_reversal() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE entry uuid; source_type text;
BEGIN
  IF TG_TABLE_NAME='reversal_proposals' THEN entry:=NEW.entry_id;
  ELSE entry:=NEW.original_entry_id; END IF;
  SELECT s.kind INTO source_type FROM finance.native_ledger_entries e
    JOIN finance.settlement_intents s ON s.facility_id=e.facility_id AND s.id=e.source_id
   WHERE e.facility_id=NEW.facility_id AND e.id=entry AND e.source_kind='settlement';
  IF source_type='inventory_cost' THEN
    RAISE EXCEPTION 'correct inventory at source' USING ERRCODE='23514',CONSTRAINT='inventory_reversal_blocked';
  ELSIF source_type IN ('price_correction','supplier_invoice','supplier_payment') THEN
    RAISE EXCEPTION 'supplier journals cannot be reversed independently' USING ERRCODE='23514',CONSTRAINT='supplier_reversal_blocked';
  END IF;
  RETURN NEW;
END $$;
