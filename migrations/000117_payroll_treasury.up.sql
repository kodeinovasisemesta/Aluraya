-- Finance receives only the approved facility-level payroll totals.
-- Accrual recognizes gross expense, net salary payable and withheld liabilities.
-- A payment records one independently reviewed bank debit, never a transfer instruction.
CREATE OR REPLACE FUNCTION finance.coa_matches_dimension(dim text, category text, normal text)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN dim IN ('patient_ar','payer_ar','cash','bank','inventory','fixed_asset') THEN category='asset' AND normal='debit'
    WHEN dim='unbilled_revenue' THEN category='revenue' AND normal='credit'
    WHEN dim IN ('deposit_liability','purchase_clearing','supplier_payable','payroll_payable','payroll_deduction') THEN category='liability' AND normal='credit'
    WHEN dim='accumulated_depreciation' THEN category='asset' AND normal='credit'
    WHEN dim IN ('inventory_opening','asset_opening') THEN category='equity' AND normal='credit'
    WHEN dim IN ('discount','provider_fee','cogs','unit_expense','stock_variance','stock_loss','depreciation_expense','payroll_expense')
      THEN category='expense' AND normal='debit'
    ELSE false
  END
$$;

ALTER TABLE finance.settlement_intents
  DROP CONSTRAINT settlement_intents_kind_check,
  ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN (
    'cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund',
    'deposit_refund','package_adjustment','bank_receipt','provider_fee','inventory_cost',
    'price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation','payroll_accrual','payroll_payment')),
  DROP CONSTRAINT settlement_source_shape,
  ADD CONSTRAINT settlement_source_shape CHECK (
    total_dr=total_cr AND total_dr>0 AND
    CASE WHEN kind IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation','payroll_accrual','payroll_payment') THEN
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
        WHEN 'payroll_accrual' THEN status='native_pending' AND source_key='payroll:payroll_accrual:'||source_id::text
        WHEN 'payroll_payment' THEN status='native_pending' AND source_key='payroll:payroll_payment:'||source_id::text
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
      AND NOT starts_with(source_key,'payroll:')
    END
  );

DROP TRIGGER settlement_lines_guard ON finance.settlement_intents;
CREATE TRIGGER settlement_lines_guard BEFORE INSERT ON finance.settlement_intents
  FOR EACH ROW WHEN (NEW.kind NOT IN ('provider_fee','inventory_cost','price_correction','supplier_invoice','supplier_payment','supplier_credit','asset_opening','asset_depreciation','payroll_accrual','payroll_payment'))
  EXECUTE FUNCTION finance.validate_settlement_lines();

CREATE TRIGGER payroll_source_writer BEFORE INSERT ON finance.settlement_intents
 FOR EACH ROW WHEN (NEW.kind IN ('payroll_accrual','payroll_payment')) EXECUTE FUNCTION finance.supplier_writer_guard();
CREATE UNIQUE INDEX payroll_source_document ON finance.settlement_intents(facility_id,source_id)
 WHERE kind IN ('payroll_accrual','payroll_payment');

CREATE TABLE finance.payroll_documents (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, run_id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN ('payroll_accrual','payroll_payment')),
 status text NOT NULL, version bigint NOT NULL CHECK (version>0),
 expense_account_id uuid, payable_account_id uuid NOT NULL, deduction_account_id uuid,
 cash_account_id uuid, bank_account_id uuid, statement_id uuid,
 statement_active_status text GENERATED ALWAYS AS
   (CASE WHEN statement_id IS NOT NULL AND status<>'returned' THEN 'approved'::text END) STORED,
 gross numeric(20,4) NOT NULL, deductions numeric(20,4) NOT NULL, net numeric(20,4) NOT NULL,
 occurred_at timestamptz NOT NULL, accounting_date date NOT NULL,
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz, review_ref text,
 request_key uuid NOT NULL, request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 UNIQUE(facility_id,run_id,version),
 FOREIGN KEY(expense_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(payable_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(deduction_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(bank_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(cash_account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id),
 FOREIGN KEY(statement_id,facility_id,cash_account_id,statement_active_status)
   REFERENCES finance.bank_statement_lines(id,facility_id,account_id,status),
 CHECK(gross=net+deductions AND gross<'Infinity'::numeric AND net>0 AND deductions>=0 AND net=trunc(net)),
 CHECK((status='submitted' AND reviewed_by IS NULL AND reviewed_at IS NULL AND review_ref IS NULL)
    OR (status IN ('approved','returned') AND reviewed_by IS NOT NULL AND reviewed_by<>created_by
       AND reviewed_at IS NOT NULL AND reviewed_at>=created_at AND review_ref IS NOT NULL AND length(btrim(review_ref)) BETWEEN 10 AND 200)),
 CHECK((kind='payroll_accrual' AND expense_account_id IS NOT NULL AND (deduction_account_id IS NOT NULL)=(deductions>0)
           AND statement_id IS NULL AND cash_account_id IS NULL AND bank_account_id IS NULL)
    OR (kind='payroll_payment' AND expense_account_id IS NULL AND deduction_account_id IS NULL
           AND statement_id IS NOT NULL AND cash_account_id IS NOT NULL AND bank_account_id IS NOT NULL))
);
CREATE UNIQUE INDEX payroll_one_active ON finance.payroll_documents(facility_id,run_id,kind) WHERE status<>'returned';
CREATE INDEX payroll_by_statement ON finance.payroll_documents(facility_id,statement_id) WHERE statement_id IS NOT NULL;
CREATE TABLE finance.payroll_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL, request_key uuid NOT NULL,
 request_hash text NOT NULL, document_id uuid NOT NULL REFERENCES finance.payroll_documents(id),
 PRIMARY KEY(facility_id,actor_id,request_key)
);
REVOKE ALL ON finance.payroll_documents,finance.payroll_requests FROM PUBLIC,aluraya_runtime;
GRANT SELECT ON finance.payroll_documents,finance.payroll_requests TO aluraya_runtime;
GRANT INSERT(id,facility_id,run_id,kind,status,version,expense_account_id,payable_account_id,deduction_account_id,statement_id,
 created_by,evidence_ref,request_key,request_hash) ON finance.payroll_documents TO aluraya_runtime;
GRANT UPDATE(status,version,reviewed_by,review_ref,request_key,request_hash) ON finance.payroll_documents TO aluraya_runtime;

-- Use the same approved, unclaimed statement lines as supplier payments. The
-- central unique bank_statement_uses key resolves competing applications.
CREATE VIEW finance.payroll_funds AS
 SELECT p.id AS run_id,f.* FROM people.payroll_payables p
 JOIN finance.supplier_funds f ON f.facility_id=p.facility_id AND f.kind='bank' AND f.amount=p.net
  AND f.booked_date::date>=p.period_end
 WHERE NOT EXISTS (SELECT FROM finance.periods x WHERE x.facility_id=p.facility_id AND x.status='closed' AND x.end_date>=f.booked_date::date);
GRANT SELECT ON finance.payroll_funds TO aluraya_runtime;

CREATE FUNCTION finance.guard_payroll_document() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
 SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 p record;
 a record;
 n int:=0;
 expected_version bigint;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'live payroll state required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('finance.calendar:'||NEW.facility_id::text,0));
 SELECT * INTO p FROM people.payroll_payables WHERE facility_id=NEW.facility_id AND id=NEW.run_id;
 IF NOT FOUND OR NEW.created_by IN (p.created_by,p.approved_by) OR NEW.reviewed_by IN (p.created_by,p.approved_by) THEN
   RAISE EXCEPTION 'independent finance staff required' USING ERRCODE='23514',CONSTRAINT='payroll_independent';
 END IF;
 IF TG_OP='UPDATE' THEN
   IF OLD.status<>'submitted' OR NEW.status NOT IN ('approved','returned') OR NEW.version<>OLD.version+1 OR
      (to_jsonb(NEW)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash','statement_active_status'])
      IS DISTINCT FROM
      (to_jsonb(OLD)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash','statement_active_status']) THEN
     RAISE EXCEPTION 'immutable payroll' USING ERRCODE='23514';
   END IF;
   NEW.reviewed_at:=clock_timestamp();
   IF NEW.status='returned' THEN RETURN NEW; END IF;
   IF (NEW.gross,NEW.deductions,NEW.net) IS DISTINCT FROM (p.gross,p.deductions,p.net) THEN
     RAISE EXCEPTION 'payroll totals changed' USING ERRCODE='23514';
   END IF;
 ELSE
   SELECT coalesce(max(version),0)+1 INTO expected_version FROM finance.payroll_documents
     WHERE facility_id=NEW.facility_id AND run_id=NEW.run_id;
   IF NEW.status<>'submitted' OR NEW.version<>expected_version THEN
     RAISE EXCEPTION 'payroll revision changed' USING ERRCODE='23514';
   END IF;
   NEW.created_at:=clock_timestamp();
   NEW.gross:=p.gross;
   NEW.deductions:=p.deductions;
   NEW.net:=p.net;
   IF NEW.kind='payroll_accrual' THEN
     NEW.accounting_date:=p.period_end;
     NEW.occurred_at:=p.period_end::timestamp AT TIME ZONE 'Asia/Jakarta';
   ELSE
     SELECT d.payable_account_id INTO NEW.payable_account_id
       FROM finance.payroll_documents d
       JOIN finance.settlement_intents s ON s.source_id=d.id AND s.facility_id=d.facility_id AND s.kind=d.kind
       JOIN finance.native_ledger_entries e ON e.source_id=s.id AND e.source_kind='settlement' AND e.facility_id=s.facility_id
      WHERE d.facility_id=NEW.facility_id AND d.run_id=NEW.run_id AND d.kind='payroll_accrual'
        AND d.status='approved' AND d.net=p.net;
     IF NOT FOUND THEN RAISE EXCEPTION 'unposted payroll' USING ERRCODE='23514'; END IF;
     SELECT f.cash_account_id,cb.coa_account_id,f.booked_date::date,
       greatest(f.booked_date::date::timestamp AT TIME ZONE 'Asia/Jakarta',f.cutoff_at)
       INTO NEW.cash_account_id,NEW.bank_account_id,NEW.accounting_date,NEW.occurred_at
       FROM finance.payroll_funds f JOIN finance.cash_bank_accounts cb ON cb.id=f.cash_account_id AND cb.facility_id=f.facility_id
       WHERE f.run_id=p.id AND f.facility_id=p.facility_id AND f.statement_id=NEW.statement_id;
     IF NOT FOUND THEN RAISE EXCEPTION 'ineligible bank statement' USING ERRCODE='23514',CONSTRAINT='payroll_statement'; END IF;
   END IF;
 END IF;
 IF NEW.occurred_at>clock_timestamp() OR EXISTS (SELECT FROM finance.periods x WHERE x.facility_id=p.facility_id
      AND x.status='closed' AND x.end_date>=NEW.accounting_date) THEN
   RAISE EXCEPTION 'closed or future payroll' USING ERRCODE='23514',CONSTRAINT='payroll_period';
 END IF;
 IF NEW.kind='payroll_payment' THEN
   PERFORM 1 FROM finance.cash_bank_accounts cb JOIN finance.bank_statement_lines b
      ON b.facility_id=cb.facility_id AND b.account_id=cb.id
     WHERE cb.id=NEW.cash_account_id AND cb.facility_id=NEW.facility_id AND cb.status='active' AND cb.kind='bank'
       AND cb.coa_account_id=NEW.bank_account_id AND b.id=NEW.statement_id AND b.status='approved'
       AND b.amount=NEW.net AND b.booked_date::date=NEW.accounting_date AND b.direction='out' AND b.binding_kind='none'
     FOR SHARE OF cb,b;
   IF NOT FOUND THEN RAISE EXCEPTION 'bank evidence changed' USING ERRCODE='23514',CONSTRAINT='payroll_statement'; END IF;
 END IF;
 FOR a IN SELECT * FROM finance.accounts WHERE facility_id=p.facility_id
   AND id IN (NEW.expense_account_id,NEW.payable_account_id,NEW.deduction_account_id,NEW.bank_account_id)
   ORDER BY lower(code),id FOR SHARE
 LOOP
   IF a.status<>'active' OR finance.coa_matches_dimension(CASE a.id
     WHEN NEW.expense_account_id THEN 'payroll_expense' WHEN NEW.payable_account_id THEN 'payroll_payable'
     WHEN NEW.deduction_account_id THEN 'payroll_deduction' ELSE 'bank' END,a.category,a.normal_balance) IS NOT TRUE THEN
     RAISE EXCEPTION 'invalid payroll account' USING ERRCODE='23514',CONSTRAINT='finance_mapping_coa';
   END IF;
   n:=n+1;
 END LOOP;
 IF n<>2+(NEW.kind='payroll_accrual' AND p.deductions>0)::int THEN
   RAISE EXCEPTION 'payroll accounts required' USING ERRCODE='23514',CONSTRAINT='finance_mapping_coa';
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.guard_payroll_document() FROM PUBLIC;
CREATE TRIGGER authorize_payroll BEFORE INSERT OR UPDATE ON finance.payroll_documents
 FOR EACH ROW EXECUTE FUNCTION finance.authorize_transfer_write();
CREATE TRIGGER guard_payroll_document BEFORE INSERT OR UPDATE ON finance.payroll_documents
 FOR EACH ROW EXECUTE FUNCTION finance.guard_payroll_document();
CREATE TRIGGER guard_payroll_statement_use AFTER INSERT OR UPDATE ON finance.payroll_documents
 FOR EACH ROW EXECUTE FUNCTION finance.guard_statement_use();
CREATE FUNCTION finance.track_payroll_document() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
 SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 amount numeric(20,4);
 entries jsonb;
 snapshot jsonb;
 codes record;
BEGIN
 INSERT INTO finance.payroll_requests VALUES
    (NEW.facility_id,coalesce(NEW.reviewed_by,NEW.created_by),NEW.request_key,NEW.request_hash,NEW.id);
 IF NEW.status<>'approved' THEN RETURN NULL; END IF;

 SELECT payable.code AS payable,expense.code AS expense,retained.code AS retained,bank.code AS bank
 INTO STRICT codes FROM finance.accounts payable
 LEFT JOIN finance.accounts expense ON expense.id=NEW.expense_account_id
 LEFT JOIN finance.accounts retained ON retained.id=NEW.deduction_account_id
 LEFT JOIN finance.accounts bank ON bank.id=NEW.bank_account_id
 WHERE payable.id=NEW.payable_account_id;
 -- Only aggregate amounts and accounting keys belong in journal metadata.
 snapshot:=jsonb_build_object('run_id',NEW.run_id,'document_id',NEW.id,'document_version',NEW.version,
    'accounting_date',NEW.accounting_date,'payable_account_id',NEW.payable_account_id);
 IF NEW.kind='payroll_accrual' THEN
   amount:=NEW.gross;
   snapshot:=snapshot||jsonb_build_object('expense_account_id',NEW.expense_account_id,'deduction_account_id',NEW.deduction_account_id);
   entries:=jsonb_build_array(
     jsonb_build_object('account_code',codes.expense,'dimension','payroll_expense','dr',NEW.gross::text,'cr','0.0000'),
     jsonb_build_object('account_code',codes.payable,'dimension','payroll_payable','dr','0.0000','cr',NEW.net::text));
   IF NEW.deductions>0 THEN
     entries:=entries||jsonb_build_array(jsonb_build_object('account_code',codes.retained,'dimension','payroll_deduction',
       'dr','0.0000','cr',NEW.deductions::text));
   END IF;
 ELSE
   amount:=NEW.net;
   snapshot:=snapshot||jsonb_build_object('cash_account_id',NEW.cash_account_id,'statement_id',NEW.statement_id,
     'credit_account_id',NEW.bank_account_id,'credit_account',codes.bank,'credit_dimension','bank');
   entries:=jsonb_build_array(
     jsonb_build_object('account_code',codes.payable,'dimension','payroll_payable','dr',NEW.net::text,'cr','0.0000'),
     jsonb_build_object('account_code',codes.bank,'dimension','bank','dr','0.0000','cr',NEW.net::text));
 END IF;
 INSERT INTO finance.settlement_intents
   (id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,patient_amount,payer_amount,
    currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
 VALUES (gen_random_uuid(),NEW.facility_id,'payroll:'||NEW.kind||':'||NEW.id::text,NEW.id,
   encode(sha256(convert_to(jsonb_build_array(NEW.facility_id,NEW.occurred_at,snapshot,entries)::text,'UTF8')),'hex'),
   NEW.kind,'internal','facility',amount,0,0,'IDR','native_pending',amount,amount,snapshot,entries,NEW.occurred_at,clock_timestamp());
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.track_payroll_document() FROM PUBLIC;
CREATE TRIGGER track_payroll_document AFTER INSERT OR UPDATE ON finance.payroll_documents
 FOR EACH ROW EXECUTE FUNCTION finance.track_payroll_document();

CREATE FUNCTION finance.payroll_payment_source_valid(fac uuid, sid uuid, funding uuid)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
 SELECT EXISTS (
   SELECT FROM finance.settlement_intents s
   JOIN finance.payroll_documents d ON d.facility_id=s.facility_id AND d.id=s.source_id AND d.kind=s.kind
   JOIN finance.cash_bank_accounts cb ON cb.facility_id=d.facility_id AND cb.id=d.cash_account_id
   JOIN finance.bank_statement_lines b ON b.facility_id=d.facility_id AND b.id=d.statement_id AND b.account_id=cb.id
   JOIN finance.bank_statement_uses u ON u.facility_id=d.facility_id AND u.statement_id=b.id
    AND u.owner_id=d.id AND u.owner_kind='payroll_documents'
   WHERE s.facility_id=fac AND s.id=sid AND s.kind='payroll_payment'
    AND d.status='approved' AND d.net=s.amount AND d.occurred_at=s.occurred_at
    AND cb.kind='bank' AND cb.id=funding AND cb.coa_account_id=d.bank_account_id
    AND cb.id::text=s.mapping_snapshot->>'cash_account_id' AND b.id::text=s.mapping_snapshot->>'statement_id'
    AND cb.coa_account_id::text=s.mapping_snapshot->>'credit_account_id'
    AND b.direction='out' AND b.binding_kind='none' AND b.status='approved' AND b.amount=d.net
    AND b.booked_date::date=d.accounting_date
 )
$$;
GRANT EXECUTE ON FUNCTION finance.payroll_payment_source_valid(uuid,uuid,uuid) TO aluraya_runtime;

CREATE VIEW finance.payroll_register AS
 SELECT d.*,s.id AS settlement_id,CASE WHEN e.id IS NOT NULL THEN 'posted' ELSE j.status END AS journal_status,
   expense.code AS expense_account,payable.code AS payable_account,ded.code AS deduction_account,bank.code AS bank_account,
   cb.code AS cash_account_code,b.reference,b.booked_date
 FROM finance.payroll_documents d
 JOIN finance.accounts payable ON payable.id=d.payable_account_id
 LEFT JOIN finance.accounts expense ON expense.id=d.expense_account_id
 LEFT JOIN finance.accounts ded ON ded.id=d.deduction_account_id
 LEFT JOIN finance.accounts bank ON bank.id=d.bank_account_id
 LEFT JOIN finance.cash_bank_accounts cb ON cb.id=d.cash_account_id
 LEFT JOIN finance.bank_statement_lines b ON b.id=d.statement_id
 LEFT JOIN finance.settlement_intents s ON s.facility_id=d.facility_id AND s.kind=d.kind AND s.source_id=d.id
 LEFT JOIN finance.journals j ON j.facility_id=s.facility_id AND j.source_kind='settlement' AND j.source_id=s.id AND j.status NOT IN ('withdrawn','cancelled')
 LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_kind='settlement' AND e.source_id=s.id;
GRANT SELECT ON finance.payroll_register TO aluraya_runtime;

-- Unpaid posted liabilities may roll forward. Unposted accruals and pending
-- payments block closing as of their own accounting date.
CREATE VIEW finance.payroll_pending AS
 SELECT p.facility_id,p.id AS run_id,p.period_end AS accounting_date FROM people.payroll_payables p
 WHERE NOT EXISTS (SELECT FROM finance.payroll_register d WHERE d.facility_id=p.facility_id AND d.run_id=p.id
   AND d.kind='payroll_accrual' AND d.journal_status='posted')
 UNION ALL
 SELECT d.facility_id,d.run_id,d.accounting_date FROM finance.payroll_register d
 WHERE d.kind='payroll_payment' AND d.status<>'returned' AND d.journal_status IS DISTINCT FROM 'posted';
GRANT SELECT ON finance.payroll_pending TO aluraya_runtime;
CREATE FUNCTION finance.guard_payroll_period() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('finance.calendar:'||NEW.facility_id::text,0));
 IF EXISTS (SELECT FROM finance.payroll_pending WHERE facility_id=NEW.facility_id AND accounting_date<=NEW.end_date) THEN
   RAISE EXCEPTION 'unfinished payroll work' USING ERRCODE='23514',CONSTRAINT='payroll_period';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_payroll_period BEFORE UPDATE ON finance.periods
 FOR EACH ROW WHEN (OLD.status='open' AND NEW.status='closed') EXECUTE FUNCTION finance.guard_payroll_period();

CREATE FUNCTION finance.guard_payroll_journal() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF EXISTS (SELECT FROM finance.payroll_register d WHERE d.facility_id=NEW.facility_id
   AND d.settlement_id=NEW.source_id AND d.accounting_date<>NEW.accounting_date) THEN
   RAISE EXCEPTION 'payroll date mismatch' USING ERRCODE='23514',CONSTRAINT='payroll_journal_date';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_payroll_journal BEFORE INSERT OR UPDATE ON finance.journals
 FOR EACH ROW WHEN (NEW.source_kind='settlement') EXECUTE FUNCTION finance.guard_payroll_journal();

CREATE FUNCTION finance.guard_payroll_reversal() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE entry uuid;
BEGIN
 IF TG_TABLE_NAME='reversal_proposals' THEN entry:=NEW.entry_id;
 ELSE entry:=NEW.original_entry_id; END IF;
 IF EXISTS (SELECT FROM finance.native_ledger_entries e JOIN finance.settlement_intents s
    ON s.facility_id=e.facility_id AND s.id=e.source_id WHERE e.facility_id=NEW.facility_id
      AND e.id=entry AND e.source_kind='settlement' AND s.kind IN ('payroll_accrual','payroll_payment')) THEN
   RAISE EXCEPTION 'independent payroll reversal' USING ERRCODE='23514',CONSTRAINT='payroll_reversal';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_payroll_reversal_proposal BEFORE INSERT ON finance.reversal_proposals
 FOR EACH ROW EXECUTE FUNCTION finance.guard_payroll_reversal();
CREATE TRIGGER guard_payroll_reversal BEFORE INSERT ON finance.native_ledger_reversals
 FOR EACH ROW EXECUTE FUNCTION finance.guard_payroll_reversal();

CREATE FUNCTION finance.guard_payroll_retirement() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF EXISTS (SELECT FROM finance.payroll_documents d WHERE d.facility_id=OLD.facility_id AND
    ((d.status='submitted' AND OLD.id IN (d.expense_account_id,d.payable_account_id,d.deduction_account_id,d.bank_account_id))
      OR (d.kind='payroll_accrual' AND d.status='approved' AND d.payable_account_id=OLD.id
          AND NOT EXISTS (SELECT FROM finance.payroll_documents pay WHERE pay.facility_id=d.facility_id AND pay.run_id=d.run_id
             AND pay.kind='payroll_payment' AND pay.status='approved')))) THEN
   RAISE EXCEPTION 'outstanding payroll' USING ERRCODE='23514',CONSTRAINT='payroll_account';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_payroll_retirement BEFORE UPDATE ON finance.accounts
 FOR EACH ROW WHEN (OLD.status='active' AND NEW.status='retired') EXECUTE FUNCTION finance.guard_payroll_retirement();
-- Only aggregate fields are visible from Finance. Keep the most recent
-- returned proposal to explain why an operator is being asked to resubmit.
ALTER TABLE finance.payroll_documents ADD FOREIGN KEY (run_id,facility_id) REFERENCES people.payroll_runs(id,facility_id);
CREATE VIEW finance.payroll_queue AS
 SELECT p.*,a.id AS accrual_id,b.id AS payment_id,b.statement_id,
   greatest(coalesce(a.version,0),coalesce(b.version,0)) AS version,
   CASE WHEN b.status='submitted' THEN b.created_by WHEN a.status='submitted' THEN a.created_by END AS submitted_by,
   CASE
    WHEN a.id IS NULL OR a.status='returned' THEN 'accrual_due'
    WHEN a.status='submitted' THEN 'accrual_submitted'
    WHEN a.journal_status IS DISTINCT FROM 'posted' THEN 'accrual_approved'
    WHEN b.id IS NULL OR b.status='returned' THEN 'payment_due'
    WHEN b.status='submitted' THEN 'payment_submitted'
    WHEN b.journal_status IS DISTINCT FROM 'posted' THEN 'payment_approved'
    ELSE 'paid' END AS status
 FROM people.payroll_payables p
 LEFT JOIN LATERAL (SELECT id,version,created_by,status,journal_status FROM finance.payroll_register
   WHERE facility_id=p.facility_id AND run_id=p.id AND kind='payroll_accrual' ORDER BY version DESC LIMIT 1) a ON true
 LEFT JOIN LATERAL (SELECT id,version,created_by,status,journal_status,statement_id FROM finance.payroll_register
   WHERE facility_id=p.facility_id AND run_id=p.id AND kind='payroll_payment' ORDER BY version DESC LIMIT 1) b ON true;
GRANT SELECT ON finance.payroll_queue TO aluraya_runtime;
