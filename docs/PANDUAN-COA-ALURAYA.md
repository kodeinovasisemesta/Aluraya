# Panduan master akun / COA

Master akun merupakan fondasi katalog Finance. Katalog ini belum mengubah mapping yang sudah ada, belum membukukan jurnal, dan belum menjadi COA resmi rumah sakit sampai ditetapkan pemilik proses.

## Menyiapkan dan meninjau akun

1. Masuk sebagai petugas dengan izin `finance.write`, lalu buka **Penjamin & tarif → Mapping & akuntansi → Daftar akun / COA**.
2. Pilih **Tambah akun**. Isi kode unik, nama, jenis akun dan saldo normal debit atau kredit sesuai kebijakan yang ditelaah Finance. Kode bersifat tetap setelah disimpan; saldo normal dipilih secara eksplisit sehingga akun kontra tidak dipaksa mengikuti jenisnya.
3. Simpan draft, periksa kembali, lalu pilih **Ajukan review** dan konfirmasikan. Jika draft perlu dikoreksi sebelum diajukan, gunakan **Ubah draft**.
4. Reviewer dengan izin `finance.review` yang berbeda dari pembuat, editor terakhir dan pengaju membuka akun yang diajukan. Reviewer dapat menyetujui setelah memeriksa isi, atau mengembalikannya ke draft dengan alasan agar diperbaiki. Pengajuan ulang dan keputusan berikutnya mempunyai riwayat tersendiri.
5. Jika akun aktif perlu dinonaktifkan, petugas berwenang mencatat alasan. Akun dan kode tetap tersimpan untuk penelusuran; kode tidak dapat digunakan ulang sebagai akun baru. Riwayat akun menunjukkan perubahan, keputusan dan alasan.

Untuk latihan lokal, gunakan kode dan nama yang jelas bertanda `DEMO`/`SIMULASI`, dan gunakan akun staf admin serta reviewer yang berbeda. Jangan menganggap contoh sebagai COA resmi atau mengubah mapping nyata berdasarkan latihan.

## Memeriksa mapping terhadap COA

1. Pada **Mapping & akuntansi → Mapping akun**, buka rincian mapping piutang dan pilih **Periksa COA**. Untuk mapping kas, buka **Billing & kasir → Finance → Mapping kas**, lalu periksa COA pada rincian mapping yang dipilih.
2. Periksa setiap kode. Hasil dapat menunjukkan akun aktif, draft, menunggu review, dinonaktifkan, atau kode yang belum ditemukan. Bila tersedia, nama, kategori dan saldo normal akun ditampilkan untuk ditelaah petugas Finance.
3. Gunakan **Perbarui pemeriksaan** jika katalog berubah. Hasil menunjukkan keadaan pada saat pemeriksaan; bila versi mapping berubah, buka ulang rincian. Pencocokan kode terhadap akun aktif bukan persetujuan otomatis atas jenis, saldo normal, atau kebijakan akuntansi.

## Batas penggunaan

- Pemeriksaan bersifat baca saja dan tidak mengubah atau menghalangi mapping Finance yang sudah ada. Intent lama mempertahankan snapshot historisnya; hasil pemeriksaan saat ini bukan validasi retrospektif snapshot intent.
- Status akun **aktif** berarti lolos review katalog; belum berarti jurnal dapat diposting atau ERP terhubung.
- Mode GL/ERP, hierarki COA, kebijakan validasi mapping, periode, jurnal, reversal, tutup buku dan laporan resmi mengikuti tahap T19 berikutnya serta keputusan Finance rumah sakit.
- Gunakan **Antrean posting** untuk meninjau intent yang masih `native_pending`. Lihat [panduan antrean Finance](PANDUAN-ANTREAN-FINANCE.md).
