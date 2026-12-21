-- F1 Visite dokter rawat inap. Catatan klinis visite adalah dokumen RME jenis
-- 'visit' (SOAP). Saat difinalkan, satu baris visite dicatat di sini dengan kode
-- visite dari katalog tindakan dan, bila tarif tersedia, biaya dari master tarif.
-- Baris tidak pernah dihapus. Perubahan yang diizinkan hanya: biaya ditetapkan
-- sekali bila saat visite tarif belum tersedia, atau pembatalan dengan alasan.
ALTER TABLE emr.documents DROP CONSTRAINT documents_kind_check;
ALTER TABLE emr.documents ADD CONSTRAINT documents_kind_check
  CHECK (kind IN ('assessment','soap','discharge_summary','instructions','medical_letter','visit'));

CREATE TABLE emr.doctor_visits(
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 document_id uuid NOT NULL,
 code text NOT NULL CHECK(length(btrim(code)) BETWEEN 1 AND 80),
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 200),
 occurred_at timestamptz NOT NULL,
 doctor_user_id uuid NOT NULL REFERENCES iam.users(id),
 doctor_staff_id uuid NOT NULL,
 doctor_snapshot jsonb NOT NULL CHECK(jsonb_typeof(doctor_snapshot)='object'),
 catalog_snapshot jsonb NOT NULL CHECK(jsonb_typeof(catalog_snapshot)='object'),
 coverage_snapshot jsonb NOT NULL CHECK(jsonb_typeof(coverage_snapshot)='object'),
 tariff_id uuid,
 charge_id uuid,
 charged_by uuid REFERENCES iam.users(id),
 charged_at timestamptz,
 status text NOT NULL CHECK(status IN('recorded','cancelled')),
 cancel_reason text NOT NULL DEFAULT '',
 cancelled_by uuid REFERENCES iam.users(id),
 cancelled_at timestamptz,
 version bigint NOT NULL CHECK(version>0),
 created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),
 UNIQUE(facility_id,document_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 FOREIGN KEY(document_id) REFERENCES emr.documents(id),
 CHECK((tariff_id IS NULL)=(charge_id IS NULL)),
 CHECK((charge_id IS NULL)=(charged_at IS NULL AND charged_by IS NULL)),
 CHECK((status='cancelled')=(cancelled_at IS NOT NULL AND cancelled_by IS NOT NULL AND length(btrim(cancel_reason))>=10))
);
CREATE INDEX emr_doctor_visits_encounter ON emr.doctor_visits(facility_id,encounter_id,occurred_at DESC,id);

CREATE FUNCTION emr.protect_doctor_visit() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 fixed text[] := ARRAY['status','version','tariff_id','charge_id','charged_by','charged_at','cancel_reason','cancelled_by','cancelled_at'];
BEGIN
 IF NEW.version<>OLD.version+1 OR OLD.status<>'recorded' OR (to_jsonb(NEW)-fixed)<>(to_jsonb(OLD)-fixed) THEN
  RAISE EXCEPTION 'EMR doctor visit immutable except charge or cancellation' USING ERRCODE='23514';
 END IF;
 IF NEW.status='recorded' THEN
  -- Biaya ditetapkan sekali.
  IF OLD.charge_id IS NOT NULL OR NEW.charge_id IS NULL THEN
   RAISE EXCEPTION 'EMR doctor visit charge is set once' USING ERRCODE='23514';
  END IF;
 ELSIF (NEW.tariff_id,NEW.charge_id,NEW.charged_by,NEW.charged_at) IS DISTINCT FROM (OLD.tariff_id,OLD.charge_id,OLD.charged_by,OLD.charged_at) THEN
  RAISE EXCEPTION 'EMR doctor visit cancellation keeps its charge reference' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER emr_doctor_visit_guard BEFORE UPDATE ON emr.doctor_visits FOR EACH ROW EXECUTE FUNCTION emr.protect_doctor_visit();

GRANT SELECT,INSERT,UPDATE ON emr.doctor_visits TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON emr.doctor_visits FROM aluraya_runtime;
