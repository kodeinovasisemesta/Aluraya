-- Fondasi cetak (B1): setiap cetak dan cetak ulang dokumen dicatat dengan
-- nomor urut per dokumen. Baris ini hanya log; isi dokumen tidak disimpan.
-- Modul pemilik dokumen memeriksa hak akses sebelum mencatat.
CREATE TABLE audit.document_prints (
  id uuid PRIMARY KEY,
  facility_id uuid NOT NULL,
  document_kind text NOT NULL CHECK (document_kind IN ('registration_slip','patient_label','queue_ticket','receipt','invoice','lab_result','radiology_result')),
  object_id uuid NOT NULL,
  sequence integer NOT NULL CHECK (sequence >= 1),
  printed_by uuid NOT NULL,
  printed_at timestamptz NOT NULL,
  request_id text NOT NULL DEFAULT '' CHECK (length(request_id) <= 128),
  UNIQUE (facility_id, document_kind, object_id, sequence)
);
GRANT SELECT, INSERT ON audit.document_prints TO aluraya_runtime;
REVOKE UPDATE, DELETE, TRUNCATE ON audit.document_prints FROM aluraya_runtime;
