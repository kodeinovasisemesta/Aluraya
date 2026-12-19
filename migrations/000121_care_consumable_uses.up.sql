-- BHP dan alkes yang dipakai perawat dari stok gudang unit pasien (G6b).
-- Stok tetap di Supply (gerakan issue/return domain care.consumption); tabel ini
-- hanya bukti klinis pemakaian. Tarif BHP memakai jenis layanan baru "consumable"
-- yang menunjuk kode barang Supply. Biaya boleh dilengkapi billing belakangan,
-- sekali saja, bila tarif belum ada saat pemakaian dicatat.

ALTER TABLE revenue.tariffs DROP CONSTRAINT tariffs_service_kind_check,
  ADD CONSTRAINT tariffs_service_kind_check CHECK(service_kind IN ('procedure','examination','drug','room','support','consumable'));
ALTER TABLE revenue.charges DROP CONSTRAINT charges_event_kind_check,
  ADD CONSTRAINT charges_event_kind_check CHECK(event_kind IN ('performed_procedure','performed_examination','dispensed_drug','occupied_room','completed_support','completed_package','used_consumable'));

CREATE TABLE care.consumable_uses(
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 item_id uuid NOT NULL,
 item_code text NOT NULL CHECK(length(btrim(item_code)) BETWEEN 1 AND 80),
 item_name text NOT NULL CHECK(length(btrim(item_name)) BETWEEN 1 AND 200),
 batch_id uuid NOT NULL,
 location_id uuid NOT NULL,
 quantity numeric(12,4) NOT NULL CHECK(quantity>0 AND quantity<=1000),
 base_unit text NOT NULL CHECK(length(btrim(base_unit)) BETWEEN 1 AND 40),
 occurred_at timestamptz NOT NULL,
 late_reason text NOT NULL DEFAULT '' CHECK(length(late_reason)<=1000),
 note text NOT NULL DEFAULT '' CHECK(length(note)<=1000),
 staff_id uuid NOT NULL,
 assignment_id uuid,
 qualification jsonb NOT NULL CHECK(jsonb_typeof(qualification)='object'),
 stock_snapshot jsonb NOT NULL CHECK(jsonb_typeof(stock_snapshot)='object'),
 coverage_snapshot jsonb NOT NULL CHECK(jsonb_typeof(coverage_snapshot)='object'),
 issue_movement_id uuid NOT NULL,
 return_movement_id uuid,
 tariff_id uuid,
 charge_id uuid,
 charged_by uuid REFERENCES iam.users(id),
 status text NOT NULL CHECK(status IN('recorded','cancelled')),
 cancel_reason text NOT NULL DEFAULT '',
 cancel_evidence text NOT NULL DEFAULT '',
 cancelled_by uuid REFERENCES iam.users(id),
 cancelled_at timestamptz,
 version bigint NOT NULL CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),
 UNIQUE(facility_id,issue_movement_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK((tariff_id IS NULL)=(charge_id IS NULL)),
 CHECK(occurred_at<=created_at+interval '1 second'),
 CHECK((status='cancelled')=(cancelled_at IS NOT NULL AND cancelled_by IS NOT NULL AND return_movement_id IS NOT NULL AND length(btrim(cancel_reason))>=10 AND length(btrim(cancel_evidence))>=8))
);
CREATE INDEX care_consumable_uses_encounter ON care.consumable_uses(facility_id,encounter_id,occurred_at DESC,id);
CREATE INDEX care_consumable_uses_unpriced ON care.consumable_uses(facility_id,created_at) WHERE status='recorded' AND charge_id IS NULL;

ALTER TABLE care.nursing_procedures ADD COLUMN charged_by uuid REFERENCES iam.users(id);
CREATE INDEX care_nursing_procedures_unpriced ON care.nursing_procedures(facility_id,created_at) WHERE status='recorded' AND charge_id IS NULL;

-- A recorded row changes only twice at most: billing attaches the charge once
-- (tariff and charge from empty), and a nurse cancels it with a reason.
CREATE FUNCTION care.protect_charged_care_row() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 charge_cols text[] := ARRAY['version','tariff_id','charge_id','charged_by'];
 cancel_cols text[] := ARRAY['status','version','cancel_reason','cancel_evidence','cancelled_by','cancelled_at','return_movement_id'];
BEGIN
 IF NEW.version<>OLD.version+1 OR OLD.status<>'recorded' THEN
  RAISE EXCEPTION 'Care charged row immutable' USING ERRCODE='23514';
 END IF;
 IF NEW.status='recorded' THEN
  IF OLD.charge_id IS NOT NULL OR NEW.charge_id IS NULL OR NEW.charged_by IS NULL OR (to_jsonb(NEW)-charge_cols)<>(to_jsonb(OLD)-charge_cols) THEN
   RAISE EXCEPTION 'Care charged row allows one late charge only' USING ERRCODE='23514';
  END IF;
 ELSIF NEW.status<>'cancelled' OR (to_jsonb(NEW)-cancel_cols)<>(to_jsonb(OLD)-cancel_cols) THEN
  RAISE EXCEPTION 'Care charged row immutable except cancellation' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;

DROP TRIGGER care_nursing_procedure_guard ON care.nursing_procedures;
DROP FUNCTION care.protect_nursing_procedure();
CREATE TRIGGER care_nursing_procedure_guard BEFORE UPDATE ON care.nursing_procedures FOR EACH ROW EXECUTE FUNCTION care.protect_charged_care_row();
CREATE TRIGGER care_consumable_use_guard BEFORE UPDATE ON care.consumable_uses FOR EACH ROW EXECUTE FUNCTION care.protect_charged_care_row();

GRANT SELECT,INSERT,UPDATE ON care.consumable_uses TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON care.consumable_uses FROM aluraya_runtime;
