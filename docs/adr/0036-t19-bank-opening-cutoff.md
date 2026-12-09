# ADR-0036: Cutoff saldo awal rekening bank

Status: fondasi development. Cutoff bukan settlement bank, saldo atau posting.

## Keputusan

Rekening bank aktif dapat memiliki cutoff eksplisit pada tanggal saldo awal dalam WIB dengan bukti, draft, pengajuan, review independen, versi, audit dan riwayat menggunakan lifecycle yang sama dengan kas. Cutoff disetujui belum dapat diubah atau dicabut pada tahap ini; prosedur koreksi memerlukan implementasi dan kebijakan terpisah.

Aktivitas tertaut serta pemeriksaan sumber digital membaca cutoff pada snapshot yang sama dengan data dan mengklasifikasikan waktu kejadian sumber provider: lebih awal sebagai sebelum cutoff, dan tepat pada atau setelah sebagai pada/setelah. Tanpa cutoff yang disetujui, relasi waktu tidak diketahui. Cutoff kas tidak berlaku untuk rekening bank lain.

Waktu kejadian sumber provider bukan waktu dana diterima atau dikeluarkan pada rekening koran. Klasifikasi bukan bukti transaksi sebelum cutoff tercakup saldo awal, kelengkapan sumber, settlement bank, saldo berjalan, posting GL, atau rekonsiliasi. Integrasi provider dan data rekening koran operasional harus diverifikasi terpisah.
