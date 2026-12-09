-- Preparation/review only: no reversal, posting, or automatic data.
CREATE TABLE finance.reversal_proposals (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL,
 entry_id uuid NOT NULL REFERENCES finance.native_ledger_entries(id),
 period_id uuid NOT NULL, accounting_date date NOT NULL CHECK(isfinite(accounting_date)),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 3 AND 500),
 status text NOT NULL CHECK(status IN ('draft','submitted','approved','cancelled')),
 version bigint NOT NULL CHECK(version > 0),
 entry_snapshot jsonb NOT NULL CHECK(jsonb_typeof(entry_snapshot)='object'),
 period_snapshot jsonb NOT NULL CHECK(jsonb_typeof(period_snapshot)='object'),
 created_by uuid NOT NULL REFERENCES iam.users(id), last_edited_by uuid NOT NULL REFERENCES iam.users(id),
 submitted_by uuid REFERENCES iam.users(id), reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz,
 cancelled_by uuid REFERENCES iam.users(id), cancelled_at timestamptz, cancel_reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL,
 FOREIGN KEY(period_id,facility_id) REFERENCES finance.periods(id,facility_id), UNIQUE(id,facility_id),
 CHECK ((status IN ('draft','cancelled') AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL)
   OR (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL)
   OR (status='approved' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by)),
 CHECK ((status='cancelled' AND cancelled_by IS NOT NULL AND cancelled_at IS NOT NULL AND length(btrim(cancel_reason)) BETWEEN 10 AND 1000)
   OR (status<>'cancelled' AND cancelled_by IS NULL AND cancelled_at IS NULL AND cancel_reason=''))
);
CREATE UNIQUE INDEX reversal_proposal_live_entry ON finance.reversal_proposals(facility_id,entry_id) WHERE status <> 'cancelled';
CREATE INDEX reversal_proposals_scope ON finance.reversal_proposals(facility_id,created_at DESC,id);
CREATE TABLE finance.reversal_proposal_history (
 id uuid PRIMARY KEY, proposal_id uuid NOT NULL, facility_id uuid NOT NULL, version bigint NOT NULL,
 action text NOT NULL CHECK(action IN ('created','updated','submit','return','approve','reopen','cancel')),
 actor_id uuid NOT NULL REFERENCES iam.users(id), reason text NOT NULL DEFAULT '', snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'), created_at timestamptz NOT NULL,
 FOREIGN KEY(proposal_id,facility_id) REFERENCES finance.reversal_proposals(id,facility_id), UNIQUE(proposal_id,version),
 CHECK(action NOT IN ('return','reopen','cancel') OR length(btrim(reason)) BETWEEN 10 AND 1000)
);
CREATE INDEX reversal_proposal_history_scope ON finance.reversal_proposal_history(facility_id,proposal_id,version DESC);
CREATE TABLE finance.reversal_proposal_create_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES iam.users(id), request_key uuid NOT NULL, payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),
 proposal_id uuid NOT NULL, created_at timestamptz NOT NULL, PRIMARY KEY(facility_id,actor_id,request_key),
 FOREIGN KEY(proposal_id,facility_id) REFERENCES finance.reversal_proposals(id,facility_id)
);
CREATE FUNCTION finance.validate_reversal_proposal_create_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM finance.reversal_proposals p WHERE p.id=NEW.proposal_id AND p.facility_id=NEW.facility_id AND p.created_by=NEW.actor_id) THEN
  RAISE EXCEPTION 'proposal request does not match creator' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_reversal_proposal_create_request BEFORE INSERT ON finance.reversal_proposal_create_requests FOR EACH ROW EXECUTE FUNCTION finance.validate_reversal_proposal_create_request();
CREATE FUNCTION finance.validate_reversal_proposal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e finance.native_ledger_entries%ROWTYPE; p finance.periods%ROWTYPE; owner_row finance.gl_owner_decisions%ROWTYPE; line jsonb;
 require_current boolean;
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by THEN RAISE EXCEPTION 'proposal must start draft' USING ERRCODE='23514'; END IF;
 ELSE
  IF ROW(NEW.id,NEW.facility_id,NEW.entry_id,NEW.entry_snapshot,NEW.created_by,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.entry_id,OLD.entry_snapshot,OLD.created_by,OLD.created_at) THEN RAISE EXCEPTION 'proposal identity immutable' USING ERRCODE='23514'; END IF;
  IF NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved') OR OLD.status='approved' AND NEW.status='draft') THEN RAISE EXCEPTION 'invalid proposal transition' USING ERRCODE='23514'; END IF;
  IF (OLD.status<>'draft' OR NEW.status<>'draft') AND ROW(NEW.period_id,NEW.accounting_date,NEW.reason,NEW.evidence_ref,NEW.period_snapshot) IS DISTINCT FROM ROW(OLD.period_id,OLD.accounting_date,OLD.reason,OLD.evidence_ref,OLD.period_snapshot) THEN RAISE EXCEPTION 'submitted proposal immutable' USING ERRCODE='23514'; END IF;
  IF OLD.status='submitted' AND NEW.last_edited_by IS DISTINCT FROM OLD.last_edited_by THEN RAISE EXCEPTION 'submitted editor immutable' USING ERRCODE='23514'; END IF;
  IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 END IF;
 IF EXISTS (SELECT 1 FROM unnest(ARRAY[NEW.created_by,NEW.last_edited_by,NEW.submitted_by,NEW.reviewed_by,NEW.cancelled_by]) a(id) WHERE a.id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM iam.users u WHERE u.id=a.id AND u.facility_id=NEW.facility_id)) THEN RAISE EXCEPTION 'proposal actor facility invalid' USING ERRCODE='23514'; END IF;
 IF current_setting('transaction_isolation') <> 'read committed' THEN RAISE EXCEPTION 'proposal writes require read committed' USING ERRCODE='23514'; END IF;
 SELECT * INTO owner_row FROM finance.gl_owner_decisions WHERE facility_id=NEW.facility_id FOR UPDATE;
 SELECT * INTO e FROM finance.native_ledger_entries WHERE facility_id=NEW.facility_id AND id=NEW.entry_id;
 IF NOT FOUND OR owner_row.id IS NULL OR owner_row.status<>'approved' OR owner_row.mode<>'native' OR owner_row.id<>e.owner_id OR owner_row.version<>e.owner_version THEN RAISE EXCEPTION 'proposal original or owner invalid' USING ERRCODE='23514'; END IF;
 SELECT * INTO p FROM finance.periods WHERE facility_id=NEW.facility_id AND id=NEW.period_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'proposal period missing' USING ERRCODE='23514'; END IF;
 IF EXISTS (SELECT 1 FROM finance.native_ledger_reversals WHERE facility_id=NEW.facility_id AND original_entry_id=NEW.entry_id) THEN RAISE EXCEPTION 'original already reversed' USING ERRCODE='23514'; END IF;
 IF NEW.entry_snapshot->>'id' IS DISTINCT FROM e.id::text OR NEW.entry_snapshot->>'owner_id' IS DISTINCT FROM e.owner_id::text OR NEW.entry_snapshot->>'owner_version' IS DISTINCT FROM e.owner_version::text OR NEW.entry_snapshot->>'binding_id' IS DISTINCT FROM e.binding_id::text OR NEW.entry_snapshot->>'source_kind' IS DISTINCT FROM e.source_kind OR NEW.entry_snapshot->>'source_id' IS DISTINCT FROM e.source_id::text OR NEW.entry_snapshot->>'journal_id' IS DISTINCT FROM e.journal_id::text OR NEW.entry_snapshot->>'period_id' IS DISTINCT FROM e.period_id::text OR NEW.entry_snapshot->>'accounting_date' IS DISTINCT FROM e.accounting_date::text OR NEW.entry_snapshot->>'currency' IS DISTINCT FROM e.currency OR NEW.entry_snapshot->>'total_dr' IS DISTINCT FROM e.total_dr::text OR NEW.entry_snapshot->>'total_cr' IS DISTINCT FROM e.total_cr::text OR NEW.entry_snapshot->'lines' IS DISTINCT FROM e.lines THEN RAISE EXCEPTION 'proposal entry snapshot mismatch' USING ERRCODE='23514'; END IF;
 require_current := TG_OP='INSERT' OR NEW.status IN ('submitted','approved') OR (TG_OP='UPDATE' AND OLD.status='draft' AND NEW.status='draft');
 IF require_current AND (p.status<>'open' OR NEW.accounting_date<p.start_date OR NEW.accounting_date>p.end_date OR NEW.accounting_date<e.accounting_date OR NEW.period_snapshot->>'id' IS DISTINCT FROM p.id::text OR NEW.period_snapshot->>'code' IS DISTINCT FROM p.code OR NEW.period_snapshot->>'name' IS DISTINCT FROM p.name OR NEW.period_snapshot->>'version' IS DISTINCT FROM p.version::text OR NEW.period_snapshot->>'status' IS DISTINCT FROM p.status OR NEW.period_snapshot->>'start_date' IS DISTINCT FROM p.start_date::text OR NEW.period_snapshot->>'end_date' IS DISTINCT FROM p.end_date::text) THEN RAISE EXCEPTION 'proposal period invalid' USING ERRCODE='23514'; END IF;
 IF NEW.status IN ('submitted','approved') THEN
  PERFORM id FROM finance.accounts WHERE facility_id=NEW.facility_id AND id IN (SELECT (x->>'account_id')::uuid FROM jsonb_array_elements(e.lines) x) ORDER BY lower(code),id FOR UPDATE;
  FOR line IN SELECT value FROM jsonb_array_elements(e.lines) LOOP
   IF NOT EXISTS(SELECT 1 FROM finance.accounts WHERE facility_id=NEW.facility_id AND id=(line->>'account_id')::uuid AND status='active') THEN RAISE EXCEPTION 'proposal account inactive' USING ERRCODE='23514'; END IF;
  END LOOP;
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_reversal_proposal BEFORE INSERT OR UPDATE ON finance.reversal_proposals FOR EACH ROW EXECUTE FUNCTION finance.validate_reversal_proposal();
GRANT SELECT,INSERT,UPDATE ON finance.reversal_proposals TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.reversal_proposal_history,finance.reversal_proposal_create_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.reversal_proposals FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.reversal_proposal_history,finance.reversal_proposal_create_requests FROM aluraya_runtime;
