# Demo harian rawat jalan sampai pembukuan

Skenario dasar memakai satu pasien umum, satu konsultasi **Rp75.000** dan satu pembayaran tunai simulasi. Hasil yang dicari adalah satu kuitansi, sisa tagihan Rp0, satu penerimaan tertaut ke kas dan dua jurnal dibukukan untuk kunjungan yang sama. Gunakan data sintetis di lingkungan lokal.

## Akun pengujian

Buka [Aluraya lokal](http://localhost:3100/login). Tambahkan `@aluraya.local` ke setiap nama akun di bawah. Keluar sebelum berpindah peran atau gunakan profil browser terpisah. Kata sandi ada di file privat lokal `work/akun-demo-lokal.txt` untuk enam akun awal dan `work/akun-sprint1-lokal.tsv` untuk 16 akun tambahan. Jangan mengunggah kedua file atau kunci autentikator ke repositori.

| Akun | Tugas |
| --- | --- |
| `admin.test` | Siapkan demo, buka pendaftaran langsung dan pantau perjalanan pasien sesuai akses. |
| `loket.test` | Jalankan pendaftaran biasa dan antrean bila ingin menguji hak petugas loket. |
| `perawat.test` → `dokter.test` | Finalisasi asesmen, SOAP, consent, order, pelaksanaan dan penyelesaian klinis. |
| `invoice.test` → `kasir.test` | Terbitkan invoice, lalu terima pembayaran dan periksa kuitansi. |
| `finance.maker.test` → `finance.reviewer.test` → `finance.poster.test` | Tautkan kas dan siapkan jurnal, tinjau secara independen, lalu bukukan dengan verifikasi dua langkah. |

## 1. Siapkan hari ini dan daftarkan pasien

1. Sebagai `admin.test`, buka [Loket hari ini](http://localhost:3100/frontdesk) → **Siapkan Demo Hari Ini**. Periksa jadwal, shift perawat, pasien, tarif, stok, shift kasir, pemetaan akun, kas, periode dan pemilik buku besar. Peringatan stok hanya berpengaruh jika berlatih dengan resep.
2. Catat **nomor RM** dan kode sesi **DEMO_YYYYMMDD** yang ditampilkan. Pilih **Daftarkan pasien demo** → **Cari pasien**. Cocokkan identitas, lalu **Pilih pasien** → **Lanjut ke penjamin**. Jika menggunakan `loket.test`, pilih **Daftarkan pasien** dan isikan RM serta sesi yang tadi dicatat.
3. Pilih pasien umum, datang sendiri dan sesi **DEMO Poli Rawat Jalan** di **Poli Uji Aluraya**. Tinjau ringkasan, konfirmasi dan simpan booking. Saat check-in, periksa kembali dua pengenal, lalu pilih **Konfirmasi check-in**. Simpan nomor antrean dan tautan **Ringkasan kunjungan**.
4. Di **Perjalanan antrean**, panggil, mulai dan selesaikan tahap loket, lalu poli. Panggil dan mulai tahap dokter. Pastikan kunjungannya sama setiap kali berpindah akun.

Bila sempat keluar, jalankan persiapan lagi. **Lanjut ke check-in** membuka booking aktif dan **Lihat perjalanan pasien** membuka kunjungan yang sedang dilayani. Setelah selesai klinis, panel dapat menawarkan pasien lain. Gunakan tautan yang disimpan atau cari kunjungan sebelumnya di loket untuk memeriksa pembayaran dan pembukuan.

## 2. Asesmen perawat

1. Masuk sebagai perawat, buka **Asuhan & eMAR** (`/care`), pilih unit **Poli Uji Aluraya**, dan buka kunjungan pasien demo yang sudah check-in.
2. Pilih **Buat asesmen awal**, isi keluhan, tanda vital dan riwayat alergi dengan data simulasi, termasuk sumber, waktu, alasan dan bukti yang diminta. Pilih **Simpan draft asesmen**.
3. Pilih **Telaah dan finalisasi catatan**, periksa kembali, lalu **Konfirmasi finalisasi asuhan**. Asesmen yang final tersedia untuk ditinjau dokter pada kunjungan yang sama.

## 3. Pemeriksaan dan tindakan simulasi

1. Masuk sebagai dokter. Buka menu **RME** / worklist klinis dan pilih pasien demo, lalu **Buka workspace RME**.
2. Isi catatan SOAP menggunakan teks simulasi. Bila mengisi diagnosis terstruktur, pilih **DEMO Diagnosis Simulasi**. Simpan dan finalkan dokumen sesuai tombol yang tersedia.
3. Pada **Consent klinis**, catat keputusan consent simulasi **Menyetujui** untuk tindakan `DEMO_CONSULT` dengan template **DEMO Persetujuan Tindakan Simulasi**. Isi identitas penandatangan dan referensi bukti sebagai data simulasi.
4. Pada **Order dan e-resep**, buat order tindakan **DEMO Konsultasi Rawat Jalan**, jumlah 1, dan pilih consent simulasi yang baru dicatat. Simpan draft, buka detailnya, lalu ajukan order.
5. Pada detail order yang sudah diajukan, pilih **Catat tindakan terlaksana**. Isi waktu dan bukti simulasi, pilih tarif **DEMO Tarif Konsultasi** (`DEMO_CONSULT_PRICE`, Rp75.000), centang konfirmasi lalu simpan.
6. Selesaikan antrean dokter melalui loket. Sebagai dokter, tinjau penyelesaian klinis, pilih SOAP final dan konfirmasi penyelesaian. Status klinis, administratif, pembayaran dan pembukuan diperbarui secara terpisah.

## 4. Terbitkan invoice dan terima pembayaran

1. Sebagai `invoice.test`, buka **Billing & kasir → Sumber & paket**. Cari nomor RM lengkap. Pilih biaya konsultasi dari kunjungan yang sama. Bila dokter menyimpan tanpa tarif, gunakan **Tindakan tertunda → Lengkapi biaya** dan pilih `DEMO_CONSULT_PRICE` sekali saja.
2. Buat draf invoice untuk satu biaya Rp75.000 dengan seluruh porsi pada pasien. Isi jatuh tempo dan bukti simulasi. Periksa detail, lalu pilih **Terbitkan invoice dari sumber aktif**. Catat nomor invoice.
3. Sebagai `kasir.test`, pastikan **Shift kas** milik akun ini terbuka. Bila belum, buka shift dengan kas awal simulasi. Cari invoice melalui RM dan periksa nomor invoice serta sisa pasien.
4. Pilih **Pembayaran & deposit → Catat pembayaran invoice**, bagian pasien, metode tunai, shift tadi dan nominal `75000`. Isi bukti simulasi dan pilih **Catat uang diterima dan receipt**. Periksa satu kuitansi dan sisa Rp0. Bila koneksi terputus, periksa status tersimpan sebelum mengulang.

Lihat juga [petugas invoice](PANDUAN-PETUGAS-INVOICE.md) dan [kasir tunai](PANDUAN-KASIR-TUNAI.md).

## 5. Tautkan kas dan bukukan dua jurnal

1. Sebagai `finance.maker.test`, buka **Cash & Bank → DEMO Kas Rawat Jalan** (`DEMO_KAS_RJ`). Periksa penerimaan tunai, nomor bukti, waktu dan nilai. Tautkan penerimaan yang sesuai dengan bukti simulasi.
2. Di **Mapping & akuntansi → Antrean posting**, cari dua sumber untuk kunjungan ini. Buat satu draf dari biaya konsultasi dan satu dari penerimaan tunai. Untuk masing-masing, pilih periode terbuka, tanggal akuntansi hari ini, alasan dan referensi bukti. Cocokkan debit dan kredit, pilih **Simpan draft jurnal** dan **Ajukan review**.
3. Sebagai `finance.reviewer.test`, periksa kedua sumber, periode, baris akun dan bukti. Setujui masing-masing jurnal bila sesuai.
4. Sebagai `finance.poster.test`, gunakan [masuk dengan verifikasi](http://localhost:3100/login?verify=1). Saat pertama kali digunakan, selesaikan penyiapan autentikator untuk akun ini. Sesi yang hanya memakai kata sandi tidak dapat membukukan jurnal. Pada setiap jurnal disetujui, pilih **Periksa kondisi saat ini** dan **Bukukan jurnal**. Periksa ID entri buku besar.
5. Kembali sebagai `admin.test` ke kunjungan yang disimpan. Pilih **Muat ulang rincian**. Di **Perjalanan pasien**, periksa satu invoice, satu kuitansi, sisa pasien dan penjamin Rp0, satu penerimaan tertaut dan **2 dari 2 dibukukan**. Buka kedua jurnal. Pada setiap jurnal, debit dan kredit masing-masing Rp75.000. Kenaikan kas untuk skenario ini Rp75.000. Jika sudah ada simulasi lain, bandingkan perubahan saldo dan ID entri.

Panduan terkait meliputi [kas dan bank](PANDUAN-CASH-BANK.md), [jurnal](PANDUAN-JURNAL-DRAFT.md) dan [buku besar](PANDUAN-BUKU-BESAR-NATIVE.md). Label sumber `native_pending` dapat tetap tersimpan sesudah pembukuan. Gunakan ID entri dan status pembalikan untuk memeriksa hasil.

## Persiapan teknis dan pengulangan

- Gunakan [mode demo lokal](../README.md#masuk-dengan-akun-demo-lokal) pada fasilitas sintetis yang sudah memiliki paket rawat jalan, akun awal, staf `DEMO_DOC` dan `DEMO_NURSE`, tindakan `DEMO_CONSULT`, tarif, pemetaan `DEMO_AR` dan `DEMO_CASH`. Penyiapan ini melengkapi paket yang ada.
- Jalankan `make demo-outpatient` dari akar proyek jika prasyarat tambahan belum disiapkan. Perintah membaca akun admin lokal dari `work/manual-test-credentials.txt`, menyiapkan 16 akun, tiga pasien tambahan, tujuh COA, pemilik buku besar native, periode bulan berjalan, kas dengan saldo awal nol, batas waktu saldo awal dan shift kasir. Pertahankan file akun privat saat mengulang. Perintah dapat dijalankan lagi untuk periode bulan berikutnya.
- Pada hari berikutnya, cukup tekan **Siapkan Demo Hari Ini**. Tanggal mengikuti WIB, sesi berlaku hingga pergantian hari. Pada menit terakhir, tunggu hari baru untuk membuat sesi baru. Jadwal dan shift perawat yang cocok dipakai kembali. Tombol ini tidak mencatat tindakan, membuka shift kasir, membayar atau membukukan jurnal. Bila pasien contoh habis, daftarkan pasien sintetis lain melalui alur biasa.
- Untuk uji otomatis terpisah, jalankan `make test-journey` dengan PostgreSQL lokal aktif. Pengujian memakai database sementara, akun sementara dan migrasi aplikasi. Database pengujian dihapus setelah selesai. Untuk memeriksa tampilan juga, jalankan `npm run web:build` lalu `node --env-file=.env tests/outpatient-journey.mjs --ui` dengan `PLAYWRIGHT_MODULE_URL` menunjuk ke modul Playwright lokal dan Chromium tersedia.

## Skenario tambahan

Untuk menguji keempat layanan dalam satu kunjungan, ikuti [demo empat layanan Rp350.000](PANDUAN-DEMO-EMPAT-LAYANAN.md) sejak pendaftaran. Gunakan kode S2 untuk lab, radiologi dan obat. Selesaikan order tambahan sebelum langkah penyelesaian klinis dan masukkan empat biaya ke satu invoice.

Latihan [laboratorium](PANDUAN-DEMO-LABORATORIUM.md), [farmasi](PANDUAN-DEMO-FARMASI.md), [radiologi](PANDUAN-DEMO-RADIOLOGI.md) dan [klaim penjamin](PANDUAN-DEMO-KLAIM-PENJAMIN.md) menggunakan prasyarat dan akun berwenang sesuai panduan masing-masing. Peran tambahan tidak otomatis memberikan penugasan atau kewenangan klinis. Layanan tambahan dapat mengubah nilai tagihan dan jumlah jurnal. Demo dasar tidak mengirim uang atau transaksi ke BPJS, SATUSEHAT maupun bank.

## Data dummy papan rawat jalan (banyak dokter, BPJS dan umum)

Skrip `deploy/seed-papan-rawat-jalan.mjs` mengisi satu hari praktik rawat jalan yang ramai, hanya dengan data sintetis dan lewat API resmi:

- 5 poli spesialis (Penyakit Dalam, Anak, Saraf, Bedah, Gigi) berjenis layanan Rawat jalan;
- 5 dokter DEMO tanpa akun login, dengan penempatan, STR sintetis dan kewenangan `DEMO_RJ_PERIKSA`;
- jadwal praktik hari ini (kuota 12) per dokter;
- 25 pasien bernama "DEMO …" dengan alamat fiktif, masing-masing satu booking hari ini.

Campurannya: sekitar tiga perempat BPJS (kontrak `KONTRAK-BPJS-2026`) dan sisanya umum; sebagian kunjungan kontrol (rujukan internal), sebagian rujukan Puskesmas fiktif, sisanya datang sendiri. Sebagian pasien BPJS memiliki **referensi SEP sintetis** `SYN-SEP-…` yang dicatat sebagai verifikasi manual. Itu bukan SEP terbit dari BPJS; adapter VClaim tetap belum dikonfigurasi. Sekitar sepertiga pasien sudah check-in dan mendapat nomor antrean.

Prasyarat: stack lokal berjalan, `deploy/seed-demo.mjs` sudah dijalankan (penjamin BPJS dan kontraknya), dan katalog `DEMO_RJ_PERIKSA` aktif. Skrip menolak berjalan bila API bukan localhost, akun admin bukan `@aluraya.local`, atau fasilitas belum berisi unit `DEMO_`.

```
ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-papan-rawat-jalan.mjs
```

Aman dijalankan ulang: pasien dicari lewat identitas `local_demo` `DEMO-PAPAN-NN`, jadwal lewat kodenya, dan booking yang sudah ada pada jadwal yang sama dilewati. Pada hari berikutnya skrip membuat jadwal dan booking baru untuk tanggal itu.

Hasil dapat dilihat di **Pendaftaran & antrean → Papan rawat jalan** (dan daftar biasa di **Loket hari ini**).

### Layar papan rawat jalan

Menu **Pendaftaran & antrean → Papan rawat jalan** (`/frontdesk/papan`, izin `frontdesk.read`, misalnya akun `pendaftaran@aluraya.local`):

1. Pilih **Tanggal layanan** (bawaan hari ini WIB). Data dummy berlaku untuk tanggal skrip dijalankan; jalankan ulang skrip untuk hari berikutnya.
2. Tiga angka di atas: **Jumlah pasien BPJS**, **Punya referensi SEP**, **Belum punya referensi SEP**. Angka ini untuk seluruh hari dan tidak berubah saat tab atau pencarian dipakai.
3. Setiap dokter tampil sebagai satu kolom: nama, poli, jam praktik, jumlah pasien/kuota, lalu tab **Semua / BPJS / Umum** dengan jumlahnya. Dokter yang belum punya pasien menampilkan "Belum ada antrean".
4. Kartu pasien: nama, jenis kelamin, umur, No. RM, penjamin, jenis kunjungan (Kontrol / Rujukan / Datang sendiri), status (Menunggu kedatangan, Sudah datang, dan lain-lain) dan referensi SEP untuk pasien BPJS. Pasien yang menunggu tampil lebih dulu.
5. Klik kartu: pasien yang belum datang membuka halaman **check-in** (hanya untuk petugas yang boleh check-in); pasien yang sudah datang membuka **kunjungan**-nya.
6. Saring dengan **Dokter** atau **Cari pasien** (nama atau No. RM, minimal 2 huruf).

Tanggal, dokter dan pencarian ikut tersimpan di alamat halaman (misalnya `/frontdesk/papan?date=2026-12-18`), sehingga tombol Kembali di browser membuka papan yang sama, dan alamat itu bisa disimpan sebagai bookmark. Halaman check-in yang dibuka dari kartu papan juga menampilkan tombol **Kembali ke papan** yang membawa ke tanggal dan saringan yang sama; tombol **Kembali ke loket** tetap tersedia.

Di ponsel, kolom dokter digeser ke samping satu per satu. Tombol mata di bagian atas menyamarkan nama pasien seperti layar lain.

### API papan rawat jalan

`GET /api/v1/frontdesk/outpatient-board` (izin `frontdesk.read`, hanya membaca) menyusun satu hari layanan per dokter:

| Parameter | Isi | Bawaan |
|---|---|---|
| `date` | `YYYY-MM-DD` | hari ini (WIB) |
| `payer` | `all`, `bpjs` atau `other` (umum, asuransi, perusahaan) | `all` |
| `doctor_staff_id` | ID staf dokter | semua dokter |
| `q` | potongan nama pasien atau No. RM, 2–80 karakter | – |

Isi jawaban:

- `summary`: jumlah booking, BPJS, BPJS dengan dan tanpa referensi SEP, non-BPJS, menunggu, sudah check-in, tidak hadir/batal. Ringkasan dihitung untuk seluruh hari (dan dokter terpilih), tidak ikut tersaring oleh `payer` dan `q`.
- `doctors`: setiap dokter yang punya jadwal terbit hari itu (termasuk yang belum ada pasiennya) atau punya booking, dengan nama poli, kuota, jam praktik, hitungan per dokter, dan kartu pasien (nama, No. RM, jenis kelamin, umur tahun/bulan/hari, penjamin, referensi SEP, jenis kunjungan, status). Kartu yang menunggu tampil lebih dulu.
- "Referensi SEP" hanya terisi untuk pasien BPJS yang verifikasinya dicatat manual dengan nomor referensi. `sep_externally_verified` selalu `false` karena belum ada koneksi VClaim.

Jenis kunjungan diturunkan dari rujukan booking: `self` = datang sendiri, `control` = rujukan internal (kontrol), `referral` = rujukan luar. Batas 500 booking per hari; bila lebih, pilih dokter.
