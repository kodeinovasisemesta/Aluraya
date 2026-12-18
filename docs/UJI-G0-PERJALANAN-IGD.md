# Uji G0 · Perjalanan pasien IGD

Tanggal: 19 Desember 2026 (dini hari WIB). Lingkungan: stack lokal pengembangan, akun demo, pasien sintetis. Tidak ada data asli, tidak ada koneksi ke pihak luar.

Tujuan: mengetahui bagian alur IGD (daftar → triase → dokter → penunjang → farmasi → pulang → tagihan → kasir) yang sudah tersambung dan yang putus, sebelum membangun fitur IGD baru.

Metode:
1. Mencari di kode semua tempat yang membatasi fitur hanya untuk rawat jalan (`encounter_kind = 'outpatient'`).
2. Mencoba API langsung sebagai `dokter.igd`, `perawat.igd`, `lab` dan `pendaftaran.igd` pada episode IGD sintetis **DEMO Pasien Tugas Asesmen IGD**.
3. Membaca jejak data uji IGD sebelumnya di database lokal (pasien sintetis *Mr. X Kecelakaan 1812*).

## Hasil

| Langkah | Status | Bukti |
|---|---|---|
| Daftar episode IGD | ✅ | `pendaftaran.igd` melihat 4 episode; episode IGD dan rawat inap sintetis sudah pernah dibuat |
| Dokter IGD melihat pasien di worklist RME | ✅ | Episode muncul di `emr/worklist` dokter IGD |
| Dokter membuka RME pasien IGD | ✅ | `emr/encounters/{id}/context` berhasil |
| Pilihan order dokter IGD | ✅ | 18 pemeriksaan lab/radiologi, 33 tindakan, 1 obat dari master |
| Order lab dari IGD sampai ke laboratorium | ✅ | Dicoba langsung: order `LAB-DARAH-LENGKAP` dibuat, dikirim, dan muncul di worklist akun `lab` |
| IGD → rawat inap → pulang | ✅ | Data uji sebelumnya: episode IGD "admitted", episode rawat inap "discharged", resume medis dan surat medis final |
| Tagihan dan pembayaran dari IGD/rawat inap | ✅ | Invoice Rp825.000 untuk pasien uji IGD → rawat inap terbit dan sudah lunas tunai pada 13 Desember (koreksi: laporan awal menyebut belum dibayar) |
| Ringkasan kunjungan (layanan, biaya, invoice, kas) | ❌ | Untuk IGD menjawab 404; kode hanya untuk rawat jalan (`frontdesk/visit_summary.go:65`) |
| Tarif dasar otomatis | ❌ | Hanya rawat jalan (`frontdesk/reference.go`, `allowBaseTariff`; `emr/outpatient_procedure.go:310`). Di IGD dan rawat inap dokter, lab dan farmasi harus memilih tarif manual setiap kali |
| Daftar tugas dan notifikasi dokter | ❌ | Tugas dokter hanya menghitung kunjungan rawat jalan (`emr/tasks.go:18`); dokter IGD tidak mendapat tugas pasien baru |
| Penutupan kunjungan oleh dokter | ⚠️ | Layar "Tinjau penutupan kunjungan" hanya rawat jalan (`emr/outpatient_completion.go:103`). IGD ditutup lewat keputusan episode (pulang/rawat inap/rujuk/meninggal); obat pulang belum ada |
| Kirim diagnosis ke SATUSEHAT | ❌ | Hanya rawat jalan (`emr/sandbox_conditions.go:156`) |
| Antrean dan nomor tiket | — | Hanya rawat jalan (`pendaftaran.igd` mendapat 403). Wajar untuk IGD, tetapi papan IGD belum menampilkan urutan prioritas triase |
| Kasir | ⚠️ → ✅ | Saat uji belum ada akun demo kasir. Ditambahkan di G4: `kasir@`, `invoice@`, `supervisor.kasir@aluraya.local`; shift kasir berhasil dibuka |
| Triase dan asesmen perawat IGD | ✅ (uji sebelumnya) | Sudah diuji di browser 18 Desember; hari ini tidak diulang karena shift perawat sintetis sudah berakhir |
| Proses lab sampai hasil rilis, farmasi sampai serah obat untuk pasien IGD | ❓ | Belum diuji pada pasien IGD. Mesinnya sama dengan rawat jalan (sudah diuji penuh), tetapi pemilihan tarif manual di atas akan terasa di sini |

## Kesimpulan

Bagian klinis IGD sudah tersambung: dokter bisa membuka RME, mengorder, dan order sampai ke penunjang. Yang putus ada di **sisi uang dan pemantauan**:
1. tarif tidak terisi otomatis untuk IGD dan rawat inap;
2. ringkasan kunjungan (biaya, invoice, kas) tidak tersedia untuk episode;
3. dokter IGD tidak mendapat daftar tugas;
4. belum ada akun demo kasir (sudah ditambahkan di G4).

## Usulan perbaikan (mengganti isi Sprint 5)

| Kode | Fitur | Alasan |
|---|---|---|
| G1 | Tarif otomatis untuk IGD dan rawat inap sesuai penjamin dan kelas | Tanpa ini setiap order IGD/rawat inap perlu pilih tarif manual; risiko lupa dan salah tarif |
| G2 | Ringkasan kunjungan untuk episode IGD dan rawat inap | Petugas dan kasir bisa melihat layanan, biaya dan status bayar per episode |
| G3 | Daftar tugas dokter IGD dan rawat inap | Dokter tahu ada pasien baru atau hasil yang perlu dilihat |
| G4 | Akun demo kasir dan uji bayar IGD | Menutup langkah terakhir uji perjalanan |
| G5 | Dokter jaga mengambil dan mendelegasikan pasien | Dari panduan Aido |
| G6 | Perawat mencatat tindakan, BHP dan alkes sebagai biaya | Dari panduan Aido |
| G7 | Unggah dokumen pendukung ke episode | Dari panduan Aido |
| G8 | Kirim diagnosis IGD ke SATUSEHAT (mode uji) | Melengkapi integrasi |

Data yang dibuat saat uji ini: satu order lab `LAB-DARAH-LENGKAP` berstatus terkirim untuk pasien sintetis DEMO Pasien Tugas Asesmen IGD. Order ini sengaja dibiarkan agar bisa dipakai menguji proses lab untuk pasien IGD.
