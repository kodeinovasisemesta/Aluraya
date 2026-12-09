# ADR-0015: Penetapan periode akuntansi untuk T19

Status: fondasi development, 3 Desember 2026. Pemilik proses Finance perlu menerima kalender dan kebijakan resmi sebelum digunakan untuk operasional.

## Konteks

COA dan pemeriksaan mapping telah tersedia, sementara intent Finance masih `native_pending`. Jurnal yang dapat diposting akan membutuhkan periode yang jelas dan tidak bertumpang tindih. Pemilik buku besar native atau ERP, kebijakan pengakuan, serta proses tutup buku masih harus ditetapkan.

## Keputusan

Sediakan katalog periode per fasilitas dengan tanggal awal dan akhir inklusif pada kalender Asia/Jakarta. Draft ditinjau, diajukan dan disetujui oleh reviewer berbeda dari pembuat, editor terakhir dan pengaju. Reviewer independen dapat mengembalikan draft dengan alasan; riwayat dan versi terdahulu tetap ada. Versi optimistis mencegah keputusan dari data yang sudah berubah.

Periode yang disetujui berstatus terbuka sebagai **penetapan kalender**, bukan izin bahwa jurnal sudah dapat diposting. Database mencegah periode terbuka pada fasilitas yang sama memiliki tanggal yang tumpang tindih, termasuk persetujuan paralel. Periode salah dapat dibatalkan secara beralasan oleh reviewer independen; status dibatalkan berbeda dari tutup buku, dan sejarah penetapan dipertahankan.

Periode tidak dibuat otomatis, dan penetapan tidak mengubah mapping, intent atau transaksi sebelumnya. Belum ada aksi posting jurnal, tutup periode, reopen atau laporan GL pada increment ini. Sebelum posting diaktifkan, pembatalan periode harus mempunyai guard yang memeriksa jurnal dan referensi sumber yang telah dibukukan; implementasi ini tidak boleh dipakai sebagai pengganti prosedur close yang disahkan.

## Konsekuensi

- Kalender periode dapat disiapkan tanpa menambah klaim bahwa transaksi historis telah diposting.
- Finance RS menetapkan kode, kalender dan kewenangan. Tidak ada rentang atau periode resmi yang diisi secara otomatis.
- Posting, penyelesaian periode, rekonsiliasi subledger, pelaporan dan pemilik buku besar memerlukan desain serta pengujian tahap selanjutnya.
