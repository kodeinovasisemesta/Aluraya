# Demo empat layanan rawat jalan sampai buku besar

Gunakan satu pasien sintetis dengan cara bayar **Umum**. Ikuti satu kunjungan sejak pendaftaran hingga **satu kuitansi Rp350.000** dan **lima jurnal dibukukan**. Semua bukti, hasil, obat dan uang dalam latihan ini adalah simulasi lokal. Tidak perlu mengirim data ke BPJS, SATUSEHAT, PACS atau bank.

## 1. Siapkan sesi dan kenali notifikasi

1. Masuk sebagai `admin.test` di [Loket hari ini](http://localhost:3100/frontdesk). Tambahkan `@aluraya.local` pada semua nama akun dalam panduan ini. Gunakan akun privat sesuai [panduan demo harian](PANDUAN-DEMO-RAWAT-JALAN.md#akun-pengujian). Gunakan profil browser berbeda atau keluar sebelum berganti akun.
2. Pilih **Siapkan Demo Hari Ini**, periksa kesiapan dan buka **Latihan empat layanan · Rp350.000**. Periksa kode, tarif dan jumlah stok yang tersedia. Bila paket belum siap, lihat bagian persiapan teknis di bawah.
3. Di [Ringkasan](http://localhost:3100/workspace) lihat **Tugas aktif** atau pilih lonceng **Notifikasi antarunit**. Angka menunjukkan jumlah pekerjaan sesuai akses akun. Satu kunjungan bisa memiliki beberapa pekerjaan. Panel diperbarui setiap menit saat aktif. Tekan **Perbarui** untuk memeriksa perubahan segera.
4. Catat nomor RM, kode sesi hari ini, ID kunjungan setelah check-in dan tautan ringkasannya. Cocokkan dua pengenal pasien dan kunjungan di setiap perpindahan. Daftar bisa berisi transaksi simulasi lama. Saat ada beberapa pekerjaan, pilih yang sesuai dari daftar modul.

| Layanan, masing-masing satu unit | Kode yang dipilih dokter | Tarif yang diperiksa petugas | Nilai |
| --- | --- | --- | ---: |
| Konsultasi | `DEMO_CONSULT` | `DEMO_CONSULT_PRICE` | Rp75.000 |
| Laboratorium | `DEMO_S2_LAB_TEST` | `DEMO_S2_LAB_TARIFF` | Rp100.000 |
| Radiologi | `DEMO_S2_RAD_TEST` | `DEMO_S2_RAD_TARIFF` | Rp150.000 |
| Farmasi | `DEMO_S2_DRUG` | `DEMO_S2_DRUG_PRICE` | Rp25.000 |
| **Jumlah** | | | **Rp350.000** |

Gunakan kode S2 untuk tiga layanan tambahan. Panduan latihan satuan memakai kode dan harga berbeda. Sistem mengisi tarif bila ada satu pilihan yang memenuhi syarat. Petugas tetap memeriksa waktu, sumber dan nominal sebelum menyimpan. Jika berbeda, periksa ulang kode, waktu dan penjamin. Jangan menambah biaya manual kedua untuk layanan yang sudah tercatat.

## 2. Daftarkan pasien dan ajukan empat order

1. **Admin atau loket.** Pilih **Daftarkan pasien demo** → **Cari pasien** → **Pilih pasien**. Untuk mencoba akses `loket.test`, buka pendaftaran biasa dengan RM dan sesi yang dicatat. Pilih umum, datang sendiri dan sesi **DEMO Poli Rawat Jalan**. Simpan booking, konfirmasi check-in dan catat nomor antrean. Jika sudah ada booking atau kunjungan aktif, lanjutkan dari situ.
2. **Loket.** Di **Perjalanan antrean**, panggil, mulai dan selesaikan tahap loket, lalu poli. Panggil dan mulai antrean dokter. Ikuti [langkah pendaftaran rinci](PANDUAN-DEMO-RAWAT-JALAN.md#1-siapkan-hari-ini-dan-daftarkan-pasien) bila perlu.
3. **`perawat.test`.** Buka tugas asesmen atau **Asuhan & eMAR → Poli Uji Aluraya**. Buat, telaah dan finalkan asesmen awal dengan data sintetis. Tugas asesmen hilang saat status sudah final.
4. **`dokter.test`.** Di RME kunjungan, tinjau asesmen dan alergi, catat tinjauan pada **Alergi & masalah**, lalu simpan dan finalkan SOAP. Catat persetujuan simulasi menggunakan **DEMO Persetujuan Tindakan Simulasi** untuk konsultasi.
5. Di **Order & e-resep**, buat order tindakan konsultasi dengan consent tadi. Simpan draf, tinjau dan ajukan. Pilih **Catat tindakan terlaksana**, isi waktu dan bukti, periksa tarif Rp75.000 lalu konfirmasi.
6. Ajukan tiga order terpisah dengan kode di tabel. Buat satu pemeriksaan lab, satu radiologi dan satu resep obat simulasi sebanyak 1 UNIT. Gunakan data latihan untuk kolom wajib dan ikuti prosedur keselamatan di RME. Periksa bahwa ketiganya sudah diajukan dan simpan nomor order. Untuk skenario ini, tunggu kedua hasil dan serah obat sebelum menyelesaikan kunjungan.

## 3. Jalankan tiga layanan pada kunjungan yang sama

| Akun | Pekerjaan dan bukti hasil |
| --- | --- |
| `lab.test` | Buka **Laboratorium → Order menunggu**, terima dengan profil `DEMO_S2_LAB_PROFILE`. Catat pengambilan `SIMULASI_SPESIMEN`, pindai barcode spesimen untuk penerimaan, kemudian gunakan kode pada **Buka label accession** untuk mulai pemeriksaan. Catat selesai dan buat draf hasil manual berlabel simulasi. |
| `radiologi.test` | Buka **Radiologi → Order menunggu**, terima dengan profil `DEMO_S2_RAD_PROFILE`. Pada **Studi radiologi** jadwalkan alat simulasi yang bebas pada interval tersebut. Catat simulasi PACS tidak tersedia, gunakan kode accession untuk mulai, catat selesai dan buat draf laporan manual simulasi. |
| `reviewer.test` | Buka kedua kasus secara terpisah. Pilih **Hasil & rilis → Validasi teknis → Tinjau dan rilis klinis**. Periksa staf validator `DEMO_LAB_VALIDATOR`, bukti, identitas dan tarif masing-masing. Konfirmasikan rilis pertama untuk setiap kasus. Pastikan dokter memperoleh dua pemberitahuan hasil. |
| `apoteker.test` | Sebagai `DEMO_S2_PREP`, buka **Farmasi → Resep menunggu**, terima dengan `DEMO_PHARM_POLICY`, telaah alergi dan interaksi sesuai simulasi dan simpan keputusan. Selesaikan klarifikasi bila diperlukan. Cadangkan 1 UNIT dari `DEMO_S2_DRUG_BATCH` pada rak demo. |
| `apoteker.verifikasi.test` | Buka **Farmasi → Pelayanan farmasi**, lakukan **Verifikasi independen** oleh `DEMO_VERIFIER`. Pada persiapan terverifikasi, pilih **Catat serah obat aktual**. Cocokkan penerima, batch, jumlah, bukti dan tarif Rp25.000. Konfirmasi sekali. Pastikan stok keluar satu unit dan ada satu biaya obat. |

Rincian kolom tersedia di panduan [lab](PANDUAN-DEMO-LABORATORIUM.md), [radiologi](PANDUAN-DEMO-RADIOLOGI.md) dan [farmasi](PANDUAN-DEMO-FARMASI.md). Tetap gunakan akun dan kode pada tabel di atas.

**Kembali ke dokter dan loket.** Periksa kedua hasil di **RME → Hasil penunjang** dan status penyerahan resep. Pastikan pekerjaan serta tindak lanjut sudah diperiksa sesuai [SOP pelayanan](SOP-ALUR-PELAYANAN-ALURAYA.md). Selesaikan antrean dokter melalui loket. Sebagai dokter, pilih **Tinjau akhir kunjungan**, pilih SOAP final dan konfirmasikan penyelesaian klinis.

## 4. Tagih sekali, terima pembayaran dan bukukan

1. **`invoice.test`.** Buka **Billing & kasir → Sumber & paket**, cari RM lengkap dan pilih tepat empat sumber dari kunjungan ini. Bila konsultasi disimpan tanpa tarif, lengkapi dulu melalui **Tindakan tertunda**. Cocokkan total Rp350.000, seluruhnya porsi pasien. Isi jatuh tempo dan bukti simulasi, simpan draf lalu terbitkan satu invoice. Catat nomornya.
2. **`kasir.test`.** Buka tagihan belum lunas. Cocokkan nomor invoice, pastikan shift kas sendiri aktif lalu pilih **Pembayaran & deposit → Catat pembayaran invoice**. Pilih porsi pasien, metode tunai, shift aktif dan nominal `350000`. Simpan bukti simulasi. Periksa satu kuitansi dan sisa pasien serta penjamin Rp0.
3. **`finance.maker.test`.** Buka **Cash & Bank → DEMO Kas Rawat Jalan** (`DEMO_KAS_RJ`). Tautkan penerimaan yang cocok dengan nomor bukti dan nilai. Di **Mapping & akuntansi → Antrean posting**, cocokkan lima sumber, yaitu empat biaya dan satu pembayaran. Buat satu draf per sumber pada periode terbuka. Isi tanggal, alasan dan bukti, periksa debit dan kredit lalu ajukan kelimanya untuk ditinjau.
4. **`finance.reviewer.test`.** Tinjau kelima jurnal secara independen. Setujui hanya jika sumber, periode, bukti dan pasangan akun sesuai.
5. **`finance.poster.test`.** Gunakan [masuk dengan verifikasi](http://localhost:3100/login?verify=1). Bila akun belum terdaftar, selesaikan pengaturan autentikator terlebih dahulu. Sesi demo dengan kata sandi saja tidak dapat membukukan jurnal. Untuk setiap jurnal disetujui, pilih **Periksa kondisi saat ini → Bukukan jurnal**. Simpan ID entri buku besar.

## 5. Periksa hasil

Sebagai `admin.test`, buka kembali ringkasan kunjungan yang disimpan dan pilih **Muat ulang rincian**. Di **Perjalanan pasien**, cocokkan satu invoice, satu kuitansi, sisa Rp0, satu penerimaan tertaut dan **5 dari 5 dibukukan**. Periksa perubahan kas sebesar Rp350.000 dan keseimbangan debit dan kredit per jurnal. Pada basis data uji kosong, laporan menunjukkan pendapatan dan kenaikan aset Rp350.000. Bila ada simulasi lain, bandingkan perubahan dan telusuri ID sumber kunjungan ini. Stok awal paket baru 100 unit, sehingga satu penyerahan menyisakan 99 unit.

Jika koneksi terputus, baca ulang status dan nomor bukti sebelum melanjutkan. Membuka notifikasi tidak menyelesaikan pekerjaan. Jika waktu atau tarif berubah, perbarui formulir dan periksa pilihan baru sebelum konfirmasi.

## Persiapan teknis dan pengulangan

- Di fasilitas demo lokal yang sudah memiliki paket dasar, akun awal dan [mode demo](../README.md#masuk-dengan-akun-demo-lokal), jalankan `make demo-outpatient-full` dari akar proyek. Perintah ini juga menjalankan persiapan Sprint 1. Pertahankan berkas akun privat. Menjalankannya lagi memakai kembali data simulasi, tanpa mengisi ulang batch yang telah dipakai.
- Untuk hari baru, gunakan **Siapkan Demo Hari Ini**. Sesi mengikuti tanggal WIB. Tombol ini tidak membuat transaksi layanan, menerima pembayaran atau membukukan jurnal.
- Jalankan `make test-journey-full` untuk memeriksa seluruh alur dengan akun dan basis data sementara. Untuk menyertakan uji tampilan, siapkan Chromium dan `PLAYWRIGHT_MODULE_URL` seperti di [README](../README.md#demo-harian-dan-perjalanan-pasien). Uji ini tidak membuat kunjungan berbayar di data lokal Anda.
