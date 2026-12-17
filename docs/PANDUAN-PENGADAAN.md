# Sprint 4 · Pengadaan sampai buku besar

Untuk pembelian dengan pagu atau retur barang, ikuti [Sprint 5 · Anggaran pengadaan dan retur pemasok](PANDUAN-ANGGARAN-DAN-RETUR.md). PO langsung di bawah ini berada di luar pagu.

Mulai dari [Stok & gudang → Pengadaan](http://localhost:3100/supply?tab=procurement). Setelah barang diterima, Finance membuka [Akuntansi → Persediaan & aset → Jejak pengadaan](http://localhost:3100/revenue/accounting?tab=procurement). Gunakan dokumen sintetis untuk latihan.

## Persiapan

Migrasi 102–105 menambahkan pesanan, penerimaan, kartu aset pembelian, pencocokan faktur dan dua peran. Administrator menugaskan staf melalui **Pengguna & akses** di fasilitas yang sama. Migrasi mempertahankan hak akun lama. Izin gudang biasa tidak memberikan akses ke harga PO.

| Peran | Pekerjaan |
| --- | --- |
| Petugas pengadaan (`supply_maker`) | Mencatat pemasok, mengajukan PO, membuat master barang dan mencatat penerimaan. |
| Pemeriksa pengadaan (`supply_reviewer`) | Memeriksa batch, menyetujui PO atau membatalkan sisanya. Pelaku harus berbeda dari pembuat PO. |
| Petugas keuangan (`finance_maker`) | Mengajukan valuasi atau kartu aset, faktur, bukti mutasi, pembayaran serta jurnal. |
| Pemeriksa keuangan (`finance_reviewer`) | Memeriksa bukti dan menyetujui atau mengembalikan pengajuan petugas lain. |
| Petugas pembukuan (`finance_poster`) | Membukukan jurnal yang sudah disetujui secara independen. |
| Peninjau (`finance_viewer`) | Menelusuri penerimaan, pembayaran, jurnal dan saldo tanpa mengubahnya. |

- Gunakan [login terverifikasi](http://localhost:3100/login?verify=1) untuk tindakan Finance dan ikuti [panduan peran](PANDUAN-ROLE-FINANCE.md). Sesi demo dengan kata sandi saja tidak dapat menyetujui transaksi Finance.
- Siapkan gudang, lokasi aktif, barang, satuan dasar dan batch berstatus dirilis. Untuk aset, pakai barang non-obat jenis `consumable` dengan pelacakan serial dan satu batch per serial. Pastikan tanggal penerimaan berada dalam periode yang dapat dibukukan.
- Tetapkan [pemilik buku besar native](PANDUAN-PEMILIK-BUKU-BESAR.md), [periode terbuka](PANDUAN-PERIODE-AKUNTANSI.md), akun persediaan, akun aset beserta penyusutannya, dua akun liabilitas berbeda untuk penampung pembelian dan utang pemasok, serta [rekening dengan batas saldo awal disetujui](PANDUAN-CASH-BANK.md).

## Skenario uji manual

| Langkah | Tindakan | Hasil yang diperiksa |
| --- | --- | --- |
| 1. Pemasok dan PO | Tambahkan pemasok uji. Buat satu PO dengan 5 unit barang seharga Rp10.500 per unit dan satu aset Rp100.000. Lampirkan referensi bukti internal. | Total pesanan Rp152.500. Belum ada mutasi stok, utang atau jurnal. |
| 2. Persetujuan | Pemeriksa lain membuka rincian, mencocokkan pemasok, barang, tujuan, jumlah dan harga, lalu memilih **Setujui PO**. | Pembuat tidak dapat menyetujui pesanannya sendiri. |
| 3. Penerimaan bertahap | Pilih **Terima barang**. Masukkan nomor penerimaan, lokasi, batch, jumlah, waktu WIB dan bukti. Terima dua unit, lalu tiga unit dengan nomor penerimaan kedua. | Nilai masing-masing Rp21.000 dan Rp31.500. Dua mutasi stok menambah lima unit. Penerimaan berlebih atau bukti ganda untuk baris dan batch yang sama ditolak. |
| 4. Aset berseri | Terima satu serial yang belum pernah dipakai. | Satu penerimaan aset. Stok tidak bertambah. PO berubah menjadi **Diterima lengkap**. |
| 5. Pengakuan | Cari nomor PO di **Jejak pengadaan**. Buka setiap penerimaan. Ajukan [valuasi](PANDUAN-VALUASI-PERSEDIAAN.md) dan [kartu aset](PANDUAN-ASET-TETAP.md). Gunakan akun penampung yang sama. Minta pemeriksaan terpisah. | Harga mengikuti PO. Tiga sumber jurnal terbentuk setelah persetujuan. Aset pembelian menggunakan penampung pembelian sebagai lawan. Jangan masukkan lagi sebagai saldo awal. |
| 6. Faktur | Dari penerimaan yang disetujui buka **Utang pemasok**. Pilih tiga penerimaan, masukkan tanggal, jatuh tempo, nomor faktur dan nominal sesuai dokumen pemasok. Pilih akun utang, ajukan dan periksa. | Kode dan nama pemasok mengikuti PO. Total wajib Rp152.500. Pengajuan mengunci ketiga penerimaan. Pengembalian usulan melepaskan ketiganya. |
| 7. Pembayaran | Setelah pembayaran terjadi di luar aplikasi, masukkan dan setujui bukti mutasi bank keluar Rp152.500 di **Kas & Bank**. Dari faktur pilih **Catat pembayaran**, pilih mutasi yang sama, isi waktu sesuai tanggal WIB dan minta persetujuan. | Satu mutasi keluar hanya dapat dipakai sekali. Sisa utang nol setelah persetujuan. Cicilan juga dapat dicatat dengan bukti berbeda. |
| 8. Rekonsiliasi dan pembukuan | Di **Jejak pengadaan**, buka **Periksa mutasi bank**. Periksa rekening, referensi, tanggal dan jumlah. Buka setiap sumber jurnal, buat draf, ajukan, setujui dan serahkan kepada petugas pembukuan. | Lima entri berbeda, debit sama dengan kredit, saldo penampung dan utang transaksi nol. Saldo bank tertaut turun Rp152.500 sekali. Ketiga penerimaan menampilkan **Selesai**. |

Tiap penerimaan ditampilkan terpisah. Jika satu faktur mencakup beberapa penerimaan, nilai faktur dan pembayaran yang terlihat pada setiap rincian adalah nilai bersama. Hindari menjumlahkannya berulang kali.

| Sumber jurnal | Debit | Kredit | Nilai contoh |
| --- | --- | --- | ---: |
| Dua valuasi stok | Persediaan | Penampung pembelian | Rp52.500 |
| Kartu aset pembelian | Aset tetap | Penampung pembelian | Rp100.000 |
| Faktur pemasok | Penampung pembelian | Utang pemasok | Rp152.500 |
| Pembayaran pemasok | Utang pemasok | Bank | Rp152.500 |

## Saat terjadi selisih

- Sebelum penerimaan, periksa kondisi barang dan catat hanya jumlah yang diterima. Gunakan **Batalkan sisa PO** untuk menutup sisa yang tidak akan dikirim. Penerimaan terdahulu tetap berlaku.
- Jika harga, pemasok atau jumlah berbeda, tahan faktur dan cocokkan bukti dengan pemasok. Penerimaan PO menggunakan harga yang disetujui. Koreksi harga lama hanya berlaku untuk penerimaan tanpa PO. Pisahkan penerimaan dengan dan tanpa PO.
- Satu faktur mendukung 1–50 penerimaan utuh untuk satu pemasok dan satu akun penampung. Jika dokumen melebihi batas, atau memuat pajak, ongkir atau potongan yang belum termasuk harga, eskalasikan ke Finance. Jangan memecah bukti atau membuat mutasi fiktif.
- Rekonsiliasi memeriksa bukti yang dimasukkan di Aluraya. Aplikasi tidak mengirim dana atau menghubungi bank. Pembayaran tunai memakai bukti kas. Untuk bank, satu mutasi harus cocok penuh dengan satu pembayaran.
- Jika pengakuan penerimaan belum disetujui, periksa penghalang **Tutup buku**. Akun penampung tetap dilindungi sampai faktur disetujui, termasuk untuk aset yang sudah selesai disusutkan.
- [Arus kas](PANDUAN-ARUS-KAS-DAN-UTANG.md) mengelompokkan pembayaran khusus persediaan ke operasi dan khusus aset ke investasi. Pembayaran faktur campuran dihitung sekali pada total keluar dan ditandai belum diklasifikasikan hingga ada dasar pemisahan.
- Retur dan nota kredit tersedia untuk persediaan dengan sisa utang yang cukup. Perubahan PO sesudah persetujuan dan pembayaran satu mutasi untuk beberapa faktur belum tersedia.

## Uji otomatis terisolasi

Dengan Docker PostgreSQL lokal menyala, konfigurasi pengembangan dan perkakas Go serta Node tersedia, jalankan `make test-procurement`. Perintah membuat database uji acak, menjalankan migrasi dan tes HTTP dengan sesi staf terpisah, lalu menghapus database tersebut. Data latihan tidak masuk ke aplikasi harian.

[Uji transaksi](../backend/internal/modules/finance/procurement_test.go) memakai nominal yang diperkecil 1.000 kali untuk menguji pecahan dengan nilai stok 52,50 dan aset 100. Saldo bank awal 500 menjadi 347,50. Uji lain mencakup penerimaan paralel, pembatalan sisa, batas fasilitas, pengembalian usulan, penyusutan dan penutupan periode.
