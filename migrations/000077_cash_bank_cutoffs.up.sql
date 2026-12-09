-- Explicit reviewed boundary, not an opening balance posting.
CREATE TABLE finance.cash_bank_cutoffs (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, account_id uuid NOT NULL,
 cutoff_at timestamptz NOT NULL, evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 1000),
 status text NOT NULL CHECK(status IN ('draft','submitted','approved','cancelled')), version bigint NOT NULL CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id), last_edited_by uuid NOT NULL REFERENCES iam.users(id),
 submitted_by uuid REFERENCES iam.users(id), reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz,
 cancel_reason text NOT NULL DEFAULT '', created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL,
 FOREIGN KEY(account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id), UNIQUE(id,facility_id),
 CHECK((status='draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND cancel_reason='') OR
 (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND cancel_reason='') OR
 (status='approved' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by AND cancel_reason='') OR
 (status='cancelled' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND length(btrim(cancel_reason)) BETWEEN 10 AND 1000))
);
CREATE UNIQUE INDEX cash_bank_cutoff_one_live ON finance.cash_bank_cutoffs(facility_id,account_id) WHERE status <> 'cancelled';
CREATE TABLE finance.cash_bank_cutoff_history (
 id uuid PRIMARY KEY, cutoff_id uuid NOT NULL, account_id uuid NOT NULL, facility_id uuid NOT NULL, version bigint NOT NULL,
 action text NOT NULL CHECK(action IN ('created','updated','submit','return','approve','cancel')),
 actor_id uuid NOT NULL REFERENCES iam.users(id), reason text NOT NULL DEFAULT '', snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 created_at timestamptz NOT NULL, UNIQUE(cutoff_id,version), FOREIGN KEY(cutoff_id,facility_id) REFERENCES finance.cash_bank_cutoffs(id,facility_id),
 FOREIGN KEY(account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id)
);
CREATE INDEX cash_bank_cutoff_history_account ON finance.cash_bank_cutoff_history(facility_id,account_id,created_at DESC,id DESC);
CREATE TABLE finance.cash_bank_cutoff_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES iam.users(id), request_key uuid NOT NULL,
 payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'), cutoff_id uuid NOT NULL,
 PRIMARY KEY(facility_id,actor_id,request_key), FOREIGN KEY(cutoff_id,facility_id) REFERENCES finance.cash_bank_cutoffs(id,facility_id)
);
CREATE FUNCTION finance.guard_cash_bank_cutoff() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cb finance.cash_bank_accounts%ROWTYPE;
BEGIN
 SELECT * INTO cb FROM finance.cash_bank_accounts WHERE id=NEW.account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR cb.kind<>'cash' OR cb.status<>'active' OR to_char(NEW.cutoff_at AT TIME ZONE INTERVAL '07:00','YYYY-MM-DD') <> cb.opening_date THEN
  RAISE EXCEPTION 'active cash and matching opening date in WIB required' USING ERRCODE='23514';
 END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by THEN RAISE EXCEPTION 'expected cutoff draft' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.created_by,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.created_by,OLD.created_at) OR NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved')) THEN RAISE EXCEPTION 'invalid cutoff transition' USING ERRCODE='23514'; END IF;
 IF (OLD.status<>'draft' OR NEW.status<>'draft') AND ROW(NEW.cutoff_at,NEW.evidence_ref,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.cutoff_at,OLD.evidence_ref,OLD.last_edited_by) THEN RAISE EXCEPTION 'cutoff content immutable after submission' USING ERRCODE='23514'; END IF;
 IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_cash_bank_cutoff BEFORE INSERT OR UPDATE ON finance.cash_bank_cutoffs FOR EACH ROW EXECUTE FUNCTION finance.guard_cash_bank_cutoff();
GRANT SELECT,INSERT,UPDATE ON finance.cash_bank_cutoffs TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.cash_bank_cutoff_history,finance.cash_bank_cutoff_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.cash_bank_cutoffs FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.cash_bank_cutoff_history,finance.cash_bank_cutoff_requests FROM aluraya_runtime;
