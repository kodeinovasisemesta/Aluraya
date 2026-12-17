-- Non-cash opening balances and monthly straight-line depreciation.
CREATE OR REPLACE FUNCTION finance.coa_matches_dimension(dim text, category text, normal text)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN dim IN ('patient_ar','payer_ar','cash','bank','inventory','fixed_asset') THEN category='asset' AND normal='debit'
    WHEN dim='unbilled_revenue' THEN category='revenue' AND normal='credit'
    WHEN dim IN ('deposit_liability','purchase_clearing','supplier_payable') THEN category='liability' AND normal='credit'
    WHEN dim='accumulated_depreciation' THEN category='asset' AND normal='credit'
    WHEN dim IN ('inventory_opening','asset_opening') THEN category='equity' AND normal='credit'
    WHEN dim IN ('discount','provider_fee','cogs','unit_expense','stock_variance','stock_loss','depreciation_expense')
      THEN category='expense' AND normal='debit'
    ELSE false
  END
$$;

ALTER TABLE finance.settlement_intents
  DROP CONSTRAINT settlement_intents_kind_check,
  ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN (
    'cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund',
    'deposit_refund','package_adjustment','bank_receipt','provider_fee','inventory_cost',
    'price_correction','supplier_invoice','supplier_payment','asset_opening','asset_depreciation')),
  DROP CONSTRAINT settlement_source_shape,
  ADD CONSTRAINT settlement_source_shape CHECK (
    total_dr=total_cr AND total_dr>0 AND
    CASE WHEN kind IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','asset_opening','asset_depreciation') THEN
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
  FOR EACH ROW WHEN (NEW.kind NOT IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','asset_opening','asset_depreciation'))
  EXECUTE FUNCTION finance.validate_settlement_lines();
CREATE UNIQUE INDEX fixed_asset_source ON finance.settlement_intents(facility_id,source_id)
  WHERE kind IN ('asset_opening','asset_depreciation');

CREATE TABLE finance.fixed_asset_documents (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE(id,facility_id),
 kind text NOT NULL CHECK (kind IN ('asset_opening','asset_depreciation')),
 status text NOT NULL, version bigint NOT NULL,
 asset_id uuid, code text NOT NULL CHECK(code ~ '^[A-Za-z0-9_.-]{1,64}$'),
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 2 AND 150),
 accounting_date date NOT NULL CHECK(isfinite(accounting_date)),
 amount numeric(20,4) NOT NULL CHECK(amount>0 AND amount<'Infinity'::numeric),
 cost numeric(20,4) NOT NULL CHECK(cost>0 AND cost<'Infinity'::numeric),
 residual numeric(20,4) NOT NULL CHECK(residual>=0 AND residual<cost),
 life_months integer NOT NULL CHECK(life_months BETWEEN 1 AND 600),
 installment integer NOT NULL,
 asset_account_id uuid NOT NULL, opening_account_id uuid NOT NULL,
 expense_account_id uuid NOT NULL, accumulated_account_id uuid NOT NULL,
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz, review_ref text,
 request_key uuid NOT NULL, request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 FOREIGN KEY(asset_id,facility_id) REFERENCES finance.fixed_asset_documents(id,facility_id),
 FOREIGN KEY(asset_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(opening_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(expense_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(accumulated_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 CHECK(cost-residual>=life_months*0.0001),
 CHECK((kind='asset_opening' AND asset_id IS NULL AND installment=0 AND amount=cost)
    OR (kind='asset_depreciation' AND asset_id IS NOT NULL AND installment BETWEEN 1 AND life_months)),
 CHECK((status='submitted' AND version=1 AND reviewed_at IS NULL AND reviewed_by IS NULL AND review_ref IS NULL)
    OR (status IN ('returned','approved') AND version=2 AND reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL
      AND reviewed_by<>created_by AND review_ref IS NOT NULL AND length(btrim(review_ref)) BETWEEN 10 AND 200))
);
CREATE UNIQUE INDEX asset_once ON finance.fixed_asset_documents(facility_id,lower(code))
 WHERE kind='asset_opening' AND status<>'returned';
CREATE UNIQUE INDEX asset_month_once ON finance.fixed_asset_documents(facility_id,asset_id,installment)
 WHERE kind='asset_depreciation' AND status<>'returned';
CREATE INDEX asset_document_queue ON finance.fixed_asset_documents(facility_id,created_at DESC,id DESC);
CREATE TABLE finance.fixed_asset_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL, request_key uuid NOT NULL,
 request_hash text NOT NULL, document_id uuid NOT NULL, PRIMARY KEY(facility_id,actor_id,request_key),
 FOREIGN KEY(document_id,facility_id) REFERENCES finance.fixed_asset_documents(id,facility_id)
);
REVOKE ALL ON finance.fixed_asset_documents,finance.fixed_asset_requests FROM PUBLIC,aluraya_runtime;
GRANT SELECT ON finance.fixed_asset_documents,finance.fixed_asset_requests TO aluraya_runtime;
GRANT INSERT,UPDATE ON finance.fixed_asset_documents TO aluraya_runtime;

-- Incremental difference of exact cumulative targets in ten-thousandths.
-- This avoids rounded monthly values leaving a balance after the last month.
CREATE FUNCTION finance.depreciation_amount(base numeric,months integer,n integer)
RETURNS numeric LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT ((div(base*10000*n,months)-div(base*10000*(n-1),months))*0.0001)::numeric(20,4)
$$;
GRANT EXECUTE ON FUNCTION finance.depreciation_amount(numeric,integer,integer) TO aluraya_runtime;
CREATE VIEW finance.fixed_asset_schedule AS
 SELECT a.id,a.facility_id,
    x.posted_count,x.posted_amount,(a.cost-x.posted_amount) AS book_value,
    CASE WHEN x.open_count=0 AND x.posted_count<a.life_months THEN
      CASE WHEN x.posted_count=0 THEN a.accounting_date
      ELSE (date_trunc('month',a.accounting_date::timestamp)+make_interval(months=>x.posted_count))::date END
    END AS next_due,
    CASE WHEN x.open_count=0 AND x.posted_count<a.life_months THEN
      finance.depreciation_amount(a.cost-a.residual,a.life_months,x.posted_count+1)
    END AS next_amount
 FROM finance.fixed_asset_documents a
 JOIN finance.settlement_intents s ON s.facility_id=a.facility_id AND s.source_id=a.id AND s.kind='asset_opening'
 JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_kind='settlement' AND e.source_id=s.id
 CROSS JOIN LATERAL (
   SELECT count(entry.id)::int posted_count,coalesce(sum(d.amount) FILTER (WHERE entry.id IS NOT NULL),0.0000) posted_amount,
     count(*) FILTER (WHERE entry.id IS NULL) open_count
   FROM finance.fixed_asset_documents d
   LEFT JOIN finance.settlement_intents dep ON dep.facility_id=d.facility_id AND dep.source_id=d.id AND dep.kind=d.kind
   LEFT JOIN finance.native_ledger_entries entry ON entry.facility_id=dep.facility_id AND entry.source_kind='settlement' AND entry.source_id=dep.id
   WHERE d.facility_id=a.facility_id AND d.asset_id=a.id AND d.kind='asset_depreciation' AND d.status<>'returned'
 ) x
 WHERE a.kind='asset_opening' AND a.status='approved';
GRANT SELECT ON finance.fixed_asset_schedule TO aluraya_runtime;

CREATE FUNCTION finance.guard_fixed_asset() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 a finance.fixed_asset_documents%ROWTYPE;
 due finance.fixed_asset_schedule%ROWTYPE;
 acct record;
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
 IF TG_OP='INSERT' AND NEW.kind='asset_depreciation' THEN
   SELECT * INTO a FROM finance.fixed_asset_documents WHERE facility_id=NEW.facility_id AND id=NEW.asset_id
      AND kind='asset_opening' AND status='approved' FOR UPDATE;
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
     CASE acct.id WHEN NEW.asset_account_id THEN 'fixed_asset' WHEN NEW.opening_account_id THEN 'asset_opening'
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
CREATE TRIGGER authorize_asset BEFORE INSERT OR UPDATE ON finance.fixed_asset_documents
 FOR EACH ROW EXECUTE FUNCTION finance.authorize_transfer_write();
CREATE TRIGGER guard_fixed_asset BEFORE INSERT OR UPDATE ON finance.fixed_asset_documents
 FOR EACH ROW EXECUTE FUNCTION finance.guard_fixed_asset();


CREATE FUNCTION finance.guard_asset_writer() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF current_user<>pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid=TG_RELID)) THEN
   RAISE EXCEPTION 'source requires approval' USING ERRCODE='23514',CONSTRAINT='asset_approval_required';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_asset_writer BEFORE INSERT ON finance.settlement_intents
 FOR EACH ROW WHEN (NEW.kind IN ('asset_opening','asset_depreciation')) EXECUTE FUNCTION finance.guard_asset_writer();

CREATE FUNCTION finance.track_fixed_asset() RETURNS trigger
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
    dr_dim:='fixed_asset'; cr_dim:='asset_opening';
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
CREATE TRIGGER track_fixed_asset AFTER INSERT OR UPDATE ON finance.fixed_asset_documents
 FOR EACH ROW EXECUTE FUNCTION finance.track_fixed_asset();

-- No independent reversal or shift to a different period through journal editing.
CREATE FUNCTION finance.guard_asset_journal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS (SELECT FROM finance.settlement_intents s
    JOIN finance.fixed_asset_documents d ON d.facility_id=s.facility_id AND d.id=s.source_id AND d.kind=s.kind
    WHERE s.facility_id=NEW.facility_id AND s.id=NEW.source_id AND d.accounting_date<>NEW.accounting_date) THEN
   RAISE EXCEPTION 'asset date mismatch' USING ERRCODE='23514',CONSTRAINT='asset_journal_date';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_asset_journal BEFORE INSERT OR UPDATE ON finance.journals
 FOR EACH ROW WHEN (NEW.source_kind='settlement') EXECUTE FUNCTION finance.guard_asset_journal();

CREATE FUNCTION finance.guard_asset_reversal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE entry uuid;
BEGIN
 IF TG_TABLE_NAME='reversal_proposals' THEN entry:=NEW.entry_id;
 ELSE entry:=NEW.original_entry_id; END IF;
 IF EXISTS (SELECT FROM finance.native_ledger_entries e
    JOIN finance.settlement_intents s ON s.facility_id=e.facility_id AND s.id=e.source_id
    WHERE e.facility_id=NEW.facility_id AND e.id=entry AND e.source_kind='settlement'
      AND s.kind IN ('asset_opening','asset_depreciation')) THEN
    RAISE EXCEPTION 'asset journal must match subledger' USING ERRCODE='23514',CONSTRAINT='asset_reversal_blocked';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_asset_reversal_proposal BEFORE INSERT ON finance.reversal_proposals
 FOR EACH ROW EXECUTE FUNCTION finance.guard_asset_reversal();
CREATE TRIGGER guard_asset_reversal BEFORE INSERT ON finance.native_ledger_reversals
 FOR EACH ROW EXECUTE FUNCTION finance.guard_asset_reversal();

CREATE FUNCTION finance.guard_asset_retirement() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS (SELECT FROM finance.fixed_asset_documents a
   LEFT JOIN finance.fixed_asset_schedule x ON x.facility_id=a.facility_id AND x.id=a.id
   WHERE a.facility_id=OLD.facility_id AND a.kind='asset_opening' AND a.status<>'returned'
     AND OLD.id IN (a.asset_account_id,a.opening_account_id,a.expense_account_id,a.accumulated_account_id)
     AND coalesce(x.posted_count,0)<a.life_months) THEN
   RAISE EXCEPTION 'unfinished depreciation' USING ERRCODE='23514',CONSTRAINT='asset_account_in_use';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_asset_retirement BEFORE UPDATE ON finance.accounts
 FOR EACH ROW WHEN (OLD.status='active' AND NEW.status='retired') EXECUTE FUNCTION finance.guard_asset_retirement();


-- No period may close (or be cancelled) between an approved opening,
-- its pending journal and its next required installment.
CREATE FUNCTION finance.guard_asset_period() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS (
   SELECT 1 FROM finance.fixed_asset_documents d
   WHERE d.facility_id=NEW.facility_id AND d.accounting_date BETWEEN NEW.start_date AND NEW.end_date
     AND d.status<>'returned' AND NOT EXISTS (
       SELECT 1 FROM finance.settlement_intents s
       JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_kind='settlement' AND e.source_id=s.id
       WHERE s.facility_id=d.facility_id AND s.source_id=d.id AND s.kind=d.kind)
 ) OR EXISTS (
   SELECT 1 FROM finance.fixed_asset_schedule x WHERE x.facility_id=NEW.facility_id
     AND x.next_due BETWEEN NEW.start_date AND NEW.end_date
 ) THEN
   RAISE EXCEPTION 'unfinished asset work' USING ERRCODE='23514',CONSTRAINT='asset_period_in_use';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_asset_period BEFORE UPDATE ON finance.periods
 FOR EACH ROW WHEN (OLD.status='open' AND NEW.status IN ('cancelled','closed')) EXECUTE FUNCTION finance.guard_asset_period();

