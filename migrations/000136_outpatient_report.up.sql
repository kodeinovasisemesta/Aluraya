-- Sprint 8 I4: laporan harian rawat jalan. Objek cetak adalah rentang tanggal
-- laporan (ID turunan dari fasilitas dan tanggal).
ALTER TABLE audit.document_prints DROP CONSTRAINT document_prints_document_kind_check;
ALTER TABLE audit.document_prints ADD CONSTRAINT document_prints_document_kind_check
  CHECK (document_kind IN ('registration_slip','patient_label','queue_ticket','receipt','invoice','lab_result','radiology_result','discharge_plan',
    'income_statement','balance_sheet','account_ledger','journal_report','outpatient_report'));

-- Sementara hanya admin dan manajemen (keputusan tertunda no. 32).
UPDATE iam.roles SET permissions = permissions || '["frontdesk.report"]'::jsonb, updated_at = now()
  WHERE code = 'manajemen' AND NOT (permissions @> '["frontdesk.report"]'::jsonb);
