# ADR-0038: Antrean rekonsiliasi rekening bank

Status: fondasi development, bersifat baca saja.

## Keputusan

Antrean per rekening bank aktif menyatukan bukti mutasi manual dan kaitan digital aktif yang belum memiliki bukti hidup. Status membedakan bukti tanpa kaitan, bukti dengan kaitan menurut status draft/diajukan/disetujui, bukti dibatalkan atau dicabut, dan kaitan yang belum memiliki bukti. Bukti disetujui tanpa kaitan tetap belum dicocokkan. Sumber digital terkait diperiksa ulang; ketidaksesuaian harus ditindaklanjuti dan tidak ditampilkan seolah cocok terverifikasi.

Ringkasan dan halaman yang difilter dibaca pada satu snapshot per permintaan, dengan audit. Halaman berikutnya merupakan permintaan lain dan data dapat berubah. Laporan menghitung objek dalam cakupan, bukan uang/saldo; pencocokan disetujui tetap review internal atas bukti yang dicatat petugas.

Antrean tidak mencakup semua sumber digital yang belum dikaitkan ke rekening, semua mutasi bank yang belum dimasukkan, biaya, settlement gabungan, atau seluruh kondisi eksternal. Lihat pemeriksaan sumber untuk transaksi digital dengan COA yang cocok dan belum dikaitkan. Hasil bukan bukti verifikasi langsung bank, kelengkapan rekening koran, saldo, posting atau rekonsiliasi penuh.
