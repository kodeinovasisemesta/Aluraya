-- The registration exchange is sandbox-only. An attempt is committed before
-- network I/O. A separate receipt records the single confirmed remote resource.
CREATE TABLE frontdesk.sandbox_encounter_attempts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    action text NOT NULL CHECK (action IN ('send','reconcile')),
    source jsonb NOT NULL CHECK (jsonb_typeof(source) = 'object'),
    source_hash text NOT NULL CHECK (source_hash ~ '^[a-f0-9]{64}$'),
    status text NOT NULL CHECK (status IN ('sending','reconciling','accepted','rejected','unknown','needs_review')),
    result_code text NOT NULL DEFAULT '',
    actor_id uuid NOT NULL REFERENCES iam.users(id),
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    PRIMARY KEY (facility_id, encounter_id, revision),
    FOREIGN KEY (encounter_id, facility_id) REFERENCES frontdesk.encounters(id, facility_id),
    CHECK ((finished_at IS NULL) = (status IN ('sending','reconciling'))),
    CHECK ((status='sending' AND action='send' OR status='reconciling' AND action='reconcile') AND result_code=''
        OR status='accepted' AND result_code IN ('created','found')
        OR status='rejected' AND action='send' AND result_code='rejected'
        OR status='unknown' AND result_code IN ('unknown','unavailable','not_found')
        OR status='needs_review' AND result_code='needs_review')
);

CREATE TABLE frontdesk.sandbox_encounter_receipts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    revision bigint NOT NULL,
    organization_id text NOT NULL CHECK (organization_id <> ''),
    partner_id text NOT NULL CHECK (partner_id ~ '^[A-Za-z0-9.-]{1,64}$'),
    partner_version text NOT NULL CHECK (partner_version ~ '^[A-Za-z0-9.-]{0,64}$'),
    confirmed_at timestamptz NOT NULL,
    PRIMARY KEY (facility_id, encounter_id),
    UNIQUE (organization_id, partner_id),
    FOREIGN KEY (facility_id, encounter_id, revision)
        REFERENCES frontdesk.sandbox_encounter_attempts(facility_id, encounter_id, revision)
);

GRANT SELECT, INSERT ON frontdesk.sandbox_encounter_attempts TO aluraya_runtime;
GRANT UPDATE (status, result_code, finished_at) ON frontdesk.sandbox_encounter_attempts TO aluraya_runtime;
GRANT SELECT, INSERT ON frontdesk.sandbox_encounter_receipts TO aluraya_runtime;
