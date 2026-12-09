# ADR-0025: Rekonsiliasi struktural tingkat fasilitas

Status: fondasi development, baca saja. Posting dan pembalikan operasional belum diaktifkan.

## Konteks

Pemeriksaan per entri membantu menelaah satu catatan, tetapi petugas juga perlu menemukan antrean sumber dan hubungan data yang terputus pada cakupan fasilitas. Status intent `native_pending` sendiri tidak menyatakan ada atau tidaknya entri ledger.

## Keputusan

Sediakan ringkasan progres untuk sumber Finance yang berstatus `native_pending` dan daftar temuan struktural berdasarkan pemindaian balik jurnal, entri native, ikatan native dan pembalikan pada fasilitas pengguna. Ringkasan membedakan sumber tanpa jurnal, tahap persiapan jurnal, sumber yang sudah memiliki entri dan jumlah yang telah memiliki pembalikan. Pembalikan merupakan bagian dari kelompok yang memiliki entri, bukan kategori tambahan untuk dijumlahkan.

Daftar temuan mencari hubungan sumber, jurnal, ikatan, periode dan entri yang tidak cocok atau tidak ditemukan. Ikatan ERP tidak dianggap sebagai ikatan native tanpa entri. Satu objek dapat menghasilkan lebih dari satu temuan; total temuan bukan total transaksi unik. Antrean persiapan biasa bukan otomatis kesalahan. Pemeriksaan per entri tetap diperlukan untuk memeriksa rincian baris dan nilai.

Jumlah dihitung dari seluruh cakupan fasilitas, bukan hanya halaman. Filter membatasi daftar temuan; setiap permintaan membaca snapshot konsisten dan mencatat audit gagal-tertutup. Waktu menunjukkan awal pemeriksaan. Halaman yang dimuat pada waktu berbeda dapat bergeser saat data berubah.

## Batas

Ini bukan laporan saldo, bukti kelengkapan semua transaksi rumah sakit, rekonsiliasi kas/bank/ERP, validasi kebijakan akuntansi atau bukti posting/pengiriman eksternal. Tidak ada perubahan pada sumber, jurnal, entri, ikatan atau pembalikan; hasil mencakup hanya pemeriksaan struktural yang disebutkan. Posting dan reversal tetap membutuhkan mekanisme, otorisasi dan penerimaan Finance sebelum aktivasi.
