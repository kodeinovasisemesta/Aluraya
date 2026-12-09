# ADR-0029: Fondasi master Cash & Bank

Status: fondasi development; tidak mengaktifkan posting atau integrasi bank.

## Keputusan

Master kas/rekening per fasilitas menyimpan kode unik, nama, jenis, referensi akun COA dan catatan saldo awal dengan tanggal serta bukti. Data bank dibatasi pada nama bank dan empat digit terakhir rekening. Empat digit tersebut bukan identitas unik rekening; identifikasi duplikat perlu ditinjau secara manual. Tidak ada data atau saldo yang dibuat otomatis oleh migrasi.

Petugas Finance membuat draft dan mengajukan review. Reviewer berbeda dari pembuat, editor terakhir dan pengaju dapat menyetujui atau mengembalikan untuk perbaikan. Versi, riwayat dan audit disimpan; perubahan dan audit berada dalam transaksi yang sama. Pada pembuatan, perubahan, pengajuan dan persetujuan, referensi COA harus berada di fasilitas yang sama, aktif, berkategori aset dan bersaldo normal debit. Kondisi dapat berubah setelah persetujuan dan harus diperiksa kembali pada penggunaan di masa depan.

Saldo awal dan master disetujui bersama dan tidak otomatis dapat diubah setelah disetujui. Nominal nonnegatif merupakan catatan yang ditelaah, bukan jurnal, saldo berjalan, rekening koran atau bukti saldo bank. Pada tahap awal master ini belum terhubung dengan mutasi kasir, mapping kas, pembayaran atau ledger. Kaitan administratif penerimaan tunai berikutnya dijelaskan di [ADR-0030](0030-t19-cash-bank-receipt-link.md); mutasi dan posting tetap belum aktif.

## Tahap berikutnya

Koreksi atau penonaktifan master yang telah disetujui, pembukaan saldo dengan pasangan jurnal dan sumber yang direkonsiliasi, mutasi/transfer, sumber kasir, impor rekening koran dan rekonsiliasi memerlukan kebijakan serta implementasi terpisah. Sebelum penggunaan operasional, Finance harus menetapkan pemilik data, bukti, akun, kewenangan dan prosedur koreksi; uji data sintetis tidak menggantikan penerimaan rumah sakit.
