-- Sprint 7 H1/H2: cetak laporan keuangan bernomor. Objek cetak adalah periode
-- (laba rugi, posisi keuangan, laporan jurnal) atau akun (buku besar).
ALTER TABLE audit.document_prints DROP CONSTRAINT document_prints_document_kind_check;
ALTER TABLE audit.document_prints ADD CONSTRAINT document_prints_document_kind_check
  CHECK (document_kind IN ('registration_slip','patient_label','queue_ticket','receipt','invoice','lab_result','radiology_result','discharge_plan',
    'income_statement','balance_sheet','account_ledger','journal_report'));
