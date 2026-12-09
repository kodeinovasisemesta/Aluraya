# ADR-0022: Penulis internal entri buku besar native

Status: fondasi development yang diuji pada database sintetis. Belum ada endpoint atau tombol posting, dan runtime belum mempunyai hak untuk menulis entri, ikatan pemilik maupun kunci permintaan.

## Konteks

Persiapan jurnal, keputusan pemilik dan penyimpanan ledger tersedia. Tahap berikutnya memerlukan transaksi yang membentuk entri dari jurnal disetujui tanpa menyisakan ikatan atau catatan sebagian ketika ada kegagalan.

## Keputusan

Sediakan perintah internal Finance yang membaca identitas dari konteks sesi tepercaya dan memeriksa `finance.review` serta MFA sebagai batas pengujian sementara; kebijakan dan izin posting final harus ditetapkan tersendiri sebelum integrasi operasional. Perintah memeriksa kembali petugas, fasilitas, keputusan pemilik native, versi dan status jurnal, periode, sumber serta akun pada transaksi READ COMMITTED dengan urutan lock yang konsisten. Ikatan pemilik, entri ledger, catatan idempotensi dan audit dibuat dalam transaksi yang sama; kegagalan membatalkan semuanya.

Kunci permintaan dikaitkan dengan fasilitas, petugas, jurnal dan versi. Pengulangan isi yang sama mengembalikan entri semula dengan audit replay; kunci yang sama dengan isi berbeda atau percobaan membuat entri kedua ditolak. Idempotensi tidak menggantikan otorisasi dan validasi status petugas.

## Batas sebelum aktivasi

Penulis ini belum dihubungkan ke pengguna atau layanan eksternal. Sebelum diaktifkan, tentukan kewenangan posting dan pemilik operasi, gunakan middleware identity pada setiap permintaan serta putuskan apakah kebijakan membutuhkan pemeriksaan revokasi sesi atomik di transaksi. Rancang privilege writer tepercaya yang sempit, reversal berimbang, penanganan retry/hasil tidak pasti, rekonsiliasi, saldo awal, tutup buku, penerimaan Finance dan pengujian operasional. Jangan menganggap hasil precheck lama atau data sintetis sebagai izin posting resmi.
