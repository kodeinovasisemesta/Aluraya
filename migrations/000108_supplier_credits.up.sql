-- A physical supplier return consumes inventory at the receipt's cost.
-- Keep the amount on purchase clearing until the vendor credit is approved.
-- No cash movement is implied, and no original journal is rewritten.
ALTER TABLE finance.supplier_documents
 ADD COLUMN return_id uuid,
 ADD FOREIGN KEY(return_id,facility_id) REFERENCES supply.purchase_returns(id,facility_id),
 DROP CONSTRAINT supplier_documents_kind_check,
 ADD CONSTRAINT supplier_documents_kind_check
   CHECK(kind IN ('supplier_invoice','supplier_payment','price_correction','supplier_credit')),
 DROP CONSTRAINT supplier_documents_check3,
 ADD CONSTRAINT supplier_document_origin CHECK (
    (kind='supplier_credit')=(return_id IS NOT NULL) AND
    CASE kind
      WHEN 'supplier_credit' THEN invoice_id IS NOT NULL AND cash_account_id IS NULL AND statement_id IS NULL AND cardinality(movement_ids)=0
      WHEN 'supplier_payment' THEN invoice_id IS NOT NULL AND cash_account_id IS NOT NULL AND cardinality(movement_ids)=0
      ELSE invoice_id IS NULL AND cash_account_id IS NULL AND statement_id IS NULL
        AND array_ndims(movement_ids)=1 AND array_lower(movement_ids,1)=1 AND cardinality(movement_ids) BETWEEN 1 AND 50
    END
 );
CREATE UNIQUE INDEX supplier_credit_return ON finance.supplier_documents(facility_id,return_id)
 WHERE kind='supplier_credit' AND status<>'returned';
CREATE UNIQUE INDEX supplier_credit_reference ON finance.supplier_documents(facility_id,lower(supplier_code),lower(reference))
 WHERE kind='supplier_credit' AND status<>'returned';

-- A return reserves its full amount exactly once, including while the credit
-- awaits review or needs resubmission. Only an approved credit reduces AP.
CREATE OR REPLACE VIEW finance.supplier_balances AS
 SELECT d.facility_id,d.id,d.due_date,d.amount-coalesce(p.settled,0.0000) AS outstanding,
        d.amount-coalesce(p.payments,0.0000)-coalesce(r.held,0.0000) AS available
 FROM finance.supplier_documents d
 LEFT JOIN LATERAL (
   SELECT sum(x.amount) FILTER (WHERE x.status='approved') AS settled,
          sum(x.amount) FILTER (WHERE x.kind='supplier_payment') AS payments
   FROM finance.supplier_documents x WHERE x.facility_id=d.facility_id AND x.invoice_id=d.id AND x.status<>'returned'
 ) p ON true
 LEFT JOIN LATERAL (
   SELECT sum(t.amount) AS held FROM supply.purchase_returns t
   WHERE t.facility_id=d.facility_id AND t.invoice_id=d.id AND t.status<>'returned'
 ) r ON true
 WHERE d.kind='supplier_invoice' AND d.status='approved';

-- Runs before guard_supplier_document, which rechecks the derived accounts,
-- timestamps and immutable review state. Physical returns take the same lock.
CREATE FUNCTION finance.derive_supplier_credit() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE inv finance.supplier_documents%ROWTYPE;
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF NEW.kind='supplier_payment' THEN
   IF NOT EXISTS (SELECT FROM finance.supplier_balances b WHERE b.facility_id=NEW.facility_id
                   AND b.id=NEW.invoice_id AND NEW.amount<=b.available) THEN
     RAISE EXCEPTION 'payment exceeds unreserved payable' USING ERRCODE='23514',CONSTRAINT='supplier_balance';
   END IF;
   RETURN NEW;
 END IF;
 SELECT d.* INTO inv FROM supply.purchase_returns r
 JOIN finance.supplier_documents d ON d.id=r.invoice_id AND d.facility_id=r.facility_id
 JOIN finance.inventory_valuations v ON v.facility_id=r.facility_id AND v.movement_id=r.movement_id
 WHERE r.facility_id=NEW.facility_id AND r.id=NEW.return_id AND r.status='approved'
   AND d.kind='supplier_invoice' AND d.status='approved' AND d.movement_ids @> ARRAY[r.receipt_id]
   AND v.status='approved' AND v.delta=-r.quantity AND v.amount=r.amount AND v.offset_dimension='purchase_clearing'
   AND v.offset_account_id=d.debit_account_id AND NEW.amount=r.amount
   AND NEW.occurred_at>=greatest(r.occurred_at,d.occurred_at);
 IF NOT FOUND THEN
   RAISE EXCEPTION 'invalid credit for purchase return' USING ERRCODE='23514',CONSTRAINT='supplier_credit_match';
 END IF;
 NEW.invoice_id:=inv.id;
 NEW.supplier_code:=inv.supplier_code; NEW.supplier_name:=inv.supplier_name;
 NEW.invoice_date:=inv.invoice_date; NEW.due_date:=inv.due_date;
 NEW.debit_account_id:=inv.credit_account_id; NEW.debit_dimension:='supplier_payable';
 NEW.credit_account_id:=inv.debit_account_id; NEW.credit_dimension:='purchase_clearing';
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.derive_supplier_credit() FROM PUBLIC;
CREATE TRIGGER derive_supplier_credit BEFORE INSERT ON finance.supplier_documents
 FOR EACH ROW WHEN (NEW.kind IN ('supplier_credit','supplier_payment')) EXECUTE FUNCTION finance.derive_supplier_credit();

-- Lock the historical clearing account before the warehouse releases goods.
CREATE FUNCTION finance.check_return_account() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 PERFORM a.id FROM finance.supplier_documents d JOIN finance.accounts a
   ON a.facility_id=d.facility_id AND a.id=d.debit_account_id
   WHERE d.facility_id=NEW.facility_id AND d.id=NEW.invoice_id AND a.status='active' FOR SHARE OF a;
 IF NOT FOUND THEN
   RAISE EXCEPTION 'inactive clearing account' USING ERRCODE='23514',CONSTRAINT='finance_mapping_coa';
 END IF;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.check_return_account() FROM PUBLIC;
CREATE TRIGGER check_return_account AFTER INSERT ON supply.purchase_returns
 FOR EACH ROW EXECUTE FUNCTION finance.check_return_account();

-- Keep the original receipt clearing account for the outbound leg.

CREATE OR REPLACE VIEW finance.inventory_cost_basis AS
WITH facts AS (
 SELECT m.facility_id,m.id AS movement_id,m.batch_id,m.item_id,m.location_id,m.kind,m.issue_movement_id,
        m.source_domain,m.occurred_at,m.delta,o.position,
        prev.movement_id AS predecessor,prior.inventory_account_id,
        COALESCE(prior.quantity_after,0.0000) AS qty,COALESCE(prior.value_after,0.0000)+COALESCE(pc.delta,0.0000) AS carrying,
        coalesce(inv.debit_account_id,original.offset_account_id) AS original_offset_id,
        CASE m.kind
          WHEN 'opening' THEN 'inventory_opening'
          WHEN 'receipt' THEN 'purchase_clearing'
          WHEN 'adjustment' THEN CASE WHEN m.source_domain='supply.purchase_return'
                 THEN 'purchase_clearing' ELSE 'stock_variance' END
          WHEN 'destruction' THEN 'stock_loss'
          WHEN 'return' THEN original.offset_dimension
          WHEN 'issue' THEN CASE m.source_domain WHEN 'pharmacy.dispensing' THEN 'cogs'
                                                WHEN 'care.consumption' THEN 'unit_expense' END
        END AS offset_dimension,
        CASE
          WHEN m.source_domain='supply.purchase_return' AND (inv.id IS NULL OR -m.delta<>ret.quantity
            OR ret.amount IS DISTINCT FROM finance.proportional_cost(prior.value_after+coalesce(pc.delta,0.0000),-m.delta,nullif(prior.quantity_after,0)))
            THEN 'Periksa bukti dan biaya retur pembelian.'
          WHEN pc.pending THEN 'Selesaikan koreksi harga penerimaan di Utang pemasok.'
          WHEN prev.movement_id IS NOT NULL AND prior.movement_id IS NULL THEN 'Selesaikan valuasi mutasi sebelumnya pada batch ini.'
          WHEN m.kind='issue' AND m.source_domain NOT IN ('pharmacy.dispensing','care.consumption') THEN 'Periksa sumber pengeluaran stok.'
          WHEN m.kind='return' AND (original.movement_id IS NULL OR original_move.source_domain<>m.source_domain
                 OR returned.qty+m.delta > -original.delta) THEN 'Periksa pengeluaran asal dan jumlah retur.'
          WHEN m.delta<0 AND -m.delta>COALESCE(prior.quantity_after,0) THEN 'Jumlah keluar melebihi stok yang telah dinilai.'
        END AS reason,
        CASE WHEN m.kind='return' AND original.movement_id IS NOT NULL THEN
          finance.proportional_cost(original.amount,returned.qty+m.delta,-original.delta)-returned.cost
          WHEN m.delta<0 AND prior.quantity_after>0 THEN
          finance.proportional_cost(prior.value_after+COALESCE(pc.delta,0.0000),-m.delta,prior.quantity_after)
        END AS expected_amount
 FROM supply.valuation_order o
 JOIN supply.movements m ON m.id=o.movement_id AND m.facility_id=o.facility_id
 LEFT JOIN LATERAL (
    SELECT x.movement_id FROM supply.valuation_order x
    WHERE x.facility_id=o.facility_id AND x.batch_id=o.batch_id AND x.position<o.position
    ORDER BY x.position DESC LIMIT 1
 ) prev ON true
 LEFT JOIN finance.inventory_valuations prior ON prior.facility_id=o.facility_id AND prior.movement_id=prev.movement_id AND prior.status='approved'
 LEFT JOIN finance.receipt_price_changes pc ON pc.facility_id=prior.facility_id AND pc.movement_id=prior.movement_id
 LEFT JOIN supply.purchase_returns ret ON ret.facility_id=m.facility_id AND ret.status<>'returned'
    AND ret.id=CASE WHEN m.source_domain='supply.purchase_return' THEN m.source_key::uuid END
 LEFT JOIN finance.supplier_documents inv ON inv.facility_id=ret.facility_id AND inv.id=ret.invoice_id
 LEFT JOIN finance.inventory_valuations original ON m.kind='return' AND original.facility_id=o.facility_id AND original.movement_id=m.issue_movement_id
    AND original.batch_id=o.batch_id AND original.kind='issue' AND original.status='approved'
 LEFT JOIN supply.movements original_move ON original_move.facility_id=original.facility_id AND original_move.id=original.movement_id
 LEFT JOIN LATERAL (
    SELECT COALESCE(sum(r.delta),0) AS qty,COALESCE(sum(r.amount),0) AS cost
    FROM finance.inventory_valuations r JOIN supply.valuation_order ro
      ON ro.movement_id=r.movement_id AND ro.facility_id=r.facility_id
    WHERE m.kind='return' AND r.facility_id=o.facility_id AND r.issue_movement_id=m.issue_movement_id
      AND r.status='approved' AND r.kind='return' AND ro.position<o.position
 ) returned ON true
)
SELECT *,CASE WHEN reason IS NOT NULL THEN reason
              WHEN expected_amount>9999999999999999.9999 OR expected_amount<0 THEN 'Nilai biaya berada di luar batas pencatatan.'
         END AS blocked_reason FROM facts;

CREATE OR REPLACE FUNCTION finance.create_inventory_cost() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
  m supply.movements%ROWTYPE;
  inventory_code text;
  offset_code text;
  dim text;
  snapshot jsonb;
  entries jsonb;
BEGIN
  SELECT * INTO STRICT m FROM supply.movements WHERE facility_id=NEW.facility_id AND id=NEW.movement_id;
  dim:=CASE
    WHEN m.kind='opening' THEN 'inventory_opening'
    WHEN m.kind='receipt' THEN 'purchase_clearing'
    WHEN m.kind='destruction' THEN 'stock_loss'
    WHEN m.kind='adjustment' AND m.source_domain='supply.purchase_return' THEN 'purchase_clearing'
    WHEN m.kind='adjustment' THEN 'stock_variance'
    WHEN m.kind IN ('issue','return') AND m.source_domain='pharmacy.dispensing' THEN 'cogs'
    WHEN m.kind IN ('issue','return') AND m.source_domain='care.consumption' THEN 'unit_expense'
  END;
  IF dim IS NULL OR dim IS DISTINCT FROM NEW.offset_dimension OR m.delta=0 THEN
    RAISE EXCEPTION 'invalid inventory movement for journal source' USING ERRCODE='23514';
  END IF;
  IF m.kind='return' AND NOT EXISTS (
    SELECT 1 FROM finance.inventory_valuations v
     WHERE v.facility_id=NEW.facility_id AND v.movement_id=m.issue_movement_id AND v.status='approved'
       AND v.kind='issue' AND v.batch_id=m.batch_id AND v.offset_dimension=dim
       AND v.offset_account_id=NEW.offset_account_id AND v.inventory_account_id=NEW.inventory_account_id
  ) THEN
    RAISE EXCEPTION 'return must restore the same issue accounts' USING ERRCODE='23514';
  END IF;
  -- The universal validate_settlement_coa trigger rechecks and locks both
  -- account codes and categories. Facility-scoped UUIDs come from the review.
  SELECT a.code,b.code INTO STRICT inventory_code,offset_code
    FROM finance.accounts a JOIN finance.accounts b ON b.facility_id=a.facility_id
   WHERE a.facility_id=NEW.facility_id AND a.id=NEW.inventory_account_id AND b.id=NEW.offset_account_id;
  snapshot:=jsonb_build_object('movement_id',m.id,'movement_kind',m.kind,'source_domain',m.source_domain,
    'issue_movement_id',m.issue_movement_id,'batch_id',m.batch_id,'item_id',m.item_id,'location_id',m.location_id,
    'inventory_account_id',NEW.inventory_account_id,'offset_account_id',NEW.offset_account_id,
    'inventory_account',inventory_code,'offset_account',offset_code,'offset_dimension',dim,
    'delta',m.delta::text,'valuation_version',NEW.version);
  entries:=jsonb_build_array(
    jsonb_build_object('account_code',CASE WHEN m.delta>0 THEN inventory_code ELSE offset_code END,
                       'dimension',CASE WHEN m.delta>0 THEN 'inventory' ELSE dim END,
                       'dr',NEW.amount::numeric(20,4)::text,'cr','0.0000'),
    jsonb_build_object('account_code',CASE WHEN m.delta>0 THEN offset_code ELSE inventory_code END,
                       'dimension',CASE WHEN m.delta>0 THEN dim ELSE 'inventory' END,
                       'dr','0.0000','cr',NEW.amount::numeric(20,4)::text));
  INSERT INTO finance.settlement_intents
    (id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,patient_amount,payer_amount,
     currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
  VALUES (gen_random_uuid(),NEW.facility_id,'supply:inventory_cost:'||m.id::text,m.id,
    encode(sha256(convert_to(jsonb_build_array(NEW.facility_id,snapshot,entries)::text,'UTF8')),'hex'),
    'inventory_cost','internal','facility',NEW.amount,0,0,'IDR','native_pending',
    NEW.amount,NEW.amount,snapshot,entries,m.occurred_at,now());
  RETURN NULL;
END $$;

-- Prevent closure while the physical return or its credit remains unresolved.

CREATE OR REPLACE VIEW finance.pending_purchase_receipts AS
 SELECT r.facility_id,r.receipt_id,r.occurred_at
 FROM supply.procurement_receipts r
 WHERE (r.kind='asset' AND NOT EXISTS (
   SELECT FROM finance.fixed_asset_documents a WHERE a.facility_id=r.facility_id
     AND a.receipt_id=r.receipt_id AND a.status='approved'))
 OR (r.kind='inventory' AND NOT EXISTS (
   SELECT FROM finance.inventory_valuations v WHERE v.facility_id=r.facility_id
     AND v.movement_id=r.receipt_id AND v.kind='receipt' AND v.status='approved'))
 UNION ALL
 SELECT r.facility_id,r.id,r.occurred_at FROM supply.purchase_returns r
 WHERE r.status<>'returned' AND NOT EXISTS (
   SELECT FROM finance.supplier_documents d WHERE d.facility_id=r.facility_id AND d.return_id=r.id
   AND d.kind='supplier_credit' AND d.status='approved'
 );

CREATE OR REPLACE FUNCTION finance.guard_supplier_retirement() RETURNS trigger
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
    SELECT FROM finance.supplier_documents i
    JOIN finance.supplier_balances b ON b.id=i.id AND b.facility_id=i.facility_id
    WHERE i.facility_id=OLD.facility_id AND
       ((i.credit_account_id=OLD.id AND b.outstanding>0)
         OR (i.debit_account_id=OLD.id AND EXISTS (
            SELECT FROM supply.purchase_returns r
            WHERE r.facility_id=i.facility_id AND r.invoice_id=i.id AND r.status<>'returned'
              AND NOT EXISTS (SELECT FROM finance.supplier_documents c
                WHERE c.facility_id=i.facility_id AND c.return_id=r.id AND c.status='approved')
         )))
  ) THEN
    RAISE EXCEPTION 'supplier account in use' USING ERRCODE='23514',CONSTRAINT='supplier_account_in_use';
  END IF;
  RETURN NEW;
END $$;

-- Supplier credits follow the existing independent review and posting process.

ALTER TABLE finance.settlement_intents
  DROP CONSTRAINT settlement_intents_kind_check,
  ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN (
    'cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund',
    'deposit_refund','package_adjustment','bank_receipt','provider_fee','inventory_cost',
    'price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation')),
  DROP CONSTRAINT settlement_source_shape,
  ADD CONSTRAINT settlement_source_shape CHECK (
    total_dr=total_cr AND total_dr>0 AND
    CASE WHEN kind IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation') THEN
      method='internal' AND party='facility'
      AND patient_id IS NULL AND payment_id IS NULL AND invoice_id IS NULL
      AND cash_mapping_id IS NULL AND ar_mapping_id IS NULL AND deposit_mapping_id IS NULL
      AND verified_provider='' AND provider_event_id='' AND reversal_of_intent_id IS NULL
      AND amount=total_dr AND patient_amount=0 AND payer_amount=0
      AND CASE kind
        WHEN 'provider_fee' THEN status IN ('native_pending','voided') AND source_key='bank:provider_fee:'||source_id::text
        WHEN 'inventory_cost' THEN status='native_pending' AND source_key='supply:inventory_cost:'||source_id::text
        WHEN 'asset_opening' THEN status='native_pending' AND source_key='asset:asset_opening:'||source_id::text
        WHEN 'asset_depreciation' THEN status='native_pending' AND source_key='asset:asset_depreciation:'||source_id::text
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
      AND NOT starts_with(source_key,'asset:')
    END
  );

DROP TRIGGER settlement_lines_guard ON finance.settlement_intents;
CREATE TRIGGER settlement_lines_guard BEFORE INSERT ON finance.settlement_intents
  FOR EACH ROW WHEN (NEW.kind NOT IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation'))
  EXECUTE FUNCTION finance.validate_settlement_lines();
CREATE UNIQUE INDEX supplier_credit_source ON finance.settlement_intents(facility_id,source_id)
 WHERE kind='supplier_credit';
CREATE TRIGGER supplier_credit_writer BEFORE INSERT ON finance.settlement_intents
 FOR EACH ROW WHEN (NEW.kind='supplier_credit') EXECUTE FUNCTION finance.supplier_writer_guard();

CREATE OR REPLACE FUNCTION finance.create_supplier_settlement() RETURNS trigger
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
    'return_id',NEW.return_id,'movement_ids',NEW.movement_ids,'previous_amount',NEW.previous_amount::text,'corrected_amount',NEW.corrected_amount::text,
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
  ELSIF source_type IN ('price_correction','supplier_invoice','supplier_payment','supplier_credit') THEN
    RAISE EXCEPTION 'supplier journals cannot be reversed independently' USING ERRCODE='23514',CONSTRAINT='supplier_reversal_blocked';
  END IF;
  RETURN NEW;
END $$;
