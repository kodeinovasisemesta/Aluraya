# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Petugas rumah sakit yang memakai Aluraya sepanjang shift:

- **Petugas loket, pendaftaran dan kasir** di PC kantor. Pekerjaan cepat dan berulang: cari pasien, daftarkan, terbitkan antrean, terima pembayaran.
- **Dokter dan perawat** di poli, IGD dan bangsal. Mereka sering berpindah tempat dan kadang memakai tablet saat visite. Pekerjaannya mencatat SOAP, asesmen, order, e-resep, triase, asuhan dan eMAR.
- **Manajemen** yang melihat ringkasan, laporan dan mutu.

Aluraya juga dipakai sebagai bahan demo untuk calon rumah sakit, jadi tampilannya harus meyakinkan tanpa mengorbankan kecepatan kerja harian.

## Product Purpose

Aluraya HIS adalah SIMRS modular yang menyatukan alur layanan rumah sakit, mulai dari kedatangan pasien, layanan klinis dan penunjang, sampai tagihan dan pelaporan, dalam satu platform yang aman. Ukuran keberhasilannya: petugas menyelesaikan tugas dengan sedikit klik dan tanpa salah pasien.

## Positioning

"Menyatukan alur layanan kesehatan." Satu alur dari kedatangan sampai pelaporan, dengan identitas pasien, kewenangan dan jejak audit yang menyertai setiap catatan.

## Operating Context

- Berjalan di rumah sakit Indonesia, dengan integrasi SATUSEHAT dan BPJS. Zona waktu WIB.
- Rekam medis, triase IGD (ATS 5 tingkat + Hitam), ADT/bed, farmasi, laboratorium, radiologi, billing, klaim dan akuntansi.
- Hak akses berbasis role dan permission. Menu hanya menampilkan yang boleh dibuka, dan server tetap memeriksa setiap akses.

## Capabilities and Constraints

- Stack: Next.js 16 (App Router) + Chakra UI v3 + lucide-react di `apps/web`; backend Go dan PostgreSQL.
- Semua teks antarmuka dalam bahasa Indonesia. Istilah teknis (FHIR, HIS) hanya bila audiens profesional membutuhkannya.
- Data development bersifat sintetis. Jangan menampilkan angka, grafik atau statistik yang tidak berasal dari API.
- Belum ada foto pasien di data. Avatar pasien memakai inisial.

## Brand Commitments

- Nama: **Aluraya** (produk Aluraya HIS), selalu satu kata dengan huruf kapital di awal. Lihat `brand-aluraya.md` di akar repo.
- Rumah sakit klien pertama: PT. Ratna Timur Tumarendem. Logonya biru cyan ke biru tua dengan aksen perak, dan menjadi dasar palet "Samudra dan perak" yang dipilih pengguna pada 16 Desember 2026.
- Nilai merek: terpercaya, terhubung, tertata, berpusat pada pasien.

## Evidence on Hand

- Referensi tampilan dari pengguna: tangkapan layar "Rekam Medis Pasien" bergaya SIMRS MediCare, dan Behance "Hospital Management System Dashboard" oleh Prajaktaa Parate.
- Tidak ada testimoni, angka kinerja atau data pasien nyata yang boleh ditampilkan.

## Product Principles

1. Pasien yang benar terlebih dahulu: identitas pasien dan konteks kunjungan selalu terlihat sebelum pencatatan atau order.
2. Cepat untuk pekerjaan berulang: tindakan utama sekali klik, pencarian menu dengan Ctrl+K, tabel padat dan mudah dipindai.
3. Jujur terhadap data: kosong berarti kosong; tidak ada angka atau grafik karangan.
4. Status klinis tidak boleh tertukar: warna triase dan bahaya hanya dipakai untuk maknanya.

## Accessibility & Inclusion

Kontras teks minimal WCAG AA 4.5:1, fokus keyboard terlihat, target sentuh minimal 44px untuk tablet, dan makna tidak hanya disampaikan lewat warna.
