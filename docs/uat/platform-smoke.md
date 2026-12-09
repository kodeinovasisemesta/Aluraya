# Platform HTTP smoke test

Test ini menguji jalur nyata **Next.js same-origin proxy → Go API → PostgreSQL** untuk fondasi T01/T02. Tes membuat database baru bernama `aluraya_e2e_<run>_test`, menjalankan migration, dan membuat admin sintetis melalui bootstrap sekali pakai. Tidak ada database existing yang di-reset, di-truncate, atau dihapus.

## Menjalankan

Prasyarat: Node 24, Go sesuai `backend/go.mod`, dependency npm terpasang, `.env` lokal sudah dihasilkan, dan container PostgreSQL Aluraya aktif/diinisialisasi. Untuk pemeriksaan antivirus lengkap, ClamAV lokal perlu siap di alamat `CLAMAV_ADDR`.

```sh
node tests/platform-smoke.mjs
```

Tes menjalankan API terisolasi pada `127.0.0.1:8082`, Next.js pada `127.0.0.1:3101` dengan cache `.next-smoke`, dan satu worker internal. Server/proses milik tes dihentikan setelah selesai. Port yang sudah dipakai membuat tes gagal sebelum menjalankan server; tes tidak menghentikan aplikasi lain.

Untuk meminta antivirus nyata sebagai syarat wajib:

```sh
SMOKE_REQUIRE_SCANNER=1 node tests/platform-smoke.mjs
```

Override port hanya bila dibutuhkan:

```sh
SMOKE_API_PORT=8083 SMOKE_WEB_PORT=3102 node tests/platform-smoke.mjs
```

## Yang dibuktikan

- Halaman login Next.js dapat dirender dan proxy meneruskan cookie, Origin, CSRF serta Idempotency-Key.
- Permintaan anonim, origin tidak sah dan CSRF salah ditolak backend.
- Admin harus menyelesaikan enrollment TOTP sebelum fungsi sensitif terbuka; recovery code hanya dapat digunakan sekali.
- Role viewer/clinician tidak memperoleh fungsi admin dan fasilitas di luar scope ditolak.
- Break-glass terbatas pada pasien/unit yang diminta, tidak membuka pasien lain, dan ditutup saat reviewer menolak.
- Dua enqueue dengan idempotency key sama menghasilkan satu event dan satu efek internal melalui outbox/inbox. Tidak ada pengiriman BPJS/SATUSEHAT atau mitra nyata.
- Jika ClamAV siap, file bersih dapat diunduh owner dan EICAR ditolak; file infected tidak dapat diunduh. Jika scanner tidak siap, upload gagal tertutup dan file yang belum dipindai tidak dapat diunduh; pemeriksaan clean/EICAR ditandai skip, bukan dianggap lolos.
- Menonaktifkan user dan logout mencabut sesi; perubahan administratif muncul di audit.

Password, sesi, secret TOTP, recovery code dan kunci enkripsi tidak dicetak atau ditulis oleh script. Database serta file sintetis di `work/platform-smoke-files-*` dipertahankan sebagai bukti; kredensial tes bersifat acak per run dan tidak menjadi akun default aplikasi utama. Pengelolaan bukti/retensinya dilakukan secara eksplisit, bukan melalui cleanup database otomatis.

## Batas bukti

Ini smoke HTTP platform, bukan UAT klinis, verifikasi kewenangan profesi, benchmark kapasitas, atau bukti integrasi production. Resolver MPI/privilege, modul layanan dan SSO masih mengikuti tahap pengembangan berikutnya. Review tampilan browser dilakukan terpisah; status HTTP tidak membuktikan kualitas layout visual.

## Hasil verifikasi awal — 24 November 2026

Perintah `node tests/platform-smoke.mjs` selesai dengan **10 pemeriksaan lulus, 0 skip** pada database sintetis `aluraya_e2e_1795458126721_ae3d7ff2_test`. ClamAV nyata tersedia saat run tersebut; upload bersih, penolakan EICAR dan pemblokiran download infected ikut diuji. Efek internal outbox diperiksa langsung pada database dan berjumlah satu setelah dua request dengan idempotency key sama. Tidak ada pengiriman data ke mitra eksternal.

## Verifikasi akhir setelah observability

Perintah `SMOKE_REQUIRE_SCANNER=1 node tests/platform-smoke.mjs` lulus **11 pemeriksaan, 0 skip** pada database sintetis `aluraya_e2e_1795458673276_96fce119_test`. Pemeriksaan tambahan membuktikan metrics ditolak untuk anonim/viewer, tersedia untuk admin setelah MFA, berisi counter/histogram, dan Traceparent melewati proxy dengan trace ID yang sama serta server span baru. Semua skenario sesi, scope, outbox, scan berkas dan recovery code di atas tetap lulus. Proses test terisolasi dihentikan setelah selesai.
