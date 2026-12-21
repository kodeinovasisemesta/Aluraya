-- F4 Rencana pulang: jenis dokumen RME baru untuk pasien IGD dan rawat inap,
-- dan dapat dicetak dengan nomor cetak (B1).
ALTER TABLE emr.documents DROP CONSTRAINT documents_kind_check;
ALTER TABLE emr.documents ADD CONSTRAINT documents_kind_check
  CHECK (kind IN ('assessment','soap','discharge_summary','instructions','medical_letter','visit','discharge_plan'));

ALTER TABLE audit.document_prints DROP CONSTRAINT document_prints_document_kind_check;
ALTER TABLE audit.document_prints ADD CONSTRAINT document_prints_document_kind_check
  CHECK (document_kind IN ('registration_slip','patient_label','queue_ticket','receipt','invoice','lab_result','radiology_result','discharge_plan'));
