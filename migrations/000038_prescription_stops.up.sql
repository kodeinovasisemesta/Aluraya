CREATE TABLE emr.prescription_stops (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 order_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 order_version bigint NOT NULL CHECK(order_version>0),
 version bigint NOT NULL DEFAULT 1 CHECK(version=1),
 stopped_at timestamptz NOT NULL,
 recorded_at timestamptz NOT NULL,
 stopped_by uuid NOT NULL REFERENCES iam.users(id),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 8 AND 500),
 source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),
 sha256 text NOT NULL CHECK(sha256 ~ '^[0-9a-f]{64}$'),
 UNIQUE(facility_id,order_id),
 FOREIGN KEY(order_id,facility_id) REFERENCES emr.orders(id,facility_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK(stopped_at=recorded_at)
);
CREATE FUNCTION emr.guard_prescription_stop() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM emr.orders o WHERE o.id=NEW.order_id AND o.facility_id=NEW.facility_id
 AND o.encounter_id=NEW.encounter_id AND o.original_patient_id=NEW.original_patient_id
 AND o.kind='prescription' AND o.status='submitted' AND o.version=NEW.order_version
 AND o.submitted_at<=NEW.stopped_at) THEN RAISE EXCEPTION 'prescription stop source differs' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER prescription_stop_source BEFORE INSERT ON emr.prescription_stops FOR EACH ROW EXECUTE FUNCTION emr.guard_prescription_stop();
GRANT SELECT,INSERT ON emr.prescription_stops TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON emr.prescription_stops FROM aluraya_runtime;
