# Waktu layanan dan laporan harian rawat jalan (Sprint 8: I1–I4)

Aluraya mencatat jam setiap tahap dari tombol yang ditekan petugas. Tahap yang tombolnya tidak ditekan ditulis **"Tidak tercatat"**. Jamnya tidak diperkirakan dan tidak bisa diisi belakangan.

| Kebutuhan | Layar | Izin |
| --- | --- | --- |
| Mencatat jam pasien tiba | **Loket hari ini**, atau menu kartu di **Papan rawat jalan** | `frontdesk.write` |
| Melihat siapa yang sedang menunggu dan sejak kapan | **Papan rawat jalan**, **Papan perawat** | `frontdesk.read`, `care.read` |
| Melihat jam setiap tahap satu pasien | Rincian kunjungan → **Waktu layanan** | Sama dengan rincian kunjungan |
| Laporan kunjungan dan lama tunggu | Mutu & regulasi → **Laporan rawat jalan** | `frontdesk.report` (sementara admin dan manajemen) |

## Yang perlu ditekan petugas

1. **Loket:** tekan **Pasien datang** begitu pasien tiba, sebelum check-in. Tombol hanya ada pada tanggal layanan dan hanya bisa ditekan sekali. Jamnya diambil dari server.
2. **Loket, perawat, dokter:** pakai **Panggil → Mulai → Selesai** di antrean. Tahap berikutnya baru mendapat nomor setelah tahap sebelumnya selesai.
3. **Farmasi dan kasir:** tidak ada tombol tambahan. Jamnya diambil dari penerimaan resep, penyerahan obat, penerbitan tagihan dan pembayaran.

Bila booking dipindah ke tanggal lain, jam datangnya dikosongkan. Catatan lamanya tetap ada di riwayat booking.

Pasien yang didaftarkan langsung tanpa booking lalu segera check-in tidak punya jam datang, kecuali tombolnya ditekan di antara kedua langkah itu. Kunjungannya terhitung tidak lengkap.

## Cara lama tunggu dihitung

| Tunggu | Dari | Sampai |
| --- | --- | --- |
| Loket | Pasien datang | Panggilan loket pertama |
| Perawat | Selesai di loket | Panggilan perawat pertama |
| Dokter | Selesai asesmen perawat | Panggilan dokter pertama |
| Farmasi | Resep dikirim dokter | Resep diterima farmasi |
| Penyiapan obat | Resep diterima farmasi | Semua obat diserahkan |
| Kasir | Tagihan terbit | Pasien membayar lunas |
| Datang sampai selesai dokter | Pasien datang | Selesai diperiksa dokter |

- Pasien yang dilewati lalu dipanggil lagi tetap memakai jam **panggilan pertama**.
- Farmasi tidak dihitung untuk kunjungan tanpa resep. Kasir tidak dihitung bila pasien tidak perlu membayar atau melunasi pada hari lain.
- Urutan jam yang tidak mungkin, misalnya dipanggil sebelum tahap sebelumnya selesai, dianggap tidak tercatat.

Di papan, lamanya mengikuti jam komputer dan diperbarui setiap 30 detik. Tidak ada warna peringatan karena batas "terlalu lama" belum ditetapkan RS (keputusan no. 30).

## Laporan harian

1. Pilih tanggal, paling lama 31 hari sekaligus.
2. Baca jumlah kunjungan, lalu rata-rata, median dan terlama untuk setiap tahap. **Median** lebih mewakili pasien pada umumnya karena tidak ditarik oleh satu pasien yang sangat lama.
3. Periksa kolom **Tidak tercatat**. Bila angkanya besar, rata-ratanya hanya mewakili sebagian pasien.
4. **Unduh CSV** menghasilkan satu baris per booking tanpa nama atau nomor rekam medis. Pemisahnya titik koma, supaya langsung terbagi per kolom di Excel berbahasa Indonesia.
5. **Cetak laporan** mencatat nomor cetak dan petugasnya ([panduan cetak](PANDUAN-CETAK.md)).

"Belum check-in" pada tanggal yang sudah lewat berarti booking itu belum ditandai batal atau tidak hadir.

## Yang belum ada

- Pengiriman ke Antrean BPJS dan SATUSEHAT. Titik waktunya sudah disiapkan; pemetaannya ada di [matriks data wajib](MATRIKS-DATA-WAJIB.md).
- Laporan untuk IGD, rawat inap dan RL.
