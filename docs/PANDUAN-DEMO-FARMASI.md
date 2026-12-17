# Demo resep dan farmasi rawat jalan

Panduan ini memakai paket satuan. Untuk menguji satu invoice Rp350.000, ikuti [demo empat layanan](PANDUAN-DEMO-EMPAT-LAYANAN.md) dengan akun petugas dan kode S2 yang tercantum di sana.

Panduan ini melanjutkan [demo rawat jalan](PANDUAN-DEMO-RAWAT-JALAN.md). Semua pasien, obat, resep, telaah, stok dan penyerahan di sini bersifat simulasi. Obat contoh bukan obat nyata dan contoh isian bukan petunjuk pengobatan.

## Akun dan data demo

- Dokter pengorder: `dokter.test@aluraya.local`.
- Apoteker penyiap: `admin.test@aluraya.local`, staf **DEMO Apoteker Penyiap**.
- Apoteker verifikator: `apoteker.verifikasi.test@aluraya.local`, staf **DEMO Apoteker Verifikator**.
- Obat: **DEMO Obat Simulasi Bukan Obat Nyata** (`DEMO_FAKE_DRUG`), satuan `UNIT`, sediaan dan kekuatan `SIMULASI`, faktor 1.
- Kebijakan: `DEMO_PHARM_POLICY`; batch `DEMO_PHARM_BATCH`; lokasi **DEMO Rak Farmasi Simulasi**. Stok awal demo 100 unit; latihan yang telah diverifikasi menggunakan 1 unit.
- Tarif: `DEMO_PHARM_PRICE`, Rp15.000 per unit.

Gunakan akun privat sesuai [panduan akun demo](PANDUAN-DEMO-RAWAT-JALAN.md#akun-pengujian). Dalam mode demo lokal, masuk dengan kata sandi untuk latihan ini. Jika verifikasi dua langkah diwajibkan, gunakan autentikator akun terkait. Jangan membagikan kunci atau kode pemulihan.

## 1. Dokter mencatat resep simulasi

1. Daftarkan dan check-in pasien demo pada sesi poli yang masih berlaku, lalu masuk sebagai dokter dan buka kunjungan tersebut di RME. Jika pasien demo sudah menyelesaikan kunjungan sebelumnya, buat pasien sintetis baru untuk latihan.
2. Buka **Alergi & masalah** dan simpan tinjauan alergi dengan sumber dan bukti simulasi. Bila sumber belum dapat dipastikan, catat sesuai keadaan simulasi; jangan mengubah status tidak diketahui menjadi tidak ada alergi tanpa peninjauan.
3. Pilih **Buat e-resep** atau **Order & e-resep → Buat order**. Pilih `DEMO_FAKE_DRUG`; untuk latihan sintetis isi jumlah dan dosis `1 UNIT`, serta rute, frekuensi dan durasi `SIMULASI`. Isi pertimbangan dan instruksi simulasi sesuai form.
4. Simpan draft, buka rincian, pilih **Tinjau pengajuan order** dan konfirmasikan. Resep yang masih draft belum masuk worklist farmasi.

## 2. Apoteker menelaah dan menyiapkan

1. Masuk sebagai admin, buka **Farmasi → Resep menunggu telaah**, temukan pasien dan pilih **Terima resep untuk telaah**. Cocokkan identitas, pilih `DEMO_PHARM_POLICY`, dan pilih **Konfirmasi penerimaan resep**.
2. Buka telaah farmasi. Tinjau data alergi RME dan sumber telaah simulasi, isi kesimpulan alergi/interaksi serta keputusan sesuai data latihan, referensi dan bukti simulasi, lalu **Simpan telaah farmasi**. Jika ada risiko atau ketidakpastian yang memerlukan klarifikasi, ajukan kepada dokter dan tunggu keputusan.
3. Pada **Persiapan dan sisa otorisasi**, pilih **Siapkan penyerahan obat**. Pilih persiapan normal, jumlah `1`, batch `DEMO_PHARM_BATCH` pada lokasi demo, dan alokasi `1 UNIT`. Isi instruksi, alasan dan bukti simulasi, lalu **Simpan persiapan dan reservasi**. Stok baru dicadangkan dan belum berkurang sebagai penyerahan.

## 3. Verifikasi dan penyerahan

1. Keluar dan masuk sebagai `apoteker.verifikasi.test@aluraya.local`. Buka **Farmasi → Kasus pelayanan farmasi** dan pilih kasus pasien yang sama.
2. Pada persiapan yang dibuat apoteker pertama, pilih **Verifikasi independen**, periksa isi dan isi bukti simulasi, lalu **Simpan verifikasi independen**.
3. Dengan akun verifikator yang sama, pilih **Catat serah obat aktual**. Pilih tarif `DEMO_PHARM_PRICE`, isi penerima, waktu dan bukti simulasi, lalu **Konfirmasi serah obat dan commit**. Untuk latihan, seluruh pernyataan ini adalah simulasi; tidak ada obat fisik yang diserahkan.
4. Pastikan persiapan tercatat diserahkan, task resep selesai untuk jumlah penuh, dan stok batch turun satu unit. Tautan **Lihat sumber charge** atau **Buka Billing & kasir** tersedia bagi pengguna yang memiliki izin terkait.

## 4. Billing

Masuk sebagai admin, buka **Billing & kasir → Sumber & paket**, cari pasien dan cocokkan kunjungan serta charge farmasi yang baru terbentuk. Susun dan terbitkan invoice, lalu catat pembayaran tunai simulasi sesuai [panduan rawat jalan](PANDUAN-DEMO-RAWAT-JALAN.md). Jika biaya konsultasi atau laboratorium sudah ditagihkan pada invoice lain, periksa sumber tiap invoice agar tidak menghitung biaya dua kali.

## Batas demo

Telaah dalam latihan bukan pemeriksaan interaksi obat otomatis. Penyerahan tidak membuktikan pasien mengonsumsi obat dan tidak mengisi eMAR; pemberian di unit mempunyai pencatatan terpisah. Integrasi farmasi eksternal, BPJS dan SATUSEHAT tidak aktif hanya karena demo lokal berhasil.
