# Panduan cetak: kop RS, cetak dan cetak ulang (B1)

Semua dokumen cetak di Aluraya memakai satu fondasi yang sama:

- kop RS dari master fasilitas;
- lembar siap cetak A4;
- setiap cetak dan cetak ulang diberi nomor dan tercatat di audit.

Dokumen yang sudah memakai fondasi ini:

- bukti pendaftaran rawat jalan (A4);
- label pasien (50 x 30 mm);
- tiket antrean loket (lebar 80 mm);
- invoice (A4);
- kuitansi pembayaran (A4);
- hasil laboratorium dan radiologi (A4).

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

## Mencetak label pasien

1. Buka data pasien, lalu pilih **Cetak label**. Izin yang dibutuhkan: `mpi.read`.
2. Isi jumlah label, 1 sampai 20. Bawaannya 2.
3. Tekan **Cetak label**. Satu tekan dicatat sebagai satu cetak, berikut jumlah labelnya.

Isi bawaan setiap label: nama RS, nama pasien, nomor rekam medis, jenis kelamin (L/P), tanggal lahir, dan barcode Code 128 nomor rekam medis. Bila pasien sudah digabung, label memakai identitas utama. Isi dan ukuran label masih bisa diubah nanti (keputusan tertunda no. 4).

Atur printer label ke kertas 50 x 30 mm tanpa margin. Setiap label dicetak di halamannya sendiri.

## Mencetak tiket antrean

1. Setelah check-in, buka halaman **Nomor antrean loket**.
2. Tekan **Cetak tiket**. Izin yang dibutuhkan: `frontdesk.read`.

Isi tiket: nama RS, nomor antrean, poli, dokter, dan waktu tiket. Nama pasien sengaja tidak dicetak, karena tiket bisa terlihat orang lain. Kertas tiket lebarnya 80 mm, cocok untuk printer struk.

## Mencetak invoice

1. Buka invoice di **Billing & kasir**, lalu pilih **Cetak invoice**. Izin yang dibutuhkan: `billing.read`.
2. Hanya invoice yang sudah terbit yang bisa dicetak. Draft masih bisa berubah. Invoice batal tidak lagi ditagihkan. Server menolak keduanya.

Isi invoice:
- nomor invoice, tanggal terbit, dan jatuh tempo;
- nama pasien dan nomor rekam medis;
- setiap baris tagihan dengan porsi pasien, porsi penjamin, dan jumlah;
- total;
- yang sudah dibayar dan sisa tagihan, untuk pasien dan penjamin.

Potongan dan kredit yang sudah disetujui sudah tercermin di sisa tagihan.

## Mencetak kuitansi

1. Di **Kasir**, buka pembayaran yang sudah punya kuitansi, lalu pilih **Cetak kuitansi**. Bisa juga lewat alamat `/billing/payments/{id}/kuitansi`.
2. Kuitansi baru tersedia setelah penerimaan dikonfirmasi dan nomor kuitansi terbit.

Isi kuitansi:
- nomor kuitansi;
- diterima dari: pasien dengan nomor rekam medisnya, atau penjamin;
- jumlah dalam kata (terbilang) dan dalam angka;
- keperluan: nomor invoice, atau deposit;
- cara bayar dan waktu diterima;
- tempat tanda tangan petugas kasir.

Tautan lama "Buka kwitansi terlindungi" masih ada sebagai dokumen polos tanpa kop.

## Mencetak hasil laboratorium dan radiologi

1. Buka kasus penunjang. Tombol **Cetak hasil** hanya muncul bila kasus itu punya hasil yang sudah dirilis.
2. Izin yang dibutuhkan: akses baca penunjang untuk jenis kasus itu (laboratorium atau radiologi).

Aturan cetak:
- Hanya hasil yang sudah dirilis yang bisa dicetak. Draft dan hasil yang baru divalidasi ditolak oleh server.
- Bila hasil sudah diamandemen, hanya versi rilis terbaru yang bisa dicetak. Versi lama ditolak oleh server.

Isi lembar hasil:
- nama pasien, nomor rekam medis, tanggal lahir, dan jenis kelamin;
- nomor accession, nama dan kode pemeriksaan, waktu pengamatan, dan waktu rilis;
- untuk laboratorium: tabel hasil, satuan, nilai rujukan, penanda nilai kritis, dan jenis spesimen;
- untuk radiologi: kesan atau laporan;
- metode dan interpretasi;
- keterangan amandemen bila ada;
- nama dokter validator;
- potongan kode integritas hasil.

## Ukuran kertas

Setiap dokumen membawa ukuran kertasnya sendiri:

| Dokumen | Ukuran |
|---|---|
| Bukti pendaftaran | A4, margin 12 mm |
| Label pasien | 50 x 30 mm |
| Tiket antrean | 80 x 110 mm |
| Invoice dan kuitansi | A4, margin 12 mm |
| Hasil laboratorium dan radiologi | A4, margin 12 mm |

Pada dialog cetak, pilih printer yang sesuai dan biarkan ukuran kertas "default" atau sesuai dokumen.

## Jejak audit

- Setiap cetak tercatat di tabel `audit.document_prints`: jenis dokumen, nomor urut per dokumen, jumlah salinan, petugas, dan waktu. Isi dokumen tidak disimpan.
- Setiap cetak juga menulis peristiwa audit:
  - `document.print` untuk cetak pertama;
  - `document.reprint` untuk cetak berikutnya.
- Catatan cetak tidak bisa diubah atau dihapus oleh aplikasi.
