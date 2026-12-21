-- Keluhan utama saat mendaftar (A4).
-- 1. Master katalog mendapat jenis 'complaint' untuk checklist keluhan. Daftar
--    nyata menunggu keputusan RS (keputusan tertunda no. 6); sementara contoh
--    sintetis. Pemetaan SNOMED di kolom mapping dipakai saat dikirim ke SATUSEHAT.
ALTER TABLE master.catalog_entries DROP CONSTRAINT catalog_entries_kind_check;
ALTER TABLE master.catalog_entries ADD CONSTRAINT catalog_entries_kind_check
  CHECK (kind IN ('diagnosis','procedure','examination','unit','complaint'));

-- 2. Keluhan per kunjungan. Setiap perubahan adalah revisi baru; revisi lama
--    tidak pernah diubah atau dihapus, sehingga riwayatnya utuh.
CREATE TABLE frontdesk.chief_complaints (
  id uuid PRIMARY KEY,
  facility_id uuid NOT NULL,
  encounter_id uuid NOT NULL,
  revision integer NOT NULL CHECK (revision > 0),
  items jsonb NOT NULL CHECK (jsonb_typeof(items) = 'array' AND jsonb_array_length(items) <= 10),
  note text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
  recorded_by uuid NOT NULL REFERENCES iam.users(id),
  recorded_at timestamptz NOT NULL,
  UNIQUE (facility_id, encounter_id, revision),
  FOREIGN KEY (encounter_id, facility_id) REFERENCES frontdesk.encounters(id, facility_id),
  CHECK (jsonb_array_length(items) > 0 OR length(trim(note)) > 0)
);
CREATE INDEX chief_complaints_latest ON frontdesk.chief_complaints (facility_id, encounter_id, revision DESC);
GRANT SELECT, INSERT ON frontdesk.chief_complaints TO aluraya_runtime;
