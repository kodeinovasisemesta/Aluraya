# ADR-0033: Pemeriksaan cakupan sumber kas

Status: laporan development, baca saja; bukan rekonsiliasi bank atau saldo resmi.

## Keputusan

Finance dapat memeriksa settlement bermetode tunai dalam fasilitas yang snapshot mapping kasnya cocok dengan kode COA pada master kas yang dipilih. Laporan mengelompokkan sumber yang valid sebagai belum ditautkan, tertaut ke kas ini, atau tertaut ke kas lain. Sumber tunai yang jenis atau asalnya belum didukung ditandai terpisah; sumber dalam cakupan yang seharusnya didukung tetapi tidak sesuai data Billing/settlement ditandai perlu pemeriksaan. COA yang sama tidak membuktikan kas tujuan; petugas tetap harus memeriksa bukti sebelum menggunakan kaitan.

Cutoff yang disetujui mengklasifikasikan waktu kejadian sebagai sebelum atau pada/setelah; tanpa cutoff klasifikasi tidak diketahui. Setiap permintaan membaca cutoff, ringkasan seluruh sumber dalam cakupan, daftar yang difilter dan audit pada satu snapshot. Paginasi merupakan permintaan terpisah dan data dapat berubah di antaranya. Ringkasan adalah hitungan, bukan total uang atau saldo.

Cakupan tidak meliputi settlement dengan metode lain atau snapshot COA berbeda/hilang, transaksi eksternal, serta sumber yang belum pernah membentuk settlement. Laporan bukan bukti kelengkapan semua transaksi kas, saldo awal, saldo berjalan, uang fisik, posting GL atau rekonsiliasi bank. Sumber yang belum didukung perlu penanganan tersendiri. Audit gagal menolak laporan, dan tidak ada mutasi ke sumber.
