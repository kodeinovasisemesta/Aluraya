-- A guarantor may transfer more than the chosen invoices owe. The excess is a
-- liability: one internal bank source per confirmed transfer, booked separately
-- from the invoice receipts and approved by the same independent reviewer.
ALTER TABLE finance.payer_remittances
  ADD COLUMN overpayment numeric(20,4) NOT NULL DEFAULT 0,
  ADD COLUMN overpayment_account_id uuid,
  ADD COLUMN overpayment_account_code text NOT NULL DEFAULT '',
  ADD COLUMN overpayment_account_name text NOT NULL DEFAULT '',
  ADD CONSTRAINT payer_remittances_overpayment_account_fkey FOREIGN KEY (overpayment_account_id) REFERENCES finance.accounts(id),
  ADD CONSTRAINT payer_remittances_overpayment_check CHECK (
    overpayment>=0 AND overpayment=trunc(overpayment) AND overpayment<amount
    AND (overpayment>0)=(overpayment_account_id IS NOT NULL)
    AND (overpayment>0)=(overpayment_account_code<>'')),
  DROP CONSTRAINT payer_remittances_items_check,
  ADD CONSTRAINT payer_remittances_items_check CHECK (
    jsonb_typeof(items)='array' AND jsonb_array_length(items)<=50
    AND jsonb_array_length(items)>=CASE WHEN overpayment>0 THEN 1 ELSE 2 END);

CREATE OR REPLACE FUNCTION finance.coa_matches_dimension(dim text, category text, normal text)
 RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN dim IN ('patient_ar','payer_ar','cash','bank','inventory','fixed_asset') THEN category='asset' AND normal='debit'
    WHEN dim='unbilled_revenue' THEN category='revenue' AND normal='credit'
    WHEN dim IN ('deposit_liability','purchase_clearing','supplier_payable','payroll_payable','payroll_deduction','payer_overpayment') THEN category='liability' AND normal='credit'
    WHEN dim='accumulated_depreciation' THEN category='asset' AND normal='credit'
    WHEN dim IN ('inventory_opening','asset_opening') THEN category='equity' AND normal='credit'
    WHEN dim IN ('discount','provider_fee','cogs','unit_expense','stock_variance','stock_loss','depreciation_expense','payroll_expense')
      THEN category='expense' AND normal='debit'
    ELSE false
  END
$$;

CREATE OR REPLACE FUNCTION finance.guard_remittance() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
   IF NEW.status<>'submitted' OR NEW.received_at>clock_timestamp() OR
      (SELECT count(DISTINCT item->>'invoice_number')<>count(*) OR
              bool_and(item=jsonb_build_object('invoice_number',item->>'invoice_number','amount',item->>'amount')
                       AND (item->>'invoice_number') ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$' AND
                       (item->>'amount') ~ '^[1-9][0-9]{0,15}[.]0000$') IS NOT TRUE OR
              count(item->>'amount')<>count(*) OR sum((item->>'amount')::numeric)<>NEW.amount-NEW.overpayment
         FROM jsonb_array_elements(NEW.items) item) THEN
     RAISE EXCEPTION 'invalid transfer allocations' USING ERRCODE='23514';
   END IF;
 ELSE
   IF OLD.status<>'submitted' OR NEW.status NOT IN ('confirmed','rejected') OR
      (to_jsonb(OLD)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','statement_active_status'])
      IS DISTINCT FROM (to_jsonb(NEW)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','statement_active_status']) THEN
     RAISE EXCEPTION 'immutable transfer' USING ERRCODE='23514';
   END IF;
 END IF;
 IF NEW.status<>'rejected' THEN
   PERFORM 1 FROM finance.bank_statement_lines l
    JOIN finance.cash_bank_accounts b ON b.id=l.account_id AND b.facility_id=l.facility_id
    JOIN finance.accounts a ON a.id=b.coa_account_id AND a.facility_id=b.facility_id
    JOIN finance.cash_mappings m ON m.facility_id=a.facility_id AND m.bank_account=a.code
    WHERE l.facility_id=NEW.facility_id AND l.id=NEW.statement_id AND l.account_id=NEW.account_id AND l.status='approved'
      AND l.binding_kind='none' AND l.direction='in' AND l.amount=NEW.amount AND l.version=NEW.statement_version
      AND l.reference=NEW.statement_reference AND l.booked_date=NEW.booked_date
      AND b.kind='bank' AND b.status='active' AND a.status='active' AND finance.coa_matches_dimension('bank',a.category,a.normal_balance)
      AND m.id=NEW.cash_mapping_id AND m.status='active' FOR SHARE;
   IF NOT FOUND THEN RAISE EXCEPTION 'invalid transfer source' USING ERRCODE='23514'; END IF;
   IF NEW.overpayment>0 THEN
     -- Patient deposits are reconciled per payment, so their account stays apart.
     PERFORM 1 FROM finance.accounts a WHERE a.facility_id=NEW.facility_id AND a.id=NEW.overpayment_account_id
       AND a.code=NEW.overpayment_account_code AND a.status='active'
       AND finance.coa_matches_dimension('payer_overpayment',a.category,a.normal_balance)
       AND NOT EXISTS (SELECT FROM finance.cash_mappings m WHERE m.facility_id=a.facility_id AND m.status='active'
         AND lower(m.deposit_liability_account)=lower(a.code)) FOR SHARE;
     IF NOT FOUND THEN
       RAISE EXCEPTION 'invalid overpayment account' USING ERRCODE='23514',CONSTRAINT='payer_overpayment_account';
     END IF;
   END IF;
 END IF;
 RETURN NEW;
END $$;

ALTER TABLE finance.settlement_intents
  DROP CONSTRAINT settlement_intents_kind_check,
  ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN (
    'cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund',
    'deposit_refund','package_adjustment','bank_receipt','provider_fee','inventory_cost',
    'price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation','payroll_accrual','payroll_payment',
    'payer_overpayment')),
  DROP CONSTRAINT settlement_source_shape,
  ADD CONSTRAINT settlement_source_shape CHECK (
    total_dr=total_cr AND total_dr>0 AND
    CASE WHEN kind IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation','payroll_accrual','payroll_payment','payer_overpayment') THEN
      method='internal' AND party='facility'
      AND patient_id IS NULL AND payment_id IS NULL AND invoice_id IS NULL
      AND cash_mapping_id IS NULL AND ar_mapping_id IS NULL AND deposit_mapping_id IS NULL
      AND verified_provider='' AND provider_event_id='' AND reversal_of_intent_id IS NULL
      AND amount=total_dr AND patient_amount=0 AND payer_amount=0
      AND CASE kind
        WHEN 'provider_fee' THEN status IN ('native_pending','voided') AND source_key='bank:provider_fee:'||source_id::text
        WHEN 'payer_overpayment' THEN status='native_pending' AND source_key='bank:payer_overpayment:'||source_id::text
        WHEN 'inventory_cost' THEN status='native_pending' AND source_key='supply:inventory_cost:'||source_id::text
        WHEN 'asset_opening' THEN status='native_pending' AND source_key='asset:asset_opening:'||source_id::text
        WHEN 'asset_depreciation' THEN status='native_pending' AND source_key='asset:asset_depreciation:'||source_id::text
        WHEN 'payroll_accrual' THEN status='native_pending' AND source_key='payroll:payroll_accrual:'||source_id::text
        WHEN 'payroll_payment' THEN status='native_pending' AND source_key='payroll:payroll_payment:'||source_id::text
        ELSE status='native_pending' AND source_key='supplier:'||kind||':'||source_id::text
      END
    ELSE
      status='native_pending' AND patient_id IS NOT NULL
      AND cash_mapping_id IS NOT NULL AND ar_mapping_id IS NOT NULL AND deposit_mapping_id IS NOT NULL
      AND patient_amount+payer_amount=amount AND amount=trunc(amount)
      AND patient_amount=trunc(patient_amount) AND payer_amount=trunc(payer_amount)
      AND NOT starts_with(source_key,'bank:')
      AND NOT starts_with(source_key,'supply:inventory_cost:')
      AND NOT starts_with(source_key,'supplier:')
      AND NOT starts_with(source_key,'asset:')
      AND NOT starts_with(source_key,'payroll:')
    END
  );

DROP TRIGGER settlement_lines_guard ON finance.settlement_intents;
CREATE TRIGGER settlement_lines_guard BEFORE INSERT ON finance.settlement_intents
  FOR EACH ROW WHEN (NEW.kind NOT IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation','payroll_accrual','payroll_payment','payer_overpayment'))
  EXECUTE FUNCTION finance.validate_settlement_lines();
-- Only the owner's trigger below may write this source.
CREATE TRIGGER payer_overpayment_writer BEFORE INSERT ON finance.settlement_intents
  FOR EACH ROW WHEN (NEW.kind='payer_overpayment') EXECUTE FUNCTION finance.supplier_writer_guard();
CREATE UNIQUE INDEX payer_overpayment_source ON finance.settlement_intents(facility_id,source_id) WHERE kind='payer_overpayment';

CREATE FUNCTION finance.record_payer_overpayment() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE bank finance.accounts%ROWTYPE; snapshot jsonb; entries jsonb;
BEGIN
 SELECT a.* INTO STRICT bank FROM finance.cash_bank_accounts b JOIN finance.accounts a ON a.facility_id=b.facility_id AND a.id=b.coa_account_id
  WHERE b.facility_id=NEW.facility_id AND b.id=NEW.account_id AND b.kind='bank' AND b.status='active' FOR SHARE OF b,a;
 snapshot:=jsonb_build_object('transfer_id',NEW.id,'statement_id',NEW.statement_id,'cash_account_id',NEW.account_id,
   'bank_coa_id',bank.id,'bank_account',bank.code,'guarantor_code',NEW.guarantor_code,
   'overpayment_account_id',NEW.overpayment_account_id,'overpayment_account',NEW.overpayment_account_code);
 entries:=jsonb_build_array(
   jsonb_build_object('account_code',bank.code,'dimension','bank','dr',NEW.overpayment::text,'cr','0.0000'),
   jsonb_build_object('account_code',NEW.overpayment_account_code,'dimension','payer_overpayment','dr','0.0000','cr',NEW.overpayment::text));
 INSERT INTO finance.settlement_intents
   (id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,patient_amount,payer_amount,
    currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
 VALUES (gen_random_uuid(),NEW.facility_id,'bank:payer_overpayment:'||NEW.id::text,NEW.id,
   encode(sha256(convert_to(jsonb_build_array(NEW.facility_id,NEW.received_at,snapshot,entries)::text,'UTF8')),'hex'),
   'payer_overpayment','internal','facility',NEW.overpayment,0,0,'IDR','native_pending',
   NEW.overpayment,NEW.overpayment,snapshot,entries,NEW.received_at,clock_timestamp());
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.record_payer_overpayment() FROM PUBLIC;
CREATE TRIGGER record_payer_overpayment AFTER UPDATE ON finance.payer_remittances
  FOR EACH ROW WHEN (OLD.status='submitted' AND NEW.status='confirmed' AND NEW.overpayment>0)
  EXECUTE FUNCTION finance.record_payer_overpayment();

CREATE FUNCTION finance.payer_overpayment_source_valid(f uuid, sid uuid, bank uuid) RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
 SELECT EXISTS (
  SELECT FROM finance.settlement_intents s
  JOIN finance.payer_remittances t ON t.facility_id=s.facility_id AND t.id=s.source_id
  JOIN finance.cash_bank_accounts cb ON cb.facility_id=t.facility_id AND cb.id=t.account_id
  JOIN finance.bank_statement_uses u ON u.facility_id=t.facility_id AND u.statement_id=t.statement_id
    AND u.owner_id=t.id AND u.owner_kind='payer_remittances'
  WHERE s.facility_id=f AND s.id=sid AND s.kind='payer_overpayment' AND t.status='confirmed'
    AND t.account_id=bank AND s.amount=t.overpayment AND s.occurred_at=t.received_at
    AND s.mapping_snapshot->>'bank_coa_id'=cb.coa_account_id::text
    AND s.mapping_snapshot->>'overpayment_account_id'=t.overpayment_account_id::text)
$$;
GRANT EXECUTE ON FUNCTION finance.payer_overpayment_source_valid(uuid,uuid,uuid) TO aluraya_runtime;
