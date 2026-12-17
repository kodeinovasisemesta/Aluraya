# Sprint 7 · Stok gudang dan distribusi antarunit

Panduan uji SOP-12 dan UAT-12B untuk satu fasilitas. Gunakan barang dan bukti sintetis di lingkungan uji. Catat nomor dokumen, waktu, lokasi, satuan dasar dan petugas pada setiap serah terima. Hindari identitas pasien dalam alasan atau bukti.

## Persiapan

Gunakan migrasi 112–114 bersama API dan web yang sesuai. Di [Stok & gudang](http://localhost:3100/supply), siapkan gudang aktif, dua lokasi aktif, satu barang habis pakai non-obat tanpa nomor seri dan satu batch yang dirilis dan belum kedaluwarsa. Buat dokumen terpisah untuk setiap batch. Gunakan titik untuk pecahan dengan maksimal empat angka desimal.

| Akun uji | Tanggung jawab |
| --- | --- |
| Petugas gudang · `supply_maker` | Meminta dan menerima transfer, mencatat hitungan fisik, mengajukan pemusnahan dan permintaan pembelian. |
| Pemeriksa gudang · `supply_reviewer` | Menentukan batas stok, mengirim atau menolak transfer, mencatat recall, memeriksa opname dan pemusnahan. |
| Keuangan · `finance_maker`, `finance_reviewer`, `finance_poster` | Menyiapkan, memeriksa dan membukukan dokumen sesuai wewenang. Gunakan [sesi terverifikasi](http://localhost:3100/login?verify=1) untuk mutasi Finance. |
| Peninjau · `finance_viewer` | Mencocokkan nilai persediaan dan buku besar. |

Gunakan akun berbeda untuk pengajuan dan pemeriksaan. **Daftar tugas** mengarahkan petugas ke dokumen terkait. Tindakan tetap diperiksa saat disimpan. Jika hasil simpan belum jelas, buka kembali daftar dan periksa nomor dokumen sebelum mengulang.

## Latihan pertama · Gudang A ke unit B

1. Catat penerimaan 10 unit di A. Untuk latihan pembukuan, selesaikan [valuasi penerimaan](PANDUAN-VALUASI-PERSEDIAAN.md) senilai total Rp100 dan jurnalnya. Mulai dari fasilitas uji tanpa saldo lain agar perbandingan di bawah tepat.
2. Pemeriksa membuka [Stok minimum](http://localhost:3100/supply?tab=reorder) → **Tambah aturan**. Pilih barang dan lokasi B, isi minimum 2, target 8 dan referensi penetapan. Usulan awal 8. Biarkan usulan ini tanpa pengajuan pembelian selama latihan pertama.
3. Petugas membuka [Transfer antarunit](http://localhost:3100/supply?tab=transfers) → **Minta transfer**. Pilih saldo di A, tujuan B, jumlah 4 dan nomor permintaan unik. Lengkapi alasan dan referensi bukti. Selama menunggu pengiriman, stok tetap di A tanpa reservasi baru.
4. Pemeriksa lain mencocokkan fisik dan bukti lalu memilih **Kirim barang** atau **Tolak**. Saat dikirim, A tersisa 6. Empat unit **Dalam perjalanan** belum bisa dipakai. Proyeksi B sudah 4 sehingga usulan turun menjadi nol.
5. Setelah kiriman cocok, petugas selain pengirim memilih **Terima barang**. Peminta boleh menerima. B sekarang memiliki 4 unit siap pakai. Proyeksi tetap 4. Cocokkan nomor transfer dan dua mutasi di **Ledger & rekonsiliasi**.
6. Di B, reservasi 2 unit. Saat stok siap pakai sama dengan minimum, usulan menjadi 6. Lepaskan reservasi untuk meneruskan latihan. Gunakan reservasi sintetis milik latihan ini saja.

Satu transfer diproses penuh. Jika barang kurang, rusak, atau terkena recall saat transit, tahan penerimaan, catat temuan, dan cocokkan fisik dengan pengirim. Pilih **Kembalikan ke asal** setelah pengembalian seluruh kiriman terbukti. Blokir batch tetap berlaku. Permintaan yang belum dikirim dapat ditolak tanpa mutasi.

## Opname, recall dan pemusnahan

1. Di [Stok opname](http://localhost:3100/supply?tab=counts), petugas memilih **Mulai stok opname**, memilih saldo B dan menyimpan saldo acuan. Pembuat memilih **Catat hitung fisik**, memasukkan 5 unit dan bukti. Pemeriksa lain meninjau selisih lalu menyetujui. Ulangi dengan dua dokumen baru untuk hitungan 3 dan 3. Selesaikan valuasi sesuai urutan mutasi.
2. Bila saldo, reservasi atau versi batch berubah sejak saldo acuan disimpan, batalkan atau tolak dokumennya lalu hitung ulang. Transaksi pelayanan tetap dapat berlangsung selama opname. Hasil di bawah reservasi aktif perlu ditindaklanjuti sebelum koreksi disetujui. Opname lama yang masih tertunda tanpa versi batch juga perlu diajukan ulang.
3. Di [Batch & recall](http://localhost:3100/supply?tab=batches), periksa dampak di **seluruh lokasi** sebelum mencatat recall. Cocokkan stok fisik, reservasi, pengiriman, pengeluaran bruto dan jumlah yang sudah dimusnahkan. Setelah recall, stok fisik tetap tercatat, pemakaian diblokir dan usulan B kembali menjadi 8. Tindak lanjuti lokasi A juga. Recall tidak dapat dibatalkan melalui pelepasan karantina.
4. Di [Pemusnahan](http://localhost:3100/supply?tab=disposals), pilih saldo B dan ajukan 3 unit dengan nomor berita acara unik, referensi saksi, alasan serta bukti. Pemeriksa lain memvalidasi dokumen. Hanya persetujuan yang mengurangi stok. Gunakan alur ini untuk persediaan non-obat karantina, recall atau kedaluwarsa di luar jumlah yang direservasi. Pemusnahan obat melalui Farmasi. Aset tetap mengikuti pengelolaan aset.
5. Pilih **Valuasi & jurnal** jika memiliki akses Finance atau buka [Opname & pemusnahan belum disetujui](http://localhost:3100/revenue/accounting?tab=inventory-valuations&status=corrections). Cocokkan nomor berita acara atau saldo acuan dan hitungan. Ajukan nilai perolehan untuk penambahan. Untuk pengurangan, periksa nilai yang dihitung sistem. Ikuti [alur pemeriksaan dan pembukuan](PANDUAN-VALUASI-PERSEDIAAN.md) sampai jurnal berstatus dibukukan.

### Hasil yang diharapkan

| Peristiwa | Fisik A | Transit | Fisik B | Dampak nilai persediaan setelah pembukuan |
| --- | ---: | ---: | ---: | --- |
| Penerimaan | 10 | 0 | 0 | +Rp100 |
| Pengiriman | 6 | 4 | 0 | Tetap |
| Penerimaan internal | 6 | 0 | 4 | Tetap |
| Opname 4 → 5 | 6 | 0 | 5 | +Rp10 berdasarkan bukti latihan |
| Opname 5 → 3 | 6 | 0 | 3 | −Rp20 |
| Opname 3 → 3 dan recall | 6 | 0 | 3 | Tetap |
| Pemusnahan di B | 6 | 0 | 0 | −Rp30 |

Hasil akhir latihan adalah **empat jurnal termasuk penerimaan**, nilai persediaan Rp60, selisih dengan buku besar Rp0 dan nol sumber tertunda. Enam unit di A tetap diblokir sampai ada tindak lanjut terpisah.

## Latihan kedua · Pengisian dari anggaran

- Gunakan barang lain tanpa pasokan dan tanpa stok. Tetapkan minimum 1 dan target 4. Buka [Perlu diisi](http://localhost:3100/supply?tab=reorder&filter=low) → **Ajukan pengisian**. Pilih pusat biaya tahun berjalan dengan sisa pagu minimal Rp100, harga satuan Rp25, nomor dan alasan. Periksa permintaan manual dan PO lain yang belum memiliki lokasi terikat.
- **Ajukan & cadangkan anggaran** membuat satu permintaan Rp100. Batas stok hanya menghasilkan usulan. Perubahan stok atau versi aturan dapat membatalkan usulan sebelum tersimpan. Muat ulang bila jumlah berubah. Target harus lebih besar dari minimum. Minimum boleh nol. Batas untuk barang berseri harus bulat.
- Ikuti [perbandingan penawaran dan pembuatan PO](PANDUAN-ANGGARAN-DAN-RETUR.md). Permintaan tahun berjalan dan PO turunannya dihitung satu kali. Permintaan tahun lalu tanpa PO tidak lagi menutup kebutuhan. Tinjau dan tutup dokumen lama sesuai kewenangan. PO terbuka tetap diperhitungkan sampai diterima atau dibatalkan.
- Pada [penerimaan PO](PANDUAN-PENGADAAN.md), lokasi harus sama dengan tujuan aturan. Jika 2 unit layak diterima, sisa PO 2 dan proyeksi tetap 4. Jika sisanya dibatalkan, proyeksi turun menjadi 2. Periksa kembali kebutuhan saat stok siap pakai mencapai 1.

## Pengujian berulang

Jalankan `node tests/t08-smoke.mjs` untuk memeriksa jalur web, API dan PostgreSQL dengan data sintetis. Jalankan `make test-procurement` untuk pengadaan, transfer, kontrol persediaan dan jurnal. Keduanya memakai basis data uji terpisah. Sebelum penggunaan operasional, validasi kewenangan, bukti, batas minimum, akun lawan dan tindak lanjut recall bersama penanggung jawab RS.
