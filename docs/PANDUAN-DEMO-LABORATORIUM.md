# Demo laboratorium rawat jalan

Panduan ini memakai paket satuan. Untuk menguji satu invoice Rp350.000, ikuti [demo empat layanan](PANDUAN-DEMO-EMPAT-LAYANAN.md) dengan akun petugas dan kode S2 yang tercantum di sana.

Panduan ini melanjutkan [demo rawat jalan](PANDUAN-DEMO-RAWAT-JALAN.md). Gunakan hanya data sintetis: hasil, bukti, spesimen dan pembayaran di sini merupakan simulasi, bukan pelayanan atau transaksi nyata.

## Pelaku dan data

- Dokter pengorder: `dokter.test@aluraya.local`.
- Petugas laboratorium dan kasir simulasi: `admin.test@aluraya.local`.
- Validator yang berbeda dari penulis: `reviewer.test@aluraya.local`, tertaut pada staf **DEMO Dokter Validator Laboratorium**.
- Pemeriksaan: **DEMO Pemeriksaan Laboratorium Simulasi** (`DEMO_LAB_TEST`).
- Profil: **DEMO Profil Laboratorium Simulasi** (`DEMO_LAB_PROFILE`), spesimen `SIMULASI_SPESIMEN`.
- Tarif: **DEMO Tarif Laboratorium Simulasi** (`DEMO_LAB_TARIFF`), Rp50.000.
- Metadata hasil simulasi: metode `SIMULASI_MANUAL`, satuan `UNIT_SIMULASI`, rentang `SIMULASI_BUKAN_RENTANG_KLINIS`.

Gunakan akun privat sesuai [panduan akun demo](PANDUAN-DEMO-RAWAT-JALAN.md#akun-pengujian). Dalam mode demo lokal, masuk dengan kata sandi untuk latihan ini. Jika verifikasi dua langkah diwajibkan, gunakan autentikator akun terkait. Jangan membagikan kunci atau kode pemulihan.

## 1. Order oleh dokter

1. Daftarkan dan check-in pasien demo pada sesi poli yang masih berlaku, lalu buka kunjungan sebagai dokter penanggung jawab. Bila pasien demo sudah selesai pada percobaan sebelumnya, gunakan pasien sintetis baru.
2. Pada workspace RME, pilih **Pesan laboratorium** atau buka **Order dan e-resep** → **Buat order**. Pilih jenis laboratorium dan pemeriksaan `DEMO_LAB_TEST`, jumlah 1, prioritas rutin, serta instruksi simulasi.
3. Simpan draft, buka rincian, pilih **Tinjau pengajuan order**, lalu konfirmasikan pengajuan. Order yang masih draft belum ada di worklist laboratorium.

## 2. Penerimaan, spesimen dan hasil

1. Masuk sebagai admin, buka **Laboratorium → Order menunggu**, cari pasien dan pilih **Terima order**. Pada panel **Verifikasi dan terima order**, pilih profil `DEMO_LAB_PROFILE`, cocokkan identitas dan pilih **Konfirmasi penerimaan**.
2. Di kasus yang terbuka, pilih **Spesimen → Catat pengambilan spesimen**. Isi jenis `SIMULASI_SPESIMEN`, waktu dan bukti simulasi, lalu simpan. Pilih **Pindai dan terima** dan masukkan barcode spesimen yang ditampilkan pada kasus sintetis yang sama.
3. Kembali ke konteks kasus, pilih **Buka label accession**, lalu mulai pemeriksaan menggunakan kode pada label tersebut. Catat pelaksanaan selesai dan isi bukti simulasi. Barcode spesimen dan accession adalah pengenal berbeda; cocokkan masing-masing dengan kolomnya.
4. Pada **Hasil & rilis**, pilih **Buat draft hasil manual**. Masukkan metode, nilai, satuan, sumber, waktu dan laporan simulasi; simpan draft. Jangan memakai contoh ini untuk menilai hasil klinis.
5. Keluar dan masuk sebagai reviewer. Buka kasus yang sama, lakukan **Validasi teknis**, lalu **Tinjau dan rilis klinis**. Pilih staf validator demo dan tarif `DEMO_LAB_TARIFF`; isi bukti simulasi, periksa identitas, dan konfirmasikan rilis.

## 3. Dokter dan billing

1. Masuk sebagai dokter, buka kunjungan yang sama dan tab **Hasil penunjang**. Pastikan hasil yang dirilis tampil. Bila hasil datang setelah selesai klinis, periksa tindak lanjut yang telah dicatat pada penyelesaian kunjungan.
2. Masuk sebagai admin, buka **Billing & kasir → Sumber & paket** dan cari pasien. Pilih charge laboratorium pada encounter yang sama untuk menyusun dan menerbitkan invoice, kemudian terima pembayaran tunai simulasi sesuai panduan rawat jalan. Bila tindakan konsultasi sudah dimasukkan ke invoice terpisah, periksa kedua invoice agar biaya tidak dihitung dua kali.
3. Hasil yang dikoreksi dicatat sebagai amendemen. Versi semula tetap terlihat dan amendemen tidak menambah charge pemeriksaan kedua.

Untuk petugas yang memiliki izin `diagnostics.read`, task laboratorium atau radiologi yang telah diterima menyediakan tautan ke kasus terkait. Dokter tanpa izin penunjang tetap melihat hasil yang dirilis melalui RME. Akses kasus dan hasil tetap diperiksa oleh server.

## Batas simulasi

Alur ini memakai hasil manual, bukan data dari alat atau LIS eksternal. Barcode di layar dapat digunakan untuk latihan sintetis, tetapi pengujian printer dan scanner fisik tetap memerlukan perangkat dan SOP rumah sakit. Tidak ada pengiriman SATUSEHAT atau BPJS yang dinyatakan berhasil oleh latihan ini.
