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

# Papan perawat dan keluhan utama (A3, A4)

## Papan perawat (A3)

Menu **Klinis → Papan perawat** (alamat `/care/papan`) menampilkan papan rawat jalan yang sama, tetapi hanya untuk unit tempat perawat **sedang bertugas**. Unit bertugas diambil dari penugasan di **Keperawatan & eMAR → Penugasan**: penugasan aktif yang shift-nya sedang berjalan.

- Di atas papan tertulis unit bertugas, misalnya "Unit bertugas: DEMO Poli Penyakit Dalam".
- Bila tidak ada shift yang sedang berjalan, papan kosong dan muncul pesan "Anda sedang tidak bertugas di unit mana pun". Minta kepala ruang mencatat shift Anda.
- Filter dokter, tanggal dan pencarian sama dengan papan pendaftaran.
- Klik kartu pasien yang sudah check-in membuka **asuhan keperawatan** kunjungan itu. Menu (>) hanya berisi "Buka asuhan keperawatan". Check-in dan panggil antrean tetap di papan pendaftaran.
- Batas unit diperiksa di server (`GET /api/v1/frontdesk/outpatient-board/nurse`, izin `care.read`). Mengubah alamat atau parameter tidak membuka unit lain.

## Keluhan utama (A4)

**Saat check-in.** Di halaman check-in ada bagian **Keluhan utama**: pilih satu atau beberapa keluhan dari daftar (paling banyak 10), lalu tulis catatan bila perlu (paling banyak 500 karakter), misalnya "sejak 2 hari". Bagian ini boleh dikosongkan.

**Sesudah check-in.** Keluhan tampil di:

- Ringkasan kunjungan (pendaftaran). Petugas dengan izin `frontdesk.write` bisa menekan **Catat** atau **Perbarui** selama kunjungan masih berjalan.
- Halaman asuhan keperawatan, di bawah identitas pasien.
- Rekam medis (RME) dokter, di bawah identitas pasien.
- Kartu pasien di papan perawat. Papan pendaftaran tidak menampilkan keluhan, karena keluhan termasuk isi klinis.

Setiap perubahan disimpan sebagai **revisi baru**. Revisi lama tidak bisa diubah atau dihapus, dan setiap pencatatan masuk ke log audit (`frontdesk.chief_complaint.recorded`).

**Daftar keluhan** dikelola di **Master → Katalog klinis → Keluhan**, dengan alur draf, ajukan, setujui seperti katalog lain. Isi kolom pemetaan dengan kode SNOMED (`{"snomed":{"system":"http://snomed.info/sct","code":"…","display":"…"}}`). Kode itu ikut disalin saat keluhan dicatat, sehingga kelak bisa dikirim ke SATUSEHAT.

Daftar nyata menunggu keputusan RS (keputusan tertunda no. 6). Untuk demo lokal, isi 10 contoh sintetis dengan:

```
ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-keluhan-demo.mjs
```

Kode SNOMED dalam contoh itu wajib diperiksa ulang oleh RS sebelum dipakai.
