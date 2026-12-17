-- Dedicated system roles, no existing account is reassigned. A collision
-- with a hospital-defined code must be reviewed before this migration runs.
INSERT INTO iam.roles (code,name,description,base_role,system,sort_order) VALUES
 ('supply_maker','Pengadaan — petugas gudang',
  'Mengelola pemasok, mengajukan PO, menerima barang dan mencatat transaksi stok.',
  'supply_maker',true,80),
 ('supply_reviewer','Pengadaan — pemeriksa',
  'Memeriksa atau membatalkan PO, memeriksa batch dan menyetujui stok opname.',
  'supply_reviewer',true,81);
