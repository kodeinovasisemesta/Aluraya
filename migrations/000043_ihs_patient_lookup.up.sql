-- The sandbox namespace is deliberately disjoint from local identifiers and production.
CREATE TABLE mpi.ihs_checks (
    facility_id uuid NOT NULL,
    patient_id uuid NOT NULL,
    environment text NOT NULL CHECK (environment = 'sandbox'),
    revision bigint NOT NULL CHECK (revision > 0),
    patient_version bigint NOT NULL CHECK (patient_version > 0),
    identifier_id uuid NOT NULL REFERENCES mpi.identifiers(id),
    status text NOT NULL CHECK (status IN ('in_progress','matched','not_found','needs_review','unavailable')),
    started_at timestamptz NOT NULL,
    checked_at timestamptz,
    actor_id uuid NOT NULL REFERENCES iam.users(id),
    PRIMARY KEY (facility_id, patient_id, environment),
    FOREIGN KEY (patient_id, facility_id) REFERENCES mpi.patients(id, facility_id),
    CHECK ((status = 'in_progress') = (checked_at IS NULL))
);

-- Preserve ownership across timeouts and MPI edits. Diverging matches require identity review.
CREATE TABLE mpi.ihs_bindings (
    facility_id uuid NOT NULL,
    patient_id uuid NOT NULL,
    environment text NOT NULL CHECK (environment = 'sandbox'),
    ihs_id text NOT NULL CHECK (ihs_id ~ '^[A-Za-z0-9.-]{1,64}$'),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (facility_id, patient_id, environment),
    UNIQUE (facility_id, environment, ihs_id),
    FOREIGN KEY (facility_id, patient_id, environment)
        REFERENCES mpi.ihs_checks(facility_id, patient_id, environment)
);
GRANT SELECT, INSERT, UPDATE ON mpi.ihs_checks TO aluraya_runtime;
GRANT SELECT, INSERT ON mpi.ihs_bindings TO aluraya_runtime;
