# ADR-0014: Fondasi master akun untuk T19

Status: implementasi development, 3 Desember 2026. Pemilik proses keuangan rumah sakit masih perlu menetapkan COA resmi, pemilik buku besar dan kebijakan akuntansi sebelum penggunaan operasional.

## Konteks

Billing dan layanan menghasilkan intent Finance berimbang yang menyimpan snapshot kode akun. Intent tersebut berstatus `native_pending`; belum ada bukti posting ke buku besar. Flowchart membutuhkan COA, jurnal dan laporan yang dapat ditelusuri, sedangkan keputusan menggunakan buku besar native Aluraya atau ERP belum disahkan.

## Keputusan

Sediakan master akun terpisah pada Finance sebagai fondasi katalog. Setiap akun milik satu fasilitas mempunyai kode unik tanpa membedakan huruf besar/kecil, nama, kategori dan saldo normal debit/kredit yang ditetapkan secara eksplisit. Saldo normal tidak dipaksakan dari kategori, sehingga akun kontra dapat dimodelkan setelah ditelaah Finance. Tidak ada COA resmi atau akun contoh yang diaktifkan otomatis.

Akun dibuat sebagai draft, diajukan, dan disetujui oleh reviewer berbeda dari pembuat, editor terakhir dan pengaju. Reviewer independen dapat mengembalikan pengajuan ke draft dengan alasan untuk dikoreksi; riwayat keputusan dan versi terdahulu tetap tersedia. Versi optimistis mencegah keputusan dari tampilan lama. Akun aktif dapat dinonaktifkan dengan alasan; kode dan riwayat tidak dihapus atau digunakan kembali. Audit mencatat aktor, fasilitas, objek dan tindakan tanpa memasukkan data pasien atau nominal. Kontrol akses API tetap berlaku meskipun tombol disembunyikan di UI.

Master ini belum dijadikan foreign key bagi mapping lama. Penerapan katalog baru tidak mengubah mapping atau snapshot intent historis, tidak memperbaiki atau memvalidasi kode lama secara diam-diam, dan tidak menyatakan jurnal telah diposting. Rekonsiliasi mapping terhadap akun, periode, review/posting, reversal, buku besar dan laporan termasuk tahap lanjutan.

## Konsekuensi

- Master akun dapat disiapkan dan ditelaah tanpa mengubah transaksi billing yang sudah berjalan.
- Penanggung jawab Finance harus menetapkan kode, klasifikasi, saldo normal, hierarki dan kebijakan akun yang sah. Penggunaan akun dalam mapping dan jurnal memerlukan aturan serta pengujian tambahan.
- Sampai pemilik GL dan periode disepakati serta alur posting diuji, intent tetap `native_pending`. Status akun aktif adalah status katalog, bukan persetujuan transaksi atau bukti pembukuan.
- Migrasi hanya menambah struktur Finance; tidak membuat akun, mereset data, memodifikasi histori atau mengaktifkan integrasi ERP.
