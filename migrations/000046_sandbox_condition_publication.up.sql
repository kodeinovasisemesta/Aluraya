-- Each diagnosis in the signed closure document has a durable publication identity.
CREATE TABLE emr.sandbox_condition_attempts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    document_id uuid NOT NULL,
    document_sha256 text NOT NULL CHECK (document_sha256 ~ '^[0-9a-f]{64}$'),
    diagnosis_key uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    action text NOT NULL CHECK (action IN ('send','reconcile')),
    source jsonb NOT NULL CHECK (jsonb_typeof(source)='object'),
    status text NOT NULL CHECK (status IN ('sending','reconciling','accepted','rejected','unknown','needs_review')),
    result_code text NOT NULL DEFAULT '',
    actor_id uuid NOT NULL REFERENCES iam.users(id),
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    PRIMARY KEY (facility_id,encounter_id,diagnosis_key,revision),
    FOREIGN KEY (encounter_id,facility_id) REFERENCES emr.outpatient_completions(encounter_id,facility_id),
    FOREIGN KEY (document_id,facility_id) REFERENCES emr.documents(id,facility_id),
    CHECK ((finished_at IS NULL) = (status IN ('sending','reconciling'))),
    CHECK ((status='sending' AND action='send' OR status='reconciling' AND action='reconcile') AND result_code=''
        OR status='accepted' AND result_code IN ('created','found')
        OR status='rejected' AND action='send' AND result_code='rejected'
        OR status='unknown' AND result_code IN ('unknown','unavailable','not_found')
        OR status='needs_review' AND result_code='needs_review')
);

CREATE TABLE emr.sandbox_condition_receipts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    diagnosis_key uuid NOT NULL,
    revision bigint NOT NULL,
    organization_id text NOT NULL CHECK (organization_id<>''),
    partner_id uuid NOT NULL,
    partner_version text NOT NULL CHECK (partner_version ~ '^[A-Za-z0-9.-]{0,64}$'),
    confirmed_at timestamptz NOT NULL,
    PRIMARY KEY (facility_id,encounter_id,diagnosis_key),
    UNIQUE (organization_id,partner_id),
    FOREIGN KEY (facility_id,encounter_id,diagnosis_key,revision)
       REFERENCES emr.sandbox_condition_attempts(facility_id,encounter_id,diagnosis_key,revision)
);
GRANT SELECT,INSERT ON emr.sandbox_condition_attempts,emr.sandbox_condition_receipts TO aluraya_runtime;
GRANT UPDATE (status,result_code,finished_at) ON emr.sandbox_condition_attempts TO aluraya_runtime;
