# Panduan master akun / COA

Finance menetapkan daftar akun per fasilitas. Kode yang dipakai untuk piutang dan kas harus sudah aktif serta sesuai dengan fungsi masing-masing saat mapping diajukan dan disetujui.

## Menyiapkan dan meninjau akun

1. Masuk sebagai petugas dengan izin `finance.write`, lalu buka **Akuntansi → Daftar akun / COA**.
2. Pilih **Tambah akun**. Isi kode unik, nama, jenis akun dan saldo normal debit atau kredit sesuai kebijakan yang ditelaah Finance. Kode bersifat tetap setelah disimpan; saldo normal dipilih secara eksplisit sehingga akun kontra tidak dipaksa mengikuti jenisnya.
3. Simpan draft, periksa kembali, lalu pilih **Ajukan review** dan konfirmasikan. Jika draft perlu dikoreksi sebelum diajukan, gunakan **Ubah draft**.
4. Reviewer dengan izin `finance.review` yang berbeda dari pembuat, editor terakhir dan pengaju membuka akun yang diajukan. Reviewer dapat menyetujui setelah memeriksa isi, atau mengembalikannya ke draft dengan alasan agar diperbaiki. Pengajuan ulang dan keputusan berikutnya mempunyai riwayat tersendiri.
5. Jika akun aktif perlu dinonaktifkan, petugas berwenang mencatat alasan. Akun dan kode tetap tersimpan untuk penelusuran; kode tidak dapat digunakan ulang sebagai akun baru. Riwayat akun menunjukkan perubahan, keputusan dan alasan.

Untuk latihan lokal, gunakan kode dan nama yang jelas bertanda `DEMO`/`SIMULASI`, dan gunakan akun staf admin serta reviewer yang berbeda. Jangan menganggap contoh sebagai COA resmi atau mengubah mapping nyata berdasarkan latihan.

## Memeriksa mapping terhadap COA

1. Buka **Akuntansi → Mapping akun** untuk piutang atau **Akuntansi → Mapping kas** untuk penerimaan. Buka rincian lalu pilih **Periksa COA**.
2. Gunakan tujuh kode berbeda. Salin kode persis seperti di katalog, termasuk huruf besar dan kecil. Daftar pemeriksaan juga menemukan perbedaan ejaan dan menunjukkan koreksi untuk akun yang belum sesuai.
3. Ajukan mapping piutang dan minta reviewer lain menyetujuinya lebih dulu. Lanjutkan dengan mapping kas. Reviewer harus berbeda dari pembuat, editor terakhir, dan pengaju.
4. Jika akun berubah setelah pengajuan, pilih **Perbarui pemeriksaan**. Reviewer dapat memilih **Kembalikan** agar pembuat memperbaiki draft dan mengajukannya kembali. Persetujuan yang gagal mempertahankan mapping aktif sebelumnya.

| Fungsi akun | Kategori | Saldo normal |
| --- | --- | --- |
| Piutang pasien, piutang penjamin, kas dan bank | Aset | Debit |
| Pendapatan belum ditagihkan | Pendapatan | Kredit |
| Kewajiban deposit | Liabilitas | Kredit |
| Diskon atau kredit | Beban | Debit |

## Peralihan dan penonaktifan akun

Migrasi 89 mempertahankan mapping dan transaksi lama. Sebelum memakai kembali mapping yang sudah aktif, periksa semua kodenya dan ajukan revisi bila diperlukan. Setiap alokasi bernilai nonnol memerlukan akun aktif di fasilitas yang sama dengan kategori dan saldo normal yang sesuai. Pemeriksaan berlaku saat pencatatan sumber baru, penyiapan dan persetujuan jurnal, serta pembukuan. Kode yang belum ada di katalog perlu dilengkapi melalui alur review COA. Jika transaksi historis memakai akun yang tidak sesuai, eskalasikan ke Finance untuk rekonsiliasi. Sistem tidak membuat COA pengganti atau menulis ulang kode pada transaksi historis.

Petugas dengan izin `finance.account.retire` hanya dapat menonaktifkan akun setelah kode dilepas dari mapping aktif, tidak dipakai master kas atau bank aktif, dan tidak memiliki alokasi bernilai nonnol yang menunggu pembukuan. Periksa [antrean Finance](PANDUAN-ANTREAN-FINANCE.md) dan bukti pencatatan di buku besar. Status sumber `native_pending` disimpan sebagai bukti awal, sehingga status itu saja tidak menentukan apakah pembukuan sudah selesai.

Pembukuan jurnal belum mengakhiri kewajiban. Setelah mapping diganti, sistem tetap melindungi akun piutang atas alokasi charge yang belum dibalik dan akun penyesuaian paket yang masih bisa dikoreksi. Invoice lunas masih dapat menerima koreksi atau refund. Selama belum ada penutupan final yang melarang koreksi, akun tersebut tetap aktif untuk transaksi historis. Kewajiban deposit dilindungi per pembayaran sampai jumlah aplikasi dan pengembalian langsung tepat sama dengan nilai deposit. Refund atas invoice yang dibayar memakai deposit tidak membuka kembali saldo deposit.

## Memeriksa umur piutang

Dengan izin `finance.read`, buka **Akuntansi → Umur piutang** lalu pilih **Perbarui saldo**. Laporan menjumlahkan sisa invoice terbit per fasilitas pada tanggal berjalan WIB. Invoice yang jatuh tempo hari ini digabung dengan yang belum jatuh tempo. Kelompok terlambat meliputi 1–30, 31–60, 61–90, dan lebih dari 90 hari.

Kolom pasien dan penjamin memisahkan saldo setelah alokasi pembayaran termasuk deposit, kredit atau diskon yang disetujui, dan pengembalian dana terkonfirmasi. Kelebihan bayar satu pihak tidak mengurangi piutang pihak lain. Satu invoice yang masih terbuka dihitung sekali. Draft, invoice batal, dan invoice tanpa sisa tagihan dikecualikan. Tampilan agregat menggunakan saldo Billing saat ini. Rekonsiliasi buku besar, laporan historis, dan validasi klaim dilakukan terpisah.
