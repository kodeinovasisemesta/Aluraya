-- Internal coordination receipt only. No operational writer or automatic data.
CREATE TABLE finance.reversal_proposal_executions (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 proposal_id uuid NOT NULL,
 proposal_version bigint NOT NULL CHECK(proposal_version > 0),
 reversal_id uuid NOT NULL,
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 request_key uuid NOT NULL,
 native_request_key uuid NOT NULL,
 payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),
 created_at timestamptz NOT NULL,
 FOREIGN KEY(proposal_id,facility_id) REFERENCES finance.reversal_proposals(id,facility_id),
 FOREIGN KEY(reversal_id,facility_id) REFERENCES finance.native_ledger_reversals(id,facility_id),
 UNIQUE(facility_id,proposal_id), UNIQUE(reversal_id), UNIQUE(facility_id,actor_id,request_key)
);
CREATE FUNCTION finance.validate_reversal_proposal_execution() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_row finance.gl_owner_decisions%ROWTYPE; ref finance.reversal_proposals%ROWTYPE;
 p finance.reversal_proposals%ROWTYPE; period_row finance.periods%ROWTYPE; rev finance.native_ledger_reversals%ROWTYPE;
BEGIN
 IF current_setting('transaction_isolation') <> 'read committed' THEN
  RAISE EXCEPTION 'reversal execution requires read committed' USING ERRCODE='23514';
 END IF;
 PERFORM id FROM iam.users WHERE id=NEW.actor_id AND facility_id=NEW.facility_id AND active FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'execution actor invalid' USING ERRCODE='23514'; END IF;
 SELECT * INTO owner_row FROM finance.gl_owner_decisions WHERE facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR owner_row.mode<>'native' OR owner_row.status<>'approved' THEN RAISE EXCEPTION 'execution owner invalid' USING ERRCODE='23514'; END IF;
 SELECT * INTO ref FROM finance.reversal_proposals WHERE id=NEW.proposal_id AND facility_id=NEW.facility_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'execution proposal missing' USING ERRCODE='23514'; END IF;
 SELECT * INTO period_row FROM finance.periods WHERE id=ref.period_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR period_row.status<>'open' THEN RAISE EXCEPTION 'execution period invalid' USING ERRCODE='23514'; END IF;
 SELECT * INTO p FROM finance.reversal_proposals WHERE id=NEW.proposal_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR p.status<>'approved' OR p.version<>NEW.proposal_version OR p.period_id<>period_row.id OR p.reviewed_by IS NULL OR p.submitted_by IS NULL OR p.reviewed_by IN (p.created_by,p.last_edited_by,p.submitted_by) THEN
  RAISE EXCEPTION 'execution proposal not independently approved' USING ERRCODE='23514';
 END IF;
 SELECT * INTO rev FROM finance.native_ledger_reversals WHERE id=NEW.reversal_id AND facility_id=NEW.facility_id;
 IF NOT FOUND OR rev.original_entry_id<>p.entry_id OR rev.owner_id<>owner_row.id OR rev.owner_version<>owner_row.version OR rev.period_id<>p.period_id OR rev.accounting_date<>p.accounting_date OR rev.reason<>p.reason OR rev.evidence_ref<>p.evidence_ref OR rev.actor_id<>NEW.actor_id THEN
  RAISE EXCEPTION 'execution reversal does not match proposal' USING ERRCODE='23514';
 END IF;
 PERFORM 1 FROM finance.native_reversal_requests WHERE facility_id=NEW.facility_id AND actor_id=NEW.actor_id AND request_key=NEW.native_request_key AND original_entry_id=p.entry_id AND reversal_id=rev.id;
 IF NOT FOUND THEN RAISE EXCEPTION 'execution native reversal request missing or mismatched' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_reversal_proposal_execution BEFORE INSERT ON finance.reversal_proposal_executions FOR EACH ROW EXECUTE FUNCTION finance.validate_reversal_proposal_execution();
CREATE FUNCTION finance.protect_reversal_proposal_execution() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'reversal proposal execution is append-only' USING ERRCODE='23514'; END; $$;
CREATE TRIGGER protect_reversal_proposal_execution BEFORE UPDATE OR DELETE ON finance.reversal_proposal_executions FOR EACH ROW EXECUTE FUNCTION finance.protect_reversal_proposal_execution();
GRANT SELECT ON finance.reversal_proposal_executions TO aluraya_runtime;
REVOKE INSERT,UPDATE,DELETE,TRUNCATE ON finance.reversal_proposal_executions FROM PUBLIC,aluraya_runtime;
