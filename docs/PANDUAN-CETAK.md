# Panduan cetak: kop RS, cetak dan cetak ulang (B1)

Semua dokumen cetak di Aluraya memakai satu fondasi yang sama:

- kop RS dari master fasilitas;
- lembar siap cetak A4;
- setiap cetak dan cetak ulang diberi nomor dan tercatat di audit.

Dokumen pertama yang memakai fondasi ini adalah **bukti pendaftaran rawat jalan**. Label pasien, tiket antrean, kuitansi dan hasil penunjang menyusul (B2 sampai B4).

## Mengisi kop RS

1. Buka **Master → Organisasi → Fasilitas** dengan akun yang punya izin `master.write`.
2. Ubah fasilitas RS, lalu isi kolom berakhiran "(kop cetak)":
   - alamat, maksimal 300 karakter;
   - telepon, maksimal 60 karakter;
   - email, maksimal 120 karakter;
   - situs web, maksimal 120 karakter;
   - nomor izin operasional, maksimal 120 karakter.
3. Simpan. Kolom yang kosong tidak dicetak.

Nama RS di kop memakai nama fasilitas. Logo belum didukung.

## Mencetak bukti pendaftaran

1. Buka ringkasan kunjungan rawat jalan, lalu pilih **Cetak bukti pendaftaran** di panel *Bukti pendaftaran*.
2. Periksa pratinjau di layar.
3. Tekan **Cetak**. Aluraya mencatat cetak lebih dulu, lalu membuka dialog cetak peramban.
   - Bila pencatatan gagal, dialog cetak tidak terbuka.
   - Hanya lembar dokumen yang tercetak. Menu dan tombol tidak ikut tercetak.
4. Tekan **Cetak ulang** untuk salinan berikutnya.

Kaki dokumen menulis "Cetak pertama" atau "Cetak ulang ke-n", nama petugas, dan waktu cetak. Membatalkan dialog cetak tetap terhitung sebagai satu cetak, karena Aluraya tidak bisa tahu apakah kertas benar-benar keluar.

Bukti pendaftaran berisi:
- nama pasien, nomor rekam medis, dan tanggal lahir;
- poli, dokter, dan waktu daftar;
- penjamin dan rujukan;
- nomor antrean.

Halaman ini membutuhkan izin `frontdesk.read`.

## Jejak audit

- Setiap cetak tercatat di tabel `audit.document_prints`: jenis dokumen, nomor urut per dokumen, petugas, dan waktu. Isi dokumen tidak disimpan.
- Setiap cetak juga menulis peristiwa audit:
  - `document.print` untuk cetak pertama;
  - `document.reprint` untuk cetak berikutnya.
- Catatan cetak tidak bisa diubah atau dihapus oleh aplikasi.
