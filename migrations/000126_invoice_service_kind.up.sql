-- Layanan asal invoice (C5): rawat jalan, IGD atau rawat inap, diambil dari
-- jenis kunjungan saat invoice dibuat. Dipakai untuk tab kasir per layanan
-- dan rekap tutup kasir per layanan. Tidak berubah setelah dicatat.
ALTER TABLE revenue.billing_invoices ADD COLUMN service_kind text NOT NULL DEFAULT 'unknown'
  CHECK (service_kind IN ('outpatient','emergency','inpatient','unknown'));

-- Isi invoice lama dari kunjungannya. Penjaga invoice menolak perubahan
-- sumber, jadi dimatikan hanya selama pengisian satu kali ini.
ALTER TABLE revenue.billing_invoices DISABLE TRIGGER billing_invoice_guard;
UPDATE revenue.billing_invoices i SET service_kind = e.encounter_kind
FROM frontdesk.encounters e
WHERE e.id = i.encounter_id AND e.facility_id = i.facility_id AND e.encounter_kind IN ('outpatient','emergency','inpatient');
ALTER TABLE revenue.billing_invoices ENABLE TRIGGER billing_invoice_guard;

CREATE INDEX billing_invoices_service_kind ON revenue.billing_invoices (facility_id, service_kind, created_at DESC);
