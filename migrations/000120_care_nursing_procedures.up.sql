-- Tindakan yang dicatat perawat pada episode IGD atau rawat inap. Hanya kode yang
-- menjadi kewenangan perawat di People yang boleh dicatat. Biaya diambil dari
-- master tarif Revenue; tanpa tarif tindakan tetap tercatat dan charge_id kosong.
-- Baris tidak pernah dihapus atau diubah; koreksi memakai pembatalan dengan alasan.
CREATE TABLE care.nursing_procedures(
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 code text NOT NULL CHECK(length(btrim(code)) BETWEEN 1 AND 80),
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 200),
 quantity numeric(12,4) NOT NULL CHECK(quantity>0 AND quantity<=100),
 occurred_at timestamptz NOT NULL,
 late_reason text NOT NULL DEFAULT '' CHECK(length(late_reason)<=1000),
 note text NOT NULL DEFAULT '' CHECK(length(note)<=1000),
 staff_id uuid NOT NULL,
 assignment_id uuid,
 qualification jsonb NOT NULL CHECK(jsonb_typeof(qualification)='object'),
 catalog_snapshot jsonb NOT NULL CHECK(jsonb_typeof(catalog_snapshot)='object'),
 coverage_snapshot jsonb NOT NULL CHECK(jsonb_typeof(coverage_snapshot)='object'),
 tariff_id uuid,
 charge_id uuid,
 status text NOT NULL CHECK(status IN('recorded','cancelled')),
 cancel_reason text NOT NULL DEFAULT '',
 cancel_evidence text NOT NULL DEFAULT '',
 cancelled_by uuid REFERENCES iam.users(id),
 cancelled_at timestamptz,
 version bigint NOT NULL CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK((tariff_id IS NULL)=(charge_id IS NULL)),
 CHECK(occurred_at<=created_at+interval '1 second'),
 CHECK((status='cancelled')=(cancelled_at IS NOT NULL AND cancelled_by IS NOT NULL AND length(btrim(cancel_reason))>=10 AND length(btrim(cancel_evidence))>=8))
);
CREATE INDEX care_nursing_procedures_encounter ON care.nursing_procedures(facility_id,encounter_id,occurred_at DESC,id);

CREATE FUNCTION care.protect_nursing_procedure() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status<>'recorded' OR NEW.status<>'cancelled' OR NEW.version<>OLD.version+1
  OR (to_jsonb(NEW)-ARRAY['status','version','cancel_reason','cancel_evidence','cancelled_by','cancelled_at'])
   <>(to_jsonb(OLD)-ARRAY['status','version','cancel_reason','cancel_evidence','cancelled_by','cancelled_at']) THEN
  RAISE EXCEPTION 'Care nursing procedure immutable except cancellation' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER care_nursing_procedure_guard BEFORE UPDATE ON care.nursing_procedures FOR EACH ROW EXECUTE FUNCTION care.protect_nursing_procedure();

GRANT SELECT,INSERT,UPDATE ON care.nursing_procedures TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON care.nursing_procedures FROM aluraya_runtime;
