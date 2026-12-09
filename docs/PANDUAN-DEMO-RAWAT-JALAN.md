# Panduan demo rawat jalan Aluraya

Paket ini khusus untuk pengujian lokal dengan data sintetis. Semua nama, tindakan, diagnosis, persetujuan, tarif, dan pembayaran di bawah adalah simulasi; tidak menggambarkan pelayanan atau transaksi pasien nyata.

## Data dan akses

- Aplikasi: http://localhost:3100.
- Pasien untuk Anda: **DEMO Pasien Uji Anda**, nomor RM **AR-0000000001**. Pasien ini disiapkan untuk mulai dari pendaftaran.
- Sesi: **DEMO Poli Rawat Jalan**, unit **Poli Uji Aluraya**, dokter **DEMO Dokter Rawat Jalan**, 1 Desember 2026 pukul 10.36–23.50 WIB, kuota 50.
- Tindakan: **DEMO Konsultasi Rawat Jalan** (`DEMO_CONSULT`); tarif **DEMO Tarif Konsultasi** (`DEMO_CONSULT_PRICE`), Rp75.000.
- Referensi diagnosis: **DEMO Diagnosis Simulasi** (`DEMO_DX`); template consent: **DEMO Persetujuan Tindakan Simulasi**.
- Loket dan kasir demo: `admin.test@aluraya.local`; perawat: `perawat.test@aluraya.local`; dokter: `dokter.test@aluraya.local`. Kata sandi dan kunci autentikator disimpan dalam `work/manual-test-credentials.txt`; jangan membagikan isi file tersebut.

Akun dokter dan perawat memakai autentikator. Di Google Authenticator, pilih tambah kode dengan kunci penyiapan, masukkan nilai `dokter_mfa_secret` atau `perawat_mfa_secret` yang sesuai dari file kredensial privat, dan pilih kode berdasarkan waktu. Gunakan kode enam digit saat masuk. Akun admin memakai autentikator yang sudah Anda siapkan. Untuk berganti peran, keluar dan masuk menggunakan akun yang sesuai.

## 1. Pendaftaran dan antrean

1. Masuk sebagai admin, buka **Loket hari ini**, lalu pilih **Daftarkan pasien**.
2. Cari RM `AR-0000000001`, pilih pasien demo dan cocokkan identitas yang ditampilkan.
3. Pilih sesi **DEMO Poli Rawat Jalan** dan penjamin **pasien umum**; rujukan dapat dipilih datang sendiri. Tinjau ringkasan, centang konfirmasi dan simpan booking.
4. Pada halaman check-in, cocokkan identitas, centang konfirmasi dan pilih **Konfirmasi check-in**. Simpan atau catat nomor antrean yang ditampilkan dan buka kunjungan untuk melihat tahap pelayanan. Proses antrean loket dan poli hingga tahap dokter dimulai.

## 2. Asesmen perawat

1. Masuk sebagai perawat, buka **Asuhan & eMAR** (`/care`), pilih unit **Poli Uji Aluraya**, dan buka kunjungan pasien demo yang sudah check-in.
2. Pilih **Buat asesmen awal**, isi keluhan, tanda vital dan riwayat alergi dengan data simulasi, termasuk sumber, waktu, alasan dan bukti yang diminta. Pilih **Simpan draft asesmen**.
3. Pilih **Telaah dan finalisasi catatan**, periksa kembali, lalu **Konfirmasi finalisasi asuhan**. Asesmen yang final tersedia untuk ditinjau dokter pada kunjungan yang sama.

## 3. Pemeriksaan dan tindakan simulasi

1. Masuk sebagai dokter. Buka menu **RME** / worklist klinis dan pilih pasien demo, lalu **Buka workspace RME**.
2. Isi catatan SOAP menggunakan teks simulasi. Bila mengisi diagnosis terstruktur, pilih **DEMO Diagnosis Simulasi**. Simpan dan finalkan dokumen sesuai tombol yang tersedia.
3. Pada **Consent klinis**, catat keputusan consent simulasi **Menyetujui** untuk tindakan `DEMO_CONSULT` dengan template **DEMO Persetujuan Tindakan Simulasi**. Isi identitas penandatangan dan referensi bukti sebagai data simulasi.
4. Pada **Order dan e-resep**, buat order tindakan **DEMO Konsultasi Rawat Jalan**, jumlah 1, dan pilih consent simulasi yang baru dicatat. Simpan draft, buka detailnya, lalu ajukan order.
5. Pada detail order yang sudah diajukan, pilih **Catat tindakan terlaksana**. Isi waktu dan bukti pelaksanaan simulasi, centang konfirmasi, lalu simpan tanpa memilih tarif. Biaya akan dilengkapi oleh petugas billing pada langkah berikutnya.
6. Tinjau penyelesaian klinis pada workspace kunjungan, pilih dokumen SOAP final, dan selesaikan jika pemeriksaan telah lengkap. Penutupan klinis dan pembayaran adalah status yang terpisah. Petugas admin dapat menyelesaikan tahap antrean dokter dari ringkasan kunjungan setelah pelayanan selesai.

## 4. Invoice dan pembayaran tunai simulasi

1. Masuk kembali sebagai admin, buka **Billing & kasir** → **Tindakan tertunda**. Cari pasien dengan RM `AR-0000000001`, pilih **Lengkapi biaya**, tarif **DEMO Tarif Konsultasi** (`DEMO_CONSULT_PRICE`), centang konfirmasi dan pilih **Catat biaya**.
2. Buka **Sumber & paket**, cari dan pilih pasien yang sama, lalu pilih charge tindakan untuk kunjungan yang sesuai. Buat draft invoice, lengkapi jatuh tempo dan bukti simulasi, lalu buka detail invoice dan pilih **Terbitkan invoice dari sumber aktif**.
3. Di **Shift kas**, gunakan shift terbuka milik akun admin yang sudah disiapkan saat pengujian. Jika shift tersebut sudah ditutup, buka shift baru dengan kas awal simulasi dan keterangan yang diminta.
4. Kembali ke detail invoice, buka **Pembayaran & deposit** → **Catat pembayaran invoice**. Pilih bagian pasien, metode tunai, shift terbuka dan nominal **75000** rupiah; isi referensi/bukti simulasi, lalu pilih **Catat uang diterima dan receipt**.
5. Periksa receipt/kuitansi dan pastikan sisa pasien **Rp0**. Invoice terbit belum berarti lunas sampai penerimaan berhasil dicatat.

Jika charge tidak muncul, periksa kembali bahwa order telah diajukan, tindakan dicatat terlaksana, dan tarif dipilih. Bila tindakan dicatat tanpa tarif, gunakan **Tindakan tertunda** di billing untuk menindaklanjuti biaya. Bila pembayaran ditolak, pastikan invoice sudah terbit dan shift milik akun yang sedang dipakai terbuka; baca pesan kesalahan dan periksa status tersimpan sebelum mengulang.

## Mengulang pada hari lain

Jadwal di atas hanya tersedia pada tanggal dan sebelum akhir sesi yang tercantum. Untuk hari lain, masuk sebagai admin dan buka **Jadwal & cuti** → buat jadwal baru dengan kode unik, misalnya `DEMO_YYYYMMDD`; pilih unit, dokter, dan tindakan demo yang sama. Isi waktu mulai yang masih akan datang, waktu akhir pada hari pelayanan, dan kuota; simpan, buka **Detail/dampak**, lalu publikasikan. Buat pula shift perawat baru melalui **Asuhan → Penugasan shift**. Pertahankan jadwal dan transaksi lama sebagai riwayat. Buat pasien sintetis lain bila ingin mengulangi pendaftaran dari awal pada sesi yang sama.

Untuk shift perawat: sebagai admin, buka **Asuhan & eMAR** → **Penugasan shift dan kewenangan** → **Catat penugasan shift**. Pilih **DEMO Perawat Rawat Jalan**, **Poli Uji Aluraya**, dan `DEMO_CONSULT`; isi rentang shift WIB yang sedang berlaku beserta alasan dan bukti simulasi, lalu **Simpan penugasan shift**.

## Batas demo

Pembayaran di sini dicatat sebagai tunai simulasi; tidak ada uang, transfer, QRIS, atau provider pembayaran yang dijalankan. VClaim, Antrean JKN dan SATUSEHAT tidak dianggap terhubung hanya karena tampil di layar. Pencatatan Finance masih berstatus `native_pending`, belum merupakan posting buku besar. Demo ini bukan penerimaan operasional atau persetujuan klinis rumah sakit.

Untuk latihan order, pemeriksaan manual dan rilis hasil laboratorium pada kunjungan yang sama, lanjutkan ke [panduan demo laboratorium](PANDUAN-DEMO-LABORATORIUM.md).

Untuk latihan e-resep, telaah dan penyerahan farmasi, lanjutkan ke [panduan demo farmasi](PANDUAN-DEMO-FARMASI.md).

Untuk latihan order, laporan manual dan rilis radiologi, lanjutkan ke [panduan demo radiologi](PANDUAN-DEMO-RADIOLOGI.md).

Untuk latihan invoice penjamin dan paket klaim lokal, lanjutkan ke [panduan demo klaim penjamin](PANDUAN-DEMO-KLAIM-PENJAMIN.md).
