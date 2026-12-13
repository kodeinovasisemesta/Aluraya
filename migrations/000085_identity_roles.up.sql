-- Configurable roles: built-in (system) roles keep code-defined permissions; hospital
-- roles store their permission set here and can be edited or added by the superadmin.
-- base_role maps a hospital role onto the legacy actor checks (admin = authorized
-- operational staff, clinician = clinical staff, viewer = read only).
CREATE TABLE iam.roles (
    code text PRIMARY KEY CHECK (code ~ '^[a-z][a-z0-9_]{2,40}$'),
    name text NOT NULL CHECK (length(name) BETWEEN 2 AND 80),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 300),
    base_role text NOT NULL,
    permissions jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(permissions) = 'array'),
    system boolean NOT NULL DEFAULT false,
    active boolean NOT NULL DEFAULT true,
    sort_order integer NOT NULL DEFAULT 100,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (system OR base_role IN ('admin', 'clinician', 'viewer')),
    CHECK (NOT system OR base_role = code)
);

INSERT INTO iam.roles (code, name, description, base_role, system, sort_order) VALUES
 ('admin', 'Superadmin', 'Akses penuh, termasuk kelola akun dan role.', 'admin', true, 1),
 ('clinician', 'Tenaga klinis (umum)', 'Role klinis bawaan.', 'clinician', true, 50),
 ('viewer', 'Hanya lihat (dasar)', 'Role bawaan tanpa akses modul.', 'viewer', true, 90),
 ('billing_viewer', 'Billing — lihat', '', 'billing_viewer', true, 60),
 ('billing_return_maker', 'Billing — pengaju retur', '', 'billing_return_maker', true, 61),
 ('billing_return_reviewer', 'Billing — reviewer retur', '', 'billing_return_reviewer', true, 62),
 ('billing_cashier', 'Kasir', '', 'billing_cashier', true, 63),
 ('billing_shift_reviewer', 'Billing — reviewer shift', '', 'billing_shift_reviewer', true, 64),
 ('billing_invoice_officer', 'Billing — petugas invoice', '', 'billing_invoice_officer', true, 65),
 ('billing_invoice_void_reviewer', 'Billing — reviewer batal invoice', '', 'billing_invoice_void_reviewer', true, 66),
 ('finance_viewer', 'Keuangan — lihat', '', 'finance_viewer', true, 70),
 ('finance_maker', 'Keuangan — pembuat jurnal', '', 'finance_maker', true, 71),
 ('finance_reviewer', 'Keuangan — reviewer', '', 'finance_reviewer', true, 72);

INSERT INTO iam.roles (code, name, description, base_role, permissions, sort_order) VALUES
 ('pendaftaran', 'Pendaftaran / Admisi', 'Identitas pasien, booking, antrean, registrasi IGD dan admisi rawat inap.', 'admin',
  '["scope.read","files.read","files.write","master.read","catalog.read","governance.read","quality.report","mpi.read","mpi.write","frontdesk.read","frontdesk.write","frontdesk.queue","frontdesk.display","frontdesk.schedule.write","episodes.read","episodes.write","adt.read","adt.write","revenue.quote"]', 10),
 ('dokter', 'Dokter', 'Rekam medis, order, e-resep, triase dan keputusan klinis.', 'clinician',
  '["scope.read","records.read","files.read","files.write","break_glass.request","master.read","catalog.read","pharmacy.read","clinical.privilege.check","governance.read","quality.report","quality.read","emr.read","emr.write","emr.finalize","emr.consent","emr.export","emr.order","emr.critical.ack","episodes.read","episodes.clinical","care.read","care.write","care.mar.write","care.mar.review"]', 11),
 ('perawat', 'Perawat / Bidan', 'Asuhan keperawatan/kebidanan, catatan, handover dan pemberian obat (eMAR).', 'clinician',
  '["scope.read","records.read","files.read","files.write","break_glass.request","master.read","catalog.read","pharmacy.read","clinical.privilege.check","governance.read","quality.report","emr.read","emr.write","emr.finalize","emr.consent","emr.critical.ack","episodes.read","episodes.clinical","adt.read","care.read","care.write","care.mar.write"]', 12),
 ('apoteker', 'Apoteker / Farmasi', 'Telaah resep, penyiapan dan serah obat, stok farmasi.', 'admin',
  '["scope.read","files.read","files.write","master.read","catalog.read","governance.read","quality.report","pharmacy.read","pharmacy.write","pharmacy.dispensing.read","pharmacy.dispensing.write","pharmacy.dispensing.review","supply.read","supply.write","emr.read","care.read","care.mar.review"]', 13),
 ('laboratorium', 'Petugas Laboratorium', 'Order, spesimen, hasil dan validasi laboratorium.', 'admin',
  '["scope.read","files.read","files.write","master.read","catalog.read","governance.read","quality.report","diagnostics.read","diagnostics.write","diagnostics.review","supply.read"]', 14),
 ('radiologi', 'Petugas Radiologi', 'Order, jadwal pemeriksaan dan laporan radiologi.', 'admin',
  '["scope.read","files.read","files.write","master.read","catalog.read","governance.read","quality.report","diagnostics.read","diagnostics.write","diagnostics.review"]', 15),
 ('rekam_medis', 'Rekam Medis', 'Identitas & koreksi data pasien, berkas rekam medis dan pelepasan informasi.', 'admin',
  '["scope.read","records.read","files.read","files.write","master.read","governance.read","quality.report","mpi.read","mpi.write","mpi.review","mpi.merge","mpi.recover","emr.read","emr.export","episodes.read","adt.read","frontdesk.read"]', 16),
 ('casemix', 'Casemix / Klaim BPJS', 'Berkas klaim, koding diagnosis dan verifikasi tagihan.', 'admin',
  '["scope.read","files.read","files.write","master.read","governance.read","quality.report","claims.read","claims.write","claims.review","billing.read","revenue.read","emr.read","episodes.read","mpi.read"]', 17),
 ('gudang', 'Gudang / Logistik', 'Stok, batch, penerimaan dan mutasi barang.', 'admin',
  '["scope.read","files.read","files.write","master.read","catalog.read","governance.read","quality.report","supply.read","supply.write","supply.review","pharmacy.read"]', 18),
 ('manajemen', 'Manajemen / Direksi', 'Melihat laporan pelayanan, mutu, keuangan dan stok (tanpa mengubah data).', 'admin',
  '["scope.read","files.read","master.read","catalog.read","people.read","governance.read","quality.read","quality.report","mpi.read","frontdesk.read","episodes.read","adt.read","care.read","diagnostics.read","pharmacy.dispensing.read","supply.read","billing.read","claims.read","revenue.read","finance.read","pilot.read","audit.read"]', 19);

ALTER TABLE iam.users DROP CONSTRAINT users_role_check;
ALTER TABLE iam.users ADD CONSTRAINT users_role_fk FOREIGN KEY (role) REFERENCES iam.roles(code);
-- NULL = follow the role; an array = the menus/permissions the superadmin allowed
-- for this account (always intersected with the role's current permissions).
ALTER TABLE iam.users ADD COLUMN permissions jsonb CHECK (permissions IS NULL OR jsonb_typeof(permissions) = 'array');

GRANT SELECT, INSERT, UPDATE ON iam.roles TO aluraya_runtime;
