# Panduan antrean pencatatan keuangan

Antrean ini membantu petugas Finance menelusuri permintaan pencatatan dari biaya layanan, penerimaan dan koreksi. Data demo sebelumnya dapat dipakai untuk latihan; tidak perlu membuat pembayaran baru.

1. Masuk sebagai `admin.test@aluraya.local`, lalu buka **Penjamin & tarif → Mapping & akuntansi** atau `http://localhost:3100/revenue/accounting`.
2. Pilih **Antrean posting**. Buka **Charge & pembalikan** untuk meninjau permintaan dari biaya layanan dan pembalikannya. Pilih **Lihat intent** untuk melihat sumber, snapshot mapping, akun serta debit dan kredit. Jika memiliki izin Revenue, pilih **Lihat charge sumber** untuk menelusuri biaya asal.
3. Pilih **Penerimaan & koreksi** untuk meninjau permintaan terkait penerimaan, deposit, refund, koreksi dan penyesuaian. Pilih **Periksa baris intent**, cocokkan akun, jumlah dan sumber. Tautan invoice tersedia bila intent mempunyai invoice dan akun Anda memiliki izin Billing.
4. Di rincian intent, periksa status jurnal terkait. Jika ada jurnal aktif, buka jurnal tersebut untuk meninjau rinciannya. Jika belum ada jurnal aktif dan Anda berwenang menulis, siapkan draft dari sumber itu. Status penarikan yang masih menunggu review tetap mengikat sumber; jurnal dibatalkan atau ditarik tidak lagi mengikatnya. Hasil pemeriksaan hanya berlaku saat dimuat dan sistem tetap menolak pembuatan ganda jika ada perubahan bersamaan.
5. Kedua daftar mempunyai halaman masing-masing. Bila satu halaman penuh, periksa halaman berikutnya; jumlah yang terlihat bukan jumlah total seluruh antrean. Pembayaran dan kuitansi diperiksa pada Billing, terpisah dari intent keuangan.

## Rekonsiliasi sumber dan jurnal

Buka **Penjamin & tarif → Mapping & akuntansi → Rekonsiliasi jurnal**. Ringkasan menunjukkan jumlah seluruh sumber `native_pending` fasilitas menurut status jurnal aktif: belum ada, draft, menunggu review, disetujui untuk penelaahan, atau penarikan menunggu review. Jurnal yang dibatalkan atau ditarik tidak lagi mengikat sumber.

Gunakan filter jenis sumber dan status untuk mempersempit daftar, lalu buka sumber atau jurnal yang perlu ditindaklanjuti. Jumlah ringkasan tetap mencakup seluruh sumber fasilitas, tidak berubah mengikuti filter atau halaman. Periksa waktu pembacaan dan perbarui sebelum bekerja; hasil dapat berubah, dan urutan halaman dapat bergeser saat sumber baru ditambahkan. Status jurnal di rincian sumber diperiksa ulang sebelum menyiapkan draft.

Ringkasan ini adalah alat bantu progres, bukan saldo buku besar, laporan keuangan atau bukti kelayakan akuntansi.

**Menunggu buku besar** (`native_pending`) berarti intent tersimpan. Status tersebut belum membuktikan jurnal, buku besar atau ERP telah diposting. Tidak ada tombol posting dalam tahap ini. COA resmi, periode, pemilik buku besar, review, pembalikan dan laporan keuangan mengikuti T19 serta keputusan Finance rumah sakit.
