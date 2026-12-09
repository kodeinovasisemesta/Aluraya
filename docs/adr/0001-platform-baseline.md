# ADR-0001 — Fondasi Aluraya development

Status: diterapkan untuk development, 24 November 2026. Baseline operasional RS pada T00 masih perlu dilengkapi bersama pemilik proses.

## Keputusan

- Monorepo npm workspaces dengan Next.js 16.4.6, React 19.3.1, Chakra UI 3.38.0 dan Emotion 11.14.0. Dependency dan lockfile dikunci.
- Go 1.26.4, GORM dan driver PostgreSQL dikunci melalui `go.mod/go.sum`. Satu composition root memasang API identity/audit/files/outbox; worker menggunakan codebase yang sama.
- PostgreSQL 18.7 development memakai role bootstrap, migrator dan runtime terpisah. Runtime tidak memiliki DDL atau kemampuan update/delete audit. Migration runner memakai advisory lock/checksum, bukan AutoMigrate saat startup.
- Web berkomunikasi melalui proxy same-origin dengan allowlist route, batas body dan timeout; Cookie sesi serta Origin/CSRF diteruskan secara terbatas. Secret dan DSN tetap di server.
- Rendering privat menggunakan no-store; status dan isi daftar bersumber dari backend. Server memeriksa sesi setiap akses; UI bukan batas otorisasi.
- Web development pada port 3100 untuk menghindari port 3000 yang digunakan aplikasi lain. API pada 8080 dan database pada 5440. Port dipublikasikan hanya pada loopback.
- MFA TOTP dipakai untuk administrator; SSO menjadi adapter berikutnya. Kunci enkripsi MFA dibuat acak pada konfigurasi lokal; bootstrap admin tidak menyediakan credential default.
- File privat di volume/filesystem, karantina dan ClamAV INSTREAM; gagal scan berarti tidak dapat diunduh. Tidak ada URL storage publik atau grant portal nyata pada tahap ini.
- Outbox/inbox PostgreSQL memakai delivery at least once dan deduplikasi. Hanya consumer internal tanpa pengiriman mitra yang dipasang.
- Backup development offline terenkripsi mencakup database, objek/file dan konfigurasi. Production PITR/HA/offsite retention memerlukan implementasi operasional berikutnya.

## Batas scope

Identity clinician/viewer/admin merupakan role platform. Scope probe/break-glass memakai identifier sintetis dan secara eksplisit tidak menyatakan privilege klinis telah diperiksa. Belum ada MPI, relasi tim perawatan, pasien, rekam medis atau konektor BPJS/SATUSEHAT production.

Dokumen BRS/roadmap tetap menjadi target. T00 pilihan layanan, PIC, kontrak penjamin, model privilege dan kondisi data lama belum dapat diisi dari kode. T01 dan irisan T02 ini menyediakan implementasi konkret untuk review dan pengembangan berikutnya.

## Referensi teknis

- [Next.js installation](https://nextjs.org/docs/app/getting-started/installation) dan [data security](https://nextjs.org/docs/app/guides/data-security).
- [Chakra UI Next.js App Router](https://chakra-ui.com/docs/get-started/frameworks/next-app). Build memakai Webpack untuk kompatibilitas Emotion pada panduan tersebut.
- [GORM transactions](https://gorm.io/docs/transactions.html) dan [PostgreSQL privileges](https://www.postgresql.org/docs/current/ddl-priv.html).
