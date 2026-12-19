# Panduan dokter jaga IGD: ambil alih dan delegasi pasien (G5)

Dokter penanggung jawab (DPJP) pasien IGD bisa berganti selama pasien masih di IGD. Ada dua cara:

- **Ambil alih**: dokter jaga mengambil pasien dari papan IGD.
- **Delegasi**: DPJP saat ini menyerahkan pasien ke dokter lain, misalnya saat pergantian jaga.

Setelah berganti, hanya DPJP baru yang bisa membuka RME, mencatat triase dan hasil akhir klinis. DPJP lama tidak lagi bisa. Dokter yang mendelegasikan langsung kembali ke papan IGD dengan pesan nama dokter tujuan.

## Siapa yang boleh

- Dokter (role Dokter) yang unit kerjanya sama dengan unit IGD pasien.
- Dokter tujuan harus punya penugasan aktif, STR/SIP yang disetujui dan kewenangan tindakan episode (misalnya `DEMO_IGD_PERIKSA`) di unit itu. Server memeriksa ini setiap kali, sama seperti saat registrasi.
- Delegasi hanya oleh DPJP saat ini atau administrator.
- Hanya episode IGD aktif yang belum punya hasil akhir klinis. Penggantian DPJP rawat inap menunggu F3.

## Papan IGD

Dokter melihat semua pasien IGD aktif di unitnya, bukan hanya pasiennya sendiri. Kolom **Dokter penanggung jawab** menunjukkan siapa yang menangani. Baris pasien Anda bertanda **Pasien Anda**.

Pada pasien dokter lain, tombol aksinya **Ambil alih** (bukan Buka). Isi alasan dan referensi bukti (sudah terisi contoh, bisa diubah), centang konfirmasi identitas, lalu **Ambil alih pasien**. Setelah itu pasien bisa dibuka dari tombol **Buka episode**.

## Delegasi dari halaman episode

DPJP membuka episode, lalu di panel **Dokter penanggung jawab** menekan **Delegasikan ke dokter lain**. Pilihan dokter hanya berisi dokter yang saat itu berwenang di unit dan tindakan episode ini. Isi alasan dan bukti, centang konfirmasi, lalu **Delegasikan**.

## Jejak

Setiap pergantian tercatat sebagai versi baru episode di tab **Riwayat lokasi & tahap** ("Diambil alih dokter jaga" atau "Didelegasikan ke dokter lain") lengkap dengan alasan, bukti, petugas dan waktu, serta di log audit. Dokter saat registrasi tetap tersimpan pada data kunjungan.

## Data demo lokal

```
ADMIN_PASSWORD=... REVIEWER_PASSWORD=... DEMO_PASSWORD=... node deploy/seed-dokter-jaga-igd.mjs
```

Skrip membuat `dokter.jaga@aluraya.local` (DEMO dr. Citra Jaga IGD) dengan STR/SIP sintetis, penugasan dan kewenangan `DEMO_IGD_PERIKSA` di unit DEMO IGD. Hanya menambah data dan aman dijalankan ulang. Coba: masuk sebagai dokter.jaga, buka **IGD & rawat inap**, ambil alih pasien dr. Andi, lalu delegasikan kembali dari halaman episode.

## Belum termasuk

- Penggantian DPJP rawat inap, konsultasi dan rawat bersama (F3).
- Jadwal jaga dokter. Saat ini yang menentukan adalah unit kerja akun dan penugasan People.
