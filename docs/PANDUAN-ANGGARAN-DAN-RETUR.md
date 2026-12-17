# Sprint 5 · Anggaran pengadaan dan retur pemasok

Gunakan [Anggaran & permintaan](http://localhost:3100/supply?tab=planning) untuk memesan barang dengan pagu. Dari [Jejak pengadaan](http://localhost:3100/revenue/accounting?tab=procurement), cari kode pusat biaya atau nomor permintaan untuk menelusuri penerimaan, faktur, retur, pembayaran dan pembukuan.

## Persiapan latihan

- Terapkan migrasi 106–108 sesudah [Sprint 4](PANDUAN-PENGADAAN.md). Siapkan dua pemasok aktif, satu barang persediaan, batch baru dan lokasi gudang dalam satu fasilitas. Gunakan bukti sintetis dan nomor unik setiap kali mengulangi latihan.
- Pisahkan akun petugas pengadaan (`supply_maker`) dan pemeriksa (`supply_reviewer`). Pemeriksa mencatat pagu yang sudah disahkan berdasarkan bukti RS. Pembuat permintaan atau pencatat penawaran tidak dapat memilih pemasok untuk permintaan tersebut.
- Siapkan akun persediaan, penampung pembelian, utang pemasok dan rekening bank. Gunakan [login terverifikasi](http://localhost:3100/login?verify=1) untuk [peran Finance](PANDUAN-ROLE-FINANCE.md). Petugas mengajukan, pemeriksa lain menyetujui dan petugas pembukuan membukukan jurnal. Sesi demo dengan kata sandi saja hanya bisa membaca data Finance.

## A. Dari pagu ke penerimaan

| Langkah | Pelaksana dan tindakan | Hasil yang diperiksa |
| --- | --- | --- |
| 1 | Pemeriksa membuka **Stok & gudang → Anggaran & permintaan → Tambah anggaran**. Isi kode `CC-01`, nama Gudang utama, tahun berjalan, pagu `100000` dan bukti. | Tersedia Rp100.000. Satu pagu per pusat biaya dan tahun. Pagu tahun depan dapat disiapkan lebih awal. |
| 2 | Petugas memilih **Buat permintaan**. Isi `PR-01`, tujuan persediaan, satu jenis barang, empat unit, estimasi satuan `25000` dan alasan. | Dicadangkan Rp100.000. Permintaan lain yang melampaui sisa ditolak. |
| 3 | Buka rincian permintaan. Pilih **Catat penawaran** dua kali. Masukkan harga satuan pemasok A `25000` dan pemasok B `22500` beserta bukti masing-masing. | Perbandingan menampilkan total Rp100.000 dan Rp90.000. Sistem menerima 2–10 pemasok berbeda untuk pemilihan. Penawaran di atas estimasi dapat dicatat dan tidak dapat dipilih. |
| 4 | Pemeriksa menilai dokumen, memilih B dengan **Pilih pemasok**, menulis alasan dan mengonfirmasi. | Dicadangkan Rp90.000 dan tersedia Rp10.000. Keputusan tetap di tangan pemeriksa. |
| 5 | Petugas memilih **Ajukan PO**, mengisi `PO-01` dan bukti. Pemeriksa lain menyetujui PO melalui [Pengadaan](http://localhost:3100/supply?tab=procurement). | Pemasok, barang, kuantitas dan harga mengikuti penawaran terpilih. Komitmen PO Rp90.000 menggantikan cadangan. Satu permintaan hanya dapat menghasilkan satu PO. |
| 6 | Terima empat unit pada satu batch dengan nomor `SJ-01`. Ikuti [panduan pengadaan](PANDUAN-PENGADAAN.md) untuk menilai persediaan dan menyetujui faktur `INV-01` senilai Rp90.000. Tunda pembayaran saat latihan retur. | Barang diterima Rp90.000. Komitmen dan cadangan nol. Utang Rp90.000. |

### Cara membaca pagu

Tersedia = pagu − cadangan permintaan − sisa komitmen PO − nilai penerimaan bruto. Penerimaan parsial mengalihkan nilai yang diterima dari komitmen ke realisasi. Menolak permintaan sebelum konversi melepas cadangan. Membatalkan sisa PO melepas bagian yang belum diterima. Retur dan nota kredit tidak memberi otorisasi belanja baru. PO langsung tetap tersedia di luar pagu. Gunakan jalur permintaan apabila pembelian perlu kontrol anggaran.

## B. Retur satu unit dan nota kredit

1. Petugas pengadaan membuka **Pengadaan → Rincian PO → Retur pembelian → Buat retur**. Pilih `SJ-01`, isi nomor `RT-01`, satu unit, waktu WIB, alasan dan referensi bukti. Utang masih Rp90.000. **Dapat dibayar** menjadi Rp67.500. Stok fisik masih empat unit.
2. Pemeriksa mencari **Retur perlu diperiksa**. Cocokkan barang, batch, lokasi dan bukti serah terima ke pemasok. Pilih **Setujui dan kurangi stok** hanya setelah penyerahan. Stok tersisa tiga unit. Penolakan usulan sebelum persetujuan melepas nilai yang ditahan tanpa mengubah stok.
3. Finance mencari `RT-01` di **Jejak pengadaan**, membuka **Valuasi retur** lalu memilih mutasi keluar untuk retur tersebut. Nilai Rp22.500 dan kedua akun mengikuti sumber. Petugas mengajukan valuasi dan pemeriksa lain menyetujuinya.
4. Setelah menerima nota kredit pemasok, buka [Utang pemasok](http://localhost:3100/revenue/accounting?tab=supplier-documents) → **Ajukan nota kredit**. Pilih `RT-01`, masukkan `NK-01`, waktu sesuai bukti sejak retur, nominal `22500` dan referensi bukti. Periksa jurnal dan ajukan. Pemasok, faktur dan akun berasal dari retur.
5. Pemeriksa Finance memeriksa lalu menyetujui nota kredit. **Sisa utang** dan **Dapat dibayar** kini sama-sama Rp67.500. Di [Umur utang](http://localhost:3100/revenue/accounting?tab=supplier-aging), periksa nilai nota kredit Rp22.500 dan pembayaran nol. Jika usulan nota dikembalikan, ajukan ulang setelah koreksi. Nilai retur tetap ditahan dan stok tidak berubah lagi.
6. Setelah pembayaran eksternal, cocokkan mutasi keluar bank Rp67.500 dan catat pembayaran bersih sesuai [panduan utang pemasok](PANDUAN-UTANG-PEMASOK.md). Minta persetujuan, periksa bukti di **Kas & Bank**, lalu selesaikan semua jurnal melalui proses pembukuan terpisah.

| Sumber | Debit | Kredit | Nilai |
| --- | --- | --- | ---: |
| Valuasi penerimaan | Persediaan | Penampung pembelian | Rp90.000 |
| Faktur pemasok | Penampung pembelian | Utang pemasok | Rp90.000 |
| Valuasi retur | Penampung pembelian | Persediaan | Rp22.500 |
| Nota kredit | Utang pemasok | Penampung pembelian | Rp22.500 |
| Pembayaran bersih | Utang pemasok | Bank | Rp67.500 |

Hasil akhir untuk latihan ini adalah tiga unit senilai Rp67.500, utang dan penampung nol, arus keluar Rp67.500, serta pagu tersedia Rp10.000. Setiap jurnal harus seimbang. Jika nota kredit menutup seluruh faktur, selesaikan pembukuan tanpa membuat pembayaran nol. Satu faktur yang mencakup beberapa penerimaan menampilkan retur dan pembayaran yang sama di setiap rincian. Hitung sekali per dokumen.

## Pengecualian dan pemeriksaan

- Retur hanya untuk penerimaan persediaan PO yang sudah dinilai dan ditagih melalui faktur yang disetujui. Jumlah dibatasi sisa penerimaan, stok bebas di lokasi asal dan sisa yang bisa dibayar. Harga PO harus cocok dengan biaya keluar batch. Selesaikan valuasi terdahulu sebelum memproses retur berikutnya.
- Satu nota aktif harus tepat senilai satu retur. Untuk aset, faktur yang sudah lunas, refund tunai, selisih biaya atau nota tanpa pengembalian barang, tahan proses dan eskalasi ke Finance. Jangan membuat penyesuaian stok fiktif atau membalik jurnal pemasok secara terpisah.
- Retur yang masih diajukan atau sudah disetujui tetapi belum memiliki nota kredit yang disetujui menghalangi tutup buku terkait. Periksa juga sumber jurnal yang belum dibukukan. Tanggal retur tidak boleh mengubah periode yang sudah ditutup.
- Latihan memakai tahun anggaran WIB berjalan. Pusat biaya mengelompokkan pengadaan. Pengaturan jenjang persetujuan berdasarkan nominal, revisi pagu dan pembagian satu permintaan ke beberapa barang belum tersedia.

## Verifikasi pengembang

Jalankan `make test-procurement` dengan Docker lokal. Pengujian membuat database sementara dan menggunakan akun terpisah. [Uji lintas modul](../backend/internal/modules/finance/supplier_credits_test.go) memakai skala 1:1.000 agar pecahan diuji sampai buku besar. Uji ini juga memeriksa penolakan pembayaran penuh saat retur ditahan, pengulangan permintaan, pembatasan fasilitas, tutup buku dan rekonsiliasi. [Uji Supply](../backend/internal/modules/supply/inventory_test.go) mencakup persaingan dua permintaan atas sisa pagu yang sama dan pembatalan sisa PO.
