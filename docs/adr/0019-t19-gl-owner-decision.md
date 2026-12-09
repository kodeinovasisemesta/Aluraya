# ADR-0019: Keputusan pemilik buku besar

Status: fondasi development. Penetapan resmi dan prosedur operasional tetap memerlukan penerimaan Finance rumah sakit.

## Konteks

Alur Aluraya membutuhkan tepat satu pemilik buku besar resmi per fasilitas: Aluraya native atau ERP. Memilih keduanya sekaligus berisiko menghasilkan dua pencatatan resmi. Tahap T19-01 mensyaratkan keputusan ini sebelum posting disiapkan.

## Keputusan

Simpan satu catatan keputusan per fasilitas, tanpa nilai awal. Petugas membuat dan mengajukan draft berisi pilihan, alasan dan referensi bukti; reviewer yang berbeda dari pembuat, editor terakhir dan pengaju dapat menyetujui atau mengembalikan draft. Perubahan, keputusan dan pembacaan yang relevan dicatat dalam histori dan audit; konflik versi ditolak. Referensi bukti adalah keterangan, bukan tempat menyimpan kredensial ERP.

Bila keputusan yang sudah disetujui keliru, reviewer yang berbeda dari reviewer sebelumnya dapat mencabut penetapan dengan alasan sehingga kembali menjadi draft. Riwayat penetapan tetap tersedia. Pilihan baru memerlukan pengajuan dan review lagi. Mekanisme ini hanya dirancang untuk kondisi saat belum ada posting atau koneksi aktif. Sebelum fitur posting atau koneksi ERP diaktifkan, proses pencabutan dan perubahan owner wajib diberi guard berdasarkan kondisi posting/koneksi serta prosedur migrasi dan rekonsiliasi yang disetujui.

Keputusan yang disetujui mencatat pilihan untuk ditindaklanjuti. Ia tidak mengaktifkan posting, menjamin kesiapan ERP, menetapkan COA/kebijakan pengakuan, mengirim data, atau menyatakan rumah sakit telah menerima implementasi. Tidak ada perubahan pada intent, jurnal, kas, stok atau sumber transaksi.
