CREATE TABLE emr.outpatient_departures (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    departed_at timestamptz NOT NULL,
    recorded_by uuid NOT NULL REFERENCES iam.users(id),
    recorded_at timestamptz NOT NULL,
    PRIMARY KEY (facility_id,encounter_id),
    FOREIGN KEY (encounter_id,facility_id) REFERENCES emr.outpatient_completions(encounter_id,facility_id),
    CHECK (departed_at <= recorded_at)
);
GRANT SELECT,INSERT ON emr.outpatient_departures TO aluraya_runtime;

CREATE TABLE emr.sandbox_finish_attempts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    action text NOT NULL CHECK (action IN ('send','reconcile')),
    source jsonb NOT NULL CHECK (jsonb_typeof(source)='object'),
    source_hash text NOT NULL CHECK (source_hash ~ '^[0-9a-f]{64}$'),
    status text NOT NULL CHECK (status IN ('sending','reconciling','accepted','rejected','unknown','needs_review')),
    result_code text NOT NULL DEFAULT '',
    actor_id uuid NOT NULL REFERENCES iam.users(id),
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    PRIMARY KEY (facility_id,encounter_id,revision),
    FOREIGN KEY (encounter_id,facility_id) REFERENCES emr.outpatient_completions(encounter_id,facility_id),
    CHECK ((finished_at IS NULL) = (status IN ('sending','reconciling'))),
    CHECK ((status='sending' AND action='send' OR status='reconciling' AND action='reconcile') AND result_code=''
        OR status='accepted' AND result_code IN ('updated','found')
        OR status='rejected' AND action='send' AND result_code='rejected'
        OR status='unknown' AND result_code IN ('unknown','unavailable','not_found')
        OR status='needs_review' AND result_code='needs_review')
);
CREATE TABLE emr.sandbox_finish_receipts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    revision bigint NOT NULL,
    partner_id uuid NOT NULL,
    partner_version text NOT NULL CHECK (partner_version ~ '^[A-Za-z0-9.-]{1,64}$'),
    confirmed_at timestamptz NOT NULL,
    PRIMARY KEY (facility_id,encounter_id),
    FOREIGN KEY (facility_id,encounter_id,revision) REFERENCES emr.sandbox_finish_attempts(facility_id,encounter_id,revision)
);
GRANT SELECT,INSERT ON emr.sandbox_finish_attempts,emr.sandbox_finish_receipts TO aluraya_runtime;
GRANT UPDATE (status,result_code,finished_at) ON emr.sandbox_finish_attempts TO aluraya_runtime;
