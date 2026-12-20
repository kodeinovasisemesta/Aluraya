# Hasil `make check` lengkap (paket 0.2)

Tanggal: 20 Desember 2026 · Commit dasar: `832ded3` (branch `staging`) · Data: sintetis

## Hasil

| Langkah | Hasil |
|---|---|
| `npm run web:lint` | lulus |
| `npm run web:typecheck` | lulus |
| `npm run web:test` | 251 tes, 251 lulus |
| `npm run web:build` | lulus |
| `node --test deploy/backup-crypto.test.mjs` | 1 tes lulus (setelah perbaikan path, lihat di bawah) |
| `node --test deploy/seed-t03.test.mjs` | 5 tes lulus |
| `node --test tests/t12-ops.test.mjs` | 11 tes lulus di Linux. Di Windows 1 tes gagal karena izin file (lihat di bawah) |
| `gofmt -l .` | tidak ada file yang perlu diformat |
| `go vet ./...` | lulus |
| `go test -race ./...` | 28 paket `ok`, 675 tes lulus, 0 dilewati, 0 gagal, 0 data race |
| Hak role runtime (`deploy/postgres/check-runtime.sql`) | lulus |

Tes Go berjalan dengan PostgreSQL dan ClamAV asli, jadi tes yang biasanya dilewati tanpa layanan itu ikut jalan, termasuk `TestRealClamAV` dan `TestClamAVINSTREAM` (berkas bersih, terinfeksi, tidak lengkap, tidak dikenal) serta semua tes integrasi database.

## Lingkungan

Laptop Windows 11 tidak punya `make` dan Go, jadi langkah-langkah di target `check` Makefile dijalankan satu per satu dengan susunan yang sama seperti CI (`.github/workflows/ci.yaml`):

- Web dan skrip Node: Node 26.15.0 langsung di Windows.
- Tes Node yang memeriksa izin file POSIX: diulang di container `aluraya-web:local` (Node 24, Linux).
- Go: container `golang:1.26.4-bookworm` dengan `-race`.
- PostgreSQL `postgres:18.7-bookworm`: database `aluraya_test` baru, role dibuat dengan `deploy/postgres/init.sql`, lalu 126 migrasi diterapkan lewat role migrator. Tes memakai role runtime.
- ClamAV `clamav/clamav:1.5.5-debian` (signature 28204), alamat lewat `TEST_CLAMAV_ADDR`.

Semua container dan jaringan uji dihapus setelah selesai. Database dan volume development tidak disentuh.

## Temuan dan perbaikan

1. **Dua tes Node gagal di Windows karena path.** `deploy/backup-crypto.test.mjs` dan `tests/t12-ops.test.mjs` memakai `new URL(...).pathname`, yang di Windows menghasilkan `/D:/...` sehingga skrip tidak ditemukan. Keduanya diganti dengan `fileURLToPath`, yang benar di semua sistem.
2. **Asersi izin `0o600` tidak bisa lulus di Windows.** Tes CLI di `tests/t12-ops.test.mjs` memastikan laporan dibuat dengan izin `0o600`. Windows tidak punya mode izin POSIX dan selalu melaporkan `0o666`. Tes itu dibiarkan ketat karena skripnya untuk server Linux, dan lulus di container Linux. Di Windows, jalankan tes ini lewat container atau CI.

## Cara mengulang di Windows tanpa `make` dan Go

Jalankan langkah web dan Node dengan `npm`/`node` seperti tabel di atas. Untuk Go, siapkan PostgreSQL dan ClamAV di satu jaringan Docker, terapkan `init.sql` dan migrasi seperti di CI, lalu jalankan:

```sh
docker run --rm --network <jaringan-uji> -v "<repo>:/src" -w /src/backend \
  -e TEST_DATABASE_URL=postgres://aluraya_runtime:<sandi-uji>@<db>:5432/aluraya_test?sslmode=disable \
  -e TEST_CLAMAV_ADDR=<clamav>:3310 \
  golang:1.26.4-bookworm sh -c 'go vet ./... && go test -race -count=1 ./...'
```
