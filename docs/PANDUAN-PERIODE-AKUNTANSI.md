# Periode akuntansi dan tutup buku

Gunakan **Akuntansi → Pengaturan → Periode akuntansi** untuk menetapkan kalender. Gunakan [Akuntansi → Penutupan → Tutup buku](http://localhost:3100/revenue/accounting?tab=book-closing) untuk mengunci atau membuka kembali periode yang telah disetujui.

Penutupan periode mengunci jurnal dan pembalikan baru pada rentang tanggal itu. Entri yang telah dibukukan tetap utuh. Laporan tetap dapat dibaca. Alur ini tidak membuat jurnal penutup tahunan atau memindahkan laba ke ekuitas secara otomatis.

## Menetapkan kalender

1. Petugas dengan izin `finance.write` membuat draf berisi kode unik, nama, tanggal awal dan tanggal akhir. Kedua tanggal termasuk dalam periode dan mengikuti kalender Asia/Jakarta.
2. Ajukan draf. Pemeriksa dengan izin `finance.review` harus berbeda dari pembuat, editor terakhir dan pengaju. Pemeriksa dapat menyetujui atau mengembalikan draf dengan alasan.
3. Periode yang disetujui tidak boleh bertumpang tindih dengan periode terbuka atau tertutup di fasilitas yang sama. Kalender baru tidak dapat dibuka mundur melewati periode yang telah ditutup.
4. Jika penetapan terbuka keliru dan belum digunakan, pemeriksa independen dapat membatalkannya dengan alasan. Jurnal aktif, pembalikan, pekerjaan aset terkait atau permintaan tutup buku menghalangi pembatalan. Kode dan riwayat keputusan tetap tersimpan.

## Pemeriksaan penggajian

Buka [Penggajian](http://localhost:3100/revenue/accounting?tab=payroll) bila ada penggajian yang belum selesai. Penggajian final harus memiliki jurnal beban yang sudah dibukukan pada akhir bulan. Pembayaran yang diajukan atau disetujui tetapi belum dibukukan juga menahan penutupan pada tanggal mutasinya. Kembalikan dokumen yang keliru untuk diperbaiki. Utang gaji yang sudah diakui tanpa pembayaran dapat dibawa ke periode berikutnya.

Koordinasikan jadwal pengesahan dengan SDM. Draf yang masih di payroll tidak menahan penutupan. Setelah buku ditutup, pengesahan payroll untuk bulan tersebut akan ditolak. Lihat [latihan penggajian dua staf](PANDUAN-SDM-PAYROLL.md).

## Uji manual di lokal

Untuk fasilitas demo yang sudah memiliki data dasar, `make demo-finance` menyiapkan empat akun aset dan satu periode latihan bulan lalu. Perintah mempertahankan kalender yang sudah disetujui dan tidak membuka ulang periode tertutup. Gunakan [akun demo](PANDUAN-DEMO-RAWAT-JALAN.md#akun-pengujian) dan [masuk dengan verifikasi](http://localhost:3100/login?verify=1) untuk pengajuan dan pemeriksaan. Sesi kata sandi saja tetap dapat membaca sesuai izin.

1. Buka **Tutup buku**, pilih periode `DEMO_BUKU_YYYYMM` bulan sebelumnya, periksa tanggal dan mutasi. Untuk latihan dengan isi buku, selesaikan [saldo awal dan penyusutan aset](PANDUAN-ASET-TETAP.md) dengan tanggal saldo awal di bulan latihan. Jangan menutup periode aktif yang sedang dipakai untuk rawat jalan.
2. Sebagai `finance.maker.test`, pilih **Perbarui pemeriksaan**. Tutup periode tertua dahulu. Periode baru dapat ditutup setelah tanggal akhirnya lewat dalam WIB. Periksa daftar berikut sebelum melanjutkan.

| Pemeriksaan | Bila belum selesai |
| --- | --- |
| Pemilik buku besar | Periksa keputusan pemilik Aluraya native di **Pengaturan**. |
| Sumber tanpa jurnal | Buka **Rekonsiliasi jurnal** dan cocokkan sumber. Telusuri jurnal yang belum jadi melalui **Jurnal draft**. |
| Jurnal belum dibukukan | Selesaikan pemeriksaan dan pembukuan jurnal yang sah atau tindak lanjuti draf yang keliru sesuai [SOP jurnal](PANDUAN-JURNAL-DRAFT.md). |
| Usulan pembalikan | Tinjau usulan di **Pencatatan** sampai ada keputusan dan pelaksanaan yang sesuai. |
| Dokumen pemasok | Periksa faktur, koreksi dan pembayaran yang diajukan di **Utang pemasok**. Saldo utang sah dapat diteruskan ke periode berikutnya. |
| Aset dan penyusutan | Periksa dokumen aset yang diajukan, selesaikan jurnal dan penyusutan terjadwal sampai akhir periode. |
| Saldo dan bukti | Cocokkan **Neraca saldo**, **Arus kas**, **Umur utang**, rekonsiliasi fasilitas dan bukti pendukung. Pemeriksaan otomatis tidak membuktikan kelengkapan dokumen di luar sistem. |

3. Pilih **Ajukan penutupan**. Isi alasan dan referensi pemeriksaan 10–1.000 karakter, periksa pernyataan konfirmasi dan kirim. Masa tunggu persetujuan belum mengunci periode.
4. Sebagai `finance.reviewer.test`, buka lonceng **Perubahan status buku menunggu pemeriksaan**. Pilih periode, tinjau alasan dan angka terbaru. Gunakan **Tutup periode** atau **Kembalikan permintaan**. Setiap keputusan membutuhkan alasan dan konfirmasi. Pengaju tidak boleh memeriksa permintaannya sendiri.
5. Jika saldo atau jumlah dokumen berubah setelah pengajuan, kembalikan permintaan dan lakukan pemeriksaan baru. Setelah persetujuan, pastikan status **Tertutup**, periode hilang dari pilihan jurnal baru, laporan masih dapat dibaca dan keputusan muncul di **Periode akuntansi → Riwayat periode**. Jika koneksi terputus, perbarui pemeriksaan sebelum mengulang.

## Membuka kembali untuk koreksi

Pilih periode tertutup paling baru. Pembuat menggunakan **Ajukan pembukaan kembali**, mengisi alasan dan referensi persetujuan sesuai kewenangan RS. Pemeriksa terpisah memutuskan **Buka kembali periode** atau **Kembalikan permintaan**. Periode tetap tertutup sampai disetujui. Bila beberapa periode harus dikoreksi, buka dari yang terbaru, lakukan koreksi melalui prosedur yang berlaku, periksa kembali saldo bawaan lalu tutup dari yang terlama.

## Uji berulang tanpa menyentuh buku lokal

Jalankan `make test-finance-cycle` pada PostgreSQL lokal. Pengujian membuat database terpisah untuk [empat layanan pasien](PANDUAN-DEMO-EMPAT-LAYANAN.md), arus kas Rp350.000, aset awal Rp1.200.000, penyusutan Rp90.000, pemeriksaan perubahan saldo, tutup buku, pembukaan kembali dan penutupan ulang. Uji memeriksa nilai buku Rp1.110.000 serta arus kas Rp0 dari dua jurnal aset. Akun dan data uji sementara dihapus bersama database setelah selesai.
