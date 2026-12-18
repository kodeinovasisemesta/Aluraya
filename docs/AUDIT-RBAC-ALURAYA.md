# Audit hak akses staf Aluraya

18 Desember 2026 · Pengembangan lokal · Acuan awal `staging` di `9a5c3ad`

## Keputusan yang disarankan

**Prioritaskan batas data dan pemisahan tugas sebelum memperluas akses.** Petugas loket sudah mendapat izin membaca identitas. Tampilan MPI masih mensyaratkan nama peran admin sehingga pencarian gagal meskipun API mengizinkannya. Pemeriksaan tersebut sudah diperbaiki di web. Tidak ada perubahan pada izin akun, basis data operasional, aturan persetujuan, atau konfigurasi autentikasi.

Gunakan izin efektif dari sesi untuk menentukan menu, halaman, tombol, dan permintaan data pendukung. API tetap memeriksa izin pada setiap permintaan, termasuk saat pengguna membuka tautan langsung. Untuk tindakan yang bergantung pada objek, API perlu memeriksa fasilitas, unit, penugasan, profesi, kepemilikan dan status dokumen sesuai kebutuhan. Tampilkan tindakan berdasarkan keputusan tersebut dan periksa ulang saat menyimpan.

Acuan internal mencakup [matriks pelaksana dan pemberi persetujuan, SOP-01, SOP-17, SEC-01](../BRS-ALURAYA.md) dan [SOP perjalanan pasien](SOP-ALUR-PELAYANAN-ALURAYA.md). Hasil ini berlaku untuk kode dan konfigurasi demo yang diuji. Penanggung jawab setiap unit tetap perlu mengesahkan matriks kewenangan operasional.

## Hasil verifikasi

| Lingkungan | Bukti | Batas pemeriksaan |
| --- | --- | --- |
| Demo lokal | 22 akun berhasil masuk melalui API. Browser memeriksa 594 keputusan menu dan membuka 227 halaman, termasuk kunjungan berulang. Loket dapat mencari dan memilih pasien simulasi. | Tidak membuat pendaftaran, insiden, pembayaran, atau persetujuan baru di demo lokal. Sesi uji ditutup setelah pemeriksaan. |
| Fasilitas sementara | 22 profil, 594 keputusan menu, 208 kunjungan halaman. Pendaftaran pasien umum diuji sampai langkah Periksa. Loket berhasil mengirim insiden tanpa bisa membaca daftar kasus. | Pemeriksa farmasi di sini memakai peran apoteker. Di demo lokal ia masih admin. Jumlah halaman juga dipengaruhi kunjungan ulang saat mengirim insiden. |
| API sementara | 50 penolakan sesuai harapan dengan HTTP 403. Terdiri dari 22 pemeriksaan payroll, 27 percobaan tindakan di luar tugas, dan 1 permintaan daftar kasus oleh loket. | Pemeriksaan ini membuktikan penolakan pada rute terpilih. Pemisahan dua petugas dengan izin sama memerlukan pengujian transaksi tersendiri. |
| Rawat jalan empat layanan | Booking, antrean, asuhan, tindakan, laboratorium, radiologi dan farmasi hingga pembayaran Rp350.000, satu kuitansi dan lima jurnal seimbang. Uji layar 390 piksel dan penelusuran buku besar lulus. | Peran pelaksana diuji dengan data sintetis pada skenario yang telah ditentukan. |
| Uji pendukung | 180 tes web lulus. Uji terpilih untuk identitas, penggabungan dan pemulihan MPI, berkas privat serta cakupan perjalanan pasien lulus. Uji terpisah SDM dan payroll, serta pengadaan sampai buku besar lulus dengan data sintetis. | Profil khusus SDM, pengadaan dan teknisi memerlukan skenario tersendiri di luar 22 akun. |

Setiap akun dibandingkan terhadap 27 tujuan menu bersyarat dan dua tautan umum, Ringkasan serta Keamanan akun. Angka 594 berasal dari 22 × 27. Tes membandingkan daftar tautan dengan izin efektif sesi dan membuka setiap tujuan yang terlihat. Kesalahan halaman dan respons HTTP gagal saat pemuatan membuat uji gagal. Tes juga memeriksa satu izin tugas utama per akun, tombol terpilih, serta akses langsung yang semestinya ditolak.

**Cakupan belum lengkap untuk semua kombinasi tindakan.** Menu yang cocok dengan sesi belum membuktikan bahwa seluruh izin di sesi sudah sesuai SOP. Pengujian ini belum mencakup setiap tombol pada setiap status dokumen, seluruh peran kustom, seluruh aturan antarunit, semua lampiran, unduhan, ekspor, portal pasien atau integrasi mitra. Tidak ada pengujian di produksi.

## Matriks 22 akun demo

Kolom tugas mencatat izin yang diperiksa pada sesi dan tujuan yang dibuka. Kolom terakhir berisi batas yang perlu dipertahankan atau dikonfirmasi dengan pemilik proses. Nama pendek akun tidak memuat kata sandi.

| Akun | Tugas dan izin utama | Batas atau keputusan SOP |
| --- | --- | --- |
| admin | Pengguna dan peran · `identity.users.write` | Pengaturan demo hanya untuk akun admin demo lokal. Hindari perubahan kewenangan sendiri. |
| reviewer | Tinjau SOP · `governance.review` | Masih admin. Buat pemeriksa khusus sesuai dokumen yang ditangani. |
| dokter | RME dan order · `emr.order` | Masih `clinician`. Verifikasi DPJP, pasien, unit dan privilege aktif. |
| perawat | Asuhan dan eMAR · `care.write` | Masih `clinician`. Uji peran khusus perawat tanpa order mandiri dokter. |
| viewer | Ringkasan · `scope.read` | Akses langsung ke MPI ditolak. |
| apoteker.verifikasi | Verifikasi farmasi · `pharmacy.dispensing.review` | Masih admin di lokal. Uji pemeriksa berbeda dari petugas penyiapan. |
| loket | Pendaftaran · `frontdesk.write` | Pencarian perlu `mpi.read`, pembuatan perlu `mpi.write`. Persetujuan koreksi dan penggabungan ditolak. |
| admisi | IGD dan rawat inap · `episodes.write` | Izin individual lebih sempit dari loket meskipun sama-sama `pendaftaran`. Form rawat jalan ditolak. |
| lab | Laboratorium · `lab.write` | Pisahkan kasus lab dari radiologi serta hak validasi dari input hasil. |
| radiologi | Radiologi · `radiology.write` | Periksa modalitas pada kasus, hasil dan komunikasi. |
| apoteker | Pelayanan resep · `pharmacy.dispensing.write` | Periksa pembuat dan pemeriksa saat verifikasi. |
| casemix | Klaim · `claims.write` | Pisahkan verifikasi klaim dari penyusunan dan penerimaan dana. |
| invoice | Penerbitan tagihan · `billing.invoice.write` | Tidak menerima pembayaran atau menyetujui tutup sif. |
| kasir | Pembayaran · `billing.cashier.write` | Tidak menerbitkan tagihan atau menyetujui tutup sif. |
| supervisor.kasir | Tinjau sif · `billing.shift.review` | Tidak menerbitkan tagihan atau menerima pembayaran. |
| finance.maker | Buat jurnal · `finance.write` | Tidak menyetujui atau membukukan jurnal. |
| finance.reviewer | Tinjau jurnal · `finance.review` | Tidak membuat atau membukukan jurnal. |
| finance.poster | Pembukuan · `finance.post` | Tidak membuat atau menyetujui jurnal. |
| finance.viewer | Baca akuntansi · `finance.read` | Tidak membuat, menyetujui atau membukukan jurnal. |
| manajemen | Baca berkas · `files.read` | Tanpa unggah. Tinjau kembali kebutuhan data pasien rinci, audit dan pengecualian pelaporan insiden. |
| rekammedis | Tinjauan identitas · `mpi.merge` | Pertahankan pemeriksa berbeda untuk penggabungan dan pemulihan identitas. |
| gudang | Persediaan · `supply.write` | Periksa izin pengadaan, persetujuan dan pembukuan secara terpisah. |

## Perbaikan web yang diterapkan

| Area | Perubahan |
| --- | --- |
| MPI dan pendaftaran | Pencarian mengikuti izin baca MPI dan status verifikasi sesi. Pembuatan, koreksi, tinjauan dan pemulihan tetap terpisah. Booking, check-in dan penjadwalan ulang yang memerlukan identitas memeriksa izin MPI. |
| Jadwal, admisi dan tarif | Halaman hanya memuat referensi yang diizinkan. Admisi memakai unit episode dan referensi bed. Form jadwal memerlukan referensi dokter, unit dan tindakan. |
| Keperawatan, RME dan penunjang | Akses langsung, tindakan eMAR, penghentian resep dan tautan kasus mengikuti izin terkait, konteks penugasan dan jenis pemeriksaan. |
| Billing dan persediaan | Pisahkan sumber tagihan, pencarian nomor RM untuk petugas invoice atau kasir, dan penerimaan barang dari akses baca. |
| Mutu | Pelapor dengan `quality.report` bisa mengirim tanpa melihat daftar kasus. Akses daftar dan pengelolaan diperiksa terpisah. |
| Staf dan administrasi | Pemeriksaan kewenangan sendiri tidak perlu membaca direktori pengguna. Unggah, tindakan antrean integrasi, permintaan dan tinjauan akses darurat serta pengelolaan pengguna mengikuti izin masing-masing. |

## Urutan tindak lanjut

1. **Sebelum memakai data pasien, pastikan batas kepemilikan dan unit.** [Resolusi peran](../backend/internal/modules/identity/roles.go) menyimpan kode peran aktual dan peran dasar secara terpisah. Sejumlah [peran operasional](../migrations/000085_identity_roles.up.sql) memakai dasar admin. [Cakupan unit](../backend/internal/modules/identity/service.go), [berkas privat](../backend/internal/platform/files/files.go) dan [daftar mutu](../backend/internal/modules/governance/http.go) memiliki percabangan menurut peran dasar. Konfirmasikan siapa yang boleh melihat data sendiri, satu unit atau seluruh fasilitas. Buat uji dua pengguna berbeda dan dua fasilitas dengan data sintetis untuk daftar, detail, pencarian, unduhan dan ekspor. Temuan ini berasal dari pembacaan kode. Pengujian yang lulus belum membuktikan cakupan lintas unit untuk setiap peran operasional yang memakai dasar admin.
2. **Batasi peran demo sesuai tugas.** Uji peran khusus dokter, perawat, pemeriksa dokumen dan pemeriksa farmasi di fasilitas sementara. Pisahkan akun penyiapan data dari pelaksana. Pastikan pelaksana tidak bisa menyetujui tindakan sendiri sekalipun memiliki dua izin. Jangan mengubah akun yang sedang digunakan sebelum skenario dan tanggung jawab peran disepakati.
3. **Sediakan pilihan terbatas untuk loket.** Loket punya `frontdesk.schedule.write` tanpa `people.read`, serta `revenue.quote` tanpa `revenue.read`. Pembuatan jadwal dan pilihan penjamin asuransi atau BPJS memerlukan referensi yang belum tersedia bagi akun ini. Jika termasuk tugas loket, sediakan daftar dokter dan penjamin aktif sesuai fasilitas, unit, tanggal dan layanan, tanpa membuka direktori SDM atau seluruh kontrak. Uji setiap jalur penjamin secara terpisah.
4. **Samakan tombol persetujuan dengan keputusan API.** Contoh pertama ada pada [payroll](../backend/internal/modules/people/payroll_http.go). Server menolak pengesahan oleh penerima gaji. Kembalikan informasi apakah pengguna dapat menyetujui atau mengembalikan dokumen tanpa mengungkap data penerima lain. Uji juga refund, validasi klinis, merge MPI, pembalikan jurnal, akses darurat serta akun dengan verifikasi dua langkah yang belum lengkap.
5. **Jadikan audit sebagai syarat rilis.** Simpan matriks peran yang disahkan unit secara terpisah dari konfigurasi aplikasi. Untuk setiap tindakan, catat pelaksana, izin, objek, syarat status, rute API, pihak kedua dan bukti audit. Uji jalur diizinkan, ditolak, akses URL langsung, perubahan izin saat sesi berjalan, dan ketiadaan perubahan data saat penolakan. Tambahkan pengguna SDM, pengadaan, teknisi dan peran kustom pada pengujian browser.

## Menjalankan ulang

Gunakan lingkungan pengembangan lokal, Node.js 24, dependensi web, Go, PostgreSQL lokal melalui Docker Compose, Chromium dan `PLAYWRIGHT_MODULE_URL` yang menunjuk ke modul Playwright lokal sesuai [README](../README.md). Bangun ulang web setelah mengubah kode.

```sh
npm run web:build
make test-rbac
npm run web:test
make test-payroll
make test-procurement
node --env-file=.env tests/outpatient-journey.mjs --complete --ui
```

[Pengujian browser RBAC](../tests/rbac-workspaces.mjs) dijalankan melalui [skenario rawat jalan](../tests/outpatient-journey.mjs). Perintah `make test-rbac` membuat basis data sementara, akun sintetis dan sesi tersendiri, lalu membersihkannya. Pemeriksaan langsung terhadap akun demo lokal dilakukan terpisah dan tidak diperlukan untuk menjalankan tes otomatis.
