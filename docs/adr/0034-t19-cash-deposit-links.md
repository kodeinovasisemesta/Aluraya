# ADR-0034: Kaitan deposit tunai dan refund ke kas

Status: fondasi development; kaitan bukan saldo, posting, atau rekonsiliasi bank.

## Keputusan

Penerimaan deposit tunai yang terkonfirmasi dan refund tunai deposit dapat ditautkan berdasarkan bukti ke master kas aktif yang dipilih petugas Finance. Refund invoice dari deposit yang telah dialokasikan dapat ditautkan bila alokasi invoice/pembayaran yang sesuai terverifikasi. Kas pengeluaran dipilih terpisah dan dapat berbeda dari kas penerimaan. Penerapan deposit ke invoice (`deposit_apply`) adalah alokasi, bukan uang diterima lagi, dan tidak ditautkan sebagai penerimaan kas baru.

Sumber Billing, jenis, pihak, nominal, waktu, fasilitas, metode dan akun COA serta settlement divalidasi ulang. Satu kaitan aktif per sumber, idempotensi, audit dan pembatalan oleh reviewer berbeda tetap berlaku; histori sumber sebelumnya dipertahankan. Tampilan activity dan laporan cakupan mengenali jenis deposit, tetap memakai cutoff yang disetujui dan tidak menyimpulkan saldo atau bukti kas fisik. Penerimaan/refund digital, transfer, rekening bank dan settlement yang belum dibuat tetap di luar cakupan.

Kondisi cutoff, data awal dan kelengkapan sumber tetap harus direkonsiliasi sebelum menghitung saldo atau melakukan posting resmi. Pengujian sintetis tidak menggantikan penerimaan operasional rumah sakit.
