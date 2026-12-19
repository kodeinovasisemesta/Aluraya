# Panduan papan rawat jalan: menu aksi dan jejak perjalanan (A1, A2)

Papan rawat jalan (**Pendaftaran & antrean → Papan rawat jalan**) menampilkan pasien per dokter untuk satu hari layanan. Setiap kartu pasien punya menu aksi dan jejak perjalanan kunjungan.

## Menu aksi (>)

Tombol biru di sisi kanan kartu membuka menu. Isinya hanya aksi yang boleh dilakukan akun Anda saat itu:

| Aksi | Muncul bila |
|---|---|
| Ringkasan kunjungan | Pasien sudah check-in |
| Check-in | Pasien belum datang dan akun boleh check-in (`frontdesk.write` dan `mpi.read`) |
| Panggil (nomor dan tahap antrean) | Tiket antrean terakhir pasien menunggu atau dilewati, dan akun boleh mengelola antrean (`frontdesk.queue`) |
| Detail pasien | Akun boleh membaca data pasien (`mpi.read`) |

Memanggil dari papan sama dengan memanggil dari **Antrean petugas**. Versi tiket diperiksa, dan kirim ulang tidak membuat panggilan ganda. Jika tiket sudah berubah di layar lain, muncul pesan kesalahan dan papan dimuat ulang. Bila menu tidak dibuka, klik kartu tetap membawa ke check-in atau ke ringkasan kunjungan seperti sebelumnya.

## Jejak perjalanan

Baris kecil di bawah kartu: **Daftar → Asesmen → Periksa → Penunjang → Farmasi → Bayar**. Hijau berarti selesai, oranye berarti berjalan, abu-abu berarti belum.

| Tahap | Selesai | Berjalan |
|---|---|---|
| Daftar | Pasien sudah check-in | Pasien terdaftar, belum datang |
| Asesmen | Asesmen awal keperawatan final | Asesmen masih draf |
| Periksa | Kunjungan rawat jalan diselesaikan dokter | Dokter sudah menulis dokumen atau order |
| Penunjang | Semua order lab/radiologi yang diajukan selesai dikerjakan | Ada order lab/radiologi yang belum selesai |
| Farmasi | Semua resep yang diajukan selesai | Ada resep yang belum selesai |
| Bayar | Semua invoice terbit sudah lunas | Ada invoice terbit yang belum lunas |

Jejak hanya berisi status. Isi pemeriksaan, nama order dan jumlah tagihan tidak dikirim ke papan. Penunjang, farmasi dan bayar tetap abu-abu bila memang tidak ada order atau invoice.
