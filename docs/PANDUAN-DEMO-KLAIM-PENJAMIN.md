# Demo klaim penjamin rawat jalan

Latihan ini memakai penjamin, pasien, dokumen dan tagihan sintetis pada Aluraya lokal. Nama BPJS pada data contoh adalah label simulasi: tidak ada verifikasi peserta atau SEP, pengiriman klaim, hasil grouper nasional, maupun respons nyata dari BPJS/E-Klaim.

## Data demo

- Pasien: **DEMO Pasien Klaim Anda**, RM `AR-0000000004`.
- Penjamin: **DEMO BPJS SIMULASI - BUKAN MITRA**.
- Kontrak: **DEMO Kontrak Klaim Simulasi 80 Persen**.
- Invoice: `INV-20261201-00000002`, terbit dengan total Rp50.000; bagian pasien Rp10.000 dan penjamin simulasi Rp40.000.
- Profil klaim: **DEMO Profil Klaim BPJS SIMULASI - MANUAL** (`DEMO_PROFIL_KLAIM_BPJS`). VClaim dan E-Klaim pada profil ini tidak aktif.
- Dokumen klinis final: SOAP simulasi dengan diagnosis `DEMO_DX`.
- Petugas billing/casemix: `admin.test@aluraya.local`; reviewer berbeda: `reviewer.test@aluraya.local`.

Kredensial dan kunci autentikator berada pada `work/manual-test-credentials.txt`. Pada saat paket disiapkan, invoice di atas belum mempunyai kasus klaim sehingga Anda dapat mulai dari pembentukan kasus.

## 1. Membuka kasus dari invoice

1. Masuk sebagai admin. Buka **Klaim → Buat kasus**, cari RM `AR-0000000004` dan pilih pasien.
2. Pada daftar invoice terbit, pilih **Periksa invoice ini** untuk `INV-20261201-00000002`. Cocokkan pasien, status terbit dan bagian penjamin Rp40.000.
3. Pilih **Siapkan klaim**, pilih profil `DEMO_PROFIL_KLAIM_BPJS`, lalu buat kasus. Jika kasus sudah ada dari percobaan sebelumnya, gunakan **Buka kasus** yang tersedia.

## 2. Coding dan bukti lokal

1. Pada kasus klaim, periksa dokumen RME final, nilai penjamin dan kekurangan. Di **Coding**, pilih **Tambahkan coding**, jenis diagnosis, kode `DEMO_DX`, posisi utama dan referensi dokumen SOAP final yang ditampilkan.
2. Di **Bukti & grouper**, pilih **Tambahkan bukti** untuk `clinical_summary` dan pilih dokumen final yang disediakan. Tambahkan bukti `service_detail` dengan invoice sumber. Identitas dan hash sumber diambil dari owner yang tampil pada form; isi catatan bukti sebagai simulasi.
3. Muat ulang dan periksa kelengkapan. Profil contoh mewajibkan ringkasan klinis dan rincian invoice. Hasil grouping manual bersifat terpisah dan tidak berarti grouper nasional telah berjalan.

## 3. Paket dan review

1. Setelah kekurangan yang diwajibkan profil terselesaikan, buka **Paket & respons**, pilih **Buat versi paket**, periksa nilai dan sumber lalu simpan. Pilih **Ajukan paket**.
2. Keluar dan masuk sebagai reviewer. Buka kasus yang sama, periksa isi paket dan bukti, lalu lakukan persetujuan reviewer. Pembuat paket tidak dapat menyetujui sendiri.
3. Ekspor paket internal bila diperlukan untuk latihan. Ekspor ini bukan bukti pengiriman ke mitra. Jangan mencatat handoff atau respons sebagai kejadian nyata bila tidak benar-benar terjadi; bila ingin menguji status lanjutan pada data demo, gunakan referensi dan keterangan yang secara eksplisit menyebut **SIMULASI**.

## 4. Pembayaran dan rekonsiliasi

Di invoice, pembayaran bagian pasien dan penjamin dicatat secara terpisah dengan bukti dan shift yang sesuai. Untuk latihan, seluruh penerimaan adalah uang simulasi. Respons accepted belum berarti uang diterima; rekonsiliasi klaim memerlukan receipt penjamin yang sesuai. Status klaim `paid` hanya menyatakan nilai accepted telah direkonsiliasi, dan invoice masih dapat mempunyai sisa pasien atau penjamin.

Untuk keperluan operasional nyata, pencatatan handoff, respons dan penerimaan harus didasarkan pada bukti nyata serta SOP rumah sakit. Modul ini belum memverifikasi kepesertaan, SEP, grouping atau penerimaan API BPJS/E-Klaim; Finance masih menyimpan intent `native_pending`, belum posting buku besar.
