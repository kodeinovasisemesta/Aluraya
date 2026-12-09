CREATE TABLE platform.system_metadata (
    key text PRIMARY KEY,
    value text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO platform.system_metadata (key, value) VALUES
    ('app_name', 'Aluraya HIS'),
    ('schema_version', '1');

GRANT USAGE ON SCHEMA platform TO aluraya_runtime;
GRANT SELECT ON platform.system_metadata, platform.schema_migrations TO aluraya_runtime;

