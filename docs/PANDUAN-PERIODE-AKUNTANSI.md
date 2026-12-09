# Panduan penetapan periode akuntansi

Periode yang disetujui adalah penetapan kalender Finance. Fitur ini belum membuka kemampuan posting jurnal atau melakukan tutup buku. Kalender, penanggung jawab, pemilik GL dan kebijakan resmi perlu ditetapkan Finance rumah sakit.

## Membuat dan meninjau periode

1. Masuk sebagai petugas dengan izin `finance.write`, lalu buka **Penjamin & tarif → Mapping & akuntansi → Periode akuntansi**.
2. Buat draft dengan kode unik, nama serta tanggal awal dan tanggal akhir. Kedua tanggal inklusif pada kalender Asia/Jakarta: misalnya periode 1–31 Januari mencakup seluruh tanggal 1 dan 31 Januari; periode berikutnya boleh dimulai 1 Februari.
3. Periksa dan ajukan draft. Reviewer dengan izin `finance.review` yang berbeda dari pembuat, editor terakhir dan pengaju dapat menyetujui penetapan atau mengembalikannya dengan alasan untuk diperbaiki dan diajukan kembali.
4. Persetujuan ditolak jika ada periode terbuka lain pada fasilitas yang sama dengan tanggal yang tumpang tindih. Periksa tanggal sumber dan ulangi proses sesuai kebutuhan. Keputusan menggunakan versi yang sudah berubah juga ditolak; muat ulang sebelum melanjutkan.
5. Jika penetapan terbuka keliru, reviewer independen dapat membatalkannya dengan alasan. Tindakan ini **bukan tutup buku**; kode, keputusan dan riwayat tetap tersimpan. Untuk latihan gunakan data bertanda `DEMO` atau `SIMULASI`.

## Batas implementasi

Tidak ada periode resmi yang dibuat otomatis. Penetapan periode tidak mengubah COA, mapping, intent atau transaksi sebelumnya. Intent masih berstatus `native_pending`; akun, jurnal, laporan buku besar, closing dan reopen resmi belum dihasilkan oleh fitur ini.

Periode tidak dapat dibatalkan selama masih dirujuk jurnal draft, diajukan, disetujui atau menunggu review penarikan. Draft dapat dibatalkan dengan alasan. Jurnal yang disetujui dapat diajukan untuk penarikan persetujuan dan ditelaah reviewer independen; setelah penarikan disetujui, jurnal tersebut tidak lagi menahan periode. Lihat [panduan jurnal](PANDUAN-JURNAL-DRAFT.md). Sebelum posting jurnal diaktifkan, guard pembatalan juga harus mencakup jurnal dan referensi yang telah dibukukan. Prosedur close dan reopen yang disahkan Finance memerlukan desain dan pengujian terpisah.
