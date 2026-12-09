# Panduan fondasi buku besar native

Menu ini menampilkan catatan yang tersimpan dan keterkaitannya dengan jurnal serta sumber pada fasilitas yang sama. Pada tahap fondasi, sistem belum menyediakan pembuatan posting, saldo awal, reversal, rekonsiliasi atau laporan keuangan resmi. Jurnal disetujui tidak otomatis menjadi posting.

1. Masuk dengan akun Finance berizin, lalu buka **Penjamin & tarif → Mapping & akuntansi → Buku besar native**.
2. Pilih **Lihat catatan** untuk memeriksa tanggal akuntansi, sumber, jurnal, baris akun, debit dan kredit. Gunakan **Buka sumber** atau **Buka jurnal** untuk menelusuri asalnya.
3. Gunakan halaman berikutnya atau muat ulang bila diperlukan. Jika belum ada catatan, layar menampilkan keadaan kosong; migrasi tidak membuat entri otomatis.
4. Jika jurnal memiliki catatan ledger, penarikan persetujuan pra-posting tidak dapat dilakukan. Rincian memperlihatkan pembalikan terkait bila sudah ada. Pembuatan pembalikan untuk pengguna belum tersedia; penulis internal hanya diuji dengan data sintetis dan memerlukan prosedur Finance sebelum aktivasi.

## Mutasi akun per periode

Buka **Mapping & akuntansi → Mutasi akun**, lalu pilih periode yang ingin ditinjau. Ringkasan menampilkan jumlah entri dan pembalikan serta debit/kredit untuk seluruh periode, bukan hanya halaman akun yang terlihat. Pembalikan diperhitungkan pada periodenya sendiri; entri asal tetap berada pada periode asalnya.

Pilih **Lihat mutasi** pada akun untuk memeriksa baris entri dan pembalikan, lalu gunakan **Buka entri asal** untuk menelusuri sumber atau menjalankan rekonsiliasi per entri. Nama, kode dan status akun adalah kondisi katalog saat ini; akun yang sudah nonaktif tetap tercakup dalam riwayat. Waktu pemeriksaan pada ringkasan dan rincian dapat berbeda karena masing-masing dibaca terpisah.

Bila data periode tidak sesuai, laporan ditolak dan perlu ditindaklanjuti melalui rekonsiliasi; sistem tidak menyajikan total parsial. Mutasi bukan saldo awal/akhir, laporan keuangan resmi, bukti kelengkapan transaksi, atau rekonsiliasi kas/bank/ERP. Lihat [ADR-0026](adr/0026-t19-account-movements.md).

## Rekonsiliasi struktural fasilitas

Buka **Mapping & akuntansi → Rekonsiliasi fasilitas** untuk melihat progres sumber Finance `native_pending` dan temuan struktural pada fasilitas. Sumber dengan jurnal yang masih dipersiapkan merupakan antrean biasa; pembalikan dihitung sebagai bagian dari sumber yang memiliki entri, bukan ditambahkan lagi sebagai transaksi baru. Status `native_pending` sendiri tidak menentukan apakah entri sudah ada.

Gunakan filter jenis temuan dan halaman berikutnya untuk meninjau daftar. Jumlah ringkasan dan total temuan mencakup seluruh fasilitas meskipun daftar difilter. Satu objek dapat menghasilkan beberapa temuan. Buka sumber, jurnal atau entri yang tersedia; untuk pemeriksaan nominal dan snapshot secara lebih mendalam, jalankan pemeriksaan pada rincian entri. Muat ulang jika diperlukan karena data dapat berubah dan halaman dapat bergeser.

Daftar ini hanya memeriksa hubungan struktural yang tercakup; jumlah nol bukan bukti kelengkapan transaksi, saldo resmi atau rekonsiliasi kas/bank/ERP. Lihat [ADR-0025](adr/0025-t19-facility-ledger-reconciliation.md).

## Periksa rekonsiliasi satu entri

Pada rincian catatan, pilih **Periksa rekonsiliasi**. Tinjau waktu pemeriksaan dan hasil hubungan jurnal, sumber, pemilik, periode, nilai dan pembalikan. Jika ada hasil gagal, telusuri jurnal atau sumber dan tindak lanjuti sesuai kewenangan Finance. Tidak adanya pembalikan berarti kategori pembalikan tidak berlaku, bukan kesalahan. Bila pembalikan memakai periode berbeda, sistem memeriksa tanggal terhadap periode pembalikan tersebut.

Pemeriksaan hanya mencakup entri yang dipilih pada waktu tersebut; bukan saldo atau laporan resmi, bukti kelengkapan seluruh fasilitas, rekonsiliasi kas/bank/ERP maupun izin posting. Lihat [ADR-0024](adr/0024-t19-ledger-reconciliation.md).

Pembuatan posting operasional harus menulis entri, ikatan pemilik, dan audit secara atomik setelah validasi ulang. Keputusan pemilik, kebijakan akuntansi, reversal dan rekonsiliasi harus disepakati sebelum fungsi tersebut diaktifkan. Lihat [ADR-0021](adr/0021-t19-native-ledger-foundation.md).
