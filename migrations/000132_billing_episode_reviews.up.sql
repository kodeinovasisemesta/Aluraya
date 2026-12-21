-- F5 Pemeriksaan tagihan rawat inap. Setiap pemeriksaan adalah baris baru
-- (tidak diubah): daftar charge yang diperiksa, jumlahnya dan pemeriksanya.
-- Tanda periksa gugur bila muncul charge baru untuk pasien yang sama setelah
-- waktu pemeriksaan; aplikasi menghitungnya saat membaca.
CREATE TABLE revenue.episode_bill_reviews(
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 patient_snapshot jsonb NOT NULL CHECK(jsonb_typeof(patient_snapshot)='object'),
 charge_ids jsonb NOT NULL CHECK(jsonb_typeof(charge_ids)='array' AND jsonb_array_length(charge_ids) BETWEEN 1 AND 500),
 charge_count integer NOT NULL CHECK(charge_count BETWEEN 1 AND 500),
 net_total numeric(20,4) NOT NULL,
 note text NOT NULL DEFAULT '' CHECK(length(note)<=1000),
 reviewed_by uuid NOT NULL REFERENCES iam.users(id),
 reviewed_at timestamptz NOT NULL,
 request_key text NOT NULL CHECK(length(request_key) BETWEEN 8 AND 128),
 UNIQUE(facility_id,reviewed_by,request_key),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id)
);
CREATE INDEX episode_bill_reviews_encounter ON revenue.episode_bill_reviews(facility_id,encounter_id,reviewed_at DESC);
CREATE INDEX episode_bill_reviews_recent ON revenue.episode_bill_reviews(facility_id,reviewed_at DESC);
GRANT SELECT,INSERT ON revenue.episode_bill_reviews TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON revenue.episode_bill_reviews FROM aluraya_runtime;
