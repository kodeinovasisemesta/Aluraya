# Demo radiologi rawat jalan

Panduan ini memakai paket satuan. Untuk menguji satu invoice Rp350.000, ikuti [demo empat layanan](PANDUAN-DEMO-EMPAT-LAYANAN.md) dengan akun petugas dan kode S2 yang tercantum di sana.

Panduan ini melanjutkan [demo rawat jalan](PANDUAN-DEMO-RAWAT-JALAN.md). Gunakan hanya pasien, pemeriksaan, laporan dan pembayaran sintetis. Tidak ada pemeriksaan atau citra pasien nyata dalam latihan ini.

## Akun dan data

- Dokter pengorder: `dokter.test@aluraya.local`.
- Petugas penunjang dan penulis laporan: `admin.test@aluraya.local`.
- Validator yang berbeda dari penulis: `reviewer.test@aluraya.local`, tertaut staf **DEMO Dokter Validator Laboratorium** yang juga memiliki kewenangan radiologi simulasi.
- Pemeriksaan: **DEMO Pemeriksaan Radiologi Simulasi** (`DEMO_RAD_TEST`).
- Profil: **DEMO Profil Radiologi Simulasi** (`DEMO_RAD_PROFILE`), metode `SIMULASI_MANUAL`.
- Tarif: **DEMO Tarif Radiologi Simulasi** (`DEMO_RAD_TARIFF`), Rp100.000.

Gunakan akun privat sesuai [panduan akun demo](PANDUAN-DEMO-RAWAT-JALAN.md#akun-pengujian). Dalam mode demo lokal, masuk dengan kata sandi untuk latihan ini. Jika verifikasi dua langkah diwajibkan, gunakan autentikator akun terkait. Jangan membagikan kunci atau kode pemulihan.

## 1. Order dokter

1. Daftarkan dan check-in pasien demo pada sesi poli yang masih berlaku, lalu buka kunjungannya sebagai dokter pengorder. Jika kunjungan sebelumnya sudah selesai, gunakan pasien sintetis baru.
2. Pilih **Pesan radiologi** atau **Order & e-resep → Buat order**. Pilih jenis radiologi dan pemeriksaan `DEMO_RAD_TEST`, jumlah 1, prioritas rutin dan instruksi simulasi.
3. Simpan draft, buka rincian order, pilih **Tinjau pengajuan order** dan konfirmasikan. Order draft belum tampil pada worklist radiologi.

## 2. Penerimaan dan pemeriksaan simulasi

1. Masuk sebagai admin dan buka **Radiologi → Order menunggu**. Temukan pasien, pilih **Terima order**, cocokkan identitas, pilih profil `DEMO_RAD_PROFILE`, lalu **Konfirmasi penerimaan**.
2. Pada kasus, buka **Studi radiologi → Jadwalkan studi**. Isi modality sintetis yang belum dipakai pada interval tersebut, misalnya `SIMULASI_RAD_DEMO`, waktu mulai dan akhir, alasan serta bukti simulasi, lalu **Simpan jadwal**. Sistem menolak bentrok modality.
3. Pilih **Catat referensi / gangguan PACS**, lalu status **Tidak tersedia / downtime**, alasan dan bukti simulasi, kemudian **Simpan referensi sumber**. Ini mencatat kondisi latihan tanpa mengklaim adanya citra atau koneksi PACS.
4. Pada konteks kasus pilih **Buka label accession**, lalu **Pindai dan mulai pemeriksaan** dengan kode pada label tersebut. Setelah itu pilih **Catat pelaksanaan selesai**, isi waktu dan bukti simulasi, lalu simpan.
5. Buka **Hasil & rilis → Buat draft hasil manual**. Isi metode `SIMULASI_MANUAL`, sumber, waktu dan laporan yang jelas bertanda simulasi, kemudian simpan. Jangan menuliskan interpretasi seolah-olah ada citra nyata.

## 3. Validasi dan rilis

1. Keluar dan masuk sebagai reviewer, lalu buka kasus yang sama di **Radiologi → Kasus penunjang**.
2. Pilih **Validasi teknis**, periksa identitas dan laporan, isi alasan serta bukti simulasi, lalu simpan.
3. Pilih **Tinjau dan rilis klinis**. Pilih staf validator demo dan tarif `DEMO_RAD_TARIFF`; cocokkan pasien, laporan dan bukti, lalu pilih **Rilis hasil klinis**.
4. Masuk sebagai dokter dan buka tab **Hasil penunjang** pada kunjungan yang sama. Hasil yang dirilis muncul di sana. Jika hasil terbit setelah selesai klinis, periksa rencana tindak lanjut yang telah dicatat.

## 4. Billing

Masuk sebagai admin dan buka **Billing & kasir → Sumber & paket**. Cari pasien, cocokkan kunjungan dan charge radiologi, lalu susun dan terbitkan invoice. Catat pembayaran tunai simulasi mengikuti panduan rawat jalan. Jika biaya lain sudah masuk invoice terpisah, periksa sumber setiap invoice untuk menghindari penagihan ulang.

Kasus yang hasilnya telah dirilis menampilkan tautan ke sumber charge dan Billing bagi pengguna yang memiliki izin terkait. Jika laporan dikoreksi, gunakan amendemen; versi awal tetap tersedia dan tidak ada charge pemeriksaan kedua.

## Batas demo

Mode downtime dan laporan manual tidak membuktikan adanya citra, viewer, PACS, modality worklist atau koneksi alat. Tidak ada pengiriman BPJS atau SATUSEHAT yang dinyatakan berhasil oleh latihan ini. Uji perangkat dan SOP klinis tetap memerlukan penerimaan rumah sakit.
