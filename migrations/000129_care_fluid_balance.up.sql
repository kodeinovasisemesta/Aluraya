-- F2 Pemantauan cairan: catatan cairan masuk dan keluar per pasien IGD atau
-- rawat inap. Balance per shift dan per hari dihitung dari baris ini saat dibaca.
-- Baris tidak pernah dihapus atau diubah; koreksi memakai pembatalan dengan alasan.
CREATE TABLE care.fluid_entries(
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 direction text NOT NULL CHECK(direction IN('intake','output')),
 route text NOT NULL CHECK(
  direction='intake' AND route IN('oral','iv','enteral','transfusion','other_in')
  OR direction='output' AND route IN('urine','vomit','drain','stool','gastric','bleeding','other_out')),
 volume_ml numeric(8,1) NOT NULL CHECK(volume_ml>0 AND volume_ml<=10000),
 occurred_at timestamptz NOT NULL,
 late_reason text NOT NULL DEFAULT '' CHECK(length(late_reason)<=1000),
 note text NOT NULL DEFAULT '' CHECK(length(note)<=500),
 staff_id uuid NOT NULL,
 assignment_id uuid,
 status text NOT NULL CHECK(status IN('recorded','cancelled')),
 cancel_reason text NOT NULL DEFAULT '',
 cancelled_by uuid REFERENCES iam.users(id),
 cancelled_at timestamptz,
 version bigint NOT NULL CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK(occurred_at<=created_at+interval '1 second'),
 CHECK((status='cancelled')=(cancelled_at IS NOT NULL AND cancelled_by IS NOT NULL AND length(btrim(cancel_reason))>=10))
);
CREATE INDEX care_fluid_entries_encounter ON care.fluid_entries(facility_id,encounter_id,occurred_at,id);

CREATE FUNCTION care.protect_fluid_entry() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status<>'recorded' OR NEW.status<>'cancelled' OR NEW.version<>OLD.version+1
  OR (to_jsonb(NEW)-ARRAY['status','version','cancel_reason','cancelled_by','cancelled_at'])
   <>(to_jsonb(OLD)-ARRAY['status','version','cancel_reason','cancelled_by','cancelled_at']) THEN
  RAISE EXCEPTION 'Care fluid entry immutable except cancellation' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER care_fluid_entry_guard BEFORE UPDATE ON care.fluid_entries FOR EACH ROW EXECUTE FUNCTION care.protect_fluid_entry();

GRANT SELECT,INSERT,UPDATE ON care.fluid_entries TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON care.fluid_entries FROM aluraya_runtime;
