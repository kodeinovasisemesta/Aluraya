# ADR-0031: Kaitan refund tunai dan daftar aktivitas kas parsial

Status: fondasi development. Kaitan adalah atribusi administratif dan belum merupakan mutasi buku kas resmi, saldo, posting, atau rekonsiliasi bank.

## Keputusan

Finance dapat menautkan refund tunai yang telah dikonfirmasi kepada master kas pengeluaran secara eksplisit berdasarkan bukti. Kas pengeluaran dapat berbeda dari kas penerimaan. Cakupan awal hanya refund invoice yang pembayaran asalnya merupakan pembayaran invoice langsung; pembayaran asal dapat tunai atau digital. Refund deposit, termasuk refund dari deposit yang dialokasikan ke invoice, tidak termasuk.

Pada transaksi yang sama sistem memeriksa fasilitas, identitas refund, pembayaran dan invoice, status konfirmasi, pihak, jumlah, waktu kejadian, metode, mata uang, COA kas yang aktif serta baris kredit dan snapshot settlement. Satu settlement memiliki paling banyak satu kaitan aktif; permintaan diulang dengan aman dan audit gagal membatalkan transaksi. Reviewer berbeda dapat membatalkan kaitan dengan alasan; histori dipertahankan.

Daftar aktivitas menggabungkan kaitan penerimaan dan refund yang aktif pada satu snapshot, memeriksa kembali sumber untuk halaman yang dibaca dan menautkan sumber/jurnal bila tersedia. Nominal ditampilkan per kejadian tanpa saldo maupun jumlah bersih; daftar tidak mencakup semua pembayaran, deposit, transfer, rekening bank atau sumber yang belum ditautkan. Pembatalan menghilangkan kaitan dari aktivitas aktif, tetapi riwayat tetap tersedia. Tidak menyimpulkan cutoff saldo awal, uang fisik, posting GL atau settlement bank.

## Kelanjutan

Cutoff saldo awal dan aturan koreksi/late entry perlu ditetapkan serta disahkan; kemudian pengembangan dapat mencakup sumber yang belum ditautkan, deposit, digital, transfer, rekonsiliasi dan posting sesuai kebijakan rumah sakit. Pengujian sintetis bukan penerimaan operasional RS.
