# Panduan akses perawat per ruangan

## Prinsip

Yang menentukan pasien mana yang boleh dibuka seorang perawat adalah **ruangan (unit)**, bukan nama perannya. Perawat dapat membuka dan menulis asuhan pasien di sebuah unit bila:

1. perannya memiliki izin Keperawatan (`care.read`, `care.write`);
2. ia punya **kewenangan (privilege) yang disetujui** pada unit itu (menu Staf & kewenangan);
3. ia sedang punya **shift Care yang aktif** pada unit itu (menu Keperawatan → Penugasan).

Perawat yang ditugaskan di Poli hanya melihat pasien Poli; yang bertugas di IGD hanya pasien IGD; yang bertugas di bangsal atau ICU/HCU hanya pasien unit itu. Seorang perawat boleh punya kewenangan di beberapa unit dan berpindah sesuai shift.

## Langkah 1 · Tandai jenis layanan setiap unit

Menu **Data master → Organisasi & lokasi → Unit / poli**, pilih unit, lalu isi **Jenis layanan**:

| Pilihan | Dipakai untuk |
|---|---|
| Rawat jalan | Poli / klinik rawat jalan |
| IGD | Instalasi Gawat Darurat |
| Rawat inap (termasuk ICU/HCU) | Bangsal, ICU, HCU, perina, ruang isolasi |
| Lainnya / penunjang | Laboratorium, radiologi, farmasi, kamar operasi, unit non-klinis |

Atribut JSON lain pada unit tidak hilang saat jenis layanan diubah. Nilai di luar daftar ditolak server.

Catatan: penanda ini tidak membatasi akses sendiri. Akses tetap ditentukan kewenangan dan shift pada unit.

## Langkah 2 · Catat shift dengan bantuan peringatan

Menu **Keperawatan & eMAR → Penugasan shift → Catat penugasan shift** (akun dengan izin "Atur penugasan perawat", misalnya Superadmin):

1. Pilih **petugas**. Di atas formulir muncul daftar unit tempat ia punya kewenangan aktif.
2. Pilih **unit**. Setiap unit menampilkan jenis layanannya; unit tempat petugas tidak punya kewenangan diberi tanda "tanpa kewenangan".
   - Bila unit itu dipilih, muncul peringatan merah bahwa shift akan ditolak, beserta unit yang sah.
   - Bila cocok, muncul keterangan "Shift ini membuka pasien … di …" dan tanggal akhir kewenangan.
3. Pilihan **kewenangan / tindakan** hanya berisi tindakan yang sudah disetujui untuk petugas itu di unit itu.
4. Isi jam shift, alasan dan bukti, lalu simpan. Server tetap memeriksa ulang semuanya; peringatan di layar hanya membantu.

"Kewenangan aktif" berarti: privilege disetujui dan masih berlaku, kredensial (STR/SIP) disetujui dan masih berlaku, dan penempatan staf pada unit itu aktif. Ketiganya diatur di menu **Staf & kewenangan**.

## Uji cepat (data sintetis)

1. Masuk sebagai `admin@aluraya.local`.
2. Buka Data master → Unit / poli. Kolom **Jenis layanan** menampilkan: DEMO Poli Umum = Rawat jalan, DEMO IGD = IGD, DEMO Bangsal Bedah = Rawat inap (termasuk ICU/HCU).
3. Klik **Ubah** pada salah satu unit, ganti jenis layanan, simpan. Versi unit naik satu dan atribut lain tetap ada.
4. Keperawatan & eMAR → Penugasan shift → Catat penugasan shift. Pilih "DEMO Ns. Dewi IGD":
   - unit Poli dan Bangsal bertanda "tanpa kewenangan";
   - memilih Poli memunculkan peringatan "tidak punya kewenangan … Shift ini akan ditolak" dan daftar tindakan kosong;
   - memilih IGD memunculkan "Shift ini membuka pasien IGD …" dan hanya tindakan DEMO_IGD_PERIKSA.
