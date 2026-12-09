# Template tinjauan master T03

Template identitas pasien T04 tersedia pada [panduan migrasi MPI](README-MPI.md), `patients.csv` dan `related-people.csv`. Template T03 di bawah tetap untuk master organisasi/staf/katalog/formularium.

CSV di direktori ini adalah **template persiapan data untuk ditinjau pemilik domain**. Aplikasi belum menyediakan endpoint unggah CSV/bulk import. Setiap baris contoh memakai data `DEMO_*` sintetis; tanggal contoh perlu disesuaikan sebelum dipakai. Jangan isi identitas pasien, password, token, secret MFA atau data payroll di berkas ini.

| Berkas | Pemilik dan pemeriksaan |
| --- | --- |
| `organization.csv` | Pengelola master memeriksa kode unik per fasilitas/jenis, hierarki parent, unit/ruang/bed, gudang dan kelas. Fasilitas mengikuti scope akun; `parent_code` dipetakan ke UUID setelah induknya tersedia. |
| `staff.csv` | HR memeriksa kode pegawai, nama/profesi, akun IAM dalam fasilitas yang sama, serta periode penugasan. `iam_email` adalah referensi untuk menemukan akun terverifikasi, bukan kredensial masuk. |
| `catalogs.csv` | Pemilik terminologi memeriksa jenis diagnosis/tindakan/pemeriksaan/satuan, code system, versi, mapping dan masa berlaku. Contoh ini bukan kode ICD atau terminologi resmi. |
| `formulary.csv` | Apoteker memeriksa sediaan, kekuatan, satuan dasar/dispense, faktor konversi desimal positif, sumber terminologi dan masa berlaku. Contoh ini bukan obat untuk pelayanan. |

Gunakan UTF-8 dengan header tetap. Kosong berarti belum diisi; jangan menuliskan string `null`. Kolom `attributes_json`/`mapping_json` harus berisi objek JSON dan diapit tanda kutip CSV bila mengandung koma atau tanda kutip. Periode organisasi/katalog/formularium memakai tanggal `YYYY-MM-DD`; penugasan staf memakai RFC3339 dengan zona waktu, misalnya `2026-11-24T08:00:00+07:00`. Akhir penugasan eksklusif. Kode bersifat stabil; koreksi master yang telah dipakai mempertahankan histori.

Urutan tinjauan dan pemasukan melalui layar admin/API yang tersedia:

1. Tetapkan fasilitas serta unit sesi IAM. Tinjau fasilitas → unit → ruang → bed; gudang dan kelas mengikuti parent fasilitas.
2. Tinjau akun IAM, lalu data staf dan penugasan. Berkas staf merangkum dua sumber input: staf (`employee_code`, `name`, `profession`, `user_id` hasil lookup IAM) dan penugasan (`staff_id`, `unit_id`, `effective_from`, `effective_until`). Data CSV tidak otomatis mengubah kedua sumber itu.
3. Tinjau katalog serta formularium sebagai draft. Petugas berbeda melakukan review sebelum versi aktif; kode, satuan, mapping dan tanggal tidak ditebak oleh importer.
4. Credential dan privilege klinis memiliki alur terpisah: dokumen → pengajuan → approver berbeda → grant tindakan/unit dengan masa berlaku dan penugasan yang sesuai. CSV staf tidak memberi privilege. Koreksi credential/grant yang disetujui memakai pencabutan beralasan dan draft pengganti.
5. Cocokkan jumlah dan referensi hasil pemasukan dengan lembar tinjauan, simpan ID/versi hasil serta bukti persetujuan. Rencana impor besar memerlukan rancangan validasi, penanganan duplikat, audit dan rekonsiliasi tersendiri.

## Seed sintetis development

Script [seed-t03.mjs](../../deploy/seed-t03.mjs) mengisi fixture JSON terkontrol melalui proxy Next.js → API, sehingga sesi, Origin, CSRF, scope fasilitas dan audit tetap dipakai. Script memakai fasilitas/unit akun saat ini, mempertahankan baris yang sudah ada, menambah staf administratif tanpa akun dan membuat katalog/formularium/SOP/konfigurasi **draft**. Script tidak membuat credential/grant klinis dan tidak menyetujui atau menimpa data.

Validasi fixture secara offline, tanpa akun, jaringan atau perubahan data:

```sh
node deploy/seed-t03.mjs --validate-only
node --test deploy/seed-t03.test.mjs
```

Untuk memasukkan fixture, jalankan stack lokal dan gunakan admin yang sudah mendaftarkan MFA. Siapkan `APP_ENV=development` (atau `test`), `ALURAYA_SEED_SYNTHETIC=1`, `SEED_ADMIN_EMAIL`, `SEED_ADMIN_PASSWORD`, dan `SEED_ADMIN_MFA_CODE` di lingkungan proses melalui prompt/secret manager lokal. Jangan menyimpan secret ke repository atau menuliskannya pada argumen command. Kemudian jalankan:

```sh
node --env-file=.env deploy/seed-t03.mjs
```

`SEED_WEB_URL` opsional, default `http://127.0.0.1:3100`; hanya origin HTTP localhost yang diterima. Gunakan origin/port yang juga tercantum pada `TRUSTED_ORIGINS` backend. Script menolak environment production, flag yang tidak eksplisit, atau admin tanpa MFA. Kode MFA bersifat sekali pakai; gunakan kode baru untuk rerun. Sesi seed dikeluarkan setelah selesai. Bila proses terputus, jalankan kembali dengan kode baru: lookup per scope/kode mempertahankan hasil sebelumnya dan melanjutkan baris yang belum ada. Konflik atau kegagalan API menghentikan proses tanpa rollback lintas modul; baris yang telah berhasil tetap tersedia untuk ditinjau.
