# ADR-0002 — Master, kewenangan staf dan tata kelola minimum

Status: diterapkan pada development T03. Tanggal: 24 November 2026.

Aluraya memerlukan referensi organisasi, tenaga dan kode layanan sebelum MPI, registrasi atau RME dibuat. T03 menambah modul dalam modular monolith yang sama, memakai Next.js/Chakra, Go/GORM serta PostgreSQL; tidak menambah service deployment terpisah.

## Kepemilikan dan batas transaksi

| Pemilik | Data | API |
| --- | --- | --- |
| Identity | Akun, sesi, role, scope dan MFA | `/api/v1/auth`, `/admin/users` |
| Master | Organisasi/lokasi dan katalog diagnosis/tindakan/pemeriksaan/satuan | `/api/v1/master` |
| Pharmacy | Formularium klinis, kekuatan/sediaan, satuan dan konversi | `/api/v1/pharmacy/formulary` |
| People | Staf, penugasan, credential dan privilege | `/api/v1/people` |
| Governance / Quality awal | SOP/template/config, snapshot dan intake laporan | `/api/v1/governance`, `/quality/cases` |

Composition root `internal/app` menghubungkan service. Validasi unit/tindakan melewati `master/api.Resolver`; validasi user aktif dan fasilitas melewati `identity/api`. Paket domain tidak menulis tabel domain lain. Validasi referensi menggunakan transaksi pemanggil dan lock bersama untuk mencegah deactivation di tengah transaksi. Domain mutation dan audit sukses di-commit dalam transaksi yang sama. Pengujian arsitektur membatasi import lintas modul ke paket kontrak `/api`.

Schema SQL 6–9 menambah `master`, `pharmacy`, `people`, `governance` dan `quality`. Role runtime tidak memiliki DELETE domain. Check/FK/unique index, optimistic version, transaksi dan trigger histori melengkapi validasi API. Perubahan tetap melalui migration baru setelah schema applied.

## Identitas, versi dan review

Master organisasi menggunakan satu ID stabil, kode unik pada scope fasilitas/jenis dan `version` monoton. Relasi induk tidak dipindah melalui PATCH. Fasilitas mengikuti facility ID akun. Unit awal dapat mengadopsi unit ID akun pemanggil bila belum terdaftar; API tidak menerima adopsi ID unit lain. Nonaktifkan anak sebelum induknya.

Katalog dan formularium memakai stream/revisi: draft → review → active → retired. Reviewer berbeda dari pembuat dan editor terakhir. Persetujuan memeriksa tanggal efektif pada zona Asia/Jakarta. Revisi baru tidak menimpa konten aktif; hanya satu revisi aktif untuk kode pada stream terkait. Konversi obat dikirim sebagai teks desimal positif dan disimpan `numeric(20,6)`, bukan floating point.

Credential/privilege memakai draft → submitted → approved → revoked, dengan reviewer berbeda dari pembuat/editor/pengaju. Koreksi record disetujui dilakukan dengan pencabutan dan draft pengganti yang merujuk pendahulu. Penugasan dan masa credential/privilege harus sesuai saat pemeriksaan. Status approved sendiri tidak berarti berlaku jika tanggal telah berakhir.

Dokumen memakai draft → submitted → approved → active → retired. Publikasi masa depan ditolak sampai efektif. Snapshot berisi proyeksi konten terbit yang stabil dan SHA-256; metadata lifecycle yang berubah tidak diklaim immutable. Revisi mengkloning konten ke draft baru. Transaksi klinis yang kelak memakai template harus menyimpan referensi revisi/hash atau snapshot konten saat digunakan; consumer tersebut belum ada pada T03.

## Otorisasi

| Role | Kemampuan T03 |
| --- | --- |
| Admin + MFA | Kelola master, staf, review, dokumen dan laporan mutu pada fasilitas akun |
| Clinician | Baca master, katalog/formularium dan dokumen terbit; periksa privilege akun sendiri; buat/baca laporan mutu sendiri |
| Viewer | Tidak memperoleh izin T03 |

Permission backend terpisah per tindakan: `master.*`, `catalog.*`, `pharmacy.*`, `people.*`, `governance.*`, `quality.*` dan `clinical.privilege.check`. UI menyesuaikan izin; API tetap menjadi penegak. Penugasan reviewer domain khusus serta policy klinis aktual ditetapkan bersama RS sebelum produksi; role admin development saat ini memegang permission administrasi tersebut.

`people/privilege-check` memeriksa akun aktif yang tertaut staf aktif, unit aktif, penugasan sekarang, credential approved yang berlaku, privilege approved yang berlaku dan tindakan aktif. Role admin tidak memberi izin klinis otomatis. Ini pemeriksaan kewenangan minimum; saat EMR dibangun, otorisasi aksi klinis harus memadukannya dengan pasien, encounter, hubungan pelayanan dan scope request. Probe platform/break-glass tidak menggantikan pemeriksaan tersebut.

Intake Quality menyimpan laporan operasional dan PIC aktif pada fasilitas yang sama. Admin mengelola lifecycle; clinician hanya melihat laporannya. PPI, klasifikasi investigasi, RCA, CAPA, eskalasi/notifikasi dan analitik mutu lengkap mengikuti T21.

## Konsekuensi dan verifikasi

T03 menyediakan master untuk T04–T10 tanpa menduplikasi identitas akun atau ledger stok/tarif. API berhalaman membatasi permintaan hingga 100 entri; UI daftar menggunakan 50 dan pilihan referensi hingga 100. Pemilihan referensi pada RS berskala besar memerlukan lookup berhalaman sebelum penerapan operasional.

SQL dan API diuji dengan PostgreSQL nyata: scoping fasilitas, CSRF/MFA, referensi induk, maker/reviewer, konflik versi/concurrency, expiry/revocation dan histori immutable. Smoke T03 menjalankan alur melalui Next proxy dan dua sesi admin MFA di database sintetis baru. Lihat `docs/uat/t03.md`. Fixture tidak berisi kode resmi/obat nyata, data pasien, credential production atau persetujuan operasional RS.
