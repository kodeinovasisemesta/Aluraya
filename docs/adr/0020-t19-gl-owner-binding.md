# ADR-0020: Fondasi perlindungan perubahan pemilik buku besar

Status: fondasi development. Tidak ada writer posting native atau pengiriman ERP dalam tahap ini.

## Konteks

Keputusan pemilik yang sudah disetujui dapat dibuka kembali sebelum pembukuan atau koneksi aktif. Setelah sumber mulai dicatat atau diserahkan kepada pemilik buku besar, perubahan tanpa rekonsiliasi berisiko memecah pencatatan. Guard harus bekerja juga bila proses pencatatan dan pembukaan kembali berjalan bersamaan.

## Keputusan

Sediakan tempat untuk mencatat ikatan pemilik per fasilitas dan sumber, yang menyimpan identitas/versi pemilik, mode, jenis sumber serta waktu. Ikatan bersifat append-only dan tidak dapat dibuat lewat endpoint pengguna atau oleh runtime pada tahap ini. Migrasi tidak membuat ikatan, posting, pengiriman, atau pilihan pemilik.

Pembukaan kembali keputusan yang memiliki ikatan ditolak. Penyimpanan ikatan dan pembukaan kembali mengunci keputusan yang sama, dan database menegakkan guard tambahan. Pembukaan kembali mensyaratkan isolasi READ COMMITTED agar pemeriksaan setelah memperoleh lock tidak memakai snapshot REPEATABLE READ yang lebih lama; implementasi writer mendatang wajib diuji terhadap aturan isolasi dan lock ini. Layar dapat menampilkan jumlah ikatan dan waktu pemeriksaan; status hanya berlaku pada saat dibaca dan transaksi perubahan tetap memeriksa ulang.

Ikatan bukan bukti mandiri bahwa posting atau pengiriman terjadi. Writer posting native atau outbox ERP yang dikembangkan nanti wajib membuktikan tindakan domain dan menulis ikatan dalam transaksi yang sama, mematuhi lock order dan menguji konkurensi, rollback serta retry. Pengiriman yang hasilnya belum pasti tetap memerlukan rekonsiliasi. Pengiriman melalui jalur yang tidak menggunakan kontrak ini tidak dilindungi oleh guard ini.

Pencabutan setelah ikatan ada, perubahan pemilik, migrasi saldo dan rekonsiliasi belum tersedia. Sebelum posting atau ERP diaktifkan, rumah sakit harus menetapkan prosedur dan pemilik proses, dan pengembang harus menguji penjagaan status jurnal/akun/periode, reversal, idempotensi, serta integrasi guard dalam transaksi sesungguhnya.
