CREATE TABLE mpi.merge_proposals (
    id uuid PRIMARY KEY,
    facility_id uuid NOT NULL,
    source_id uuid NOT NULL,
    target_id uuid NOT NULL,
    source_version bigint NOT NULL CHECK (source_version > 0),
    target_version bigint NOT NULL CHECK (target_version > 0),
    reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 10 AND 2000),
    evidence text NOT NULL CHECK (length(btrim(evidence)) BETWEEN 10 AND 4000),
    status text NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed','approved','rejected')),
    proposed_by uuid NOT NULL REFERENCES iam.users(id),
    reviewed_by uuid REFERENCES iam.users(id),
    reviewed_at timestamptz,
    decision_note text NOT NULL DEFAULT '',
    source_before jsonb NOT NULL,
    target_before jsonb NOT NULL,
    source_hash text NOT NULL,
    target_hash text NOT NULL,
    source_after jsonb,
    target_after jsonb,
    post_source_version bigint,
    post_target_version bigint,
    post_source_hash text NOT NULL DEFAULT '',
    post_target_hash text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (source_id,facility_id) REFERENCES mpi.patients(id,facility_id),
    FOREIGN KEY (target_id,facility_id) REFERENCES mpi.patients(id,facility_id),
    UNIQUE (id,facility_id),
    CHECK (source_id <> target_id),
    CHECK ((status='proposed' AND reviewed_by IS NULL AND reviewed_at IS NULL)
      OR (status IN ('approved','rejected') AND reviewed_by IS NOT NULL AND reviewed_by <> proposed_by AND reviewed_at IS NOT NULL)),
    CHECK (status <> 'approved' OR (source_after IS NOT NULL AND target_after IS NOT NULL AND post_source_version IS NOT NULL AND post_target_version IS NOT NULL AND post_source_version > source_version AND post_target_version > target_version AND length(post_source_hash)=64 AND length(post_target_hash)=64)),
    CHECK (status <> 'rejected' OR length(btrim(decision_note)) >= 10)
);
CREATE UNIQUE INDEX merge_one_pending_pair ON mpi.merge_proposals(facility_id,source_id,target_id) WHERE status='proposed';
CREATE INDEX merge_scope_history ON mpi.merge_proposals(facility_id,created_at DESC,id);
CREATE INDEX merge_dependency ON mpi.merge_proposals(facility_id,status,reviewed_at,source_id,target_id);

CREATE TABLE mpi.recovery_proposals (LIKE mpi.merge_proposals INCLUDING DEFAULTS INCLUDING CONSTRAINTS);
ALTER TABLE mpi.recovery_proposals ADD PRIMARY KEY(id);
ALTER TABLE mpi.recovery_proposals ADD COLUMN merge_id uuid NOT NULL;
ALTER TABLE mpi.recovery_proposals ADD FOREIGN KEY (merge_id,facility_id) REFERENCES mpi.merge_proposals(id,facility_id);
ALTER TABLE mpi.recovery_proposals ADD FOREIGN KEY (source_id,facility_id) REFERENCES mpi.patients(id,facility_id);
ALTER TABLE mpi.recovery_proposals ADD FOREIGN KEY (target_id,facility_id) REFERENCES mpi.patients(id,facility_id);
ALTER TABLE mpi.recovery_proposals ADD FOREIGN KEY (proposed_by) REFERENCES iam.users(id);
ALTER TABLE mpi.recovery_proposals ADD FOREIGN KEY (reviewed_by) REFERENCES iam.users(id);
CREATE UNIQUE INDEX recovery_one_pending ON mpi.recovery_proposals(merge_id) WHERE status='proposed';
CREATE UNIQUE INDEX recovery_once ON mpi.recovery_proposals(merge_id) WHERE status='approved';
CREATE INDEX recovery_scope ON mpi.recovery_proposals(facility_id,created_at DESC,id);

CREATE FUNCTION mpi.protect_merge_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status <> 'proposed' THEN
      RAISE EXCEPTION 'decided identity history is immutable' USING ERRCODE='23514';
    END IF;
    IF ROW(NEW.id,NEW.facility_id,NEW.source_id,NEW.target_id,NEW.source_version,NEW.target_version,NEW.reason,NEW.evidence,NEW.proposed_by,NEW.source_before,NEW.target_before,NEW.source_hash,NEW.target_hash,NEW.created_at)
      IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.source_id,OLD.target_id,OLD.source_version,OLD.target_version,OLD.reason,OLD.evidence,OLD.proposed_by,OLD.source_before,OLD.target_before,OLD.source_hash,OLD.target_hash,OLD.created_at) THEN
      RAISE EXCEPTION 'proposed identity evidence is immutable' USING ERRCODE='23514';
    END IF;
    IF NEW.status NOT IN ('approved','rejected') OR NEW.version <> OLD.version+1 THEN
      RAISE EXCEPTION 'invalid identity review transition' USING ERRCODE='23514';
    END IF;
    IF TG_TABLE_NAME='recovery_proposals' AND to_jsonb(NEW)->'merge_id' IS DISTINCT FROM to_jsonb(OLD)->'merge_id' THEN
      RAISE EXCEPTION 'recovery parent is immutable' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER immutable_merge_evidence BEFORE UPDATE ON mpi.merge_proposals FOR EACH ROW EXECUTE FUNCTION mpi.protect_merge_evidence();
CREATE TRIGGER immutable_recovery_evidence BEFORE UPDATE ON mpi.recovery_proposals FOR EACH ROW EXECUTE FUNCTION mpi.protect_merge_evidence();
GRANT SELECT,INSERT,UPDATE ON mpi.merge_proposals,mpi.recovery_proposals TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON mpi.merge_proposals,mpi.recovery_proposals FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION mpi.protect_merge_evidence() TO aluraya_runtime;

-- Future domain consumers append this in their own transaction before writing
-- a patient reference. Version gates, rather than wall-clock timestamps, fence
-- controlled recovery against a downstream use of the merged identity group.
CREATE TABLE mpi.reference_uses (
    id uuid PRIMARY KEY,
    facility_id uuid NOT NULL,
    original_patient_id uuid NOT NULL,
    canonical_patient_id uuid NOT NULL,
    original_version bigint NOT NULL CHECK (original_version > 0),
    canonical_version bigint NOT NULL CHECK (canonical_version > 0),
    domain text NOT NULL,
    object_key text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
    FOREIGN KEY (canonical_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
    UNIQUE (facility_id,domain,object_key,original_patient_id)
);
CREATE INDEX reference_use_recovery_gate ON mpi.reference_uses(facility_id,canonical_patient_id,canonical_version);
GRANT SELECT,INSERT ON mpi.reference_uses TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON mpi.reference_uses FROM aluraya_runtime;
