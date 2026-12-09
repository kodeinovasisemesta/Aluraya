# ADR-0004 — Harga berversi, charge dan intent akuntansi

Tanggal: 24 November 2026. Scope: T05 development dengan data sintetis. Status: keputusan engineering yang harus ditelaah pemilik Revenue/Finance RS sebelum operasional. Keputusan ini tidak menetapkan tarif RS, kepesertaan penjamin, pengakuan pendapatan atau aturan klaim BPJS.

## Pemilik data dan arsitektur

Modular monolith tetap dipakai. Revenue memiliki penjamin, kontrak, tarif, paket, quote dan ledger charge; Finance memiliki account mapping serta intent akuntansi. Kelas/ruang dan katalog klinis dimiliki Master, obat dimiliki Pharmacy, identitas pasien dimiliki MPI. Modul mengakses kontrak `*/api` milik pemilik data; tidak menulis tabel domain lain. Root composition di `internal/app` memasang adapter dan dependency.

Next.js + Chakra UI menyediakan `/revenue`, `/revenue/quote`, `/revenue/charges`, detail charge dan `/revenue/accounting`. Next proxy hanya meneruskan route yang disetujui. Go + GORM memakai transaksi PostgreSQL yang sama untuk perubahan domain, pemakaian referensi MPI, ledger, intent Finance dan audit. Skema dipasang melalui migration 12–15 dengan role migrator; runtime tidak mendapat UPDATE/DELETE atas ledger dan intent.

```mermaid
flowchart LR
  UI[Next.js + Chakra UI] --> Proxy[Proxy allowlist + sesi / CSRF]
  Proxy --> IAM[Go Identity: fasilitas + izin + MFA]
  IAM --> Revenue[Revenue: master / quote / charge / reversal]
  Master[Master + Pharmacy owner API] --> Revenue
  Revenue --> MPI[MPI reference-use + snapshot minimum]
  Revenue --> Finance[Finance recorder: native_pending]
  Revenue --> Audit[Audit append-only]
  MPI --> TX[(Satu transaksi PostgreSQL)]
  Finance --> TX
  Audit --> TX
```

Konsumen klinis berikutnya memakai `revenue/api.Recorder` di dalam transaksi domainnya. API tersebut memerlukan transaksi SQL yang sebenarnya; objek `*gorm.DB` biasa ditolak. Setiap error diteruskan agar seluruh perubahan dibatalkan. Hook MPI mengunci penggunaan referensi sebelum resolusi/snapshot, sehingga controlled recovery MPI dapat mengetahui binding finansial yang sudah tercatat. UUID fasilitas/actor dinormalisasi sebelum kunci transaksi; source claim memakai row lock agar permintaan paralel untuk pasien berbeda tetap terproteksi.

## Representasi dan urutan perhitungan

Uang, quantity dan persentase memakai JSON string desimal dengan maksimal empat angka pecahan, finite bounded `numeric(20,4)` pada database dan integer berskala empat berbasis `math/big.Int` di Go. Nilai uang tidak melewati float JavaScript/Go. Pemilihan `numeric` untuk nilai tepat mengikuti [dokumentasi PostgreSQL 18](https://www.postgresql.org/docs/18/datatype-numeric.html); operasi integer presisi arbitrer tersedia pada [pustaka standar Go math/big](https://pkg.go.dev/math/big). Ketepatan dan batas implementasi lokal dibuktikan oleh tes Decimal4 serta database, bukan oleh pemilihan tipe saja.

Baseline hanya mendukung IDR dengan policy `IDR_HALF_UP_4DP_WHOLE_IDR_PER_QUOTE_V1`:

1. Harga satuan × quantity dibulatkan half-up ke empat angka pecahan menjadi bruto.
2. Bruto × persentase diskon / 100 dibulatkan ke empat angka pecahan; batasi dengan cap diskon dan bruto.
3. Bruto − diskon menjadi neto sebelum pembulatan.
4. Neto sebelum pembulatan × persentase tanggungan / 100 dibulatkan ke empat angka pecahan; batasi dengan cap tanggungan dan neto tersebut.
5. Neto serta bagian penjamin dibulatkan half-up menjadi rupiah utuh; bagian penjamin dibatasi neto akhir. Bagian pasien = neto akhir − bagian penjamin.
6. Penyesuaian pembulatan = neto akhir − neto sebelum pembulatan. Pasien + penjamin selalu sama dengan neto akhir.

Cap diskon/tanggungan harus rupiah utuh; `"1000.0000"` sah, `"1000.50"` ditolak. Cap berlaku **per quote**; belum ada akumulasi manfaat per kunjungan/tahun. Persentase 0–100, harga nonnegatif, quantity positif; paket memerlukan quantity bulat. Overflow, exponent, separator ribuan, JSON number, NaN dan Infinity ditolak. Antarmuka memakai format lokal hanya saat menampilkan; input contoh `125000.50`.

Contoh sintetis: `200.5000 × 3 = 601.5000`; diskon 10% dengan cap 20 menghasilkan diskon 20 dan neto 581.5000; pertanggungan 80% dengan cap 100 menghasilkan bagian penjamin 100. Setelah pembulatan, neto 582, pasien 482, penjamin 100 dan adjustment 0.5000. Ini contoh uji, bukan rekomendasi tarif RS.

## Versi harga dan snapshot

Kontrak/tarif/paket melewati draft → submitted → active; reviewer berbeda dari pembuat, editor terakhir dan pengaju. PATCH memakai optimistic version. Isi yang disetujui tidak dapat diubah; revisi membuat UUID baru dalam lineage yang sama. Business key lineage dikunci. Persetujuan menolak overlap lineage yang bersaing untuk key yang sama.

Tanggal memakai kalender Asia/Jakarta. `effective_until` inklusif. Saat revisi pengganti disetujui, versi lama memperoleh lifecycle `superseded_from` yang eksklusif; konten dan harga lamanya dipertahankan. Versi pengganti mulai setelah awal pendahulunya dan tidak boleh melakukan cutover sebelum hari persetujuan. Versi retired tetap eligible untuk kejadian sebelum cutover; versi mendatang belum dipakai lebih awal. Celah tanggal menghasilkan penolakan, bukan tebakan harga.

Pemilihan otomatis mencari tariff exact/default contract lalu exact/default class, dengan prioritas kontrak spesifik sebelum kelas spesifik. Tariff ID eksplisit tetap harus cocok dengan kelas, kontrak dan tanggal. Kontrak menentukan penjamin; penjamin yang dikirim eksplisit harus konsisten. Penjamin selain self-pay memerlukan kontrak yang valid. Lookup layanan dan kelas memeriksa fasilitas melalui API pemiliknya; obat memakai konversi sumber enam desimal tanpa kehilangan digit.

Quote immutable menyimpan policy, seluruh angka sebelum/sesudah pembulatan, ID/revisi serta snapshot tarif, kontrak, penjamin, kelas dan sumber layanan. Quote berlaku 15 menit untuk capture pertama. Kejadian lebih dari lima menit di masa depan ditolak; estimasi untuk booking mendatang merupakan workflow berikutnya. Perubahan master tidak mereprice quote atau charge lama. Exact replay capture lama tetap mengembalikan hasil lama walau quote telah kedaluwarsa.

Paket memakai harga tetap dan snapshot komponen included/excluded saat persetujuan. Perubahan katalog tidak mengganti komponen yang sudah disetujui. Capture paket selesai membuat satu charge paket; T05 tidak membuat charge anak otomatis. Rekonsiliasi fulfillment instance paket dan penekanan charge terpisah komponen included harus ditambahkan bersama domain pelayanan. Source-key guard saja tidak dapat mengetahui hubungan dua event klinis berbeda dengan satu paket.

## Charge, reversal dan transaksi

Slot sumber terdiri atas fasilitas, source domain, opaque source key, jenis kejadian dan component key. Hanya satu charge aktif per slot, termasuk jika source revision dinaikkan. Payload/revisi yang sama melakukan replay; hash berbeda pada key sama ditolak. Full reversal diperlukan sebelum rebill dengan revisi sumber lebih tinggi. Konsumen harus menggunakan key event/komponen stabil dari domainnya; mengganti key untuk melewati deduplikasi dilarang oleh kontrak.

Trigger yang diterima adalah `performed_procedure`, `performed_examination`, `dispensed_drug`, `occupied_room`, `completed_support` dan `completed_package`. Order dibuat belum merupakan layanan terlaksana. Pemberian obat tidak mengulang charge dispensing. Caller klinis mendatang wajib membuktikan kejadian, otorisasi actor, relasi pasien/encounter serta quantity; label event dari klien publik tidak menjadi bukti klinis.

Endpoint capture HTTP T05 hanya untuk development/test, izin `revenue.charge.test`, `synthetic=true` dan domain `development.manual`. Belum ada endpoint umum untuk membentuk charge pelayanan nyata. Klien tidak mengirim nominal capture; server memakai quote. Snapshot identitas minimum berisi UUID/MRN/nama/DOB/sex/status/versi asli dan kanonis. NIK, kontak, keluarga serta bukti verifikasi tidak disalin ke snapshot finansial. Audit umum tidak memuat data pasien atau body kontrak.

Full reversal memakai `revenue.charge.reverse`, key idempotensi dan alasan minimal 10 karakter. Satu administrator berwenang mengonfirmasi dampak negatif yang ditampilkan; reversal belum memakai proposal/reviewer berbeda. Ledger asli tetap terbaca. Baris reversal berisi quantity dan amounts negatif tepat dari snapshot asli, dengan referensi ke charge serta account mapping asli. Tidak ada repricing. Retry identik melakukan replay; reversal kedua dan payload berbeda pada key sama ditolak. Pembalikan finansial tidak membatalkan layanan klinis, mengembalikan stok/kas atau mengoreksi klaim eksternal.

## Keputusan Finance

T05 memilih **native pending intent** sebagai fondasi. Tidak ada dua buku besar atau adapter ERP yang dijalankan bersamaan. Mapping konfigurasi memiliki tiga kode akun berbeda: piutang pasien, piutang penjamin dan pendapatan belum ditagihkan. Mapping melewati review independen dan hanya dapat diaktifkan setelah waktu efektif tiba; satu mapping aktif per fasilitas. Revisi mapping tidak mengubah intent lama.

Charge menghasilkan DR piutang pasien + DR piutang penjamin = CR pendapatan belum ditagihkan. Reversal menukar DR/CR dengan akun original. Intent menyimpan nominal dan mapping snapshot, source posting key unik, tiga baris desimal tepat serta total berimbang. Database memeriksa field/type JSON, nilai finite, dimensi unik, kecocokan akun dengan snapshot, alokasi per dimensi dan total; field missing/null ditolak melalui migration15. Semua intent tetap `native_pending`, immutable dan belum merupakan jurnal buku besar.

COA tervalidasi, periode, pengakuan pendapatan, cost center, closing, journal posting serta adapter ERP mengikuti T19. Invoice/kasir/pembayaran/klaim mengikuti T11. T05 tidak mempunyai endpoint menandai posted/paid/delivered. Kebijakan akuntansi, pemetaan akun dan pemisahan fungsi petugas RS tetap harus diterima pemilik Finance sebelum penggunaan operasional.

## Akses dan bukti

Izin Revenue/Finance awal dimiliki admin+MFA dalam fasilitas sesi. Clinician/viewer tidak mendapat akses finansial otomatis. Role petugas tarif/kasir/supervisor/finance khusus, approval limit dan kebijakan reversal RS ditetapkan sebelum operasional. Kontrak harga tidak membuktikan kepesertaan BPJS atau penjamin; konektor eksternal belum aktif.

Bukti terperinci ada di `docs/uat/t05.md` dan `docs/IMPLEMENTATION-STATUS.md`: tes presisi/invariant, PostgreSQL/race, constraint dan imutabilitas, concurrency source slot lintas pasien/UUID case, rollback lintas domain, HTTP melalui Next proxy, serta browser dengan data sintetis. Template persiapan tersedia di `docs/import-templates/README-REVENUE.md`; belum ada bulk importer.
