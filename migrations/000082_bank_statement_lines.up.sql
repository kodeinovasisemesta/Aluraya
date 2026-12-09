-- A manually attested statement line; never a live bank confirmation or posting.
ALTER TABLE finance.cash_bank_receipt_bindings ADD CONSTRAINT receipt_binding_active_reference UNIQUE(id,facility_id,account_id,status);
ALTER TABLE finance.cash_bank_refund_bindings ADD CONSTRAINT refund_binding_active_reference UNIQUE(id,facility_id,account_id,status);
CREATE TABLE finance.bank_statement_lines (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,account_id uuid NOT NULL,
 reference text NOT NULL CHECK(reference ~ '^[A-Za-z0-9_.-]{1,64}$'),booked_date text NOT NULL CHECK(booked_date ~ '^\d{4}-\d{2}-\d{2}$' AND booked_date::date::text=booked_date),
 direction text NOT NULL CHECK(direction IN ('in','out')),amount numeric(20,4) NOT NULL CHECK(amount>0 AND amount<=9999999999999999.9999),evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 1000),
 binding_kind text NOT NULL CHECK(binding_kind IN ('none','receipt','refund')),receipt_binding_id uuid,refund_binding_id uuid,
 status text NOT NULL CHECK(status IN ('draft','submitted','approved','cancelled','voided')),version bigint NOT NULL CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),last_edited_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),reviewed_at timestamptz,
 voided_by uuid REFERENCES iam.users(id),voided_at timestamptz,decision_reason text NOT NULL DEFAULT '',created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 binding_active_status text GENERATED ALWAYS AS (CASE WHEN status IN ('draft','submitted','approved') THEN 'active'::text ELSE NULL::text END) STORED,
 UNIQUE(id,facility_id),FOREIGN KEY(account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id),
 FOREIGN KEY(receipt_binding_id,facility_id,account_id,binding_active_status) REFERENCES finance.cash_bank_receipt_bindings(id,facility_id,account_id,status),
 FOREIGN KEY(refund_binding_id,facility_id,account_id,binding_active_status) REFERENCES finance.cash_bank_refund_bindings(id,facility_id,account_id,status),
 CHECK((binding_kind='none' AND receipt_binding_id IS NULL AND refund_binding_id IS NULL) OR (binding_kind='receipt' AND direction='in' AND receipt_binding_id IS NOT NULL AND refund_binding_id IS NULL) OR (binding_kind='refund' AND direction='out' AND refund_binding_id IS NOT NULL AND receipt_binding_id IS NULL)),
 CHECK((status='draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND decision_reason='') OR
 (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND decision_reason='') OR
 (status='approved' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by AND voided_by IS NULL AND voided_at IS NULL AND decision_reason='') OR
 (status='cancelled' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND length(btrim(decision_reason)) BETWEEN 10 AND 1000) OR
 (status='voided' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL AND voided_by<>reviewed_by AND voided_by<>created_by AND voided_by<>last_edited_by AND voided_by<>submitted_by AND length(btrim(decision_reason)) BETWEEN 10 AND 1000))
);
CREATE UNIQUE INDEX bank_statement_reference ON finance.bank_statement_lines(facility_id,account_id,lower(reference)) WHERE status IN ('draft','submitted','approved');
CREATE UNIQUE INDEX bank_statement_live_receipt ON finance.bank_statement_lines(facility_id,receipt_binding_id) WHERE receipt_binding_id IS NOT NULL AND status IN ('draft','submitted','approved');
CREATE UNIQUE INDEX bank_statement_live_refund ON finance.bank_statement_lines(facility_id,refund_binding_id) WHERE refund_binding_id IS NOT NULL AND status IN ('draft','submitted','approved');
CREATE INDEX bank_statement_list ON finance.bank_statement_lines(facility_id,account_id,created_at DESC,id DESC);
CREATE TABLE finance.bank_statement_line_history(id uuid PRIMARY KEY,line_id uuid NOT NULL,account_id uuid NOT NULL,facility_id uuid NOT NULL,version bigint NOT NULL,action text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),reason text NOT NULL DEFAULT '',snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),created_at timestamptz NOT NULL,UNIQUE(line_id,version),FOREIGN KEY(line_id,facility_id) REFERENCES finance.bank_statement_lines(id,facility_id));
CREATE TABLE finance.bank_statement_line_requests(facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),request_key uuid NOT NULL,payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),line_id uuid NOT NULL,PRIMARY KEY(facility_id,actor_id,request_key),FOREIGN KEY(line_id,facility_id) REFERENCES finance.bank_statement_lines(id,facility_id));
CREATE FUNCTION finance.guard_bank_statement_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cb finance.cash_bank_accounts%ROWTYPE; coa finance.accounts%ROWTYPE; sid uuid; source_amount numeric; source_valid boolean;
BEGIN
 SELECT * INTO cb FROM finance.cash_bank_accounts WHERE id=NEW.account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR cb.kind<>'bank' OR cb.status<>'active' THEN RAISE EXCEPTION 'active bank required' USING ERRCODE='23514'; END IF;
 IF TG_OP='INSERT' AND (NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by) THEN RAISE EXCEPTION 'expected statement draft' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' THEN
  IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.reference,NEW.created_by,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.reference,OLD.created_by,OLD.created_at) OR NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved') OR OLD.status='approved' AND NEW.status='voided') THEN RAISE EXCEPTION 'invalid statement transition' USING ERRCODE='23514'; END IF;
  IF (OLD.status<>'draft' OR NEW.status<>'draft') AND ROW(NEW.booked_date,NEW.direction,NEW.amount,NEW.evidence_ref,NEW.binding_kind,NEW.receipt_binding_id,NEW.refund_binding_id,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.booked_date,OLD.direction,OLD.amount,OLD.evidence_ref,OLD.binding_kind,OLD.receipt_binding_id,OLD.refund_binding_id,OLD.last_edited_by) THEN RAISE EXCEPTION 'submitted statement immutable' USING ERRCODE='23514'; END IF;
  IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
  IF OLD.status='approved' AND NEW.status='voided' AND ROW(NEW.submitted_by,NEW.reviewed_by,NEW.reviewed_at) IS DISTINCT FROM ROW(OLD.submitted_by,OLD.reviewed_by,OLD.reviewed_at) THEN RAISE EXCEPTION 'review immutable' USING ERRCODE='23514'; END IF;
 END IF;
 IF NEW.status IN ('draft','submitted','approved') AND NEW.binding_kind<>'none' THEN
  SELECT * INTO coa FROM finance.accounts WHERE id=cb.coa_account_id AND facility_id=NEW.facility_id FOR SHARE;
  IF NOT FOUND OR coa.status<>'active' OR coa.category<>'asset' OR coa.normal_balance<>'debit' THEN RAISE EXCEPTION 'active bank COA required' USING ERRCODE='23514'; END IF;
  IF NEW.binding_kind='receipt' THEN SELECT settlement_id INTO sid FROM finance.cash_bank_receipt_bindings WHERE id=NEW.receipt_binding_id AND account_id=NEW.account_id AND facility_id=NEW.facility_id AND status='active' FOR SHARE;
   source_valid := finance.bank_receipt_source_valid(NEW.facility_id,sid,coa.code);
  ELSE SELECT settlement_id INTO sid FROM finance.cash_bank_refund_bindings WHERE id=NEW.refund_binding_id AND account_id=NEW.account_id AND facility_id=NEW.facility_id AND status='active' FOR SHARE;
   source_valid := finance.bank_refund_source_valid(NEW.facility_id,sid,coa.code);
  END IF;
  SELECT amount INTO source_amount FROM finance.settlement_intents WHERE id=sid AND facility_id=NEW.facility_id;
  IF source_valid IS NOT TRUE OR source_amount IS DISTINCT FROM NEW.amount THEN RAISE EXCEPTION 'source mismatch' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_bank_statement_line BEFORE INSERT OR UPDATE ON finance.bank_statement_lines FOR EACH ROW EXECUTE FUNCTION finance.guard_bank_statement_line();
GRANT SELECT,INSERT,UPDATE ON finance.bank_statement_lines TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.bank_statement_line_history,finance.bank_statement_line_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.bank_statement_lines FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.bank_statement_line_history,finance.bank_statement_line_requests FROM aluraya_runtime;
