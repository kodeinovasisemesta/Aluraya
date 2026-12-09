# Panduan role peninjau Billing

Role **Peninjau Billing (baca saja)** atau `billing_viewer` ditujukan untuk meninjau antrean retur, invoice, dan valuasi tanpa kewenangan membuat, mengubah, menyetujui atau mengeksekusi transaksi Billing. Role ini tidak memperoleh akses kasus farmasi, RME, MPI secara umum, pengaturan Finance atau administrasi pengguna. Informasi identitas dan finansial yang disajikan oleh endpoint Billing tetap dapat dilihat sesuai lingkup fasilitas akun.

## Menyiapkan akun

1. Administrator membuat akun staf melalui **Pengguna & akses** dan memilih **Peninjau Billing (baca saja)**, fasilitas dan unit sesuai penugasan. Akun tidak dibuat secara otomatis.
2. Staf masuk menggunakan kredensial yang diberikan administrator dan membuka **Keamanan akun** untuk mengaktifkan autentikasi dua langkah. Masukkan kunci yang ditampilkan ke aplikasi autentikator, verifikasi kode, lalu simpan kode pemulihan di tempat aman.
3. Dengan kebijakan MFA bawaan aktif, akses Billing dibatasi sampai autentikasi dua langkah selesai; login berikutnya meminta kode autentikator atau kode pemulihan. Pada development, pengaturan yang menonaktifkan kewajiban MFA administrator juga menonaktifkan kewajiban ini untuk role tersebut; production tidak mengizinkan pengaturan tersebut.
4. Perubahan role, unit atau status akun oleh administrator mencabut sesi akun yang bersangkutan sehingga staf perlu masuk kembali.

## Meninjau retur

1. Buka **Billing & kasir → Retur farmasi**, lalu cocokkan nomor RM dan waktu retur. Pilih invoice terkait bila tersedia. Retur tanpa invoice tetap tampak untuk tindak lanjut oleh petugas berwenang.
2. Pada invoice, cocokkan identitas dan pilih pemeriksaan valuasi retur yang tersedia. Nilai dan aturan paket merupakan informasi saat diperiksa, bukan persetujuan kredit.
3. Jika status **Kredit menunggu review**, buka daftar review koreksi. Role pembaca tidak dapat mengajukan atau menyetujui koreksi, menerima pembayaran, maupun melakukan refund; petugas berwenang harus menjalankan langkah tersebut sesuai SOP dan pemisahan reviewer.

Daftar bersifat berhalaman dan dapat bergeser ketika retur diputuskan; muat ulang saat melanjutkan pekerjaan. Kebijakan pembagian tugas yang berlaku, akses produksi, dan pemisahan kewenangan transaksi tetap memerlukan penetapan rumah sakit.
