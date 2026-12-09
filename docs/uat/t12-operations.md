# T12 — Validasi migrasi dan latihan pemulihan terisi

Tanggal: 1 Desember 2026, Asia/Jakarta. Lingkup: alat persiapan engineering, data sintetis dan database/storage terisolasi. Penerimaan data, latihan petugas, cutover dan target produksi tetap memerlukan pemilik proses RS.

## Dry run migrasi

`deploy/pilot/validate.mjs` membaca paket JSON tanpa koneksi database. Pemeriksaan meliputi format/batas, local ID/MRN/UUID target, relasi/siklus master, item/lokasi/batch, expired available, jumlah per unit, rupiah utuh, saldo pasien/penjamin/deposit, external ID namespace dan total kontrol. Nilai di atas2^53 dihitung tepat dengan integer, tanpa floating point.

Laporan deterministik memuat hash input kanonis, hash alat, hitungan/total serta lokasi/kode kesalahan. Nilai pasien dan baris sumber tidak masuk log/laporan. File keluaran0600 dibuat eksklusif; output yang sudah ada dipertahankan. `applied` dan `ready_for_apply` selalu false. Bukti operator mapping tetap `external_api_verified=false`.

Run aktual fixture sintetis (`work/t12-migration-dry-run-final.json`) lulus dengan1 pasien,4 master,1 opening stock,3 saldo finansial dan2 external mapping. Laporan SHA-256 `61b28a1400c0dae4c54b9ec9b638dcd8b2827cb9f5f56d1c2523e628e32cd723`. Ini pembuktian validator, belum impor pasien/master/saldo atau rekonsiliasi sumber→target RS. Contoh/format dan prosedur tindak lanjut terdapat di `docs/import-templates/PILOT-MIGRATION.md`.

`node --test tests/t12-ops.test.mjs` lulus11 pemeriksaan,0 skip (`work/t12-ops-tests.log`): exact/deterministic totals, duplikasi/conflict IDs tanpa nilai sumber, angka invalid, selisih kontrol, rujukan/siklus/target/expired, attestation manual, stock per unit, tuple mapping/tanggal invalid, input terbatas tanpa PHI, output eksklusif/privat serta guard recovery.

## Latihan recovery yang terisolasi

`deploy/pilot/recovery-drill.mjs` hanya menerima source database sintetis bernama generated `aluraya_t*_..._test`/`aluraya_e2e_..._test`/`aluraya_pilot_..._test`, folder file privat di bawah `work/t11-...files-*` atau `work/t12-...files-*`, acknowledgement writers-quiesced dan tujuan laporan baru di work privat. Source main/shared `aluraya`/`aluraya_test` ditolak. Target baru selalu `aluraya_restore_t12_*_test`; tidak ada reset/drop/overwrite database atau volume aplikasi.

Operator harus menghentikan seluruh writer source yang spesifik sebelum handoff. Helper menolak koneksi client source yang masih aktif, membandingkan hash/count seluruh tabel serta sequence sebelum/sesudah checkpoint, dan membandingkan kembali source file manifest. Acknowledgement bukan pengganti pembatasan akses writer atau prosedur offline produksi.

Helper mensyaratkan source berisi pasien, dokumen klinis, dispensing, stok, invoice, settlement, audit serta sekurangnya1 file clean yang metadata/hash/ukurannya cocok. Dump custom, file privat dan konfigurasi identity-key minimal dibundel dan dienkripsi melalui helper AES-GCM yang ada. Passphrase test acak tidak dicetak atau disimpan setelah drill. Plaintext scratch/config dibersihkan; arsip terenkripsi hanya menjadi bukti drill dan tidak dapat dipakai kembali tanpa passphrase.

Restore dilakukan ke database baru dan direktori file baru. Semua count/hash baris tabel, sequence, key config, file clean/quarantine serta runtime-role checks harus cocok. Report schema `deploy/pilot/report.schema.json` membedakan hasil dry run dan recovery, serta menandai `app_access_verified=false` dan `production_rpo_rto_verified=false`: akses aplikasi terotorisasi setelah restore masih perlu dibuktikan terpisah.

```sh
node deploy/pilot/recovery-drill.mjs \
  --source-db aluraya_t12_TIMESTAMP_HEX_test \
  --files-dir /absolute/path/aluraya/work/t12-smoke-files-UNIQUE \
  --writers-quiesced \
  --output work/pilot-recovery-report-baru.json
```

Nama pada command adalah placeholder dan harus diganti dengan handoff sintetis aktual. Main stack dan writer lain tidak dihentikan oleh helper. Jangan gunakan drill di atas sebagai target RPO/RTO, PITR, HA, backup offsite atau bukti pemulihan data RS nyata.

### Hasil recovery aktual

Run aktual lulus pada source `aluraya_t12_1796061040900_eec87c5b_test` setelah seluruh writer source berhenti dan jumlah koneksi client teramati0. Target baru `aluraya_restore_t12_1796061248794_3ff2667f_test` serta storage `work/t12-recovery-5npWS9/restored-files` dipertahankan untuk pemeriksaan. Tidak ada database/file volume utama yang ditimpa atau layanan utama yang dihentikan.

Seluruh 138 tabel mempunyai count dan hash baris yang sama sebelum dump, sesudah checkpoint, dan setelah restore. Sequence cocok. Source berisi pasien, dokumen final/addendum RME dan task, dispensing/retur, stok, invoice/pembayaran/refund, packet/respons klaim, intent Finance serta audit. Satu file clean yang diunggah melalui aplikasi dan scanner nyata dipulihkan ke storage baru; ukuran/hash cocok dengan metadata yang direstore. Konfigurasi identity-key minimal lolos roundtrip enkripsi/dekripsi tanpa menampilkan nilainya. Runtime-role check lulus pada target.

| Sampel tabel | Jumlah source = target pada checkpoint |
| --- | --- |
| Migration history | 30 |
| MPI pasien | 3 |
| Dokumen RME / task | 2 / 6 |
| Line dispensing | 5 |
| Movement stok / saldo | 9 / 3 |
| Invoice / receipt | 6 / 4 |
| Kasus klaim | 2 |
| Settlement Finance | 13 |
| Audit | 1.107 |

Laporan aktual `work/t12-recovery-drill.json` memiliki SHA-256 `c4b7594b41f0121322f495aad6fb2314ba8580a7be371f77dcc32686cb2b9920`; log aman `work/t12-recovery-drill.log`. Total run lokal 4,755 detik, mencakup persiapan/bundle/restore/comparison. Angka tersebut adalah pengamatan development pada fixture kecil, belum ukuran workload produksi atau target RTO. Plaintext scratch dibersihkan; passphrase test tidak disimpan, sehingga arsip terenkripsi yang dipertahankan hanya bukti drill dan bukan backup operasional siap pakai.

Report checkpoint sengaja mempertahankan `app_access_verified=false`. Pemeriksaan aplikasi berikutnya dijalankan terpisah melalui `tests/t12-restore-access.mjs` dan lulus 7 kelompok: schema/API ready, anonymous401, dua login/MFA pada instance target, download privat dengan SHA-256 yang sama, katalog/runtime pilot schema30, revocation akun target yang menolak sesi lama, serta akun source tetap aktif. Bukti `work/t12-restored-access-report.json` dengan SHA-256 `2976eb99b8d0682d18cf5a64f720aa97e2bf143f296c6ab45f2d523e84218ded` dan log `work/t12-restored-access.log`; API target pada8095 telah berhenti dan fixture credential privat dihapus. Pemeriksaan akses menulis audit/sesi pada target setelah checkpoint, sehingga count/hash checkpoint dipertahankan sebagai bukti historis dan tidak ditulis ulang mengikuti efek pengujian akses. Akses RME melalui role/proses klinis target belum menjadi bagian dari tujuh kelompok akses file ini; keutuhan row/hash klinis dibuktikan pada checkpoint terpisah di atas.

## Regresi platform dan master

Run pada sumber T12 lulus21 kelompok HTTP: platform11/11 dengan ClamAV nyata dan0 skip pada `aluraya_e2e_1796060981893_75a674d4_test`, serta T03 10/10 pada `aluraya_t03_1796060981895_79608210_test`. Query baca setelah run membuktikan kedua database mempunyai30 migration/versi maksimum30. Log: `work/t12-regression-platform.log` dan `work/t12-regression-t03.log`.

Platform menguji origin/CSRF/MFA/scope, metrics/trace, break-glass, file/scanner dan audit. T03 mencakup master/People/governance/Quality, seed sintetis terotorisasi dua kali tanpa overwrite dan tes integrasi domain. Masing-masing memakai proses/database baru; API/web pengujian telah berhenti dan layanan utama tetap berjalan. Hasil ini merupakan regresi engineering, belum penerimaan RS.

## Operasi, latihan dan gate RS

Panduan `docs/import-templates/PILOT-CUTOVER-TRAINING.md` menyediakan skenario per role, catatan latihan, PIC/kontak bantuan, scope/cutover, input downtime, rekonsiliasi dan penghentian pilot. Dokumen ini tidak membuat daftar hadir, persetujuan RS, verifikasi integrasi production atau aktivasi unit secara otomatis.

Laporan engineering dan hash dapat menjadi reference evidence gate migration/restore pada paket pilot, dengan review pengguna berbeda. Origin serta scope harus sesuai; hasil latihan engineering tidak diganti menjadi attestation RS/mitra. Load/restart-worker, akses end to end dan otorisasi file setelah restore dicatat pada run terpisah dengan provenance aktual. Kesiapan operational_pilot tetap dinilai dari scope, evidence yang berlaku, dependency runtime, issue dan persetujuan nyata.
