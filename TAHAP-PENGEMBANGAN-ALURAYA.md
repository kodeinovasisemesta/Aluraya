# Aluraya HIS — Tahap Pengembangan Modul dari Awal

| Atribut | Nilai |
| --- | --- |
| ID dokumen | ALR-DEV-PLAN-001 |
| Versi | 1.13 — engineering T01–T14; berikutnya T15 penunjang khusus |
| Tanggal | 1 Desember 2026 |
| Acuan | `BRS-ALURAYA.md` versi 1.0 dan `brand-aluraya.md` |
| Lokasi proyek | `/Users/rly/Project/aluraya` |
| Frontend | Next.js + TypeScript + Chakra UI |
| Backend | Go + GORM |
| Database | PostgreSQL |
| Arsitektur | Modular monolith; satu codebase backend, proses API dan worker terpisah |
| Baseline instalasi | Satu RS dengan banyak unit; RS pelanggan lain memakai instalasi/database terpisah |
| Status implementasi terkini | Engineering T01–T11, kontrol/verifikasi rehearsal T12, episode/ADT/bed T13 serta Care/asuhan/handover/eMAR/pathway T14 tersedia; tahap berikutnya T15. Gate T12 operasional, T17/layanan unit untuk rawat inap dan T00/RS tetap terbuka. Detail bukti/batas di `docs/IMPLEMENTATION-STATUS.md` |

Dokumen ini menerjemahkan BRS menjadi urutan pekerjaan yang dapat dijadikan backlog pengembangan. Setiap tahap memiliki dependensi, langkah, deliverable, dan gate selesai. Checklist menunjukkan pekerjaan yang direncanakan; belum ada fitur yang dinyatakan selesai hanya karena tercantum di sini.

## Daftar isi

1. [Cara menggunakan rencana](#1-cara-menggunakan-rencana)
2. [Urutan dan dependensi](#2-urutan-dan-dependensi)
3. [Peran pelaksana](#3-peran-pelaksana)
4. [Siklus kerja untuk setiap modul](#4-siklus-kerja-untuk-setiap-modul)
5. [Langkah pengembangan T00–T12](#5-langkah-pengembangan-t00t12)
6. [Langkah pengembangan T13–T24](#6-langkah-pengembangan-t13t24)
7. [Jalur integrasi dan pekerjaan paralel](#7-jalur-integrasi-dan-pekerjaan-paralel)
8. [Pemetaan seluruh modul](#8-pemetaan-seluruh-modul)
9. [Rencana increment awal](#9-rencana-increment-awal)
10. [Gate rilis dan cutover](#10-gate-rilis-dan-cutover)
11. [Template backlog dan bukti selesai](#11-template-backlog-dan-bukti-selesai)
12. [Checklist memulai proyek](#12-checklist-memulai-proyek)

## 1. Cara menggunakan rencana

1. Mulai dari T00 dan kerjakan prasyarat suatu tahap sebelum mengaktifkannya untuk pengguna nyata.
2. Pecah setiap ID langkah, misalnya `DEV-T06-03`, menjadi issue/backlog. Hubungkan issue dengan requirement `FR-*`, SOP, dan UAT pada BRS.
3. Selesaikan satu alur kecil sampai database, backend, frontend, audit, dan tes bekerja bersama; lalu tambahkan kemampuan berikutnya pada domain yang sama.
4. Gunakan kolom dependensi untuk menentukan pekerjaan paralel. Nomor tahap adalah urutan utama; tidak berarti semua tim harus menunggu tahap sebelumnya selesai seluruhnya.
5. P0 pada BRS tetap menjadi baseline produk lengkap. Untuk rilis parsial, buat matriks kapabilitas/requirement yang benar-benar diaktifkan beserta batasnya; seluruh kontrol P0 pada use case aktif wajib terpenuhi. Irisan staf/privilege atau intake insiden tidak berarti seluruh domain People/Quality sudah diterima.
6. Pisahkan gate pengembangan dan gate production. Modul dapat selesai di staging, tetapi pemakaian nyata menunggu paket layanan, migrasi, master, training, pemulihan dan integrasi yang diperlukan siap.
7. Jika unit pilot menggunakan HD, bank darah, OK, rawat inap atau layanan spesialis lain, majukan tahap domain tersebut ke paket pilot. Cakupan layanan nyata menentukan gate.

Dokumen ini tidak menetapkan tanggal selesai atau biaya sebelum jumlah pengembang, ketersediaan pemilik proses RS, kondisi data lama, vendor alat dan akses API diketahui. Urutan serta hasil yang dibutuhkan tetap bisa digunakan untuk menyusun jadwal setelah kapasitas tim ditetapkan.

### 1.1 Hal yang harus konsisten sejak awal

- Core/MPI memiliki identitas pasien; Frontdesk/ADT memiliki encounter administratif serta okupansi bed.
- EMR memiliki catatan klinis dan resep; Care memiliki eMAR; Pharmacy memiliki telaah/dispensing; Supply memiliki satu ledger stok obat/alkes/barang.
- Diagnostics memiliki hasil final dan register khusus unit komponen darah. Register darah tidak dibuat ulang sebagai saldo item generik Supply.
- Revenue memiliki tarif, charge, invoice dan transaksi pendapatan; Finance memiliki jurnal dan buku besar terposting.
- People memiliki data staf serta privilege; IAM memiliki akun, sesi dan role. Kewenangan klinis minimum tersedia sebelum fitur klinis dipakai.
- Integrasi eksternal memakai adapter dan outbox. Perubahan uang/stok yang perlu atomik memakai transaksi yang sama; komunikasi jaringan dikerjakan setelah commit.
- Nominal uang memakai decimal, dokumen final dikoreksi melalui addendum, dan ledger dikoreksi melalui reversal/adjustment.

## 2. Urutan dan dependensi

| Tahap | Fokus | Dependensi utama | Hasil yang membuka tahap berikutnya |
| --- | --- | --- | --- |
| T00 | Discovery dan scope pilot | BRS | Flow nyata, owner, layanan pilot dan backlog awal |
| T01 | Repo, environment, CI dan kerangka aplikasi | T00 | Web/API/worker/database dapat dijalankan dan dibangun ulang |
| T02 | IAM, audit, file privat, outbox, monitoring dan backup | T01 | Kontrol platform dapat digunakan semua modul |
| T03 | Organisasi, katalog dasar/obat minimum dan staf/privilege minimum | T02 | Referensi, identitas staf serta kewenangan klinis sah |
| T04 | MPI dan identitas pasien | T02–T03 | Patient ID stabil dan workflow koreksi/merge |
| T05 | Tarif, penjamin dan fondasi Revenue | T03 | Tarif/paket terversi, decimal dan kontrak charge |
| T06 | Jadwal, booking, antrean dan registrasi rawat jalan | T04–T05 | Encounter dan worklist kunjungan |
| T07 | EMR dasar, consent, order dan e-resep | T03, T06 | Catatan final/addendum dan instruksi klinis terstruktur |
| T08 | Item, batch, lokasi dan ledger stok | T03, T02 | Reservasi, mutasi dan saldo yang konsisten |
| T09 | Lab dan radiologi dasar | T07, T05 | Order → spesimen/studi → hasil/laporan |
| T10 | Telaah resep dan dispensing | T07–T08, T05 | Dispense, stok dan charge terhubung atomik |
| T11 | Billing/kasir, pembayaran dan klaim awal | T05, sumber charge T09–T10 | Invoice, receipt, rekonsiliasi dan workflow penjamin |
| T12 | UAT dan pilot rawat jalan | T00–T11 sesuai scope + jalur integrasi | Satu alur layanan nyata yang telah diterima RS |
| T13 | IGD, admission, transfer, discharge dan bed | T06–T07 | Episode IGD/rawat inap dan lokasi pasien |
| T14 | Keperawatan, eMAR dan clinical pathway | T13, T07, T10 | Handover, observasi dan bukti pemberian obat |
| T15 | Bank darah, patologi dan penunjang khusus | T09, T13–T14 bila terkait inpatient | Chain of custody dan hasil khusus tervalidasi |
| T16 | OK, ICU dan layanan klinis spesialis | T13–T15, T17/T18 sesuai layanan/resource | Workflow, resource, template dan privilege per layanan |
| T17 | Gizi, CSSD, linen, housekeeping dan transport | T08, T13, order terkait | Dukungan pelayanan dan kesiapan ruang/instrumen |
| T18 | Pengadaan, vendor dan aset lengkap | T08, fondasi Finance T05/T11 | PO–penerimaan–invoice dan maintenance |
| T19 | Akuntansi dan keuangan lengkap | T05, T08, T11, T18 | Jurnal, AP/AR, anggaran dan closing terekonsiliasi |
| T20 | HR, roster, absensi dan payroll lengkap | T03, T06, kontrak Finance | SDM dan remunerasi terintegrasi |
| T21 | Mutu, PPI, risiko dan akreditasi lengkap | Data klinis/operasional terkait | Tindak lanjut dan indikator yang dapat diaudit |
| T22 | Portal pasien, CRM dan telemedicine | T04, T06–T07, T09, T11, kontrol T02 | Akses mandiri pasien/wali yang terotorisasi |
| T23 | Insight, laporan regulator dan BI | Sumber domain yang dilaporkan | Laporan dengan definisi, lineage dan waktu refresh |
| T24 | Rollout seluruh unit dan stabilisasi | Seluruh domain dalam scope RS | Operasional penuh dengan dukungan dan bukti penerimaan |

```mermaid
flowchart TD
    T00[Scope dan alur RS] --> T01[Repo dan platform]
    T01 --> T02[IAM audit outbox backup]
    T02 --> T03[Master dan privilege minimum]
    T03 --> T04[MPI]
    T03 --> T05[Tarif dan charge]
    T03 --> T08[Ledger stok]
    T04 --> T06[Registrasi dan encounter]
    T05 --> T06
    T06 --> T07[EMR dan order]
    T07 --> T09[Lab dan radiologi]
    T07 --> T10[Farmasi]
    T08 --> T10
    T09 --> T11[Kasir dan klaim]
    T10 --> T11
    T11 --> T12[Pilot rawat jalan]
    T12 --> T13[IGD dan rawat inap]
    T13 --> T14[Care dan eMAR]
    T14 --> Expand[Penunjang spesialis operasi dan back office]
    Expand --> Patient[Portal dan BI lengkap]
    Patient --> T24[Rollout penuh]
    T00 -. paralel sejak awal .-> INT[BPJS SATUSEHAT migrasi dan UAT]
    INT -. gate sesuai rilis .-> T12
    INT -. gate sesuai rilis .-> T24
```

Diagram menunjukkan jalur utama, bukan seluruh edge dependensi. T08 dapat berjalan paralel dengan T04–T07; desain/adapter integrasi dan pengumpulan master dimulai dari T00. T17 serta kontrol mutu minimum harus ikut siap sebelum layanan inpatient terkait diaktifkan. Finance dan People tidak perlu menunggu semua spesialis selesai untuk mulai dikembangkan.

## 3. Peran pelaksana

| Peran | Tanggung jawab |
| --- | --- |
| Sponsor / manajemen RS | Menetapkan scope, unit pilot, sumber daya dan keputusan go-live |
| Product owner / business analyst | Menjaga BRS, alur, backlog, prioritas dan acceptance criteria |
| Pemilik domain RS | Memvalidasi master, formulir, aturan, SOP dan hasil UAT sesuai profesi/unit |
| Tech lead / backend | Menjaga batas modul, model data, transaksi, API, event dan integrasi |
| Frontend / designer | Menyusun flow dan state layar, komponen Chakra, form serta aksesibilitas |
| QA | Menyusun skenario, menguji lintas modul, race/retry, regresi dan bukti penerimaan |
| Platform / DBA / security | CI/CD, akses, backup, monitoring, deployment dan pemulihan |
| Tim migrasi dan champion unit | Mapping data lama, rekonsiliasi, training, cutover dan pendampingan |
| PIC mitra | Mengonfirmasi credential, kontrak, UAT dan kesiapan production mitra |

Satu orang dapat menjalankan beberapa peran pada tim kecil. Review keputusan klinis, persetujuan keuangan dan maker-checker tetap mengikuti kewenangan RS.

## 4. Siklus kerja untuk setiap modul

Pola berikut diterapkan pada seluruh tahap fitur, termasuk ketika beberapa developer bekerja paralel.

1. **Definisikan use case:** aktor, scope pasien/unit, input, output, status, aturan dan pengecualian; tautkan `FR`, SOP dan UAT BRS.
2. **Gambarkan flow dan layar:** normal, kosong, error, loading, draft, konflik edit, pending integrasi, finalisasi dan koreksi.
3. **Tetapkan kontrak:** data owner, OpenAPI, DTO, event serta operasi yang harus atomik. Consumer dapat memakai stub berdasarkan kontrak yang disepakati.
4. **Buat migration:** tabel, constraint, index, versi, foreign key/scope dan data referensi. Uji fresh install serta upgrade.
5. **Implementasikan domain/backend:** permission, privilege, validasi, state transition, transaction boundary, repository GORM dan audit.
6. **Hubungkan frontend:** client API bertipe, form, permission-aware UI dan feedback nyata dari backend; backend tetap menjadi penentu izin.
7. **Tambahkan integrasi/event:** outbox/inbox, mapping, idempotency, retry dan jalur rekonsiliasi bila dibutuhkan.
8. **Uji:** unit/use case, integration PostgreSQL, kontrak, UI/E2E dan failure/concurrency yang relevan; gunakan data sintetis.
9. **Review unit dan operasional:** pemilik proses meninjau flow/data; lengkapi SOP, monitoring, runbook, training serta data migrasi.
10. **Rilis increment:** uji di staging, terima bukti, aktifkan hanya scope yang memenuhi gate, lalu pantau transaksi dan pengecualian.

Contoh urutan satu slice registrasi: migration encounter → use case create encounter → endpoint + permission/audit/idempotency → form registrasi → worklist → uji klik ulang/akses/salah pasien → UAT petugas. Setelah slice itu stabil, lanjutkan antrean dan penjamin.

## 5. Langkah pengembangan T00–T12

### T00 — Discovery, keputusan awal dan scope pilot

**Owner:** product owner, sponsor dan pemilik proses RS. **Acuan:** seluruh cakupan BRS dan `OPEN-01`–`OPEN-10`.

- [ ] `DEV-T00-01` Inventarisasi jenis RS, unit, layanan aktif, penjamin, volume transaksi, jam layanan, perangkat dan konektivitas.
- [ ] `DEV-T00-02` Petakan alur pasien dan dokumen aktual: registrasi → pemeriksaan → order/hasil → obat/tindakan → tagihan/klaim → pulang/laporan.
- [ ] `DEV-T00-03` Pilih unit pilot serta layanan yang benar-benar dikerjakannya; tetapkan kondisi inklusi/eksklusi pasien dan jalur layanan di luar scope.
- [ ] `DEV-T00-04` Inventarisasi SIMRS lama, data sumber, LIS/PACS/alat, ERP/HRIS, akun RS Online/SATUSEHAT serta PIC BPJS dan mitra.
- [ ] `DEV-T00-05` Tetapkan data owner, approver, matriks role/unit, privilege klinis, formulir serta sumber terminologi/tarif/alert.
- [ ] `DEV-T00-06` Susun backlog dengan ID FR, dependensi dan acceptance criteria; catat keputusan terbuka tanpa menganggapnya sudah disetujui.
- [ ] `DEV-T00-07` Tetapkan strategi deploy dan target beban/pemulihan untuk diuji; buat daftar data/master yang perlu disiapkan RS.

**Deliverable:** scope pilot, flow tervalidasi, daftar owner/PIC, inventaris integrasi/data, backlog awal dan ADR baseline. **Gate:** batas pilot dan keputusan yang memengaruhi fondasi cukup jelas untuk bootstrap; pilihan yang belum final memiliki owner serta baseline tertulis.

### T01 — Inisialisasi proyek dan kerangka teknis

**Owner:** tech lead, frontend, backend dan platform. **Prasyarat:** T00. **Acuan:** BRS arsitektur dan `FR-INT-06/07`.

- [x] `DEV-T01-01` Inisialisasi repository di folder proyek; susun `apps/web`, `backend`, `contracts`, `migrations`, `deploy`, `docs` dan test sesuai BRS.
- [x] `DEV-T01-02` Pilih versi Next.js/React/Chakra/Emotion dan Go/GORM/PostgreSQL yang kompatibel, lalu kunci dependency dan catat keputusannya.
- [x] `DEV-T01-03` Buat shell Next.js dengan Provider Chakra, token awal, layout staf/pasien/auth, error boundary dan halaman health aplikasi.
- [x] `DEV-T01-04` Buat `backend/go.mod`, composition root, API, worker, konfigurasi environment, health/readiness, graceful shutdown serta request ID.
- [x] `DEV-T01-05` Siapkan PostgreSQL lokal/dev, role migrator/runtime terpisah dan migration versioned; gunakan contoh konfigurasi tanpa secret nyata.
- [x] `DEV-T01-06` Siapkan CI untuk lint/typecheck, build, Go test dan integration test PostgreSQL; tetapkan struktur package yang mencegah import lintas internal domain.
- [x] `DEV-T01-07` Dokumentasikan cara menjalankan seluruh stack dengan data sintetis serta cara membuat ulang database test dari nol.

**Deliverable:** kerangka web/API/worker, pipeline CI, migration awal dan README developer. **Gate:** anggota tim dapat menjalankan stack dari checkout bersih, CI hijau, restart aman dan konfigurasi terpisah per environment. Tahap ini belum berisi fitur RS siap pakai.

### T02 — Platform bersama: IAM, audit, outbox dan pemulihan

**Owner:** backend/platform/security. **Prasyarat:** T01. **Acuan:** `FR-CORE-05/06`, `FR-INT-04`–`07`, `SEC-*`, SOP-19–21.

- [ ] `DEV-T02-01` Buat akun/sesi, login/logout, expiry/revocation, role/action dan scope fasilitas/unit; sediakan jalur MFA/SSO sesuai keputusan T00.
- [ ] `DEV-T02-02` Buat authorization service backend dan contract untuk relasi pelayanan/privilege; siapkan test akses objek langsung dan perubahan izin.
- [ ] `DEV-T02-03` Implementasikan audit baca/ubah/finalisasi/ekspor serta perubahan hak; lindungi audit dari edit aplikasi dan redact telemetry.
- [ ] `DEV-T02-04` Buat file privat dengan metadata, karantina/scan upload, hash dan download proxy berotorisasi; pisahkan grant portal yang akan dikembangkan nanti.
- [ ] `DEV-T02-05` Buat transaction coordinator, outbox, worker lease, retry, inbox deduplikasi dan status `unknown/dead_letter`; uji crash sesudah commit.
- [ ] `DEV-T02-06` Siapkan metrik/log/tracing minimum, redaction secret, dashboard error/backlog dan runbook yang memiliki PIC.
- [ ] `DEV-T02-07` Siapkan backup database/objek/config penting serta material pemulihan kunci; lakukan restore awal terisolasi sebelum data nyata.
- [ ] `DEV-T02-08` Siapkan mekanisme break-glass terbatas dengan alasan, expiry, notifikasi dan review; pastikan tidak menambah privilege klinis atau hak approval uang.

**Deliverable:** service platform reusable, middleware, audit viewer terbatas, outbox monitor dan bukti restore awal. **Gate:** izin ditegakkan API, secret tidak bocor, delivery ulang tidak menggandakan efek, dan akses file ditolak setelah grant dicabut pada request berikutnya.

### T03 — Master organisasi, katalog dan staf minimum

**Owner:** Core/People, pemilik master dan komite terkait. **Prasyarat:** T02. **Acuan:** `FR-CORE-03/04/08`, `FR-HR-01/02`, `FR-QUAL-01/06` untuk irisan awal.

- [x] `DEV-T03-01` Buat fasilitas, unit/poli, ruang, bed, kelas/atribut layanan serta lokasi gudang dengan kode unik dan penonaktifan tanpa merusak histori.
- [x] `DEV-T03-02` Buat staf/dokter, profesi, penugasan, credential dan privilege minimum dengan tanggal efektif/berakhir; tautkan ke akun IAM.
- [x] `DEV-T03-03` Buat katalog diagnosis, tindakan, pemeriksaan, satuan dan code system/version. Siapkan formularium obat minimum milik Pharmacy: item/kode, sediaan, kekuatan, satuan dan konversi yang dipakai resep pilot; apoteker memverifikasi sebelum e-resep diterima. Pisahkan master klinis dari tarif milik Revenue.
- [x] `DEV-T03-04` Buat proses draft–review–aktif untuk template dan konfigurasi; simpan snapshot versi pada transaksi yang menggunakannya.
- [x] `DEV-T03-05` Bangun halaman admin/master Chakra dengan validasi, pencarian, audit perubahan dan izin pemilik domain.
- [x] `DEV-T03-06` Siapkan irisan minimum Quality: intake insiden/keluhan ke PIC terbatas dan kontrol versi SOP pilot; perluas modul lengkap di T21.
- [x] `DEV-T03-07` Isi seed sintetis untuk development dan siapkan template impor master RS untuk ditinjau owner.

**Status engineering 24 November 2026:** seluruh butir T03 tersedia untuk development, dibuktikan melalui API/database sintetis dan review browser. Snapshot terbit tersedia sebagai kontrak; penyimpanan referensinya dalam transaksi klinis dikerjakan saat consumer EMR/order dibangun. Seed diuji pada database terisolasi; database development utama tidak diberi akun/default atau master otomatis. Verifikasi sumber terminologi, apoteker, credential profesi, SOP dan matriks kewenangan operasional tetap memerlukan pemilik proses RS. Lihat `docs/uat/t03.md` dan `docs/IMPLEMENTATION-STATUS.md`; checklist ini bukan approval klinis atau gate produksi.

**Deliverable:** master terversi termasuk obat minimum, data staf/privilege, admin screens dan SOP pilot yang dapat diakses role terkait. **Gate:** staf tanpa privilege aktif ditolak pada aksi yang membutuhkannya; master yang sudah dipakai tidak bisa dihapus sembarangan. Ini irisan awal People/Quality, bukan penerimaan domain lengkap; batas serta proses di luar aplikasi dicatat pada matriks paket rilis bagian 10.2.

### T04 — MPI dan identitas pasien

**Owner:** Core/MPI dan rekam medis. **Prasyarat:** T02–T03. **Acuan:** `FR-CORE-01/02/07`, SOP-01, UAT-02/13.

- [x] `DEV-T04-01` Buat patient ID internal, MRN per fasilitas, identifier alternatif, kontak dan related person; jangan jadikan NIK sebagai primary key wajib.
- [x] `DEV-T04-02` Buat pencarian multiatribut dan matching kandidat; tampilkan pembeda yang membantu petugas menghindari salah pasien.
- [x] `DEV-T04-03` Buat form registrasi identitas, koreksi demografi, provenance verifikasi dan identitas sementara.
- [x] `DEV-T04-04` Buat usulan merge, review petugas berbeda, alias ID lama, histori dan rencana pemulihan merge salah; jangan merge otomatis dari kemiripan nama.
- [x] `DEV-T04-05` Rekam relasi keluarga/wali dan bukti dasarnya; akses akun portal tetap memerlukan verifikasi terpisah pada T22.
- [x] `DEV-T04-06` Uji pasien nama sama, tanpa NIK, bayi, identitas sementara, identitas keliru dan penggunaan MRN lama sesudah merge.

**Status engineering 24 November 2026:** T04 terimplementasi untuk development dan diuji melalui PostgreSQL, Next proxy dan browser dengan data sintetis. Koreksi/merge/recovery memakai reviewer berbeda, versi dan histori; pasien tanpa NIK/DOB dan bayi didukung. Pemulihan otomatis ditolak setelah perubahan/dependensi/pemakaian referensi yang tidak aman. Domain layanan berikutnya wajib memakai `mpi/api`, mempertahankan ID asli/snapshot dan mencatat pemakaian dalam transaksi yang sama; ini belum membuktikan hubungan encounter, consent klinis atau akses portal. Izin awal admin+MFA tetap memerlukan pemetaan profesi/role RS sebelum operasional. Template migrasi dan bukti: `docs/import-templates/README-MPI.md`, `docs/uat/t04.md`.

**Deliverable:** API/UI MPI, audit identitas, alias mapping dan template migrasi pasien. **Gate:** seluruh domain dapat memakai patient ID stabil; merge mempertahankan referensi dan bukti, serta akses pencarian tetap sesuai scope.

### T05 — Tarif, penjamin dan fondasi Revenue

**Owner:** Revenue dan finance/kontrak RS. **Prasyarat:** T03. **Acuan:** `FR-REV-01/02`, `FR-FIN-01/02` untuk kontrak awal, RULE-08/09.

- [x] `DEV-T05-01` Buat penjamin, kontrak, kelas, tarif layanan, komponen paket dan tanggal efektif.
- [x] `DEV-T05-02` Tetapkan decimal, mata uang, aturan pembulatan, diskon dan split pasien/penjamin; contoh dan invariants engineering diuji, penerimaan pemilik Finance RS masih menjadi gate operasional.
- [x] `DEV-T05-03` Buat model charge dengan source key unik, snapshot tarif, pembayar dan referensi pembatalan/reversal.
- [x] `DEV-T05-04` Tetapkan kontrak antarservice agar Diagnostics/Pharmacy/Care dapat meminta charge tanpa menulis tabel Revenue langsung.
- [x] `DEV-T05-05` Tentukan kapan charge dianggap terjadi per layanan; bedakan order dibuat, pelayanan terlaksana, obat diserahkan dan obat diberikan.
- [x] `DEV-T05-06` Tentukan Finance native/ERP, mapping sumber jurnal, status accounting pending dan kunci deduplikasi posting sejak awal.
- [x] `DEV-T05-07` Bangun UI master tarif/kontrak dan test transaksi lama tetap memakai snapshot ketika tarif baru aktif.

**Status engineering 24 November 2026:** T05 tersedia untuk development: IDR/decimal tepat, review versi dan cutover, quote15 menit, source slot satu charge aktif, snapshot harga/identitas, full reversal serta intent Finance berimbang `native_pending`. Capture HTTP terbatas uji sintetis development/test; sumber klinis mendatang wajib mengotorisasi kejadian nyata dan memakai kontrak internal dalam transaksi bersama MPI/Finance/audit. Paket belum merekonsiliasi fulfillment instance. Tidak ada posting GL/ERP, invoice atau pembayaran. Penerimaan tarif, mapping akun, kebijakan pembulatan dan pemisahan kewenangan Finance RS tetap gate operasional; tanda selesai di atas menunjukkan implementasi engineering. Bukti/SOP: `docs/uat/t05.md`, ADR-0004 dan `docs/IMPLEMENTATION-STATUS.md`.

**Deliverable:** master tarif/penjamin, engine charge dasar dan kontrak posting akuntansi. **Gate:** sumber layanan dapat membentuk satu charge sah dengan nilai tepat; tarif historis tidak berubah oleh edit master. Pembayaran/invoice lengkap menyusul T11.

### T06 — Front office dan pendaftaran rawat jalan

**Owner:** Frontdesk dan pendaftaran. **Prasyarat:** T04–T05, jadwal/privilege minimum T03. **Acuan:** `FR-FO-01`–`04/07`, SOP-01.

- [x] `DEV-T06-01` Buat jadwal dokter, kuota sesi, publikasi jadwal, cuti dan daftar booking terdampak perubahan.
- [x] `DEV-T06-02` Buat booking, konfirmasi, reschedule, pembatalan dan no-show; lindungi kuota terakhir dari dua transaksi bersamaan.
- [x] `DEV-T06-03` Buat registrasi/check-in encounter rawat jalan; gunakan idempotency agar klik ulang tidak menggandakan kunjungan.
- [x] `DEV-T06-04` Buat antrean loket/poli/dokter, worklist dan proyeksi display beridentitas terbatas; display awal tetap memerlukan sesi berizin, belum kiosk anonim.
- [x] `DEV-T06-05` Rekam rujukan, penjamin serta status verifikasi/referensi SEP lokal bila relevan; adapter BPJS tetap di jalur I02 dan belum dikonfigurasi.
- [x] `DEV-T06-06` Hubungkan patient workspace dan status administratif; tampilkan pending mitra sebagai pending, bukan berhasil simulasi.
- [x] `DEV-T06-07` Uji kuota, booking ganda, salah pasien, perubahan dokter dan no-show; uji status lokal penjamin failed/unconfigured tanpa mengklaim pengujian API BPJS nyata.

**Status engineering 24 November 2026:** T06 terimplementasi untuk development dengan sesi bertanggal/kuota gabungan, validasi dokter melalui owner API, histori booking/jadwal, check-in idempotent, encounter administratif dan antrean tiga tahap. Reference-use MPI, perubahan versi, snapshot, idempotensi dan audit berada dalam transaksi yang sama. Semua mutasi Frontdesk terserialisasi per fasilitas pada baseline; belum benchmark produksi. Rujukan/verifikasi penjamin bersifat administratif lokal. Tidak ada RME, charge registrasi, publikasi BPJS/SEP, notifikasi pasien eksternal atau ADT rawat inap yang dinyatakan tersedia. Penerimaan operasional RS tetap terpisah dari tanda selesai engineering. SOP/bukti: `docs/uat/t06.md`, ADR-0005 dan `docs/IMPLEMENTATION-STATUS.md`.

**Deliverable:** kalender/jadwal, booking/antrean, API encounter dan worklist rawat jalan. **Gate:** satu booking/check-in sah menghasilkan encounter benar dengan sumber rujukan/penjamin yang dapat ditelusuri.

### T07 — EMR dasar, consent, order dan e-resep

**Owner:** EMR dan tim klinis pilot. **Prasyarat:** T03, T06, platform file/audit T02. **Acuan:** `FR-EMR-01/02/03/06/07/08`, SOP-03/04.

- [x] `DEV-T07-01` Buat patient context bar, timeline encounter, alergi/masalah aktif, riwayat yang diizinkan dan peringatan perubahan pasien.
- [x] `DEV-T07-02` Implementasikan asesmen, SOAP, diagnosis dan vital sign dengan satuan, waktu kejadian serta atribusi penulis.
- [x] `DEV-T07-03` Buat draft server-side, optimistic version, finalisasi dan addendum; stale edit ditolak dan versi final tidak ditimpa.
- [x] `DEV-T07-04` Buat consent klinis, pihak pemberi persetujuan, versi formulir dan bukti lokal yang dicatat petugas; bedakan dari izin akses/release informasi.
- [x] `DEV-T07-05` Buat typed order untuk tindakan, konsultasi, lab/radiologi dan resep, termasuk prioritas, instruksi, pembatalan serta histori transisi. E-resep memakai katalog obat minimum Pharmacy yang diverifikasi pada T03; teks bebas tidak menggantikan kode/sediaan/kekuatan yang wajib untuk transaksi resep terstruktur.
- [x] `DEV-T07-06` Buat resume/instruksi/surat medis dan evidence finalisasi lokal; adapter TTE tersertifikasi tetap jalur I06 dan belum aktif.
- [x] `DEV-T07-07` Simpan event order/finalisasi atomik di outbox; siapkan task pending dan kontrak penerimaan/acknowledgement/eskalasi hasil kritis. Consumer eksternal belum aktif dan tidak ditandai delivered secara simulasi.
- [x] `DEV-T07-08` Uji edit paralel, privilege, salah konteks pasien, order berulang, addendum dan ekspor dokumen.

**Status engineering 24 November 2026:** T07 tersedia untuk development dengan hubungan dokter penanggung jawab dan qualification aktif, konteks MPI/encounter berversi, dokumen final immutable, consent/histori serta typed order/e-resep. Hash/attestation lokal bukan TTE tersertifikasi. Task menunggu domain pelaksana T09/T10; tidak ada hasil/dispensing/stok/charge yang dipalsukan. Riwayat lintas episode memakai versi final, sementara draft dibatasi pada penulis/kunjungan yang relevan. Bukti consent adalah referensi lokal tercatat, belum verifikasi berkas eksternal. Gate penerimaan use case klinis pilot RS tetap belum disahkan oleh tanda selesai engineering. SOP/bukti: `docs/uat/t07.md`, ADR-0006 dan `docs/IMPLEMENTATION-STATUS.md`.

**Deliverable:** workspace EMR, dokumen terversi, consent, order/e-resep dan event contract. **Gate:** use case klinis pilot diterima tim RS; task penunjang/farmasi dapat dibentuk dari order. Clinical pathway dan eMAR lengkap dikembangkan di T14, sesuai layanan yang diaktifkan.

### T08 — Fondasi stok, item, batch dan ledger

**Owner:** Supply dengan farmasi/gudang. **Prasyarat:** T02–T03; dapat paralel T04–T07. **Acuan:** `FR-SUP-02`, `FR-PHARM-04/05/06`, RULE-06.

- [x] `DEV-T08-01` Buat item, satuan dasar/konversi, lokasi, batch/serial, kedaluwarsa dan status karantina/recall.
- [x] `DEV-T08-02` Buat ledger movement, saldo materialized, reservasi, transfer dan transaksi adjustment beralasan.
- [x] `DEV-T08-03` Implementasikan transaction/lock serta unique source key; hitung available stock dari saldo layak dikurangi reservasi yang relevan.
- [x] `DEV-T08-04` Siapkan saldo awal pilot melalui impor/penerimaan berotorisasi dengan cutoff dan rekonsiliasi; PO lengkap boleh menyusul T18.
- [x] `DEV-T08-05` Buat kontrak reservasi/keluar/retur untuk Pharmacy dan pemakaian unit; pertahankan satu ledger Supply.
- [x] `DEV-T08-06` Buat UI saldo/batch, transfer, stok opname dan approval adjustment; tampilkan pemisahan tersedia, reserved dan karantina.
- [x] `DEV-T08-07` Uji dua permintaan pada stok terakhir, pembatalan reservasi, retry, retur tidak layak serta rekonsiliasi saldo-ledger.

**Status engineering 24 November 2026:** Supply T08 tersedia untuk development. Item obat merujuk Pharmacy, lokasi merujuk Master; kuantitas unit dasar exact4dp dan metadata konversi6dp. Ledger, saldo, reservasi, transfer, saldo awal/cutoff, status batch dan stock count/approval memakai satu transaksi dengan audit/outbox. Kontrak Issue/Return internal menunggu konsumen Pharmacy/Care; tidak ada dispensing/charge yang disimulasikan. Saldo awal disediakan melalui penerimaan terotorisasi, bukan bulk importer; data/hitungan awal RS tetap perlu diterima pada pilot. Retur masuk quarantine batch-wide secara konservatif, pelepasan perlu inspeksi/reviewer berbeda; trace penerima pasien mengikuti konsumen T10/T14. SOP obat khusus/recall, matriks kewenangan dan kapasitas produksi belum disahkan RS. Bukti: `docs/uat/t08.md`, ADR-0007 dan status implementasi.

**Deliverable:** inventory service, ledger, saldo awal dan stock UI. **Gate:** stok tersedia tidak menjadi negatif dan setiap mutasi memiliki sumber/bukti; tersedia interface yang dapat ikut transaksi Go yang sama saat dispensing.

### T09 — Laboratorium dan radiologi dasar

**Owner:** Diagnostics dan unit penunjang. **Prasyarat:** T07, tarif T05, file privat T02. **Acuan:** `FR-DX-01/02/03/07`, SOP-05/06.

- [x] `DEV-T09-01` Buat worklist order, accession, barcode spesimen/studi dan status diterima/diproses/ditolak.
- [x] `DEV-T09-02` Buat pengambilan/penerimaan spesimen, scan dan chain of custody; mismatch memblokir pengaitan sampai koreksi berotorisasi.
- [x] `DEV-T09-03` Buat hasil manual dan adapter alat bila dibutuhkan pilot; simpan metode, satuan, rentang rujukan dan sumber.
- [x] `DEV-T09-04` Buat jadwal radiologi, pelaksanaan, laporan dan referensi PACS; viewer memakai otorisasi yang sesuai pasien/encounter.
- [x] `DEV-T09-05` Buat validasi/rilis/amendemen hasil; komunikasi hasil kritis mencatat penerima, acknowledgment dan eskalasi.
- [x] `DEV-T09-06` Hubungkan hasil yang dirilis ke EMR, charge sekali ke Revenue dan mapping outbound melalui Connect.
- [x] `DEV-T09-07` Uji spesimen ditolak/recollect, salah pasien, hasil direvisi, alat/PACS gagal dan status hasil yang belum boleh dirilis.

**Status engineering 24 November 2026:** alur manual LIS/RIS dasar T09 tersedia untuk development: profil pemeriksaan approved, order/accession dan Code39 teruji decoder independen, custody/mismatch/recollect, jadwal/studi/manual downtime, hasil final/amendemen, komunikasi dan RME publication. Release pertama atomik dengan task/critical/MPI/Revenue/Finance/audit/outbox, satu charge; amendemen tidak menggandakan biaya. Kewenangan validator terikat profil People aktif. Penyiapan outbound berupa kontrak metadata/source publication; pemetaan payload dan pengiriman adapter Connect/SATUSEHAT aktual mengikuti I01/I04/T24 dan belum aktif. Hasil alat/citra/PACS/MWL, printer/scanner fisik, TTE, portal release dan penerimaan use case RS belum dinyatakan siap. Pilihan vendor/perangkat pilot belum ditetapkan, sehingga workflow yang diuji adalah input manual dengan sumber/downtime eksplisit. Gate operasional unit tetap terbuka. Bukti: `docs/uat/t09.md`, ADR-0008 dan status implementasi.

**Deliverable:** LIS/RIS dasar atau adapter sistem spesialis, hasil berversi dan audit akses. **Gate:** order sampai hasil final terlacak, koreksi tidak menghilangkan histori, dan unit pilot dapat beroperasi dengan penunjang yang benar-benar siap.

### T10 — Farmasi, dispensing, racikan dan recall

**Owner:** Pharmacy dengan EMR, Supply dan Revenue. **Prasyarat:** T07–T08, T05. **Acuan:** `FR-PHARM-01`–`07`, SOP-07, UAT-06/08.

- [x] `DEV-T10-01` Lengkapi formularium/sediaan/kekuatan, mapping obat dan aturan konversi dari master minimum Pharmacy T03; gunakan identifier yang sama agar resep T07 tidak perlu dipetakan ulang ke master kedua.
- [x] `DEV-T10-02` Buat worklist telaah resep, alergi/interaksi dari sumber yang disahkan, klarifikasi dan persetujuan perubahan/substitusi.
- [x] `DEV-T10-03` Buat persiapan racikan/unit dose, pemilihan batch layak/FEFO, label dan verifikasi penyerahan.
- [x] `DEV-T10-04` Implementasikan commit dispense, ledger/reservasi Supply, charge Revenue, audit dan outbox dalam satu transaksi eksplisit.
- [x] `DEV-T10-05` Tambahkan dispense parsial, sisa resep, retur, karantina, recall, pemusnahan dan kontrol obat sensitif.
- [x] `DEV-T10-06` Tambahkan rekonsiliasi obat admission/transfer/pulang yang relevan serta jalur laporan dugaan efek samping ke Quality.
- [x] `DEV-T10-07` Uji stok terakhir paralel, retry, batch expired/recall, partial dispense, retur dan rollback seluruh transaksi bila posting salah satu domain gagal.

**Status engineering 30 November 2026:** T10 tersedia untuk development: worklist resep, kebijakan dua pihak, telaah manual bersumber dengan versi/fingerprint bukti keselamatan RME, klarifikasi dokter, FEFO, racikan multi bahan proporsional tepat, unit dose, label, verifikasi apoteker independen dan penyerahan parsial/penuh. Commit menggabungkan issue setiap bahan, charge/intent, task RME, MPI/histori/audit/outbox dalam satu transaksi. Retur masuk karantina dan menunggu review finansial T11 tanpa membuka jatah resep; trace/recall dan pemusnahan memerlukan bukti/kewenangan. Rekonsiliasi obat bersifat dokumenter, laporan efek samping terhubung Quality. Belum menjadi eMAR, mesin interaksi/dosis, manufaktur WIP, refund, pelaporan regulator atau integrasi mitra aktif. SOP/sumber klinis/BUD, matriks profesi dan UAT operasional RS tetap terbuka. Bukti: `docs/uat/t10.md`, ADR-0009 dan status implementasi.

**Deliverable:** pharmacy worklist, label, dispense/return/recall, traceability batch-pasien dan charge sah. **Gate:** satu dispense menghasilkan satu efek stok/charge; dispensing tidak otomatis dianggap sebagai pemberian obat di eMAR.

### T11 — Billing, kasir, pembayaran dan klaim awal

**Owner:** Revenue, casemix dan finance. **Prasyarat:** T05, sumber layanan dalam pilot T07/T09/T10. **Acuan:** `FR-REV-02`–`07`, SOP-13/14.

- [x] `DEV-T11-01` Integrasikan charge tindakan/pemeriksaan/obat aktual, paket serta alokasi pasien/penjamin; tambahkan worklist charge bermasalah.
- [x] `DEV-T11-02` Buat invoice, invoice line, deposit, split/cost sharing, payment allocation, receipt dan piutang.
- [x] `DEV-T11-03` Buat transaksi pembayaran cash/digital, external ID, callback tervalidasi dan rekonsiliasi `unknown`; redirect browser bukan bukti penerimaan uang.
- [x] `DEV-T11-04` Buat diskon, void/credit note, refund berotorisasi dan closing shift dengan maker-checker.
- [x] `DEV-T11-05` Buat coding diagnosis/prosedur, worklist kelengkapan, review casemix, versi berkas/grouper, submit/koreksi dan rekonsiliasi klaim sesuai penjamin pilot.
- [x] `DEV-T11-06` Pisahkan adapter BPJS VClaim dari E-Klaim/grouper Kemenkes; simpan versi skema aktif tanpa mengunci semua RS ke satu skema selamanya.
- [x] `DEV-T11-07` Hubungkan status posting Finance native/ERP dan rekonsiliasi sumber; buku besar lengkap dapat menyusul T19 sesuai mode yang dipilih.
- [x] `DEV-T11-08` Uji klik bayar ulang, callback ganda, timeout, refund bersamaan, klaim pending/resubmit, pembayaran parsial dan perubahan tarif historis.

**Deliverable:** kasir/billing, subledger pendapatan/piutang, paket klaim pilot dan laporan kas. **Gate:** uang, invoice, charge dan dokumen klaim dapat direkonsiliasi; alur keuangan tidak mengubah fakta pulang klinis.

**Status engineering 1 Desember 2026:** T11 tersedia untuk development dengan invoice dari sumber Diagnostics/Pharmacy aktual, paket fulfilled, split/piutang, receipt parsial, deposit, koreksi/retur, refund berotorisasi, shift serta rekonsiliasi. Selisih paket menjadi intent signed; void membalik persis baris/akun asal. Gateway HMAC generik diuji pada server lokal dan default nonaktif. Casemix manual mempunyai profil skema/grouper berversi, coding/bukti final, deficiency, packet/review, ekspor/handoff, respons/koreksi dan settlement dari receipt penjamin. VClaim dan E-Klaim/grouper dipisahkan, belum live; Finance tetap native_pending tanpa posting GL/ERP. Sumber jenis layanan lain menunggu consumer klinis aktual. Gate RS untuk kebijakan biaya, kas/akun, profesi, provider, data, downtime dan kapasitas tetap terbuka. SOP/bukti: `docs/uat/t11.md`, `docs/uat/t11-claims.md`, ADR-0010 dan status implementasi.

### T12 — Integrasi end to end dan pilot rawat jalan

**Owner:** product owner, QA, champion unit, platform dan PIC mitra. **Prasyarat:** paket T00–T11 sesuai scope; I01–I08 yang dibutuhkan rilis.

- [x] `DEV-T12-01` Jalankan alur lengkap MPI → booking/registrasi → EMR → order/hasil → dispensing → kasir/klaim → laporan dengan aktor berbeda.
- [ ] `DEV-T12-02` Sahkan matriks kapabilitas pilot; buktikan acceptance criteria aktif, kontrol P0, SOP serta UAT terkait. Tandai FR yang masih parsial dan bagian di luar rilis, tanpa menyatakan seluruh domain sudah selesai.
- [ ] `DEV-T12-03` Lakukan dry run migrasi pasien/master/saldo awal, rekonsiliasi serta pemeriksaan mapping ID eksternal.
- [ ] `DEV-T12-04` Validasi integrasi production yang diperlukan: otorisasi, mapping, endpoint, status kirim, retry dan unknown outcome. Pilot JKN memasukkan eligibility/SEP dan proses klaim yang diperlukan.
- [ ] `DEV-T12-05` Uji beban pada workload representatif, akses pasien/role, kegagalan mitra, restart worker, backup/restore dan input downtime.
- [ ] `DEV-T12-06` Latih petugas tiap role, sediakan quick guide/SOP efektif, kontak bantuan, dashboard dan jalur eskalasi.
- [ ] `DEV-T12-07` Lakukan go/no-go berdasarkan paket konkret; aktifkan satu unit secara terkendali, pantau, lalu rekonsiliasi setiap siklus operasional.

**Deliverable:** aplikasi pilot yang diterima RS, hasil UAT, manifest rilis, bukti cutover/restore dan daftar perbaikan stabilisasi. **Gate:** tidak ada defect terbuka yang berpotensi salah pasien, bocor/hilang catatan, stok/uang ganda atau menghalangi layanan inti. Status ini hanya berlaku bagi kapabilitas/unit pada matriks rilis; requirement yang baru dipenuhi sebagian tidak ditandai selesai seluruhnya.

**Status engineering 1 Desember 2026:** alur sintetis lintas domain lulus pada database baru, beserta kontrol pilot berversi, sepuluh gate, bukti/review independen, issue, NO-GO/GO rehearsal dan manifest immutable. Validator migrasi tanpa DB write, workload40 request/4 pengguna, restart worker, input downtime terlambat, scanner/file privat dan drill restore terisi dengan akses aplikasi telah diverifikasi lokal. Delapan kelompok browser lulus. `DEV-T12-02`–`07` tetap belum dicentang sebagai penerimaan operasional: alat/matriks/runbook dan hasil sintetis tersedia, tetapi data nyata/source-to-target, integrasi production, workload RS, pelatihan serta aktivasi/pemantauan satu unit belum dilakukan. Ini paket konkret untuk penelaahan RS, bukan tanda seluruh T12 operasional selesai. Bukti: ADR-0011, `docs/uat/t12.md`, `t12-operations.md`, `t12-ui.md` dan matriks pilot.

## 6. Langkah pengembangan T13–T24

### T13 — IGD, ADT, rawat inap dan manajemen bed

**Owner:** Frontdesk/ADT, IGD, admisi dan kepala ruang. **Prasyarat:** T06–T07; gunakan hasil stabilisasi T12. **Acuan:** `FR-FO-02/05/06/07`, SOP-02.

- [x] `DEV-T13-01` Tambahkan registrasi IGD cepat/identitas sementara, triase dan hasil akhir layanan sesuai template RS tanpa menunggu administrasi lengkap.
- [x] `DEV-T13-02` Buat admission request, pencarian bed, reservation dengan expiry, penempatan dan daftar tunggu.
- [x] `DEV-T13-03` Implementasikan lock bed dan pemeriksaan interval untuk reservasi/bed stay, termasuk data backdated/import; index occupancy aktif saja tidak cukup.
- [x] `DEV-T13-04` Buat transfer unit/kelas/bed secara konsisten, waktu efektif, pengirim/penerima dan riwayat lokasi.
- [x] `DEV-T13-05` Pisahkan pulang klinis, keluar fisik, administrasi dan pembayaran; dukung rujuk/meninggal sesuai otorisasi serta dokumen yang diperlukan.
- [x] `DEV-T13-06` Hubungkan bed board, status blocked/cleaning/ready, housekeeping, charge kamar dan publikasi kapasitas sesuai kontrak.
- [x] `DEV-T13-07` Uji dua admisi pada bed terakhir, transfer batal, reservasi expired, transfer backdated, pasien tanpa identitas dan discharge saat tagihan masih terbuka.

**Deliverable:** ADT/bed board, episode IGD/inap, riwayat lokasi dan kontrak Care/Operations. **Gate pengembangan:** alur/konkurensi lokasi diterima. **Gate production inpatient:** T14, dukungan T17 serta penunjang/layanan lain yang diperlukan unit juga siap; T13 sendiri belum cukup untuk mengaktifkan rawat inap.

**Status engineering 1 Desember 2026:** `DEV-T13-01`–`07` dicentang untuk implementasi serta verifikasi sintetis engineering. Episode IGD/inap memakai encounter kanonis tanpa booking fiktif, MPI sementara dan dokter berwenang. Triase manual serta outcome berasal dari RME final dengan protokol terbit; admitted IGD menunjuk child inpatient pasien yang sama dengan penempatan aktif. Unit/dokter saat ini mengikuti penempatan/transfer sementara sumber registrasi dan histori tetap immutable. Reservasi/occupied dilindungi seluruh interval PostgreSQL; schema35 juga menjaga interval hold asal dan inspeksi ready independen. Biaya kamar memakai closed occupied segment, policy yang direview, quantity durasi aktual dan harga as-of awal occupied; invoice unpaid tidak menghalangi keluar fisik. Pengujian PostgreSQL/race, vet serta HTTP komposisi dan regresi T06/T07 telah lulus; bukti final browser/deployment dicatat pada dokumen UAT oleh pemeriksa run terkait. Checklist ini tidak menyatakan protokol atau aktivasi RS sudah diterima. `DEV-T13-06` mencakup kontrak status/inspeksi housekeeping dan metadata kapasitas lokal; Operations lengkap T17 serta publikasi/acknowledgement mitra tetap terbuka (`external_publication_verified=false`). Fondasi ini dipakai oleh Care/keperawatan/eMAR T14 yang statusnya dicatat pada tahap berikut di bawah; kesiapan operasional T14/T17, penunjang unit dan penerimaan T00/RS tetap berlaku. Acuan: `docs/adr/0012-t13-acute-adt.md`, `docs/uat/t13.md`, `t13-episodes.md`, `t13-adt.md`, `contracts/openapi/t13-episodes.yaml` dan `t13-adt.yaml`.

### T14 — Keperawatan, eMAR dan clinical pathway

**Owner:** Care, keperawatan, DPJP dan farmasi. **Prasyarat:** T13, resep T07, dispense/stok T10. **Acuan:** `FR-EMR-04/05/08`, `FR-CARE-01`, SOP-08.

- [x] `DEV-T14-01` Buat worklist pasien per unit/shift, asesmen keperawatan, observasi, rencana asuhan dan tugas tertunda.
- [x] `DEV-T14-02` Buat handover dengan pengirim, penerima, waktu serta acknowledgment; perubahan penugasan memperbarui scope akses.
- [x] `DEV-T14-03` Bangun eMAR dari instruksi aktif untuk alur rutin: jadwal, verifikasi pasien/obat, status administered/held/refused/not given dan alasan.
- [x] `DEV-T14-04` Pisahkan bukti instruksi, review farmasi, dispensing dan pemberian aktual. Perubahan resep tidak menulis ulang pemberian yang sudah tercatat.
- [x] `DEV-T14-05` Buat jalur dokumentasi obat darurat/late order bila disahkan RS: catat kejadian nyata, waktu input, alasan dan review susulan tanpa membuat verifikasi terdahulu palsu.
- [x] `DEV-T14-06` Tambahkan clinical pathway/care plan terversi, tugas, deviasi beralasan, evaluasi dan ringkasan pulang.
- [x] `DEV-T14-07` Hubungkan konsumsi/floor stock melalui Supply, rekonsiliasi, audit dan notifikasi tugas/hasil kritis.
- [x] `DEV-T14-08` Uji order dihentikan, dosis ditunda/tidak diberikan, pencatatan terlambat, koreksi addendum, handover dan input ulang setelah downtime.

**Deliverable:** nursing workspace, eMAR, handover dan pathway. **Gate:** pelaksanaan dan review memiliki status terpisah, riwayat tidak hilang, dan workflow unit telah disetujui pemilik klinis. Sistem mencatat protokol RS; tahap ini tidak mendefinisikan dosis atau keputusan terapi.

**Status engineering 1 Desember 2026:** `DEV-T14-01`–`08` dicentang untuk implementasi dan verifikasi sintetis engineering, dengan schema39 serta sumber Care/RME/Pharmacy/Supply yang terpisah. Penugasan unit/shift tidak menggantikan pemeriksaan People saat ini; current nurse/bidan atau DPJP berwenang menelaah asuhan, sedangkan admin teknis tanpa hubungan profesi ditolak. Catatan final dikoreksi melalui addendum. Handover menyimpan snapshot instruksi/task aktual dan acknowledgement penerima berbeda, tanpa memalsukan perpindahan fisik atau acknowledgement dokter. Pathway memakai template published/hash/versi, tugas dan deviasi memerlukan bukti final encounter yang sama serta evaluasi eksplisit. eMAR rutin memakai instruksi aktif dan penyerahan Pharmacy actual; jadwal/dosis/rute ditelaah manual dan pemeriksaan independen mengikuti kebijakan RS. Patient-dispensed tidak di-issue ulang oleh Supply, dan guard retur menjaga output yang telah diberikan. Instruksi RME dapat dihentikan terpisah dari fulfillment Pharmacy; tugas mendatang direkonsiliasi tanpa rewrite kejadian lama dan proses Pharmacy baru tidak meneruskan instruksi stopped. Darurat/late order bersifat opt-in published dengan waktu kejadian/input terpisah, sumber instruksi tersedia, review prescriber/apoteker pending dan ledger floor stock atomik atau rekonsiliasi susulan; review tidak mengklaim validasi terdahulu. Receipt/acknowledgement/eskalasi hasil kritis perawat tetap terpisah dari bukti dokter dan delivery eksternal. Workspace tersedia pada `/care`, `/care/encounters/{id}`, `/care/medication-review` serta tab RME Asuhan & eMAR. Bukti PostgreSQL/race, HTTP, browser dan deployment akhir beserta provenance aktual dicatat pada SOP/status terkait; checklist ini tidak menyatakan seluruh gate operasional telah diterima. **Tahap berikutnya T15**: bank darah, patologi dan penunjang khusus. T17 Operations/housekeeping, layanan penunjang unit, profesi/kewenangan, protokol, data nyata, perangkat, workload/downtime/recovery, training serta keputusan aktivasi T00/RS tetap terbuka. Acuan: `docs/adr/0013-t14-care-emar.md`, `docs/uat/t14.md`, `t14-care.md`, `t14-emar.md`, `t14-ui.md`, `contracts/openapi/t14-care.yaml` dan `t14-emar.yaml`.

### T15 — Bank darah, patologi dan penunjang khusus

**Owner:** Diagnostics dan unit terkait. **Prasyarat:** T09, T13–T14 jika terhubung inpatient. **Acuan:** `FR-DX-04/05/06/07`, SOP-05/09.

- [ ] `DEV-T15-01` Buat register unit komponen darah dengan identifier, status, masa berlaku, lokasi dan alokasi per pasien.
- [ ] `DEV-T15-02` Bangun permintaan, spesimen/uji, pencatatan kompatibilitas oleh petugas berwenang, release dan serah terima unit.
- [ ] `DEV-T15-03` Hubungkan verifikasi bedside, pemakaian, monitoring yang dicatat, retur/karantina/pemusnahan dan pelaporan reaksi ke Care/Quality.
- [ ] `DEV-T15-04` Buat patologi anatomi: kasus, spesimen, blok/slide, pemeriksaan tambahan, validasi dan laporan berversi.
- [ ] `DEV-T15-05` Tambahkan template/proses endoskopi/kardiologi dan lampiran yang relevan; gunakan order/hasil/charge yang sama kerangkanya.
- [ ] `DEV-T15-06` Uji satu unit darah dialokasikan dua pasien, scan mismatch, koreksi hasil, recall/retur dan traceability setiap penyerahan.

**Deliverable:** modul penunjang spesialis dan register darah khusus Diagnostics. **Gate:** seluruh unit/hasil dapat ditelusuri ke pasien/order; mismatch tidak dapat diteruskan tanpa koreksi sah. Aktifkan hanya layanan yang sudah memiliki workflow serta privilege tervalidasi.

### T16 — Layanan klinis khusus

**Owner:** Care dan masing-masing kepala layanan. **Prasyarat:** T13–T15 serta T17/T18 sesuai kebutuhan resource/layanan. **Acuan:** `FR-CARE-02`–`07`, SOP-04/10.

- [ ] `DEV-T16-01` Tentukan layanan aktif RS dan backlog terpisah per layanan; dahulukan layanan yang termasuk scope unit rollout berikutnya.
- [ ] `DEV-T16-02` Buat OK/anestesi: booking tim/ruang/alat, checklist, pra–intra–pascaoperasi, konsumsi dan handover pemulihan.
- [ ] `DEV-T16-03` Buat ICU/NICU/PICU: flowsheet, input/output, observasi berulang, provenance data alat, review dan tugas unit.
- [ ] `DEV-T16-04` Buat maternitas/neonatal: episode, template profesi dan hubungan ibu–bayi dengan MPI/encounter masing-masing, termasuk kelahiran multipel.
- [ ] `DEV-T16-05` Buat HD: jadwal pasien/mesin, sesi, observasi dan completion; resource mesin tidak boleh bentrok.
- [ ] `DEV-T16-06` Buat rehabilitasi medik/fisioterapi: rencana, sesi, terapis, penilaian perkembangan dan penyelesaian terverifikasi.
- [ ] `DEV-T16-07` Buat gigi/odontogram, onkologi dan jiwa dengan template, rangkaian sesi dan pembatasan informasi yang sesuai.
- [ ] `DEV-T16-08` Buat ambulans/home care: dispatcher, kendaraan/tim, penugasan, perjalanan, dokumentasi lapangan dan serah terima; hubungkan portal bila sudah aktif.
- [ ] `DEV-T16-09` Untuk setiap layanan, hubungkan consent, privilege, order/hasil, konsumsi, charge dan pelaporan; jalankan UAT normal, batal/darurat dan handover.

**Deliverable:** paket per layanan, template efektif, resource scheduler dan bukti UAT masing-masing unit. **Gate:** setiap layanan memiliki kelulusan sendiri; selesainya satu spesialis tidak menandakan semua layanan pada T16 sudah siap.

### T17 — Gizi, CSSD, linen, housekeeping dan transport

**Owner:** Operations dan unit layanan pendukung. **Prasyarat:** T08, T13 dan order/lokasi terkait. **Acuan:** `FR-SUP-03/04/05/07`, SOP-10/11.

- [ ] `DEV-T17-01` Buat order diet, alergi terkait makanan, versi diet aktif, cutoff produksi, jumlah porsi dan daftar distribusi per lokasi pasien.
- [ ] `DEV-T17-02` Tangani perubahan diet/lokasi setelah cutoff melalui tugas konfirmasi/penggantian; simpan bukti verifikasi penerima.
- [ ] `DEV-T17-03` Buat CSSD: identitas set, penerimaan, siklus, alat/operator, hasil kontrol, release/karantina, expiry dan distribusi/recall.
- [ ] `DEV-T17-04` Buat linen/laundry: serah terima, proses, inspeksi, distribusi, hilang/rusak dan rekonsiliasi jumlah.
- [ ] `DEV-T17-05` Buat tiket housekeeping dan konfirmasi kamar/bed siap melalui service ADT; Operations tidak mengubah tabel okupansi langsung.
- [ ] `DEV-T17-06` Buat transport pasien internal dan permintaan dukungan unit, dengan penugasan, status serta penerima.
- [ ] `DEV-T17-07` Hubungkan movement barang/bahan ke Supply bila relevan dan charge melalui Revenue sesuai kebijakan.
- [ ] `DEV-T17-08` Uji diet berubah saat distribusi, pasien transfer, set steril gagal/expired, recall, linen selisih dan bed belum dibersihkan.

**Deliverable:** operational worklists, traceability instrumen/linen/diet dan kesiapan lokasi. **Gate:** layanan pendukung yang dibutuhkan unit inpatient/OK telah diterima sebelum unit tersebut go-live.

### T18 — Pengadaan, vendor, gudang dan aset lengkap

**Sprint 4 · 17 Desember 2026.** [Alur PO sampai buku besar](docs/PANDUAN-PENGADAAN.md) telah diuji melalui `make test-procurement`. Sudah tersedia master pemasok, persetujuan PO, sisa pesanan, penerimaan parsial, valuasi stok, kartu aset berserial, pemeriksaan faktur, pembayaran, pencocokan bukti bank dan pembukuan. Selisih ditolak untuk diperiksa.

**Sprint 5 · 17 Desember 2026.** [Anggaran dan retur](docs/PANDUAN-ANGGARAN-DAN-RETUR.md) mencakup pusat biaya dan pagu tahunan, cadangan permintaan, perbandingan harga, pemilihan pemasok terpisah, komitmen PO, retur stok, nota kredit dan jurnal koreksi. Sisa pekerjaan T18 meliputi jenjang kewenangan berdasarkan nominal, revisi PO, penolakan saat penerimaan, retur aset, pemeliharaan dan integrasi jadwal alat.

**Sprint 7 · 17 Desember 2026.** [Gudang antarunit](docs/PANDUAN-GUDANG-ANTARUNIT.md) memisahkan permintaan, pengiriman dan penerimaan penuh. Usulan stok minimum per tujuan terhubung ke pengadaan setelah konfirmasi petugas. Opname, penarikan batch, bukti pemusnahan dan valuasi koreksi terhubung ke tugas serta buku besar. Uji ulang dengan `node tests/t08-smoke.mjs` dan `make test-procurement`. Transfer parsial, pengadaan darurat dan validasi lapangan RS masih terpisah.

**Sprint 6 · 17 Desember 2026.** [Register alat dan IPSRS](docs/PANDUAN-ASET-IPSRS.md) menghubungkan satu kartu aset yang sudah disetujui dengan satu alat, penanggung jawab, tenggat, laporan kerusakan, perintah kerja, bukti uji, keputusan independen, tugas dan penjadwalan poli serta radiologi. Uji lintas modul mencakup alat yang rusak setelah publikasi dan benturan antarunit. Pemetaan alat wajib per tindakan dan pemesanan beberapa alat sekaligus belum tersedia.

**Owner:** Supply/Assets, procurement, gudang, IPSRS dan finance. **Prasyarat:** T08, kontrak posting/mapping T05/T11. **Acuan:** `FR-SUP-01/02/06`, SOP-12.

- [ ] `DEV-T18-01` Buat vendor, penawaran, permintaan pembelian, cost center dan approval sesuai batas kewenangan.
- [ ] `DEV-T18-02` Buat PO, komitmen anggaran, perubahan/pembatalan dan outstanding quantity.
- [ ] `DEV-T18-03` Buat penerimaan parsial, batch/serial, pemeriksaan kondisi, penolakan/retur dan posting ke ledger yang sudah ada.
- [x] `DEV-T18-04` Cocokkan PO, penerimaan dan faktur pemasok. Tolak selisih dan tautkan utang, pembayaran serta sumber jurnal melalui Finance.
- [x] `DEV-T18-05` Lengkapi gudang/unit, in transit, reorder, stok opname, adjustment maker-checker, recall dan bukti pemusnahan.
- [x] `DEV-T18-06` Buat register aset, lokasi, serial, kondisi laik pakai, pemeliharaan/kalibrasi, kerusakan serta work order.
- [x] `DEV-T18-07` Hubungkan kondisi alat ke penjadwalan layanan dan aset operasional ke register aset finansial.
- [ ] `DEV-T18-08` Uji over receipt, PO parsial/batal, invoice duplikat, selisih opname, alat rusak dan posting ulang.

**Deliverable:** procurement lengkap, vendor/receipt matching, gudang dan maintenance assets. **Gate:** satu penerimaan memiliki satu mutasi sah, pengeluaran berotorisasi, dan alat tidak laik tidak muncul sebagai resource tersedia.

### T19 — Keuangan dan akuntansi lengkap

**Owner:** Finance, treasury, akuntansi dan tech lead. **Prasyarat:** T05, sumber Revenue/Supply T08/T11/T18; kontrak People dapat memakai fixture dulu. **Acuan:** `FR-FIN-01`–`06`, SOP-15.

- [ ] `DEV-T19-01` Konfirmasi mode native/ERP; tetapkan satu pemilik jurnal/GL resmi, COA, cost center, periode dan aturan pengakuan.
- [ ] `DEV-T19-02` Implementasikan jurnal dari sumber pendapatan, pembayaran, persediaan, pembelian, aset dan payroll memakai mapping berversi.
- [ ] `DEV-T19-03` Terapkan debit = kredit, source posting key unik, review/post dan reversal; event ulang tidak membentuk jurnal kedua.
- [ ] `DEV-T19-04` Lengkapi AP/AR, aging, pelunasan parsial, memo koreksi, pembayaran vendor dan rekonsiliasi bank.
- [ ] `DEV-T19-05` Lengkapi anggaran/komitmen/realisasi, kas/bank, aset finansial dan depresiasi sesuai kebijakan yang disahkan.
- [ ] `DEV-T19-06` Buat checklist close, lock periode, reopen berotorisasi dan laporan keuangan yang dapat ditelusuri ke sumber.
- [ ] `DEV-T19-07` Uji transaksi lintas periode, posting tertunda, retry, selisih subledger–GL, reversal dan event payroll sebelum payroll live.

**Deliverable:** Finance native atau adapter ERP, buku besar, rekonsiliasi dan closing. **Gate:** seluruh saldo contoh/awal cocok dengan sumber serta disetujui finance; status akuntansi pending tidak menyembunyikan transaksi operasional yang gagal diposting.

### T20 — SDM, roster, presensi dan payroll lengkap

**Sprint 8 · 17 Desember 2026.** [Penggajian bulanan](docs/PANDUAN-SDM-PAYROLL.md) menghubungkan presensi unit ke slip terbatas, beban, utang, pembayaran, rekonsiliasi bank dan buku besar native. Roster sudah memeriksa bentrok. Tukar shift, publikasi jadwal klinis, pembagian jasa dari Billing, penyelesaian potongan dan koreksi setelah final masih terbuka. Uji `make test-payroll` mencakup UAT-18A. Skenario staf keluar dengan presensi tertunda masih memerlukan proses penyelesaian.

**Owner:** People, HR, kepala unit, komite profesi dan finance. **Prasyarat:** staf/privilege T03, jadwal T06, kontrak Finance T19. **Acuan:** `FR-HR-01`–`06`, SOP-16.

- [ ] `DEV-T20-01` Lengkapi hubungan kerja, mutasi, kontrak, dokumen, masa berlaku dan histori penempatan dari fondasi staf yang sama.
- [ ] `DEV-T20-02` Lengkapi credentialing, review privilege, kompetensi/pelatihan dan reminder; sinkronkan konsekuensi izin ke IAM dan layanan klinis.
- [ ] `DEV-T20-03` Bangun roster/shift, cuti dan tukar jadwal, lalu publikasi jadwal layanan resmi ke Frontdesk tanpa dua sumber jadwal bertentangan.
- [x] `DEV-T20-04` Buat presensi, lembur, izin dan koreksi dengan nilai awal, alasan serta approval.
- [x] `DEV-T20-05` Buat komponen payroll/remunerasi/jasa pelayanan, rumus terversi, draft run, review, finalisasi dan slip terbatas.
- [x] `DEV-T20-06` Hubungkan pembayaran treasury dan jurnal; pilih idempotency key agar rerun/perubahan tidak membayar dua kali.
- [ ] `DEV-T20-07` Uji privilege expired, staf keluar, roster bentrok, koreksi periode terkunci, perhitungan ulang serta batas akses gaji.

**Deliverable:** HR/roster/payroll native atau adapter HRIS dan bukti rekonsiliasi. **Gate:** input serta hasil payroll disahkan HR/finance, dan perubahan kepegawaian memengaruhi akses sesuai waktu efektif.

### T21 — Mutu, keselamatan, PPI dan kepatuhan lengkap

**Owner:** Quality, tim mutu/PPI, rekam medis dan pemilik unit. **Prasyarat:** irisan awal T03 dan sumber domain terkait. **Acuan:** `FR-QUAL-01`–`06`, SOP-17.

- [ ] `DEV-T21-01` Kembangkan intake insiden/keluhan awal menjadi klasifikasi, penugasan, investigasi, bukti dan tindak lanjut terbatas.
- [ ] `DEV-T21-02` Buat surveillance PPI/HAI dengan definisi kasus, sumber denominator, validasi dan follow-up.
- [ ] `DEV-T21-03` Buat indikator mutu, audit klinis, register risiko, mitigasi dan bukti akreditasi per unit/periode.
- [ ] `DEV-T21-04` Hubungkan farmakovigilans dari Pharmacy/Care dan kasus klinis tanpa menyebarkan identitas ke dashboard umum.
- [ ] `DEV-T21-05` Buat corrective action dengan PIC, tenggat, bukti efektivitas dan review penutupan.
- [ ] `DEV-T21-06` Lengkapi document control, sosialisasi/bukti baca, versi efektif dan arsip versi usang.
- [ ] `DEV-T21-07` Uji kerahasiaan laporan, kasus duplikat, indikator direvisi, denominator nol, tindakan terlambat dan hak auditor.

**Deliverable:** workflow Quality lengkap, surveillance dan indikator terverifikasi. **Gate:** status dugaan/tervalidasi dan versi indikator jelas; perubahan sumber tetap dilakukan melalui domain asal.

### T22 — Portal pasien, CRM dan telemedicine

**Owner:** Patient/CRM, layanan pelanggan, klinis dan security. **Prasyarat:** T04, T06–T07, T09, T11, platform izin/file T02. **Acuan:** `FR-PAT-01`–`06`, SOP-18.

- [ ] `DEV-T22-01` Buat akun pasien dan penautan MPI dengan verifikasi; mengetahui NIK/MRN atau memiliki nomor telepon saja tidak cukup untuk membuka RME.
- [ ] `DEV-T22-02` Buat grant wali/delegasi, bukti, scope, expiry dan revoke; uji pergantian kontak dan salah taut pasien.
- [ ] `DEV-T22-03` Gunakan API booking/kuota Frontdesk yang sama untuk booking/check-in, ubah/batal dan antrean mandiri.
- [ ] `DEV-T22-04` Buat publication policy hasil/resume/resep, versi koreksi dan download melalui pemeriksaan izin backend setiap request.
- [ ] `DEV-T22-05` Tampilkan invoice/payment milik pasien melalui Revenue; tambah preferensi notifikasi, call center, feedback dan survei ke Quality.
- [ ] `DEV-T22-06` Buat telemedicine bila diaktifkan: jadwal, consent, encounter, catatan ke EMR dan penanganan putus koneksi; hubungkan home care bila relevan.
- [ ] `DEV-T22-07` Uji patient ID/URL file orang lain, revoke wali, hasil belum dirilis, cache sesi, callback payment dan akses perangkat ponsel.

**Deliverable:** portal responsif, CRM dan telemedicine sesuai scope. **Gate:** portal tidak memiliki data klinis yang diedit terpisah, kuota tetap satu sumber, dan batas publikasi/relasi pasien telah dibuktikan.

### T23 — Dashboard, laporan regulator dan BI lengkap

**Owner:** Insight, pemilik laporan dan analis. **Prasyarat:** kontrak sumber domain; dashboard minimum sudah dibangun per rilis. **Acuan:** `FR-BI-01`–`06`, `FR-INT-08`.

- [ ] `DEV-T23-01` Tetapkan kamus metrik: BOR/ALOS/TOI/BTO, waktu tunggu, kunjungan, pendapatan, kas, klaim, mutu, stok dan SDM; simpan formula/versi, periode dan definisi denominator.
- [ ] `DEV-T23-02` Bangun read model atau dataset terkontrol beserta provenance/lineage dan watermark/cutoff; jangan menambah beban query besar pada jalur layanan inti.
- [ ] `DEV-T23-03` Lengkapi dashboard per role, filter fasilitas/unit, drill-down sesuai izin dan waktu refresh yang terlihat.
- [ ] `DEV-T23-04` Buat laporan manajemen/regulator sesuai format aktif; hubungkan pengiriman API/file ke Connect dengan status terpisah dari pembuatan file.
- [ ] `DEV-T23-05` Buat export job, pembatasan data, audit unduh dan dataset BI/data warehouse bila dibutuhkan skala/analitik RS.
- [ ] `DEV-T23-06` Rekonsiliasi angka pada cutoff yang sama; pisahkan charge/invoice/pendapatan akuntansi/kas dan stok tersedia/karantina.
- [ ] `DEV-T23-07` Uji data terlambat/revisi, denominator nol, ekspor besar, scope unit dan dampak performa pada transaksi.

**Deliverable:** kamus indikator, dashboard lengkap, format regulator dan dataset analitik. **Gate:** setiap angka penting dapat ditelusuri serta direproduksi; laporan operasional tidak bergantung pada pembangunan data warehouse besar.

### T24 — Rollout seluruh unit, stabilisasi dan pengembangan berikutnya

**Owner:** sponsor, product owner, pemilik domain, QA dan operasi. **Prasyarat:** seluruh domain yang termasuk layanan RS siap sesuai gate rilis.

- [ ] `DEV-T24-01` Susun paket rollout per unit: fitur aktif, master, pengguna/privilege, integrasi, data awal, training serta alur pengecualian.
- [ ] `DEV-T24-02` Jalankan regression end to end, uji beban aktual, review izin, migrasi dry run serta drill downtime/restore sesuai paket.
- [ ] `DEV-T24-03` Putuskan cutover per unit dari bukti; catat cutoff, transaksi delta, source of truth dan rencana pembatalan yang menjaga data baru.
- [ ] `DEV-T24-04` Aktifkan bertahap dan lakukan pendampingan; pantau salah identitas, task klinis, backlog, posting stok/uang/GL serta keluhan pengguna.
- [ ] `DEV-T24-05` Rekonsiliasi setelah tiap siklus layanan dan close periode yang relevan; perbaiki defect sebelum memperluas scope.
- [ ] `DEV-T24-06` Serahkan runbook, dashboard, daftar akses, jadwal backup/restore, ownership dan on-call kepada tim operasi.
- [ ] `DEV-T24-07` Prioritaskan optimasi dari metrik nyata. Perluasan multi-RS/shared tenancy, aplikasi native atau ekstraksi service memakai ADR dan scope terpisah bila dibutuhkan.

**Deliverable:** Aluraya operasional pada seluruh unit dalam scope, bukti penerimaan per unit dan backlog peningkatan. **Gate:** sponsor/pemilik layanan menerima hasil, data serta dukungan operasional; instalasi satu RS yang lengkap tidak otomatis berarti kapabilitas jaringan multi-RS sudah tersedia.

## 7. Jalur integrasi dan pekerjaan paralel

Jalur berikut dibuka sejak T00–T02 dan dikerjakan mengikuti domain sumber yang tersedia. Operator dapat menguji stub/sandbox lebih awal; readiness production diperiksa sebelum unit terkait diluncurkan.

| Jalur | Mulai | Langkah berurutan | Gate pemakaian nyata |
| --- | --- | --- | --- |
| I01 — SATUSEHAT | Pencocokan IHS dari loket serta pengiriman dan rekonsiliasi kedatangan serta waktu mulai pemeriksaan dokter tersedia untuk sandbox. RME dapat mengirim diagnosis dari dokumen pilihan DPJP, memakai pasangan ICD-10 dan SNOMED CT dan menyimpan bukti Condition per diagnosis. Penutupan Encounter memakai bukti Condition dan waktu kepulangan aktual yang dicatat DPJP. Keluhan, durasi, kondisi keluar dan tindak lanjut memerlukan pemetaan lanjutan. Onboarding dan uji layanan mitra masih terbuka. T00 untuk onboarding; T03–T07 untuk mapping | Tetapkan PIC/otorisasi → peroleh sandbox → mapping organisasi/lokasi/practitioner/pasien/terminologi → kirim use case yang dibangun → simpan external ID/versi → validasi dependency/koreksi → uji backlog/reconciliation | Credential production fasilitas sah, profil/use case aktif teruji, owner error data dan monitoring tersedia |
| I02 — BPJS | T00; eligibility/SEP mengikuti T06 | Konfirmasi kerja sama/akses RS dan kontrak produk → dapatkan credential/UAT yang diotorisasi → bangun adapter server-side → eligibility/rujukan/SEP → jadwal/antrean/task/bed sesuai produk → uji arah masuk/keluar dan rekonsiliasi | Kebutuhan JKN pada unit pilot/rollout telah diuji, termasuk jalur pending dan exception administratif |
| I03 — E-Klaim/grouper | T00–T05 desain; T07/T11 data layanan sintetis di staging | Konfirmasi versi/sumber aturan → mapping diagnosis/prosedur/layanan → paket kelengkapan → review coder → grouping/export/submit → koreksi/resubmit → rekonsiliasi pembayaran | Terpisah dari VClaim, versi berkas/grouper tersimpan, tim casemix menerima hasil serta tidak ada pengajuan ganda |
| I04 — Alat/LIS/RIS/PACS | T00 inventaris; T07–T09 implementasi | Konfirmasi protokol/kontrak vendor → mapping identifier/order/accession → stub → sandbox/perangkat uji → validasi hasil/identitas → mismatch quarantine → uji downtime | Unit menerima chain of custody, matching pasien dan hasil; viewer berotorisasi serta prosedur manual/downtime jelas |
| I05 — Payment dan notifikasi | T05 desain; T11 transaksi | Pilih provider → sandbox → signature/callback → external ID/deduplikasi → unknown/reconciliation/refund → template pesan minimum → preferensi/status kirim | Callback sah, transaksi ganda ditolak, settlement cocok dan pesan tidak membocorkan data sensitif |
| I06 — SSO/TTE/ERP/HRIS | T00 keputusan; T02/T05 kontrak | Tetapkan provider dan owner data → protokol/izin → kontrak adapter → uji expiry/revocation → mapping sumber → verifikasi evidence/posting → rekonsiliasi | Satu sumber resmi per domain; tidak ada dua GL/payroll atau metode tanda tangan yang diklaim setara tanpa bukti |
| I07 — QA, security dan SOP | T00 dan setiap increment | Tetapkan traceability → skenario normal/exception → permission/concurrency/retry → review flow unit → UAT → training/SOP → regresi | Bukti untuk seluruh FR P0 paket rilis; defect kritis terselesaikan sebelum go-live |
| I08 — Migrasi, platform dan pemulihan | T00 inventaris; T01–T02 kerangka | Profil data → mapping/staging → dry run → validasi jumlah/relasi/saldo/lampiran → backup/restore → cutoff/delta → cutover → reconciliation/hypercare | Pemilik domain menyetujui saldo/identitas; RPO/RTO aktual terukur dan transaksi baru terlindungi saat pembatalan cutover |

### 7.1 Aturan menjalankan pekerjaan paralel

1. Sepakati OpenAPI, event schema dan contoh DTO terlebih dahulu; frontend dan consumer modul dapat memakai stub yang mematuhi kontrak tersebut.
2. Stub hanya untuk development/UAT terlabel. Jangan menampilkan hasil simulasi sebagai verifikasi mitra production.
3. Satu developer/modul tidak menulis tabel modul lain untuk mengejar integrasi cepat; gunakan interface aplikasi dan transaction coordinator.
4. PR migration memiliki urutan/checksum dan diuji bersama. Perubahan kontrak yang dipakai tim lain memerlukan review kompatibilitas.
5. Tugas yang menunggu mitra ditandai blocked pada backlog beserta PIC dan kebutuhan input; tim tetap mengerjakan bagian independen yang sudah memiliki kontrak.
6. Perubahan yang perlu atomik, seperti dispense–stok–charge, diselesaikan sebagai satu use case sebelum gate. Event async dipakai untuk turunan yang memang boleh tertunda.
7. Kontrak minimum Finance/People disepakati sejak awal; implementasi lengkapnya dapat berjalan paralel dengan pengembangan klinis lanjutan.

### 7.2 Dashboard minimum hadir bersama modul

- Frontdesk: antrean, booking terdampak dan encounter pending.
- EMR/Care: kelengkapan, draft/final, tugas, hasil kritis dan review pemberian darurat.
- Diagnostics/Pharmacy: order tertunda, spesimen ditolak, hasil belum dirilis, resep klarifikasi dan batch bermasalah.
- Revenue/Finance: payment unknown, charge exception, klaim pending dan accounting posting gagal.
- Supply/Operations: stok kritis/expired, transfer belum diterima, bed cleaning, diet berubah dan set karantina.
- Connect/platform: backlog/oldest age, retry/dead letter, error, storage serta backup/restore.

T23 memperluas dan menyatukan laporan; visibilitas operasional di atas tidak menunggu T23.

## 8. Pemetaan seluruh modul

| Kelompok kebutuhan pengguna | Fondasi / irisan awal | Penyelesaian modul lengkap | Acuan FR pada BRS |
| --- | --- | --- | --- |
| Admin dan master data | T02 akun/audit; T03 organisasi/staf/katalog; T04 MPI; T05 tarif/penjamin | Master formularium T10, data People T20 dan kontrol versi sepanjang pengembangan | FR-CORE-01–08; FR-HR-01/02; FR-REV-01; FR-PHARM-01 |
| Front office / pendaftaran | T06 jadwal, booking, antrean, registrasi dan penjamin | T13 IGD/rawat inap/ADT/bed, I02 BPJS dan T17 housekeeping | FR-FO-01–07 |
| RME / EMR | T07 asesmen/SOAP/vital/diagnosis/order/resep/consent/finalisasi | T14 eMAR/pathway; T16 template spesialis; I06 TTE bila diaktifkan | FR-EMR-01–08 |
| Layanan klinis | Rawat jalan T06/T07; IGD/inap T13/T14 | T16 OK/anestesi/ICU/NICU/PICU/maternitas/HD/rehab/gigi/onkologi/jiwa/ambulans/home care | FR-CARE-01–07 |
| Penunjang medis | T09 LIS/barcode, RIS/PACS dan hasil kritis; Pharmacy T10 | T15 bank darah/PA/kardiologi/endoskopi; fisioterapi T16 | FR-DX-01–07; FR-PHARM-*; FR-CARE-06 |
| Farmasi dan logistik | T08 stok/ledger/batch; T10 formularium/telaah/racikan/dispense/recall/narkotika | T17 CSSD/linen/gizi, T18 pengadaan/vendor/PO/gudang/aset/maintenance | FR-PHARM-01–07; FR-SUP-01–07 |
| Billing, kasir dan klaim | T05 tarif/paket/charge; T11 invoice/deposit/refund/piutang/coding/klaim | Ekstensi semua layanan; I02 BPJS, I03 E-Klaim/grouper dan T19 rekonsiliasi keuangan | FR-REV-01–07 |
| Keuangan dan SDM | Staf/privilege T03; kontrak jurnal T05/T11 | T19 GL/AP/AR/kas/bank/anggaran/cost center; T20 payroll/roster/absensi/credentialing | FR-FIN-01–06; FR-HR-01–06 |
| Mutu, keselamatan dan kepatuhan | Intake insiden dan SOP pilot T03; audit T02; farmakovigilans T10 | T21 PPI/HAI/audit klinis/risiko/akreditasi/keluhan/kontrol dokumen | FR-QUAL-01–06 |
| Portal pasien / CRM | Kontrak booking/hasil/billing dari T06/T09/T11; preferensi/notifikasi dasar I05 | T22 portal/wali/hasil/tagihan/telemedicine/call center/feedback/survei | FR-PAT-01–06 |
| Dashboard dan laporan | Worklist/dashboard minimum setiap increment | T23 BOR/ALOS/TOI/BTO, pendapatan/klaim/mutu/stok, manajemen/regulator/BI/data warehouse | FR-BI-01–06 |
| Integrasi, keamanan dan infrastruktur | T01–T02 platform; I01–I08 sejak awal | Konektor berkembang bersama domain dan diuji pada tiap gate rilis | FR-INT-01–08; SEC-*; NFR-* |

Tidak ada kelompok yang dianggap selesai hanya karena layar menu tersedia. Modul lengkap berarti use case, state, data, otorisasi, audit, pengecualian, integrasi yang diperlukan dan bukti UAT sesuai scope tersedia.

## 9. Rencana increment awal

Berikut urutan increment yang dapat langsung dipakai untuk merencanakan pekerjaan pertama. Increment bukan estimasi satu sprint atau jumlah minggu; ukur kapasitas tim, lalu pecah/kelompokkan task berdasarkan ukuran yang realistis.

| Increment | Fokus hasil | Tahap / bagian yang dikerjakan | Demo yang harus bisa ditunjukkan |
| --- | --- | --- | --- |
| INC-01 | Baseline dan aplikasi bisa berjalan | T00, T01 dan kerangka T02 | Checkout bersih → build → web/API/worker/database aktif; keputusan pilot tertulis |
| INC-02 | Pengguna dan master yang dapat dipercaya | T02–T03 | Login, scope unit, role/privilege, audit dan perubahan master; akses langsung yang tidak sah ditolak |
| INC-03 | Identitas pasien dan aturan biaya | T04–T05; T08 mulai paralel | Cari/buat pasien, kandidat duplikat, tarif/penjamin terversi dan simulasi satu charge |
| INC-04 | Kunjungan pasien pertama di staging | T06 dan irisan T07 | Booking → check-in → encounter → SOAP draft/final; klik ulang tidak menggandakan kunjungan |
| INC-05 | Order dan hasil | Selesaikan order T07, T09; lanjut T08 | Order lab/radiologi → worklist → hasil dirilis → tampil di EMR; mismatch ditolak |
| INC-06 | Resep sampai serah obat | T08 dan T10 | Telaah → batch → partial/full dispense → ledger + charge; rollback/retry teruji |
| INC-07 | Penyelesaian biaya dan penjamin | T11, I02/I03/I05 yang relevan | Invoice → bayar → receipt/refund → closing; klaim/unknown outcome dapat ditelusuri |
| INC-08 | Kesiapan pilot | T12, I01–I08 sesuai scope | UAT lintas role, migrasi dry run, drill downtime/restore, training dan go/no-go |

Setelah INC-08, gunakan pola increment yang sama untuk T13–T24. Satu paket inpatient misalnya harus menyatukan ADT, Care/eMAR, Pharmacy, dukungan gizi/cleaning dan penunjang yang dipakai unit; jangan memecah go-live sehingga petugas kehilangan jalur kerja wajib.

### 9.1 Jalur awal untuk developer tunggal atau tim kecil

1. Kerjakan bootstrap/platform dan fondasi satu per satu sesuai dependensi.
2. Bangun satu slice use case sampai UI dan backend teruji, lalu demo ke pemilik proses sebelum memperluas fitur.
3. Pakai stub/adapter test untuk mitra sambil PIC mengurus akses; jangan menggantung seluruh pengembangan pada satu credential.
4. Prioritaskan alur rawat jalan end to end terlebih dahulu, kecuali layanan pilot yang dipilih memerlukan domain lain lebih awal.
5. Minta review pemilik klinis/finance sesuai bidangnya; kapasitas developer kecil tidak menggantikan validasi proses RS.

## 10. Gate rilis dan cutover

### 10.1 Paket rilis

| Gate | Paket minimum | Bukti sebelum diluluskan |
| --- | --- | --- |
| G0 — Lingkungan siap | T01–T02 | Build/deploy ulang, migration, permission, audit, worker dan restore awal lolos |
| G1 — Pilot rawat jalan | T03–T12 sesuai scope, Quality minimum dan integrasi yang diperlukan | Satu flow end to end, master/saldo/migrasi diterima, seluruh P0 paket rilis lolos, training dan dukungan aktif |
| G2 — IGD / rawat inap | T13–T14, T17 serta T15/T16 sesuai layanan unit | Identitas darurat, bed interval, handover/eMAR, dukungan unit, penunjang dan resume/pulang teruji |
| G3 — Spesialis / back office | Paket domain T15–T21 yang akan diaktifkan | UAT layanan/otorisasi dan rekonsiliasi stok/uang/GL/payroll sesuai domain |
| G4 — Portal / analitik | T22–T23 sesuai scope | Verifikasi pasien/wali, publication/revoke/download, laporan/reconciliation dan load test |
| G5 — Rollout penuh | T24 untuk seluruh layanan yang dipilih RS | Penerimaan per unit, saldo/data benar, monitoring, runbook, on-call dan stabilisasi |

### 10.2 Matriks kapabilitas untuk rilis parsial

Matriks ini memperinci baseline fase pilot pada BRS. Product owner dan pemilik domain mengisi requirement/acceptance criteria yang masuk paket, status parsial dan proses resmi untuk bagian di luar Aluraya. Perubahan scope dicatat pada manifest dan backlog; prioritas BRS tidak diturunkan diam-diam.

| Domain / irisan pilot | Yang diaktifkan pada G1 | Yang tetap belum lengkap / tindak lanjut |
| --- | --- | --- |
| People minimum | Identitas staf, penugasan dan privilege yang diperlukan aksi klinis; irisan FR-HR-01/02 | Presensi dan payroll FR-HR-04/05 tersedia untuk uji Sprint 8. Proses HR resmi tetap pada sumber yang dipilih RS sampai T20 diterima |
| Quality minimum | Intake/rujukan insiden ke PIC, kerahasiaan, SOP pilot dan versi efektif; irisan FR-QUAL-01/06 | Investigasi lengkap/PPI FR-QUAL-01/02 dan fitur lain belum dinyatakan selesai; mekanisme mutu/PPI resmi RS tetap berjalan dan referensi kasus dijaga sampai T21 |
| EMR rawat jalan | Asesmen, order/resep, final/addendum, consent dan ringkasan sesuai layanan pilot | Bila ada pemberian obat oleh petugas pada pilot, FR-EMR-04 dan irisan T14 yang diperlukan ikut G1; fitur pathway atau inpatient yang tidak dipakai tetap di luar paket |
| Penunjang / klinis khusus | Hanya layanan yang benar-benar dipakai pasien pilot, lengkap dengan permission/validasi/hasil/koreksi | Bank darah, HD, OK atau layanan spesialis lain dimajukan bila pilot menggunakannya; tidak dilabel siap hanya karena order/menunya ada |
| Finance minimum | Kontrak posting dan rekonsiliasi sumber Revenue dengan Finance/ERP resmi | GL penuh serta fungsi Finance lain belum dinyatakan selesai sebelum T19; status pending/selisih memiliki PIC dan bukti penyelesaian |
| Laporan / portal | Dashboard minimum bagi unit aktif dan pengiriman yang diperlukan rilis | BI/portal lengkap belum aktif sebelum gate T22/T23; akses pasien tidak dibuka dari layar staf sebagai jalan pintas |

Sebuah FR yang baru dipenuhi sebagian tetap berstatus parsial pada traceability. Gate memeriksa seluruh acceptance criteria untuk kapabilitas aktif serta kontrol P0 yang melekat padanya. Jika kontrol wajib tidak dapat dipenuhi, kapabilitas itu belum boleh diaktifkan; proses di luar aplikasi harus jelas owner dan sumber datanya.

### 10.3 Checklist setiap rilis production

- [ ] Scope, versi build/migration dan feature yang diaktifkan tercatat pada manifest.
- [ ] Matriks kapabilitas/requirement paket disahkan; seluruh acceptance criteria aktif dan kontrol P0 terkait memiliki bukti uji, sementara FR parsial/belum aktif ditandai dengan jujur.
- [ ] Tidak ada defect kritis yang dapat menyebabkan salah pasien, kebocoran/kehilangan catatan, uang/stok ganda atau penghentian layanan inti.
- [ ] Master, formulir, terminologi, tarif, privilege, akun serta credential yang dibutuhkan telah diverifikasi.
- [ ] Migration dan data awal diuji; source ID, jumlah, relasi, saldo serta lampiran direkonsiliasi.
- [ ] Backup/restore dan downtime kit diuji; pemilik layanan mengetahui cara melanjutkan pencatatan saat sistem gagal.
- [ ] Integrasi memiliki bukti nyata sesuai lingkungan; stub tidak terbuka sebagai layanan production.
- [ ] SOP/quick guide efektif, petugas terlatih, PIC bantuan/on-call dan jalur eskalasi tersedia.
- [ ] Pemilik rilis dan RS menyetujui go/no-go berdasarkan hasil di atas.

### 10.4 Urutan cutover per unit

1. Konfirmasi scope dan sumber data resmi sesudah cutover; tetapkan waktu cutoff serta siapa yang menghentikan/membuka trafik.
2. Ambil backup/checkpoint dan catat perubahan sumber/delta; bekukan bagian yang memang disepakati.
3. Muat data idempoten, validasi mapping, saldo, relasi dan lampiran; pemilik data memeriksa laporan selisih.
4. Jalankan smoke test dengan role/unit sebenarnya pada data uji yang ditetapkan, tanpa transaksi palsu bercampur pelayanan nyata.
5. Putuskan go/no-go; buka unit secara bertahap dan pantau alur prioritas serta backlog.
6. Rekonsiliasi transaksi baru, termasuk klinis, stok, uang, klaim dan respons mitra; tangani exception dengan PIC.
7. Bila harus membatalkan cutover, lindungi dan rekonsiliasi seluruh delta sebelum kembali ke sistem sebelumnya. Jangan menimpa pelayanan baru dengan snapshot lama.
8. Tutup masa pendampingan setelah indikator stabilisasi yang disepakati tercapai, lalu serahkan operasi rutin.

## 11. Template backlog dan bukti selesai

### 11.1 Template satu issue pengembangan

```markdown
# DEV-Txx-nn — Nama use case

- Tahap / produk:
- Requirement BRS (FR/RULE/SEC/NFR):
- SOP / UAT terkait:
- Owner engineering / pemilik proses RS:
- Dependensi issue / kontrak / master:
- Scope rilis / feature flag:

## Tujuan dan alur

Siapa melakukan apa, pada data pasien/encounter/unit mana, dan hasilnya.

## Pekerjaan

- [ ] Flow/UI: normal, empty, error, pending, konflik, koreksi.
- [ ] Data: migration, constraint, index, snapshot/versi.
- [ ] Backend: use case, permission/privilege, transaction boundary.
- [ ] API/event: DTO, idempotency, outbox/inbox, error contract.
- [ ] Frontend: form, validasi, feedback, aksesibilitas.
- [ ] Audit/observability: aksi, actor, correlation dan alert.
- [ ] Uji: normal, izin, retry/concurrency dan kegagalan yang relevan.
- [ ] SOP/migrasi/training/runbook bila terpengaruh.

## Acceptance criteria

Given [kondisi], when [aksi], then [hasil yang dapat dibuktikan].
Sertakan skenario penolakan dan pemulihan yang relevan.

## Bukti selesai

- Commit/PR dan versi build:
- Hasil tes/UAT:
- Reviewer engineering:
- Penerimaan pemilik proses:
- Risiko/keputusan terbuka yang memengaruhi rilis:
```

### 11.2 Template laporan kemajuan

| Tahap / issue | Status | Bukti yang tersedia | Kendala / dependensi | PIC / tindakan berikutnya |
| --- | --- | --- | --- | --- |
| DEV-Txx-nn | Planned / Ready / In progress / Review / UAT / Accepted / Blocked | PR, demo, hasil test atau sign-off | Item konkret yang belum tersedia | Nama peran dan aksi |

`Accepted` berarti acceptance criteria pada scope issue terpenuhi. `Production` dicatat pada manifest rilis terpisah; tidak disimpulkan dari status issue saja. Tidak perlu menyatakan persentase progres dari jumlah layar/menu.

### 11.3 Definition of Done lintas modul

- Backend dan UI use case bekerja pada database nyata di lingkungan test/staging.
- Data ownership, permission/privilege, transaksi, versi serta audit mengikuti BRS.
- Failure path relevan diuji: klik ulang/retry, konflik, cancellation/reversal, akses tidak sah dan mitra gagal.
- Migration/OpenAPI/event dan dokumentasi operasional diperbarui sesuai perubahan.
- CI dan test yang relevan lolos; hasil dapat dihubungkan ke requirement dan build.
- Pemilik proses menerima flow/data yang menjadi kewenangannya; pekerjaan yang menunggu input eksternal diberi status serta owner yang jelas.

## 12. Checklist memulai proyek

Urutan pekerjaan pertama yang disarankan setelah dokumen ini:

- [ ] Tetapkan scope pilot dan isi keputusan T00 yang memengaruhi fondasi.
- [ ] Buat backlog `DEV-T00-*` dan `DEV-T01-*`; setiap item memiliki owner dan acceptance criteria.
- [ ] Konfirmasi unit/dokter/staf, master awal, penjamin serta data lama yang akan dimigrasikan.
- [ ] Tetapkan PIC BPJS/SATUSEHAT/alat/mitra dan buka pekerjaan I01–I08 yang relevan.
- [ ] Inisialisasi repo dan stack pada T01 dengan konfigurasi development sintetis.
- [ ] Selesaikan IAM, audit, outbox, file privat dan restore awal T02 sebelum data pelayanan nyata.
- [ ] Bangun master/privilege, MPI, tarif dan ledger dasar sebagai fondasi modul berikutnya.
- [ ] Demo increment pertama yang benar-benar bekerja, catat bukti dan perbarui backlog berdasarkan review.

Rencana ini berhenti pada dokumentasi tahapan. Pembuatan codebase, koneksi production, impor data nyata dan peluncuran unit menjadi pelaksanaan tahap yang dipilih dari rencana ini.
