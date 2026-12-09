-- Only an already confirmed sandbox registration can acquire progress attempts.
-- Keep both the original arrival receipt and the immutable first doctor start.
CREATE TABLE frontdesk.sandbox_progress_attempts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    doctor_start_event_id uuid NOT NULL REFERENCES frontdesk.queue_history(id),
    action text NOT NULL CHECK (action IN ('send','reconcile')),
    source jsonb NOT NULL CHECK (jsonb_typeof(source)='object'),
    source_hash text NOT NULL CHECK (source_hash ~ '^[a-f0-9]{64}$'),
    status text NOT NULL CHECK (status IN ('sending','reconciling','accepted','rejected','unknown','needs_review')),
    result_code text NOT NULL DEFAULT '',
    actor_id uuid NOT NULL REFERENCES iam.users(id),
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    PRIMARY KEY (facility_id,encounter_id,revision),
    FOREIGN KEY (facility_id,encounter_id) REFERENCES frontdesk.sandbox_encounter_receipts(facility_id,encounter_id),
    CHECK ((finished_at IS NULL) = (status IN ('sending','reconciling'))),
    CHECK ((status='sending' AND action='send' OR status='reconciling' AND action='reconcile') AND result_code=''
        OR status='accepted' AND result_code IN ('updated','found')
        OR status='rejected' AND action='send' AND result_code='rejected'
        OR status='unknown' AND result_code IN ('unknown','unavailable','not_found')
        OR status='needs_review' AND result_code='needs_review')
);

CREATE TABLE frontdesk.sandbox_progress_receipts (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    revision bigint NOT NULL,
    partner_version text NOT NULL CHECK (partner_version ~ '^[A-Za-z0-9.-]{1,64}$'),
    confirmed_at timestamptz NOT NULL,
    PRIMARY KEY (facility_id,encounter_id),
    FOREIGN KEY (facility_id,encounter_id,revision)
        REFERENCES frontdesk.sandbox_progress_attempts(facility_id,encounter_id,revision)
);

CREATE INDEX queue_doctor_start_history ON frontdesk.queue_history (facility_id,ticket_id,occurred_at,id)
    WHERE action='start' AND from_status='called' AND to_status='serving';

GRANT SELECT, INSERT ON frontdesk.sandbox_progress_attempts, frontdesk.sandbox_progress_receipts TO aluraya_runtime;
GRANT UPDATE (status,result_code,finished_at) ON frontdesk.sandbox_progress_attempts TO aluraya_runtime;
