-- The original departure is retained as revision 1. Corrections are append-only.
CREATE TABLE emr.outpatient_departure_corrections (
    facility_id uuid NOT NULL,
    encounter_id uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision >= 2),
    departed_at timestamptz NOT NULL,
    recorded_by uuid NOT NULL REFERENCES iam.users(id),
    recorded_at timestamptz NOT NULL,
    reason text NOT NULL CHECK (length(trim(reason)) BETWEEN 10 AND 1000),
    PRIMARY KEY (facility_id, encounter_id, revision),
    FOREIGN KEY (facility_id, encounter_id)
        REFERENCES emr.outpatient_departures(facility_id, encounter_id),
    CHECK (departed_at <= recorded_at)
);
GRANT SELECT, INSERT ON emr.outpatient_departure_corrections TO aluraya_runtime;
