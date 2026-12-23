// Human-readable catalog of server permissions, grouped by the menu they unlock.
// The server stays authoritative; unknown codes are shown under "Lainnya".
export type PermissionGroup = { key: string; menu: string; items: [code: string, label: string][] };

export const permissionGroups: PermissionGroup[] = [
  {
    key: "mpi",
    menu: "Identitas pasien",
    items: [
      ["mpi.read", "Buka menu & cari pasien"],
      ["mpi.write", "Daftarkan / ubah data pasien"],
      ["mpi.review", "Setujui koreksi identitas"],
      ["mpi.merge", "Gabungkan rekam duplikat"],
      ["mpi.recover", "Pulihkan penggabungan"]
    ]
  },
  {
    key: "frontdesk",
    menu: "Pendaftaran & antrean",
    items: [
      ["frontdesk.read", "Buka menu pendaftaran"],
      ["frontdesk.write", "Booking & check-in"],
      ["frontdesk.queue", "Kelola antrean"],
      ["frontdesk.display", "Layar antrean"],
      ["frontdesk.schedule.write", "Atur jadwal dokter"],
      ["frontdesk.report", "Laporan harian rawat jalan"]
    ]
  },
  {
    key: "episodes",
    menu: "IGD & rawat inap",
    items: [
      ["episodes.read", "Buka menu IGD & rawat inap"],
      ["episodes.write", "Registrasi episode / permintaan rawat"],
      ["episodes.clinical", "Triase & keputusan klinis (dokter)"],
      ["episodes.triage", "Triase IGD oleh perawat"],
      ["episodes.review", "Review episode"]
    ]
  },
  {
    key: "adt",
    menu: "Bed & ADT",
    items: [
      ["adt.read", "Buka menu bed"],
      ["adt.write", "Admisi, transfer, pulang"],
      ["adt.review", "Review ADT"]
    ]
  },
  {
    key: "emr",
    menu: "Rekam medis (RME)",
    items: [
      ["emr.read", "Buka & baca RME"],
      ["emr.write", "Tulis catatan"],
      ["emr.finalize", "Finalisasi dokumen"],
      ["emr.consent", "Persetujuan tindakan"],
      ["emr.order", "Order & e-resep"],
      ["emr.critical.ack", "Terima nilai kritis"],
      ["emr.export", "Ekspor / cetak RME"],
      ["records.read", "Baca rekam unit"],
      ["clinical.privilege.check", "Cek kewenangan klinis"]
    ]
  },
  {
    key: "care",
    menu: "Keperawatan & eMAR",
    items: [
      ["care.read", "Buka menu keperawatan"],
      ["care.write", "Asuhan & handover"],
      ["care.assign", "Atur penugasan perawat"],
      ["care.mar.write", "Catat pemberian obat"],
      ["care.mar.review", "Konfirmasi eMAR (apoteker/dokter)"]
    ]
  },
  {
    key: "lab",
    menu: "Laboratorium",
    items: [
      ["lab.read", "Buka menu laboratorium"],
      ["lab.write", "Terima order, spesimen & input hasil"],
      ["lab.review", "Validasi & rilis hasil lab"]
    ]
  },
  {
    key: "radiology",
    menu: "Radiologi",
    items: [
      ["radiology.read", "Buka menu radiologi"],
      ["radiology.write", "Jadwal, pemeriksaan & laporan"],
      ["radiology.review", "Validasi & rilis hasil radiologi"]
    ]
  },
  {
    key: "diagnostics",
    menu: "Lab + radiologi (gabungan)",
    items: [
      ["diagnostics.read", "Buka kedua menu penunjang"],
      ["diagnostics.write", "Kerjakan lab & radiologi"],
      ["diagnostics.review", "Validasi hasil lab & radiologi"]
    ]
  },
  {
    key: "dispensing",
    menu: "Farmasi (resep)",
    items: [
      ["pharmacy.dispensing.read", "Buka menu farmasi"],
      ["pharmacy.dispensing.write", "Telaah & siapkan obat"],
      ["pharmacy.dispensing.review", "Verifikasi & serah obat"],
      ["pharmacy.read", "Lihat formularium"],
      ["pharmacy.write", "Usulkan formularium/kebijakan"],
      ["pharmacy.review", "Setujui formularium/kebijakan"]
    ]
  },
  {
    key: "supply",
    menu: "Stok & persediaan",
    items: [
      ["supply.read", "Buka menu stok"],
      ["supply.write", "Terima, mutasi, opname"],
      ["supply.review", "Setujui mutasi/opname"]
    ]
  },
  {
    key: "equipment",
    menu: "Aset & IPSRS",
    items: [
      ["supply.equipment.read", "Lihat register dan riwayat alat (perlu akses stok)"],
      ["supply.equipment.write", "Catat aset, kerusakan, pekerjaan dan hasil uji"],
      ["supply.equipment.review", "Periksa bukti dan kelayakan alat"]
    ]
  },
  {
    key: "procurement",
    menu: "Pengadaan",
    items: [
      ["supply.procurement.read", "Lihat pemasok, harga dan PO (perlu akses stok)"],
      ["supply.procurement.write", "Ajukan PO dan terima barang (perlu izin mutasi stok)"],
      ["supply.procurement.review", "Setujui atau batalkan PO (perlu izin pemeriksaan stok)"]
    ]
  },
  {
    key: "billing",
    menu: "Billing & kasir",
    items: [
      ["billing.read", "Buka menu billing"],
      ["billing.write", "Buat tagihan & pembayaran"],
      ["billing.review", "Review billing"],
      ["billing.procedure.charge", "Lengkapi tarif tindakan tertunda"]
    ]
  },
  {
    key: "claims",
    menu: "Klaim & casemix",
    items: [
      ["claims.read", "Buka menu klaim"],
      ["claims.write", "Susun berkas klaim"],
      ["claims.review", "Verifikasi klaim"]
    ]
  },
  {
    key: "revenue",
    menu: "Tarif & kontrak",
    items: [
      ["revenue.read", "Buka menu tarif"],
      ["revenue.write", "Usulkan tarif"],
      ["revenue.review", "Setujui tarif"],
      ["revenue.quote", "Estimasi biaya"],
      ["revenue.charge.test", "Uji charge"],
      ["revenue.charge.reverse", "Batalkan charge"]
    ]
  },
  {
    key: "finance",
    menu: "Akuntansi, kas & bank",
    items: [
      ["finance.read", "Buka menu akuntansi"],
      ["finance.write", "Buat jurnal"],
      ["finance.review", "Setujui jurnal"],
      ["finance.account.retire", "Nonaktifkan akun COA"],
      ["finance.post", "Bukukan jurnal disetujui"],
      ["finance.reverse", "Laksanakan pembalikan disetujui"]
    ]
  },
  {
    key: "quality",
    menu: "Mutu & insiden",
    items: [
      ["quality.report", "Laporkan insiden"],
      ["quality.read", "Lihat laporan mutu"],
      ["quality.manage", "Kelola investigasi"]
    ]
  },
  {
    key: "governance",
    menu: "SOP & template",
    items: [
      ["governance.read", "Baca SOP & protokol"],
      ["governance.write", "Susun dokumen"],
      ["governance.review", "Setujui & terbitkan"]
    ]
  },
  {
    key: "masters",
    menu: "Data master",
    items: [
      ["master.read", "Lihat data master"],
      ["master.write", "Ubah data master"],
      ["catalog.read", "Lihat katalog layanan"],
      ["catalog.write", "Usulkan katalog"],
      ["catalog.review", "Setujui katalog"]
    ]
  },
  {
    key: "attendance",
    menu: "Roster & presensi",
    items: [
      ["people.attendance.read", "Lihat jadwal dan kehadiran staf"],
      ["people.attendance.write", "Ajukan shift, presensi dan koreksi"],
      ["people.attendance.review", "Periksa shift, presensi dan koreksi"]
    ]
  },
  {
    key: "payroll",
    menu: "Payroll & slip",
    items: [
      ["people.payroll.read", "Lihat rincian gaji dan slip terbatas"],
      ["people.payroll.write", "Hitung dan ajukan penggajian"],
      ["people.payroll.review", "Periksa dan sahkan penggajian"]
    ]
  },
  {
    key: "people",
    menu: "Staf & privilege",
    items: [
      ["people.read", "Buka menu staf"],
      ["people.write", "Ubah data staf/kredensial"],
      ["people.review", "Setujui kredensial/privilege"]
    ]
  },
  {
    key: "system",
    menu: "Sistem & berkas",
    items: [
      ["files.read", "Lihat berkas"],
      ["files.write", "Unggah berkas"],
      ["break_glass.request", "Minta akses darurat"],
      ["break_glass.review", "Tinjau akses darurat"],
      ["audit.read", "Jejak audit"],
      ["integrations.read", "Antrean integrasi"],
      ["integrations.manage", "Kelola integrasi"],
      ["pilot.read", "Kesiapan pilot"],
      ["pilot.write", "Isi kesiapan pilot"],
      ["pilot.review", "Setujui kesiapan pilot"]
    ]
  }
];

const labels = new Map(permissionGroups.flatMap(group => group.items));
export function permissionLabel(code: string) {
  return labels.get(code) ?? code;
}

/** Menus (group names) a permission list unlocks, for compact summaries. */
export function menusOf(perms: string[]) {
  const set = new Set(perms);
  return permissionGroups.filter(group => group.items.some(([code]) => set.has(code))).map(group => group.menu);
}
