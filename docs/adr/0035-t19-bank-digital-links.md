# ADR-0035: Kaitan pembayaran digital ke master bank

Status: fondasi development; kaitan bukan settlement bank, saldo atau posting.

## Keputusan

Penerimaan digital dan refund digital yang telah dikonfirmasi Billing melalui adapter provider dapat ditautkan oleh Finance ke master bank aktif yang dipilih secara eksplisit berdasarkan bukti. Cakupan mencakup invoice dan deposit serta refund yang memiliki sumber dan alokasi yang valid. Hasil pending, unknown, gagal, atau tanpa bukti provider yang diperlukan tidak menjadi kandidat terkonfirmasi. Penggunaan deposit pada invoice bukan penerimaan kedua.

Pemeriksaan sumber mengikat fasilitas, payment/refund, invoice atau alokasi, nominal, waktu, pihak, status, bukti provider, snapshot akun bank dan baris settlement. Kaitan unik/idempotent dan audit atomik; reviewer berbeda dapat membatalkan dengan alasan, dengan histori. Penggunaan kembali kode COA pada beberapa master tidak menentukan rekening yang benar. Cash dan digital memiliki cakupan terpisah sesuai master; kaitan tidak melakukan transfer dana.

Aktivitas dan cakupan rekening bank tidak mempunyai cutoff yang disetujui pada tahap ini; klasifikasi waktunya tidak diketahui. Belum ada saldo rekening, data rekening koran atau bukti dana telah diterima bank. Adapter gateway produksi belum dinyatakan aktif atau terverifikasi oleh fitur ini. Tidak ada posting GL atau rekonsiliasi otomatis.
