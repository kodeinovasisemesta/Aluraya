CREATE SCHEMA private_files;
CREATE TABLE private_files.files (
    id uuid PRIMARY KEY,
    facility_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    owner_id uuid NOT NULL REFERENCES iam.users(id),
    storage_key text NOT NULL UNIQUE CHECK (storage_key ~ '^[0-9a-f-]{36}$'),
    original_name text NOT NULL CHECK (length(original_name) BETWEEN 1 AND 180),
    mime_type text NOT NULL CHECK (mime_type IN ('application/pdf','image/png','image/jpeg','text/plain')),
    byte_size bigint NOT NULL CHECK (byte_size > 0),
    sha256 text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    status text NOT NULL CHECK (status IN ('quarantined','clean','infected','scan_failed')),
    created_at timestamptz NOT NULL DEFAULT now(),
    scanned_at timestamptz
);
CREATE INDEX files_scope_created_idx ON private_files.files(facility_id,unit_id,owner_id,created_at DESC);
GRANT USAGE ON SCHEMA private_files TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON private_files.files TO aluraya_runtime;

