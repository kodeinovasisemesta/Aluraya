CREATE SCHEMA iam AUTHORIZATION aluraya_migrator;
CREATE SCHEMA audit AUTHORIZATION aluraya_migrator;

CREATE TABLE iam.users (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    name text NOT NULL,
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'clinician', 'viewer')),
    facility_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    active boolean NOT NULL DEFAULT true,
    mfa_secret text NOT NULL DEFAULT '',
    mfa_pending_secret text NOT NULL DEFAULT '',
    mfa_last_step bigint NOT NULL DEFAULT -1,
    recovery_hashes jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_unique ON iam.users (lower(email));
CREATE INDEX users_facility ON iam.users (facility_id);

CREATE TABLE iam.sessions (
    token_hash text PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES iam.users(id),
    mfa_authenticated boolean NOT NULL DEFAULT false,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user ON iam.sessions (user_id);
CREATE INDEX sessions_expiry ON iam.sessions (expires_at);

CREATE TABLE iam.login_limits (
    bucket_key text PRIMARY KEY,
    window_start timestamptz NOT NULL,
    attempts integer NOT NULL CHECK (attempts >= 0)
);

CREATE TABLE iam.break_glass_grants (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES iam.users(id),
    facility_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    patient_id uuid NOT NULL,
    reason text NOT NULL CHECK (length(reason) BETWEEN 10 AND 500),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    review_status text NOT NULL DEFAULT 'pending' CHECK (review_status IN ('pending', 'accepted', 'rejected')),
    reviewer_id uuid REFERENCES iam.users(id),
    reviewed_at timestamptz,
    review_note text NOT NULL DEFAULT '',
    CHECK (reviewer_id IS NULL OR reviewer_id <> user_id)
);
CREATE INDEX grants_lookup ON iam.break_glass_grants (user_id, facility_id, patient_id, expires_at);

CREATE TABLE audit.events (
    id uuid PRIMARY KEY,
    actor_id uuid,
    facility_id uuid,
    action text NOT NULL,
    object_type text NOT NULL,
    object_id text NOT NULL DEFAULT '',
    request_id text NOT NULL DEFAULT '',
    outcome text NOT NULL,
    details jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX events_facility_time ON audit.events (facility_id, occurred_at DESC);

GRANT USAGE ON SCHEMA iam, audit TO aluraya_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA iam TO aluraya_runtime;
GRANT SELECT, INSERT ON audit.events TO aluraya_runtime;
REVOKE UPDATE, DELETE, TRUNCATE ON audit.events FROM aluraya_runtime;
