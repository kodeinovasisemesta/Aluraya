# ADR-0039: Pencocokan gabungan sumber digital

Status: fondasi development. Pencocokan berdasarkan bukti yang dicatat dan ditinjau internal, bukan verifikasi langsung bank, saldo atau posting.

## Keputusan

Untuk bukti mutasi rekening koran yang sudah disetujui dan belum mempunyai kaitan satu-ke-satu, Finance dapat mengajukan grup yang memilih minimal dua kaitan digital aktif pada rekening yang sama. Sumber harus searah dengan mutasi dan jumlah nominalnya tepat sama menggunakan presisi desimal. Biaya provider, selisih, transaksi gabungan tanpa rincian atau konversi tidak dihitung otomatis; jangan memaksakan kecocokan.

Grup memiliki draft, pengajuan dan review independen serta histori; pembatalan atau pencabutan mengikuti kewenangan dan alasan. Anggota yang diajukan dipertahankan sebagai bukti; jika salah, gunakan pembatalan dan pengajuan baru. Klaim unik bersama mencegah satu sumber dipakai simultan oleh bukti satu-ke-satu maupun grup yang masih hidup. Selama grup hidup, pembatalan kaitan digital dan pencabutan bukti yang terlibat dilindungi transaksi; pembatalan/pencabutan grup melepas klaim tanpa menghapus histori.

Antrean pemeriksaan rekening membedakan bukti dan grup menurut statusnya, serta kaitan tanpa bukti atau grup. Nominal dan sumber diperiksa ulang sebelum tindakan; tidak ada pembayaran, settlement bank, saldo, posting atau verifikasi langsung bank yang terjadi. Koreksi, biaya, selisih dan rekonsiliasi penuh memerlukan prosedur dan implementasi tersendiri.
