# Desain UI Aluraya: "Samudra dan perak"

Tanggal: 16 Desember 2026 · Status: menunggu persetujuan

## Maksud

Tampilan staf Aluraya dirombak mengikuti dua referensi pengguna: halaman "Rekam Medis Pasien" bergaya SIMRS MediCare (sidebar gelap, kartu identitas pasien, tab klinis) dan Behance "Hospital Management System Dashboard" (kartu putih, statistik, tata letak lapang). Semua teks dalam bahasa Indonesia. UX ditingkatkan, tidak sekadar disalin. Aplikasi ini dipakai harian oleh petugas sekaligus untuk demo ke calon rumah sakit.

## Tujuan

- Tema baru "Samudra dan perak" berlaku di semua halaman (sekitar 55).
- Shell baru: sidebar biru tua, header dengan pencarian global, profil pengguna dan jam WIB.
- Lima halaman inti dirombak penuh: Ringkasan (dashboard), Data pasien, Rekam medis pasien, Pendaftaran & antrean, Papan IGD.

## Bukan tujuan

- Mengubah API, backend, izin akses atau alur bisnis.
- Merombak penuh tata letak halaman di luar lima halaman inti; halaman lain hanya berganti tema.
- Mode gelap.
- Grafik atau statistik yang belum punya sumber data di API.

## Anti-tujuan (gagal walau berjalan)

- Angka atau grafik karangan di dashboard.
- Warna merah, kuning atau hitam dipakai di luar makna bahayanya atau makna triase.
- Identitas pasien tidak terlihat saat dokter mencatat.
- Ada fitur lama yang hilang atau tersembunyi karena perombakan.

## Palet

| Peran | Nilai | Catatan |
| --- | --- | --- |
| Sidebar | `#0A2E44` | Biru tua dari logo |
| Utama (tombol, menu aktif, tautan) | `#0077A8` | 5:1 dengan teks putih |
| Utama hover/teks tegas | `#005A80` | |
| Aksen | `#0BB8E6` | Hanya di atas latar gelap atau sebagai elemen dekoratif, tidak untuk teks di atas putih (2,3:1) |
| Tint utama | `#E6F4FA` | Latar badge dan baris terpilih |
| Perak | `#A7ADB3` | Garis dekoratif dan ikon nonaktif |
| Latar halaman | `#F3F6F8` | |
| Kartu | `#FFFFFF` dengan garis `#E1E7EC` | |
| Teks | `#0F2537`; sekunder `#5B6B7A` | Sekunder 5:1 di atas latar |
| Sukses | `#15803D` di atas `#E8F5EC` | |
| Peringatan | `#B45309` di atas `#FEF3E2` | |
| Bahaya | `#B42318` di atas `#FEF3F2` | |
| Triase | Tetap seperti sekarang (ATS 1–5, Merah/Kuning/Hijau, Hitam) | Standar klinis, tidak diubah |

Huruf: Inter (dipilih pengguna 2026-12-17, menggantikan Plus Jakarta Sans), dimuat dengan `next/font/local` dari file Inter 4.1 resmi di `apps/web/src/app/fonts/` (sejak 2026-12-20, paket 0.3; sebelumnya `next/font/google`) dan fallback `Segoe UI`, sans-serif. Fitur OpenType `zero`, `cv05`, `cv08` dan `tnum` aktif agar 0/O dan l/I/1 tidak tertukar pada No. RM, NIK dan dosis. Sapaan dashboard yang dulu memakai Georgia ikut diganti.

## Cara membangunnya

Ada tiga cara yang saya pertimbangkan:

1. **Dipilih: token tema Chakra + komponen bersama, lalu lima halaman dirombak di tempat.** Palet masuk ke `theme/system.ts` sebagai token. Sekitar 366 warna hex hijau yang tertulis langsung di 94 file dipetakan ke padanannya di palet baru dengan skrip sekali jalan, jadi semua halaman ikut berganti tanpa diubah satu per satu. Komponen bersama yang baru dipakai ulang oleh lima halaman inti. Ini cara paling murah untuk sampai ke semua halaman dan tetap memakai stack yang ada.
2. **Pustaka UI terpisah lalu migrasi bertahap.** Lebih rapi jangka panjang, tetapi halaman lama tetap berwarna hijau sampai dimigrasi, sehingga tampilan campur aduk.
3. **Prototipe statis dulu, baru kode.** Bagus untuk membahas tampilan, tetapi palet dan referensi sudah jelas; langkah ini hanya menunda.

## Komponen bersama baru

Di `components/platform/`:

- `StatCard`: kartu statistik dengan ikon, label, angka dan keterangan; ada keadaan memuat dan kosong.
- `PatientHeader`: kartu identitas pasien (avatar inisial, nama, No. RM, tanggal lahir dan usia, jenis kelamin, alergi), badge jenis kunjungan/penjamin/unit, dan kotak info kunjungan (no. kunjungan, tanggal, dokter, status).
- `SectionCard`: kartu berjudul dengan ikon dan tombol aksi di kanan, pengganti `Panel` di modul EMR.
- `StatusBadge`: badge status dengan warna semantik; menggantikan `Status` yang ada di beberapa modul tanpa mengubah label.
- `Tabs` gaya garis bawah dengan ikon.

`PageIntro` tetap ada dengan tampilan baru: tombol kembali opsional, judul, remah roti, dan aksi di kanan, seperti referensi.

## Shell

- Sidebar `#0A2E44` selebar 256px berisi logo Aluraya. Kelompok menu tetap seperti sekarang dan bisa dilipat. Item aktif memakai blok `#0077A8` dengan teks putih; item lain berwarna `#B9C7D2`. Di bawah ada kartu pengguna dan tombol keluar.
- Sidebar bisa diciutkan menjadi ikon saja; pilihan ini disimpan di localStorage. Ini membantu tablet dan layar kecil.
- Header putih berisi pencarian menu (Ctrl+K, seperti sekarang), penanda lingkungan, jam WIB, dan profil (nama + role).
- Layar di bawah `lg`: menu dibuka dari tombol hamburger sebagai laci, menggantikan deretan tombol horizontal yang ada sekarang.

## Lima halaman inti

1. **Ringkasan**: sapaan dan tanggal, lalu baris `StatCard` yang hanya diisi data dari API yang sudah boleh dibaca role tersebut. Contohnya jumlah booking hari ini dan antrean dari frontdesk, serta pasien IGD aktif dan yang belum ditriase dari papan IGD. Kartu yang tidak punya izin atau sumber data tidak ditampilkan. Di bawahnya ada kisi akses cepat ke menu (seperti sekarang, dengan gaya baru) dan status sistem untuk admin.
2. **Data pasien**: kolom pencarian besar di atas, hasil dalam tabel padat (avatar inisial, nama, No. RM, tanggal lahir, aksi). Detail pasien memakai `PatientHeader`.
3. **Rekam medis pasien** (`/emr/encounters/[id]`): `PatientHeader` menempel di atas saat halaman digulir. Tab memakai ikon dan mengikuti istilah referensi: Ringkasan, SOAP, Asesmen (alergi & masalah), Order, e-Resep, Hasil penunjang, Persetujuan, Asuhan & eMAR, serta Tugas & hasil kritis. Order dan e-Resep tetap memakai komponen `Orders` yang sama dengan jenis awal berbeda. Tab Ringkasan dibagi dua kolom: kiri berisi asesmen keperawatan, tindakan cepat dan timeline dokumen; kanan berisi ringkasan alergi/masalah dan penyelesaian kunjungan. Penjaga perubahan yang belum disimpan dan pemeriksaan versi konteks tetap seperti sekarang. Worklist `/emr` memakai tabel bergaya baru.
4. **Pendaftaran & antrean** (`/frontdesk`): baris `StatCard` dari data booking hari ini, lalu tabel booking bergaya baru dengan badge status. Alur check-in tidak berubah.
5. **Papan IGD** (`/acute`): badge triase tetap memakai warna klinis, dan kartu ringkasan per kategori triase dihitung dari data papan. Chip filter dan tabel memakai gaya baru.

## Peningkatan UX yang saya usulkan

- Tombol "Sembunyikan identitas" di header untuk demo atau berbagi layar. Nama pasien disamarkan seperti di referensi ("An** Ku***"). Pengaturan ini hanya untuk tampilan dan tersimpan di localStorage.
- Sidebar yang bisa diciutkan dan laci menu di tablet.
- Keadaan memuat berupa kerangka (skeleton) dan keadaan kosong yang mengarahkan ke tindakan berikutnya.
- Fokus keyboard memakai cincin biru `#0077A8`, dan target sentuh minimal 44px di tablet.

## Batasan

- Next.js 16 punya perubahan API. Baca `node_modules/next/dist/docs/` sebelum menulis kode, sesuai `apps/web/AGENTS.md`.
- Pemetaan warna hex harus dicek ulang dengan `npm run typecheck`, `npm run lint` dan `npm test`.
- Docker sedang mati, jadi pengecekan visual dengan data asli butuh Docker Desktop menyala. Tanpa itu, pengecekan hanya sampai halaman login dan typecheck.

## Diserahkan ke pembangun

- Pemetaan rinci tiap hex lama ke hex baru, dengan prinsip abu hijau → abu biru dan hijau merek → biru utama.
- Ikon lucide untuk tiap tab dan kartu.
- Ukuran dan jarak mengikuti skala Chakra.
