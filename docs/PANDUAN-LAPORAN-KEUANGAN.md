# Laporan keuangan, piutang penjamin dan harga pembelian (Sprint 7: H1–H4)

Laporan membaca jurnal yang **sudah dibukukan** di buku besar Aluraya, untuk fasilitas akun yang sedang masuk. Transaksi yang belum dijurnal tidak ikut. Bila ada jurnal yang belum dibukukan sampai akhir periode, laporan menampilkan jumlahnya sebagai peringatan.

| Pertanyaan | Layar | Izin |
| --- | --- | --- |
| Berapa laba atau rugi periode ini? | Akuntansi → **Laba rugi & posisi keuangan** | `finance.read` |
| Dari mana saldo satu akun berasal? | Akuntansi → **Buku besar per akun** | `finance.read` |
| Jurnal apa saja yang dibukukan bulan ini? | Akuntansi → **Laporan jurnal** | `finance.read` |
| Penjamin mana yang paling banyak menunggak? | Akuntansi → **Umur piutang** | `finance.read` |
| Satu transfer melunasi banyak invoice, atau lebih bayar | Kas & bank → rincian rekening → **Transfer penjamin** | `finance.write`, lalu `finance.review` oleh petugas lain, keduanya dengan MFA |
| Harga beli barang naik atau turun? | Stok & gudang → **Riwayat harga** | `supply.read` dan `supply.procurement.read` |

## Laba rugi dan posisi keuangan (H1)

1. Pilih periode. Periode tepat sebelumnya ditampilkan sebagai pembanding.
2. Pindah antara **Laba rugi** dan **Posisi keuangan**. Totalnya sama dengan **Neraca saldo** pada periode itu.
3. Di posisi keuangan, cocokkan **Jumlah aset** dengan **Jumlah liabilitas dan ekuitas**. Laba atau rugi yang belum dipindahkan ke ekuitas tampil terpisah: *Hasil periode sebelumnya, belum dialokasikan* dan *Hasil periode berjalan*. Jurnal penutup tahunan belum tersedia.

Angka dalam kurung bernilai negatif. Akun dikelompokkan menurut kategori akun di COA. Susunan baris menurut standar akuntansi RS masih menunggu keputusan no. 27.

## Buku besar per akun dan laporan jurnal (H2)

- **Buku besar per akun:** pilih periode dan akun. Laporan memuat saldo awal, setiap mutasi dengan saldo berjalan, dan saldo akhir. Saldo mengikuti sisi normal akun, jadi angka dalam kurung berarti saldonya berada di sisi sebaliknya. Contoh: piutang penjamin bersaldo kredit bila penerimaan sudah dibukukan tetapi jurnal piutangnya belum.
- **Laporan jurnal:** semua jurnal dan pembalikan dalam satu periode, urut tanggal, dengan total debit dan kredit.
- Laporan panjang dibagi menjadi beberapa bagian, masing-masing paling banyak 1.000 baris. Setiap bagian dicetak sendiri.

## Mencetak

Tombol **Cetak** mencatat nomor cetak dan petugasnya di server sebelum dialog cetak terbuka. Cetak berikutnya ditandai sebagai cetak ulang. Lihat [panduan cetak](PANDUAN-CETAK.md).

## Piutang per penjamin dan transfer banyak invoice (H3)

**Umur piutang** memuat tabel per penjamin dengan rentang keterlambatan yang sama. Saldonya memakai data Billing terkini, bukan saldo buku besar.

Untuk mencatat satu transfer penjamin:

1. Buka **Transfer penjamin → Cocokkan invoice**, lalu pilih mutasi masuk yang sudah disetujui dan penjaminnya.
2. Centang invoice yang dibayar. Nominal terisi dari sisa yang dapat dialokasikan dan masih bisa diubah. Invoice yang klaimnya belum disetujui tidak dapat dicentang.
3. Bila jumlahnya pas, pilih **Periksa alokasi** lalu ajukan. Petugas lain menyetujui. Setiap invoice mendapat kuitansi dan sumber jurnal sendiri.

### Bila penjamin membayar lebih

1. Pastikan tidak ada invoice lain yang ikut dibayar. Semua invoice yang dipilih harus dialokasikan penuh dahulu.
2. Pilih **Pilih akun titipan**, yaitu akun liabilitas aktif yang bukan akun deposit pasien. Dengan titipan, satu invoice saja sudah cukup.
3. Setelah disetujui, sisa dana menjadi sumber jurnal tersendiri: debit bank, kredit akun titipan. Bukukan lewat **Antrean posting** seperti sumber lain.

Contoh: mutasi Rp2.000.000 untuk invoice Rp750.000 dan Rp1.100.000 menghasilkan dua kuitansi dan titipan Rp150.000. Setelah tiga jurnalnya dibukukan, bank bertambah Rp2.000.000, piutang berkurang Rp1.850.000 dan liabilitas titipan bertambah Rp150.000.

**Batas saat ini.** Titipan baru dicatat; belum bisa dipakai untuk invoice lain atau dikembalikan lewat Aluraya (keputusan no. 28). Bila penjamin membayar kurang dari tagihan, sisanya tetap menjadi piutang (keputusan no. 29).

## Riwayat harga pembelian (H4)

1. Cari barang atau pemasok. Daftar memuat harga terakhir, harga sebelumnya, terendah, tertinggi dan persentase perubahan.
2. Pilih **Riwayat** untuk membandingkan harga antarpemasok dan melihat setiap pesanan.

Harga berasal dari pesanan pembelian yang sudah disetujui, per satuan dasar barang. Pesanan yang dibatalkan sebelum barang diterima tidak dihitung. HPP obat dan margin belum termasuk.
