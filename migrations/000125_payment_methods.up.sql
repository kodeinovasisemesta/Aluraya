-- Cara bayar dari master (C1). Tunai tetap memakai shift kas; non-tunai
-- (transfer, debit, kartu kredit, QRIS) dicatat manual dengan nomor referensi
-- dan masuk ke akun bank untuk direkonsiliasi. Belum terhubung ke bank.
CREATE TABLE revenue.payment_methods (
  id uuid PRIMARY KEY,
  facility_id uuid NOT NULL,
  code text NOT NULL CHECK (code ~ '^[A-Z][A-Z0-9_]{1,31}$'),
  name text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 80),
  settlement text NOT NULL CHECK (settlement IN ('cash','noncash')),
  requires_reference boolean NOT NULL,
  active boolean NOT NULL DEFAULT true,
  sort_order smallint NOT NULL DEFAULT 100 CHECK (sort_order BETWEEN 0 AND 999),
  version integer NOT NULL DEFAULT 1 CHECK (version > 0),
  created_by uuid NOT NULL,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  UNIQUE (facility_id, code),
  CHECK (settlement = 'noncash' OR NOT requires_reference)
);
GRANT SELECT, INSERT, UPDATE ON revenue.payment_methods TO aluraya_runtime;
REVOKE DELETE, TRUNCATE ON revenue.payment_methods FROM aluraya_runtime;

-- Daftar bawaan untuk fasilitas yang sudah ada (keputusan tertunda no. 3).
INSERT INTO revenue.payment_methods(id, facility_id, code, name, settlement, requires_reference, sort_order, created_by, created_at, updated_at)
SELECT gen_random_uuid(), f.facility_id, d.code, d.name, d.settlement, d.ref, d.ord, f.created_by, now(), now()
FROM master.organization_nodes f
CROSS JOIN (VALUES ('TUNAI','Tunai','cash',false,10),('TRANSFER','Transfer bank','noncash',true,20),('DEBIT','Kartu debit','noncash',true,30),
  ('KREDIT','Kartu kredit','noncash',true,40),('QRIS','QRIS','noncash',true,50)) AS d(code,name,settlement,ref,ord)
WHERE f.kind = 'facility' AND f.id = f.facility_id
ON CONFLICT (facility_id, code) DO NOTHING;

-- Kanal non-tunai pada pembayaran. Kosong untuk tunai, transfer penjamin dan
-- pembayaran digital lewat gateway. Tidak berubah setelah dicatat.
ALTER TABLE revenue.billing_payments ADD COLUMN channel text NOT NULL DEFAULT ''
  CHECK (channel = '' OR (channel ~ '^[A-Z][A-Z0-9_]{1,31}$' AND method = 'digital'));
