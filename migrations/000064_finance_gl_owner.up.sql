-- Decision record only; no ledger, external delivery, posting, or automatic seed.
CREATE TABLE finance.gl_owner_decisions (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL UNIQUE,
 mode text NOT NULL CHECK (mode IN ('native','erp')),
 reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK (length(btrim(evidence_ref)) BETWEEN 1 AND 200),
 status text NOT NULL CHECK (status IN ('draft','submitted','approved')),
 version bigint NOT NULL CHECK (version > 0),
 created_by uuid NOT NULL REFERENCES iam.users(id), last_edited_by uuid NOT NULL REFERENCES iam.users(id),
 submitted_by uuid REFERENCES iam.users(id), reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz,
 created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL,
 UNIQUE(id, facility_id),
 CHECK ((status='draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL)
  OR (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL)
  OR (status='approved' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL
   AND reviewed_by <> created_by AND reviewed_by <> last_edited_by AND reviewed_by <> submitted_by))
);
CREATE TABLE finance.gl_owner_history (
 id uuid PRIMARY KEY, owner_id uuid NOT NULL, facility_id uuid NOT NULL,
 version bigint NOT NULL, action text NOT NULL CHECK (action IN ('created','updated','submit','return','approve','reopen')),
 actor_id uuid NOT NULL REFERENCES iam.users(id), reason text NOT NULL DEFAULT '',
 snapshot jsonb NOT NULL CHECK (jsonb_typeof(snapshot)='object'), created_at timestamptz NOT NULL,
 FOREIGN KEY(owner_id, facility_id) REFERENCES finance.gl_owner_decisions(id, facility_id), UNIQUE(owner_id, version),
 CHECK (action NOT IN ('return','reopen') OR length(btrim(reason)) BETWEEN 10 AND 1000)
);
CREATE FUNCTION finance.validate_gl_owner_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status <> 'draft' OR NEW.version <> 1 OR NEW.created_by <> NEW.last_edited_by THEN
  RAISE EXCEPTION 'GL owner decision must start as draft' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_gl_owner_insert BEFORE INSERT ON finance.gl_owner_decisions FOR EACH ROW EXECUTE FUNCTION finance.validate_gl_owner_insert();
CREATE FUNCTION finance.protect_gl_owner_decision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF ROW(NEW.id,NEW.facility_id,NEW.created_by,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.created_by,OLD.created_at) THEN
  RAISE EXCEPTION 'GL owner identity immutable' USING ERRCODE='23514';
 END IF;
 IF NEW.version <> OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted') OR OLD.status='submitted' AND NEW.status IN ('draft','approved') OR OLD.status='approved' AND NEW.status='draft') THEN
  RAISE EXCEPTION 'invalid GL owner transition' USING ERRCODE='23514';
 END IF;
 IF (OLD.status <> 'draft' OR NEW.status='submitted') AND ROW(NEW.mode,NEW.reason,NEW.evidence_ref) IS DISTINCT FROM ROW(OLD.mode,OLD.reason,OLD.evidence_ref) THEN
  RAISE EXCEPTION 'reviewed decision content immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status='draft' AND NEW.status='submitted' AND NEW.last_edited_by IS DISTINCT FROM OLD.last_edited_by THEN
  RAISE EXCEPTION 'submission editor immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status='submitted' AND NEW.last_edited_by IS DISTINCT FROM OLD.last_edited_by THEN
  RAISE EXCEPTION 'submitted editor immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN
  RAISE EXCEPTION 'submission evidence immutable' USING ERRCODE='23514';
 END IF;
 -- Reopen is permitted only before any GL implementation exists. Future posting
 -- must add a transactional guard for existing postings / active delivery first.
 IF OLD.status='approved' AND (NEW.last_edited_by = OLD.reviewed_by OR NEW.last_edited_by IS NULL) THEN
  RAISE EXCEPTION 'reviewer cannot reopen own approval' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER protect_gl_owner_decision BEFORE UPDATE ON finance.gl_owner_decisions FOR EACH ROW EXECUTE FUNCTION finance.protect_gl_owner_decision();
GRANT SELECT,INSERT,UPDATE ON finance.gl_owner_decisions TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.gl_owner_history TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.gl_owner_decisions FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.gl_owner_history FROM aluraya_runtime;
