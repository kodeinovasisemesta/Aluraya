# ADR-0037: Bukti mutasi rekening koran manual

Status: fondasi development; belum terhubung ke bank atau menghasilkan saldo/posting.

## Keputusan

Petugas Finance mencatat baris mutasi rekening berdasarkan bukti secara manual pada master bank aktif: referensi per rekening, tanggal buku, arah, nominal, referensi bukti dan opsional kaitan sumber digital. Draft diajukan dan disetujui atau dikembalikan reviewer independen. Pembatalan draft dan pencabutan bukti yang telah disetujui disertai alasan; pencabutan memerlukan reviewer berbeda dari pihak yang menyiapkan/mengajukan/menyetujui. Histori tetap tersimpan.

Pencocokan bersifat eksplisit satu baris ke satu kaitan digital aktif pada rekening yang sama, dengan arah dan nominal identik. Tanggal buku bank tidak disamakan dengan waktu provider. Nominal yang berbeda, biaya provider atau settlement gabungan tidak dipaksakan cocok; petugas dapat menyimpan baris tanpa kaitan untuk ditindaklanjuti. Satu referensi aktif per rekening dan satu sumber digital per baris hidup ditegakkan. Baris yang telah dicabut dapat diganti dengan referensi yang sama, tanpa menghapus histori.

Kaitan digital yang dipakai baris draft, diajukan atau disetujui tidak dapat dibatalkan sampai baris dibatalkan atau dicabut. Database mempertahankan kendali ini saat permintaan bersamaan. Pencatatan adalah pernyataan dan review internal terhadap bukti yang diberikan, bukan verifikasi langsung ke bank. Tidak ada pergerakan uang, posting, perhitungan saldo atau pernyataan bahwa seluruh rekening koran sudah terekonsiliasi.
