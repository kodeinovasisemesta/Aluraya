-- Sprint 8 I2: jam pasien datang, dicatat loket sebelum check-in. Sekali
-- tercatat, jam ini tidak dapat diubah; hanya kosong kembali bila booking
-- dipindah ke tanggal layanan lain. Riwayatnya tetap ada di booking_revisions.
ALTER TABLE frontdesk.bookings
  ADD COLUMN arrived_at timestamptz,
  ADD COLUMN arrived_by uuid REFERENCES iam.users(id),
  ADD CONSTRAINT bookings_arrival_check CHECK ((arrived_at IS NULL) = (arrived_by IS NULL));

CREATE OR REPLACE FUNCTION frontdesk.protect_booking_identity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 mutable text[] := ARRAY['schedule_id','unit_id','doctor_staff_id','service_date','patient_snapshot','schedule_snapshot','coverage_snapshot','canonical_patient_id','status','impact_reason','version','encounter_id','updated_by','updated_at','arrived_at','arrived_by'];
BEGIN
 IF (to_jsonb(NEW)-mutable) IS DISTINCT FROM (to_jsonb(OLD)-mutable) THEN
  RAISE EXCEPTION 'booking identity and source evidence immutable' USING ERRCODE='23514';
 END IF;
 IF (NEW.arrived_at, NEW.arrived_by) IS DISTINCT FROM (OLD.arrived_at, OLD.arrived_by) AND NOT (
  (OLD.arrived_at IS NULL AND NEW.status=OLD.status AND NEW.status IN ('booked','confirmed') AND NEW.service_date=OLD.service_date)
  OR (NEW.arrived_at IS NULL AND NEW.service_date<>OLD.service_date)
 ) THEN
  RAISE EXCEPTION 'recorded arrival immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;

-- Panggilan pertama dibaca dari riwayat, bukan dari called_at yang tertimpa
-- saat pasien dipanggil ulang.
CREATE INDEX queue_history_first_events ON frontdesk.queue_history (facility_id, ticket_id, action, occurred_at)
  WHERE action IN ('call','start');
