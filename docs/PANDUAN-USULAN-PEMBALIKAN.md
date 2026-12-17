# Panduan usulan pembalikan ledger

Usulan ini menyiapkan permintaan pembalikan untuk ditinjau. Persetujuan usulan **belum melaksanakan pembalikan atau posting**. Entri asal, jurnal, sumber dan ikatan pemilik tetap dipertahankan.

1. Petugas Finance berwenang membuka **Mapping & akuntansi → Usulan pembalikan**, atau menelusuri entri asal dari **Buku besar native**. Pilih entri yang belum dibalik dan periode pembalikan terbuka.
2. Isi tanggal pembalikan yang tidak lebih awal dari tanggal entri asal, alasan, dan referensi bukti. Jangan masukkan kata sandi atau token pada referensi bukti. Simpan draft lalu periksa kembali sebelum mengajukan review.
3. Reviewer Finance yang berbeda dari pembuat, editor terakhir dan pengaju membuka daftar usulan. Reviewer dapat menyetujui atau mengembalikan usulan dengan alasan. Histori menyimpan setiap versi dan keputusan.
4. Draft dapat dibatalkan dengan alasan. Bila usulan disetujui perlu diperbaiki dan pembalikan belum terjadi, petugas berwenang dapat membuka kembali dengan alasan, memperbaiki draft, lalu mengajukan untuk review ulang.
5. Periksa kondisi periode yang ditampilkan. Periode atau akun dapat berubah setelah persetujuan; bila periode telah dibatalkan, buka kembali usulan untuk koreksi. Persetujuan tidak menjamin pelaksanaan dapat dilakukan.

Pada rincian usulan yang disetujui, periksa **status pelaksanaan**. Jika ada catatan pelaksanaan yang cocok dengan pembalikan entri, buka entri untuk meninjau keduanya. Jika status gagal dimuat atau tidak cocok, perbarui dan tinjau sebelum mengambil tindakan. Status dapat berubah setelah dibaca; server tetap memeriksa ulang. Tidak ada tombol untuk melaksanakan pembalikan pada tahap ini.

Hanya satu usulan yang masih aktif untuk entri yang sama. Sistem memeriksa ulang kondisi dan versi pada setiap tindakan. Untuk melaksanakan pembalikan, masuk sebagai petugas pembukuan yang independen dengan izin `finance.reverse` dan MFA. Tinjau bukti dan nilai, lalu pilih **Laksanakan pembalikan**. Buka entri asal dan pembalikan untuk rekonsiliasi. Jika muncul koreksi dari Billing, gunakan jurnal koreksi sumber dan jangan mengeksekusi pembalikan manual. Lihat [ADR-0027](adr/0027-t19-reversal-proposals.md).
