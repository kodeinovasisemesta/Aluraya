-- Serialized asset purchases use the existing asset card, period, review,
-- settlement and depreciation lifecycle. A purchase credits the same
-- clearing account later debited by the supplier invoice, never equity.
ALTER TABLE finance.fixed_asset_documents
 ADD COLUMN receipt_id uuid,
 ADD CONSTRAINT asset_receipt_fk FOREIGN KEY (receipt_id,facility_id)
   REFERENCES supply.purchase_receipts(id,facility_id),
 ADD CONSTRAINT asset_receipt_kind CHECK(receipt_id IS NULL OR kind='asset_opening');
CREATE UNIQUE INDEX asset_receipt_once ON finance.fixed_asset_documents(facility_id,receipt_id)
 WHERE receipt_id IS NOT NULL AND status<>'returned';

CREATE OR REPLACE FUNCTION finance.guard_fixed_asset() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 a finance.fixed_asset_documents%ROWTYPE;
 due finance.fixed_asset_schedule%ROWTYPE;
 acct record;
 purchase boolean:=false;
 n integer:=0;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current asset state required' USING ERRCODE='23514';
 END IF;
 IF TG_OP='UPDATE' THEN
   IF OLD.status<>'submitted' OR NEW.status NOT IN ('approved','returned') OR NEW.version<>2 OR
      (to_jsonb(NEW)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash'])
      IS DISTINCT FROM
      (to_jsonb(OLD)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash']) THEN
     RAISE EXCEPTION 'immutable asset' USING ERRCODE='23514';
   END IF;
   NEW.reviewed_at:=clock_timestamp();
   IF NEW.status='returned' THEN RETURN NEW; END IF;
 ELSIF NEW.status<>'submitted' THEN
   RAISE EXCEPTION 'submission required' USING ERRCODE='23514';
 ELSE
   NEW.created_at:=clock_timestamp();
 END IF;
 PERFORM 1 FROM finance.periods WHERE facility_id=NEW.facility_id AND status='open'
   AND NEW.accounting_date BETWEEN start_date AND end_date FOR UPDATE;
 IF NOT FOUND OR NEW.accounting_date>(clock_timestamp() AT TIME ZONE 'Asia/Jakarta')::date THEN
    RAISE EXCEPTION 'open period required' USING ERRCODE='23514',CONSTRAINT='asset_period';
 END IF;
 PERFORM 1 FROM finance.gl_owner_decisions WHERE facility_id=NEW.facility_id
   AND status='approved' AND mode='native' FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'native owner required' USING ERRCODE='23514',CONSTRAINT='asset_owner'; END IF;
 IF NEW.kind='asset_opening' AND NEW.receipt_id IS NOT NULL THEN
   -- Recheck the immutable receipt on submission and approval. The document
   -- cannot change price, acquisition date, facility or type of purchase.
   IF NOT EXISTS (SELECT 1 FROM supply.procurement_receipts r
       WHERE r.facility_id=NEW.facility_id AND r.receipt_id=NEW.receipt_id AND r.kind='asset'
         AND r.quantity=1 AND length(btrim(r.serial_number))>0
         AND r.amount=NEW.cost AND r.amount=NEW.amount
         AND (r.occurred_at AT TIME ZONE 'Asia/Jakarta')::date=NEW.accounting_date) THEN
     RAISE EXCEPTION 'asset receipt mismatch' USING ERRCODE='23514',CONSTRAINT='asset_receipt_match';
   END IF;
   purchase:=true;
 ELSIF NEW.kind='asset_depreciation' THEN
   SELECT * INTO a FROM finance.fixed_asset_documents WHERE facility_id=NEW.facility_id AND id=NEW.asset_id
      AND kind='asset_opening' AND status='approved' FOR UPDATE;
   purchase:=a.receipt_id IS NOT NULL;
 END IF;
 IF TG_OP='INSERT' AND NEW.kind='asset_depreciation' THEN
   SELECT * INTO due FROM finance.fixed_asset_schedule WHERE facility_id=NEW.facility_id AND id=NEW.asset_id;
   IF NOT FOUND OR due.next_due IS NULL OR NEW.accounting_date IS DISTINCT FROM due.next_due OR NEW.amount IS DISTINCT FROM due.next_amount THEN
     RAISE EXCEPTION 'stale or missing installment' USING ERRCODE='23514',CONSTRAINT='asset_schedule';
   END IF;
   NEW.code:=a.code; NEW.name:=a.name; NEW.cost:=a.cost; NEW.residual:=a.residual; NEW.life_months:=a.life_months;
   NEW.installment:=due.posted_count+1;
   NEW.asset_account_id:=a.asset_account_id; NEW.opening_account_id:=a.opening_account_id;
   NEW.expense_account_id:=a.expense_account_id; NEW.accumulated_account_id:=a.accumulated_account_id;
 END IF;
 FOR acct IN SELECT * FROM finance.accounts WHERE facility_id=NEW.facility_id
    AND id IN (NEW.asset_account_id,NEW.opening_account_id,NEW.expense_account_id,NEW.accumulated_account_id)
    ORDER BY lower(code),id FOR SHARE
 LOOP
   IF acct.status<>'active' OR finance.coa_matches_dimension(
     CASE acct.id WHEN NEW.asset_account_id THEN 'fixed_asset' WHEN NEW.opening_account_id THEN
       CASE WHEN purchase THEN 'purchase_clearing' ELSE 'asset_opening' END
     WHEN NEW.expense_account_id THEN 'depreciation_expense' ELSE 'accumulated_depreciation' END,
     acct.category,acct.normal_balance) IS NOT TRUE THEN
     RAISE EXCEPTION 'wrong account' USING ERRCODE='23514',CONSTRAINT='finance_mapping_coa';
   END IF;
   n:=n+1;
 END LOOP;
 IF EXISTS(SELECT FROM finance.cash_bank_accounts cb WHERE cb.facility_id=NEW.facility_id
    AND cb.coa_account_id=NEW.asset_account_id AND cb.status='active') THEN
    RAISE EXCEPTION 'cash account is not fixed asset' USING ERRCODE='23514',CONSTRAINT='asset_cash_coa';
 END IF;
 IF n<>4 THEN RAISE EXCEPTION 'four active accounts required' USING ERRCODE='23514',CONSTRAINT='finance_mapping_coa'; END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.guard_fixed_asset() FROM PUBLIC;

CREATE OR REPLACE FUNCTION finance.track_fixed_asset() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 dr finance.accounts%ROWTYPE;
 cr finance.accounts%ROWTYPE;
 dr_dim text;
 cr_dim text;
 snapshot jsonb;
 entries jsonb;
BEGIN
 INSERT INTO finance.fixed_asset_requests VALUES
   (NEW.facility_id,COALESCE(NEW.reviewed_by,NEW.created_by),NEW.request_key,NEW.request_hash,NEW.id);
 IF NEW.status<>'approved' THEN RETURN NULL; END IF;
 IF NEW.kind='asset_opening' THEN
    dr.id:=NEW.asset_account_id; cr.id:=NEW.opening_account_id;
    dr_dim:='fixed_asset'; cr_dim:=CASE WHEN NEW.receipt_id IS NULL THEN 'asset_opening' ELSE 'purchase_clearing' END;
 ELSE
    dr.id:=NEW.expense_account_id; cr.id:=NEW.accumulated_account_id;
    dr_dim:='depreciation_expense'; cr_dim:='accumulated_depreciation';
 END IF;
 SELECT code INTO STRICT dr.code FROM finance.accounts WHERE facility_id=NEW.facility_id AND id=dr.id;
 SELECT code INTO STRICT cr.code FROM finance.accounts WHERE facility_id=NEW.facility_id AND id=cr.id;
 snapshot:=jsonb_build_object('document_id',NEW.id,'asset_id',coalesce(NEW.asset_id,NEW.id),'code',NEW.code,
   'accounting_date',NEW.accounting_date,'installment',NEW.installment,'life_months',NEW.life_months,
   'debit_account_id',dr.id,'credit_account_id',cr.id,'debit_account',dr.code,'credit_account',cr.code,
   'debit_dimension',dr_dim,'credit_dimension',cr_dim);
 IF NEW.receipt_id IS NOT NULL THEN
   snapshot:=snapshot||jsonb_build_object('receipt_id',NEW.receipt_id);
 END IF;
 entries:=jsonb_build_array(
   jsonb_build_object('account_code',dr.code,'dimension',dr_dim,'dr',NEW.amount::text,'cr','0.0000'),
   jsonb_build_object('account_code',cr.code,'dimension',cr_dim,'dr','0.0000','cr',NEW.amount::text));
 INSERT INTO finance.settlement_intents
   (id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,patient_amount,payer_amount,
    currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
 VALUES (gen_random_uuid(),NEW.facility_id,'asset:'||NEW.kind||':'||NEW.id::text,NEW.id,
   encode(sha256(convert_to(jsonb_build_array(NEW.facility_id,snapshot,entries)::text,'UTF8')),'hex'),
   NEW.kind,'internal','facility',NEW.amount,0,0,'IDR','native_pending',
   NEW.amount,NEW.amount,snapshot,entries,NEW.accounting_date::timestamp AT TIME ZONE 'Asia/Jakarta',now());
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.track_fixed_asset() FROM PUBLIC;

-- Recognize a goods receipt once, on the asset or stock branch. After
-- approval the period checks for journal posting and depreciation take over.
CREATE VIEW finance.pending_purchase_receipts AS
 SELECT r.facility_id,r.receipt_id,r.occurred_at
 FROM supply.procurement_receipts r
 WHERE (r.kind='asset' AND NOT EXISTS (
   SELECT FROM finance.fixed_asset_documents a WHERE a.facility_id=r.facility_id
     AND a.receipt_id=r.receipt_id AND a.status='approved'))
 OR (r.kind='inventory' AND NOT EXISTS (
   SELECT FROM finance.inventory_valuations v WHERE v.facility_id=r.facility_id
     AND v.movement_id=r.receipt_id AND v.kind='receipt' AND v.status='approved'));
GRANT SELECT ON finance.pending_purchase_receipts TO aluraya_runtime;

-- Serialize a backdated delivery against the same facility lock used by
-- period closing. A closed period also fixes its opening balance, so a date
-- before that period is blocked until the later books are reopened.
CREATE FUNCTION finance.guard_purchase_calendar() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current calendar required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('finance.calendar:'||NEW.facility_id::text,0));
 IF TG_OP='INSERT' THEN
   IF EXISTS (SELECT FROM finance.periods p WHERE p.facility_id=NEW.facility_id AND p.status='closed'
     AND p.end_date>=(NEW.occurred_at AT TIME ZONE 'Asia/Jakarta')::date) THEN
     RAISE EXCEPTION 'receipt affects closed books' USING ERRCODE='23514',CONSTRAINT='purchase_receipt_period';
   END IF;
 ELSIF EXISTS (SELECT FROM finance.pending_purchase_receipts r WHERE r.facility_id=NEW.facility_id
           AND r.occurred_at<((NEW.end_date+1)::timestamp AT TIME ZONE 'Asia/Jakarta')) THEN
   RAISE EXCEPTION 'unrecognized purchase receipt' USING ERRCODE='23514',CONSTRAINT='pending_purchase_receipts';
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.guard_purchase_calendar() FROM PUBLIC;
CREATE TRIGGER guard_purchase_calendar AFTER INSERT ON supply.purchase_receipts
 FOR EACH ROW EXECUTE FUNCTION finance.guard_purchase_calendar();
CREATE TRIGGER guard_purchase_closing BEFORE UPDATE ON finance.periods
 FOR EACH ROW WHEN (OLD.status='open' AND NEW.status='closed')
 EXECUTE FUNCTION finance.guard_purchase_calendar();
