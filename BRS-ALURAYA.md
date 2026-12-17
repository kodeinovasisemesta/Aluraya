# Aluraya HIS — Business Requirements Specification, SOP, dan Arsitektur Sistem

| Atribut | Nilai |
| --- | --- |
| ID dokumen | ALR-BRS-001 |
| Versi | 1.0 — rancangan untuk review |
| Tanggal | 24 November 2026 |
| Lampiran pengembangan | 1 Desember 2026 — empat flowchart layanan dipetakan ke SOP bagian 8 dan arsitektur bagian 9, dengan acuan implementasi T14 |
| Brand | Aluraya Health |
| Produk | Aluraya HIS — Hospital Information System / SIMRS |
| Tagline | Menyatukan alur layanan kesehatan. |
| Frontend | Next.js, TypeScript, Chakra UI |
| Backend | Go (Golang), GORM |
| Database | PostgreSQL |
| Arsitektur | Modular monolith; API dan worker dari satu codebase backend |
| Lokasi proyek | `/Users/rly/Project/aluraya` |
| Acuan brand | `brand-aluraya.md` di root proyek |

Dokumen ini menjadi baseline kebutuhan bisnis, rancangan pengalaman pengguna, SOP penggunaan sistem, dan arahan teknis pengembangan. Semua kemampuan merupakan kebutuhan yang akan dibangun, bukan fitur yang sudah tersedia. SOP di sini mengatur pencatatan dan alur kerja aplikasi; keputusan perawatan, protokol klinis, dan kewenangan profesi mengikuti kebijakan RS. Pemilik proses RS perlu meninjau SOP sebelum digunakan dalam operasional nyata.

## Daftar isi

1. [Tujuan bisnis dan ukuran keberhasilan](#1-tujuan-bisnis-dan-ukuran-keberhasilan)
2. [Asumsi, cakupan, dan prioritas](#2-asumsi-cakupan-dan-prioritas)
3. [Struktur produk dan kepemilikan domain](#3-struktur-produk-dan-kepemilikan-domain)
4. [Pengguna dan matriks kewenangan](#4-pengguna-dan-matriks-kewenangan)
5. [Rancangan pengalaman pengguna](#5-rancangan-pengalaman-pengguna)
6. [Kebutuhan fungsional](#6-kebutuhan-fungsional)
7. [Aturan bisnis dan status transaksi](#7-aturan-bisnis-dan-status-transaksi)
8. [SOP operasional sistem](#8-sop-operasional-sistem)
9. [Arsitektur sistem](#9-arsitektur-sistem)
10. [Arsitektur data dan model konseptual](#10-arsitektur-data-dan-model-konseptual)
11. [Kontrak API dan event](#11-kontrak-api-dan-event)
12. [Integrasi eksternal](#12-integrasi-eksternal)
13. [Keamanan dan tata kelola data](#13-keamanan-dan-tata-kelola-data)
14. [Kebutuhan nonfungsional](#14-kebutuhan-nonfungsional)
15. [Deployment dan operasional teknologi](#15-deployment-dan-operasional-teknologi)
16. [SOP pengembangan dan rilis](#16-sop-pengembangan-dan-rilis)
17. [Pengujian dan kriteria penerimaan](#17-pengujian-dan-kriteria-penerimaan)
18. [Roadmap implementasi](#18-roadmap-implementasi)
19. [Risiko, keputusan terbuka, dan persetujuan](#19-risiko-keputusan-terbuka-dan-persetujuan)
20. [Glosarium dan sumber](#20-glosarium-dan-sumber)

## 1. Tujuan bisnis dan ukuran keberhasilan

Aluraya HIS menyatukan pendaftaran, pelayanan klinis, penunjang, obat, persediaan, pendapatan, keuangan, SDM, mutu, dan pelaporan dalam satu pengalaman kerja. Data pasien dan encounter menjadi penghubung layanan; setiap transaksi mempertahankan penulis, waktu, fasilitas/unit, status, dan jejak perubahan.

| ID | Tujuan | Ukuran penerimaan / pengukuran |
| --- | --- | --- |
| BR-01 | Satu identitas pasien yang dapat ditelusuri | Seluruh encounter merujuk MPI; merge tidak menghilangkan identitas lama dan tidak mengubah dokumen final |
| BR-02 | Alur layanan lintas unit yang konsisten | Registrasi → RME → order/hasil → obat/tindakan → billing/klaim lolos UAT end to end |
| BR-03 | Mengurangi input berulang | Demografi, encounter, order, dan sumber charge direferensikan kembali; perubahan klinis tetap diverifikasi petugas |
| BR-04 | Integritas uang, obat, dan kapasitas | Uji paralel tidak menghasilkan satu bed untuk dua pasien, stok negatif, pembayaran ganda, atau charge ganda |
| BR-05 | Ketertelusuran dan pembatasan akses | Semua akses rekam medis, ekspor, perubahan hak, finalisasi, dan reversal menghasilkan audit yang dapat dicari |
| BR-06 | Integrasi yang dapat dipantau | Tiap pengiriman memiliki status, external ID bila berhasil, error aman, attempt, dan jalur rekonsiliasi |
| BR-07 | Keberlangsungan layanan | Simulasi downtime, pemulihan database/lampiran, dan rekonsiliasi data susulan berhasil sebelum go-live |
| BR-08 | Perbaikan operasional terukur | Waktu tunggu, kelengkapan RME, pending klaim, stockout, dan lama antrean integrasi dibandingkan dengan baseline RS |

Target pengurangan waktu tunggu atau kenaikan pendapatan ditetapkan setelah baseline nyata tersedia; dokumen ini tidak mengasumsikan persentase manfaat bisnis yang sudah terbukti.

## 2. Asumsi, cakupan, dan prioritas

### 2.1 Asumsi baseline

- Satu deployment melayani satu RS/legal operator, banyak unit, gedung, ruang, dan bed. Identitas `facility_id` disiapkan sejak awal untuk pemetaan fasilitas dan integrasi.
- RS lain yang menjadi pelanggan memakai deployment/database dan kredensial terpisah pada tahap awal. Shared SaaS lintas RS independen memerlukan keputusan arsitektur tambahan.
- Antarmuka utama berupa web desktop untuk staf; tablet mendukung ronde/eMAR; portal pasien responsif untuk ponsel. Aplikasi native bukan prasyarat awal.
- Bahasa utama Indonesia; waktu disimpan sebagai `timestamptz` dan ditampilkan sesuai zona waktu fasilitas, bukan selalu WIB. Nominal awal IDR; model tetap menyimpan kode mata uang.
- Master tarif, formularium, clinical pathway, hak akses, indikator, serta formulir diisi dan disahkan pemilik proses RS.
- Akses production BPJS/SATUSEHAT bergantung pada kredensial dan kewenangan RS. Sandbox memakai data sintetis; izin production bukan hasil otomatis dari pembangunan aplikasi.
- Dokumen ini mendeskripsikan cakupan penuh. Modul spesialis diaktifkan berdasarkan layanan RS; jadwal dan anggaran implementasi belum ditetapkan.

### 2.2 Dalam cakupan

Seluruh 12 kelompok kebutuhan yang diberikan pengguna: admin/master data; front office; RME; layanan klinis; penunjang; farmasi/logistik; billing/klaim; keuangan/SDM; mutu/keselamatan; portal/CRM; dashboard/laporan; serta integrasi/keamanan/infrastruktur. Kebutuhan tersebut dijabarkan menjadi domain pada bagian 3 dan requirement pada bagian 6.

### 2.3 Batas implementasi

- Aluraya menyimpan order, laporan, dan referensi imaging; PACS/DICOM server dan modalitas menjadi komponen spesialis yang diintegrasikan.
- Verifikasi eligibilitas atau status klaim dari mitra ditampilkan sesuai respons resmi; aplikasi tidak menjamin persetujuan pembiayaan.
- Grouper dan tarif klaim menggunakan sistem/versi resmi yang berlaku bagi RS; Aluraya tidak membuat algoritma pengganti grouper resmi.
- Tanda tangan finalisasi internal, informed consent, dan tanda tangan elektronik tersertifikasi merupakan kemampuan berbeda. Penyedia, sertifikat, dan bukti verifikasi untuk TTE tersertifikasi ditentukan saat integrasi.
- Tidak ada diagnosis, keputusan terapi, atau dosis otomatis yang diterapkan tanpa validasi dan persetujuan klinis. Alert klinis memerlukan sumber pengetahuan dan aturan yang dikelola RS.
- Payroll menghitung berdasarkan kebijakan yang dikonfigurasi; pengiriman dana payroll, bank, dan pelaporan pajak menjadi integrasi tersendiri bila diaktifkan.

### 2.4 Prioritas requirement

`P0` = fondasi atau kontrol yang harus ada saat domain terkait pertama kali go-live. `P1` = fungsi operasional domain lengkap yang dikembangkan bertahap. `P2` = perluasan dan optimasi. P0 tidak berarti semua domain harus diluncurkan serentak; paket pilot dijelaskan pada bagian 18. Label `kondisional` berarti wajib hanya bila layanan/kontrak itu aktif di RS.

## 3. Struktur produk dan kepemilikan domain

Struktur berikut memperluas draft brand untuk menampung cakupan penuh. Nama produk adalah pengelompokan kemampuan untuk pengguna dan komersial; tidak berarti setiap nama menjadi microservice atau database terpisah.

| Produk | Domain / schema utama | Kepemilikan data dan kemampuan |
| --- | --- | --- |
| Aluraya Core | `iam`, `master`, `mpi`, `audit` | Identitas dan izin, organisasi, identitas pasien, referensi bersama, audit |
| Aluraya Frontdesk | `scheduling`, `adt` | Jadwal/slot, antrean, registrasi, encounter administratif, perpindahan dan okupansi bed |
| Aluraya EMR | `emr` | Dokumen klinis, diagnosis, order klinis/resep, consent klinis, resume, versi final/addendum |
| Aluraya Care | `care` | Worklist layanan, keperawatan/eMAR, OK/anestesi, ICU, maternitas, HD, rehabilitasi dan spesialis lain |
| Aluraya Diagnostics | `diagnostics` | Spesimen, accession, hasil lab/patologi, laporan radiologi, referensi PACS, blood product traceability |
| Aluraya Pharmacy | `pharmacy` | Verifikasi resep, dispensing, racikan, farmasi klinis; saldo fisik dirujuk ke ledger Supply |
| Aluraya Supply | `supply`, `assets` | Item/batch, saldo dan ledger stok obat/alkes/nonmedis, procurement, vendor, aset dan pemeliharaan |
| Aluraya Operations | `operations` | Gizi/diet, CSSD, linen/laundry, transport internal, housekeeping dan logistik layanan |
| Aluraya Revenue | `revenue`, `claims` | Tarif jual/kontrak/paket, charge, invoice, pembayaran, deposit, refund, piutang layanan dan klaim |
| Aluraya Finance | `finance` | Chart of accounts, jurnal, general ledger, AP/AR akuntansi, anggaran, kas/bank, closing |
| Aluraya People | `people` | Staf, hubungan kerja, absensi, shift, payroll, credentialing/privilege dan pelatihan |
| Aluraya Quality | `quality` | Insiden, PPI/HAI, risiko, indikator mutu/akreditasi, audit dan kontrol dokumen |
| Aluraya Patient | `patient_portal`, `crm` | Akun pasien/wali, relasi akses, booking mandiri, publikasi hasil, keluhan/survei, telemedicine |
| Aluraya Connect | `integration` | Kontrak mitra, credential reference, mapping eksternal, delivery outbox/inbox dan rekonsiliasi |
| Aluraya Insight | `reporting` | Read model, definisi indikator, dataset laporan dan akses agregat |

Pemisahan yang harus dijaga: resep dimiliki EMR, penyerahan obat dimiliki Pharmacy, pemberian obat ke pasien dimiliki Care, dan pergerakan stok obat/alkes/barang dimiliki Supply. Register unit komponen darah merupakan persediaan khusus milik Diagnostics/bank darah dan tidak diduplikasi sebagai saldo item generik Supply. Revenue memiliki tarif/transaksi layanan; Finance memiliki jurnal terposting. Rujukan master di layar Core tetap diedit melalui service domain pemiliknya. `consent` akses data/portal dan informed consent klinis juga memiliki tujuan serta bukti persetujuan yang berbeda.

## 4. Pengguna dan matriks kewenangan

### 4.1 Persona dan kebutuhan utama

| Pengguna | Tugas utama | Informasi utama |
| --- | --- | --- |
| Petugas registrasi/call center | Cari pasien, booking, penjamin, registrasi | Demografi minimum, slot, nomor antrean, status administratif |
| Dokter/DPJP | Menilai pasien, order, resep, finalisasi resume | Ringkasan klinis, alergi, hasil, riwayat, tugas tertunda |
| Perawat/bidan | Asesmen, observasi, eMAR, handover | Daftar pasien unit, jadwal pemberian, order aktif, peringatan |
| Petugas lab/radiologi/bank darah | Proses order dan hasil | Worklist, identitas spesimen/pasien, status validasi dan komunikasi hasil |
| Apoteker/tenaga farmasi | Review resep dan dispensing | Alergi, regimen, stok batch, klarifikasi dan penyerahan |
| Kasir/casemix/verifikator | Tagihan, pembayaran, coding dan klaim | Charge, kontrak penjamin, kelengkapan berkas, respons mitra |
| Gudang/pengadaan/operasional | Stok, PO, aset, CSSD, diet dan linen | Permintaan unit, persediaan, jadwal, bukti penerimaan/penyerahan |
| Finance/HR | Jurnal, closing, staf, shift, payroll | Dokumen sumber, cost center, persetujuan dan data kepegawaian |
| Mutu/PPI/rekam medis | Audit, insiden, indikator, koreksi identitas | Data sesuai penugasan; identitas sensitif dibatasi |
| Manajemen | Memantau kinerja dan pengecualian | Agregat operasional/keuangan; drill-down berdasarkan kewenangan |
| IT/security/helpdesk | Akses, deployment, insiden dan integrasi | Telemetri tersamarkan; akses isi klinis memerlukan penugasan khusus |
| Pasien/wali | Booking, hasil yang dirilis, tagihan, feedback | Hanya data diri atau relasi perwalian yang sudah diverifikasi |

### 4.2 Matriks kontrol minimum

Izin ditetapkan per `role + action + facility/unit + relasi/penugasan pasien + konteks`. Memiliki role tidak otomatis memberi akses ke seluruh pasien. Kombinasi role diperbolehkan jika tidak melanggar pemisahan tugas.

| Aksi | Pelaksana | Pemberi persetujuan / kontrol |
| --- | --- | --- |
| Membuat pasien / koreksi demografi | Registrasi | Perubahan identitas utama ditinjau petugas rekam medis |
| Merge identitas pasien | Rekam medis berwenang | Reviewer berbeda; tautan alias dan bukti matching dipertahankan |
| Membaca/mengisi RME | Tim layanan terkait | Scope pasien/unit, privilege aktif; semua pembacaan diaudit |
| Finalisasi dokumen klinis | Penulis berwenang | Identitas penulis, privilege, waktu dan versi diverifikasi |
| Validasi hasil penunjang | Validator profesi terkait | Pembuat/validator berbeda bila kebijakan unit mensyaratkan |
| Dispensing / stok sensitif | Petugas farmasi/gudang berwenang | Verifikasi dan persetujuan sesuai jenis item/kebijakan RS |
| Refund / penyesuaian saldo / jurnal | Petugas domain | Maker-checker; pemohon tidak menyetujui transaksinya sendiri |
| Akses darurat lintas penugasan | Tenaga layanan yang memenuhi kebijakan | Break-glass berbatas waktu, alasan wajib, notifikasi dan review retrospektif |
| Mengubah role / credential mitra | Admin IAM / admin integrasi | Pemilik unit/security menyetujui; secret tidak tampil di audit |
| Ekspor data beridentitas | Petugas dengan tujuan resmi | Otorisasi ekspor terpisah, batas data, penerima dan audit unduh |
| Melihat gaji/biaya personal | HR/payroll yang ditugaskan | Manajemen klinis/IT tidak otomatis memiliki izin |

## 5. Rancangan pengalaman pengguna

### 5.1 Prinsip antarmuka

- Navigasi berdasarkan pekerjaan: Pendaftaran, Pelayanan, Penunjang, Farmasi, Supply/Operasional, Pendapatan, Finance, People, Mutu, Insight, dan Pengaturan.
- Context bar pasien selalu menunjukkan nama, nomor rekam medis, tanggal lahir/usia, encounter aktif, lokasi, dan alergi yang relevan. Nomor kamar bukan identitas pasien.
- Halaman kerja menampilkan status, penanggung jawab, waktu terakhir berubah, dan aksi berikutnya. Status simpan, status finalisasi, serta status kirim ke mitra ditampilkan terpisah.
- Pencarian pasien memakai beberapa atribut; hasil tidak otomatis memilih pasien hanya dari kemiripan nama. Peralihan pasien memerlukan konteks yang jelas dan melindungi draft belum tersimpan.
- Chakra UI menjadi dasar komponen dan token konsisten. Target aksesibilitas adalah WCAG 2.2 AA: keyboard, fokus, label/error yang terbaca, kontras dan status selain warna. Ini target desain yang akan diuji, bukan klaim sertifikasi. [Acuan WCAG 2.2](https://www.w3.org/TR/WCAG22/).
- Error menampilkan tindakan pemulihan dan correlation ID aman. Nomor identitas lengkap, diagnosis, token, serta payload integrasi tidak tampil pada layar publik/antrean.
- Draft tersimpan ke server dengan indikator waktu dan versi; konflik edit menampilkan perbandingan. Hindari menyimpan RME di localStorage atau service worker cache.
- Aksi finalisasi, pembatalan, refund, merge dan publikasi hasil menampilkan dampak, alasan serta konfirmasi yang sesuai risikonya.

### 5.2 Katalog layar awal

| ID | Layar | Konten dan aksi utama | State yang harus dirancang |
| --- | --- | --- | --- |
| UX-01 | Login & pilih unit | Login, MFA sesuai role, pilih scope kerja | Sesi habis, akun nonaktif, izin berubah |
| UX-02 | Worklist per role | Pasien/tugas, prioritas, filter unit/status | Kosong, loading, stale, error parsial |
| UX-03 | Cari/MPI pasien | Matching, buat identitas, alias/riwayat merge | Potensi duplikat, identitas sementara |
| UX-04 | Booking & registrasi | Slot, penjamin, rujukan, antrean | Slot habis, eligibilitas pending, no-show |
| UX-05 | Patient workspace | Ringkasan, timeline, dokumen, order, hasil | Akses ditolak, break-glass, konflik edit |
| UX-06 | ADT & bed board | Admission, transfer, okupansi/cleaning | Reservasi kedaluwarsa, bed diblokir, race |
| UX-07 | Dokumentasi & eMAR | Draft/final/addendum, jadwal pemberian | Alergi, dosis belum diverifikasi, ditunda/tidak diberikan |
| UX-08 | Lab/radiologi/bank darah | Spesimen, worklist, validasi dan komunikasi | Salah label, hasil kritis, revisi laporan |
| UX-09 | Resep & dispensing | Review, klarifikasi, batch, serah obat | Stockout, parsial, substitusi perlu persetujuan |
| UX-10 | Kasir & klaim | Charge, invoice, metode bayar, berkas klaim | Timeout pembayaran, pending klaim, refund |
| UX-11 | Supply & operasional | PO, penerimaan, stok, CSSD, diet, aset | Selisih, karantina batch, recall, alat rusak |
| UX-12 | Finance/People/Quality | Jurnal/closing, payroll, insiden dan indikator | Periode terkunci, izin kedaluwarsa, akses terbatas |
| UX-13 | Integrasi & audit | Delivery status, error aman, rekonsiliasi | Unknown outcome, token kedaluwarsa, dead letter |
| UX-14 | Portal pasien | Booking, hasil dirilis, tagihan, feedback | Wali belum valid, hasil belum dirilis, akses dicabut |
| UX-15 | Dashboard & laporan | Definisi indikator, periode, filter, ekspor | Data tertunda, denominator nol, ekspor diproses |

Rancangan ini merupakan spesifikasi pengalaman pengguna. Mockup visual dan prototype interaktif menjadi pekerjaan desain lanjutan, dengan baseline alur dan kriteria di dokumen ini.

## 6. Kebutuhan fungsional

Seluruh kebutuhan berikut termasuk cakupan produk lengkap. Aktivasi modul bergantung pada layanan RS dan fase implementasi; ID kebutuhan tetap dipertahankan agar dapat ditelusuri ke desain, backlog, SOP, dan hasil UAT. Setiap operasi memakai konteks fasilitas, pengguna, waktu, serta alasan perubahan bila relevan. Pencatatan waktu membedakan waktu kejadian pelayanan dengan waktu entri.

Prioritas P0/P1 berlaku saat domain diaktifkan, sebagaimana bagian 2.4. Kontrol keselamatan, otorisasi, audit dan integritas data tetap wajib untuk fitur P1 yang sudah masuk paket rilis. Seluruh fitur spesialis bersifat kondisional terhadap layanan RS.

### FR-CORE — Admin, identitas, dan master data

Pemilik produk: **Aluraya Core**. MPI memiliki identitas pasien; master klinis memiliki penanggung jawab verifikasi; master tarif menjadi milik Revenue dan direferensikan oleh modul lain.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-CORE-01 | P0 | Kelola MPI, nomor rekam medis lokal, identitas alternatif, kontak, penanggung jawab, dan hubungan keluarga. | Petugas pendaftaran, rekam medis | Pencarian menampilkan kandidat duplikat; identitas eksternal yang tersedia diperiksa unik sesuai jenisnya; pasien tanpa NIK tetap dapat diregistrasi melalui alur terdokumentasi. |
| FR-CORE-02 | P0 | Sediakan pengajuan dan verifikasi penggabungan pasien duplikat beserta pemetaan semua ID lama. | Rekam medis, supervisor | Merge membutuhkan pemeriksaan petugas berwenang; referensi encounter tidak hilang; hasil pencarian ID lama mengarah ke pasien kanonis; histori merge dan mekanisme pemulihan terkontrol tersedia. |
| FR-CORE-03 | P0 | Kelola fasilitas, unit, poli, ruang, bed, kelas, lokasi gudang, dan hierarki organisasi dengan masa berlaku. | Administrator fasilitas | Kode unik per fasilitas; master yang sudah dipakai tidak dapat dihapus sehingga memutus histori; penonaktifan tidak mengubah kunjungan sebelumnya. |
| FR-CORE-04 | P0 | Kelola katalog diagnosis, tindakan, pemeriksaan, satuan, dan terminologi beserta versi dan mapping eksternal. | Rekam medis, komite terkait, administrator master | Mapping menyimpan sumber, versi, masa berlaku, dan status review; transaksi menyimpan referensi versi yang dipakai; perubahan tidak menulis ulang dokumen lama. |
| FR-CORE-05 | P0 | Kelola akun, profesi, penugasan unit, role, dan pembatasan akses berdasarkan konteks pelayanan. | Administrator akses, atasan unit | Pengguna tanpa izin mendapat penolakan di API meskipun memanggil endpoint langsung; akun nonaktif tidak dapat membuat sesi baru; perubahan akses dicatat. |
| FR-CORE-06 | P0 | Catat akses baca, perubahan, ekspor, pencetakan, persetujuan, dan akses darurat pada audit trail. | Keamanan informasi, auditor | Setiap peristiwa menyimpan aktor, fasilitas, objek, tindakan, waktu, dan correlation ID; akses darurat membutuhkan alasan dan muncul dalam antrean review. |
| FR-CORE-07 | P0 | Kelola consent, pemberi persetujuan/wali, tujuan penggunaan, lampiran, masa berlaku, dan pencabutan. | Admisi, dokter, petugas privasi | Sistem membedakan consent pelayanan dan pelepasan informasi; pencabutan berlaku pada penggunaan berikutnya sesuai kebijakan, tanpa menghilangkan histori persetujuan. |
| FR-CORE-08 | P0 | Kelola versi konfigurasi dan template per fasilitas dengan persetujuan sebelum aktif. | Administrator, pemilik proses | Template baru dapat diuji sebelum publikasi; pengguna melihat versi aktif; dokumen yang sudah ditandatangani tetap memakai snapshot template saat penandatanganan. |

### FR-FO — Front office, pendaftaran, dan ADT

Pemilik produk: **Aluraya Frontdesk**. ADT menjadi sumber resmi episode kunjungan, perpindahan pasien, serta okupansi bed.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-FO-01 | P0 | Kelola jadwal dokter, kuota poli, slot, cuti, booking, pembatalan, dan penjadwalan ulang. | Petugas jadwal, pendaftaran, pasien | Dua permintaan untuk slot terakhir tidak menghasilkan kelebihan kuota; perubahan jadwal menampilkan daftar booking terdampak dan notifikasi yang perlu ditindaklanjuti. |
| FR-FO-02 | P0 | Daftarkan rawat jalan, IGD, dan rawat inap dengan verifikasi identitas, sumber rujukan, dan penjamin. | Pendaftaran, admisi | Setiap kunjungan memiliki encounter ID unik; check-in ulang tidak menggandakan encounter; pasien IGD tidak dikenal dapat memakai identitas sementara yang ditautkan setelah verifikasi. |
| FR-FO-03 | P0 | Kelola antrean berdasarkan poli, dokter, loket, prioritas yang disetujui, dan status kehadiran. | Pendaftaran, perawat, petugas loket | Status menunggu, dipanggil, dilayani, dilewati, selesai, dan batal memiliki timestamp; display publik memakai identitas yang dibatasi. |
| FR-FO-04 | P0 | Kelola rujukan masuk/keluar serta hasil verifikasi penjamin dan dokumen SEP bila relevan. | Pendaftaran, petugas penjamin | Hasil cek menyimpan waktu dan sumber; kegagalan API memiliki status perlu tindak lanjut; override administratif membutuhkan otoritas dan alasan. |
| FR-FO-05 | P0 | Kelola reservasi bed, admission, transfer, izin keluar, dan discharge. | Admisi, kepala ruang, perawat | Dua transaksi tidak dapat menempati bed yang sama dalam interval bertumpang tindih; transfer mencatat lokasi asal/tujuan dan waktu efektif dalam satu perubahan konsisten. |
| FR-FO-06 | P0 | Kelola status bed kosong, dipesan, terisi, perlu dibersihkan, diblokir, dan siap pakai. | Kepala ruang, housekeeping, admisi | Discharge tidak otomatis membuat bed siap pakai; status siap perlu konfirmasi pembersihan; perubahan terlihat pada papan bed dan dipublikasikan ke integrasi sesuai konfigurasi. |
| FR-FO-07 | P0 | Kelola penyelesaian administratif kunjungan, pasien batal, no-show, rujuk, dan meninggal. | Admisi, rekam medis | Alasan serta status akhir terstruktur; status klinis pulang, penyelesaian administratif, dan penutupan tagihan dibedakan; kewajiban finansial tidak menjadi prasyarat pencatatan kejadian klinis. |

### FR-EMR — Rekam Medis Elektronik

Pemilik produk: **Aluraya EMR**. Order resep menjadi milik EMR/prescriber, verifikasi dan penyerahan obat menjadi milik Pharmacy, sedangkan administrasi obat/eMAR dimiliki Care dan ditampilkan kembali pada workspace EMR.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-EMR-01 | P0 | Tampilkan workspace pasien dengan dua identitas, encounter aktif, alergi, masalah aktif, dan riwayat relevan. | Dokter, perawat, tenaga klinis | Identitas pasien selalu terlihat saat input/order; perpindahan pasien memberi konteks jelas dan peringatan draft belum disimpan; riwayat tampil sesuai hak akses. |
| FR-EMR-02 | P0 | Rekam triase, asesmen, SOAP, diagnosis, vital sign, rencana perawatan, dan catatan perkembangan profesi. | Dokter, perawat, profesi pemberi asuhan | Form memvalidasi data wajib, satuan, dan waktu kejadian; penandatangan dan profesinya tercatat; data abnormal dapat ditandai sesuai konfigurasi RS tanpa menetapkan terapi otomatis. |
| FR-EMR-03 | P0 | Kelola order tindakan, pemeriksaan, konsultasi, dan e-resep dengan instruksi, prioritas, dan pembatalan. | Dokter berwenang | Order mengacu pasien/encounter dan status yang sah; submit ulang tidak menggandakan order; pembatalan setelah dikerjakan masuk alur koreksi dengan alasan. |
| FR-EMR-04 | P0 | Tampilkan eMAR dari Care pada workspace EMR, berbasis resep terverifikasi untuk alur rutin, jadwal, serta kejadian pemberian/tidak diberikan; dukung pencatatan darurat berotorisasi sesuai SOP-08. | Perawat, dokter | Pemberian mencatat petugas, waktu aktual, dosis, rute, dan identitas obat; dosis terlewat/ditolak mempunyai alasan; penyerahan farmasi tidak otomatis berarti obat telah diberikan. Catatan darurat ditandai pending review, mempertahankan waktu input/kejadian serta tidak mengklaim verifikasi farmasi sudah terjadi. |
| FR-EMR-05 | P1 | Kelola clinical pathway dan care plan dengan versi, tugas, target, serta deviasi. | DPJP, perawat, tim mutu | Pathway yang diterapkan tercatat versinya; deviasi memiliki alasan dan penanggung jawab; checklist tidak menandai tindakan selesai tanpa bukti pencatatan. |
| FR-EMR-06 | P0 | Kelola draft, review, tanda tangan, addendum, dan koreksi dokumen klinis. | Penulis, supervisor klinis, rekam medis | Dokumen bertanda tangan terkunci; addendum menyimpan referensi dokumen asli dan alasan; metode tanda tangan serta bukti verifikasinya dapat ditelusuri. |
| FR-EMR-07 | P0 | Susun resume pulang, rekonsiliasi obat, instruksi, surat medis, dan ringkasan rujukan. | DPJP, perawat, rekam medis | Ringkasan mengambil data tervalidasi dan dapat direview; tanda tangan serta penerima dokumen tercatat; pasien mendapat versi yang diizinkan. |
| FR-EMR-08 | P0 | Kelola notifikasi hasil kritis dan tugas klinis dengan acknowledgement serta eskalasi. | Dokter, perawat, petugas penunjang | Pengiriman, penerimaan, acknowledgement, dan eskalasi tercatat terpisah; notifikasi biasa tidak dianggap sebagai bukti dokter telah membaca hasil. |

### FR-CARE — Layanan klinis khusus

Pemilik produk: **Aluraya Care**, terhubung dengan EMR, Frontdesk, Diagnostics, Pharmacy, dan Revenue. Aktivasi setiap layanan mengikuti kapasitas RS; protokol pelayanan ditetapkan tim klinis RS.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-CARE-01 | P0 | Sediakan worklist rawat jalan, rawat inap, dan IGD beserta handover antarunit. | Dokter, perawat, koordinator layanan | Handover memuat pengirim, penerima, waktu, daftar masalah/order aktif, dan acknowledgement; satu encounter dapat memiliki beberapa episode unit tanpa kehilangan histori. |
| FR-CARE-02 | P1 | Kelola jadwal OK, kebutuhan tim/ruang/alat, checklist, catatan operasi, anestesi, dan pemulihan. | Tim bedah, anestesi, perawat OK | Konflik resource memicu penolakan/peringatan terkontrol; checklist menyimpan pelaksana dan waktu; catatan pra-, intra-, dan pascaoperasi terhubung ke kasus yang sama. |
| FR-CARE-03 | P1 | Sediakan flowsheet ICU/NICU/PICU untuk observasi berulang, input-output, dukungan alat, dan handover. | Dokter intensif, perawat | Nilai mencatat satuan, waktu pengukuran, sumber manual/alat, dan verifikasi; data alat tidak dipublikasikan sebagai data klinis tervalidasi tanpa aturan review. |
| FR-CARE-04 | P1 | Kelola episode maternitas, persalinan, neonatal, dan hubungan ibu-bayi. | Dokter obgyn, bidan, dokter anak | Ibu dan bayi memiliki patient ID masing-masing; hubungan ibu-bayi tersimpan eksplisit; nomor dan label bayi tidak tertukar pada kelahiran multipel. |
| FR-CARE-05 | P1 | Kelola sesi hemodialisis, jadwal mesin, jadwal pasien, asesmen sesi, dan dokumentasi penyelesaian. | Dokter, perawat HD | Booking mesin tidak bertumpang tindih; satu sesi menyimpan order, resource, observasi, komplikasi yang dicatat, serta hasil penyelesaian dan charge terkait. |
| FR-CARE-06 | P1 | Kelola rehabilitasi medik/fisioterapi, odontogram gigi, serta sesi onkologi dan layanan jiwa sesuai template profesi. | Dokter spesialis, terapis, dokter gigi | Tiap layanan memiliki template dan hak akses yang sesuai; episode/sesi terhubung ke rencana pelayanan; informasi sensitif dibatasi berdasarkan kebutuhan akses. |
| FR-CARE-07 | P1 | Kelola ambulans, transport pasien, dan home care dengan penugasan tim serta perlengkapan. | Dispatcher, tenaga klinis | Penugasan memiliki lokasi, waktu, tim, kendaraan bila relevan, status perjalanan, dan serah terima; dokumentasi di luar RS ditautkan kembali ke encounter yang benar. |

### FR-DX — Penunjang medis

Pemilik produk: **Aluraya Diagnostics**. Hasil final tetap dimiliki domain penunjang; EMR menampilkan hasil yang telah dirilis. Penyimpanan citra besar dikelola PACS, sementara HIS menyimpan referensi dan metadata.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-DX-01 | P0 | Kelola worklist order, pengambilan, penerimaan, pemrosesan, dan penolakan spesimen berbarcode. | Analis, perawat pengambil sampel | Barcode tertaut ke pasien, order, jenis spesimen, dan waktu; spesimen ditolak memiliki alasan dan kebutuhan recollect. Scan mismatch memblokir pengaitan/pemrosesan sampai koreksi identitas berotorisasi; label lama dan alasan koreksi dipertahankan. |
| FR-DX-02 | P0 | Terima hasil alat/manual, lakukan validasi teknis dan klinis, lalu rilis hasil laboratorium. | Analis, dokter penanggung jawab lab | Hasil memiliki satuan, nilai rujukan yang berlaku, identitas validator, dan versi; data belum dirilis tidak tampil sebagai hasil final di portal pasien. |
| FR-DX-03 | P0 | Kelola jadwal radiologi, modality worklist, pelaksanaan, pembacaan, dan laporan final. | Radiografer, radiolog | Accession ID menghubungkan order dengan studi PACS; link viewer mengikuti otorisasi pasien; koreksi laporan mempertahankan versi sebelumnya. |
| FR-DX-04 | P0 | Kelola permintaan darah, identifikasi produk, stok, status kecocokan, pelepasan, dan pelacakan pemakaian. | Bank darah, dokter, perawat | Setiap unit produk memiliki ID dan status; pelepasan memerlukan verifikasi sesuai kebijakan RS; pemakaian/retur dan pelaporan reaksi tertaut ke pasien serta unit produk. |
| FR-DX-05 | P1 | Kelola spesimen patologi anatomi, nomor kasus, pemrosesan, slide/blok, dan laporan. | Petugas PA, patolog | Rantai identitas kasus-spesimen-blok-slide dapat ditelusuri; hasil memiliki reviewer dan status rilis; permintaan pemeriksaan tambahan tercatat. |
| FR-DX-06 | P1 | Dukung pemeriksaan khusus seperti endoskopi/kardiologi dengan template, lampiran, dan validasi. | Dokter pemeriksa, petugas penunjang | Hasil tertaut ke order, encounter, dan pelaksana; lampiran dapat diakses sesuai izin; penyelesaian pemeriksaan memicu charge sekali saja. |
| FR-DX-07 | P0 | Kelola hasil kritis, hasil amendemen, dan pembatalan hasil dengan komunikasi terpantau. | Penanggung jawab penunjang, tim perawatan | Amendemen memiliki alasan dan pemberitahuan ulang; acknowledgement pihak penerima dapat ditelusuri; nilai historis tetap tersedia bagi auditor berwenang. |

### FR-PHARM — Farmasi dan obat

Pemilik produk: **Aluraya Pharmacy**. Pharmacy memiliki formularium, telaah dan dispensing obat; Supply memiliki proses pengadaan serta satu ledger fisik obat/alkes/barang. Pharmacy memerintahkan reservasi dan mutasi melalui kontrak service Supply dalam transaksi yang sama; tidak membangun ledger obat kedua.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-PHARM-01 | P0 | Kelola formularium, sediaan, kekuatan, satuan, konversi, mapping obat, dan aturan substitusi. | Apoteker penanggung jawab | Perubahan memiliki masa berlaku dan reviewer; konversi unit harus didefinisikan sebelum transaksi; substitusi menyimpan obat asal, pengganti, alasan, dan otorisasi. |
| FR-PHARM-02 | P0 | Review resep untuk kelengkapan, alergi, interaksi, dan masalah yang memerlukan klarifikasi. | Apoteker, dokter | Resep bermasalah berstatus klarifikasi dan kembali ke prescriber; override alert membutuhkan alasan; sumber dan versi pengetahuan obat dapat ditelusuri. |
| FR-PHARM-03 | P0 | Kelola dispensing, racikan, unit dose, penyerahan parsial, label, dan edukasi penyerahan. | Apoteker, tenaga teknis kefarmasian | Jumlah diserahkan tidak melebihi sisa order yang diotorisasi; batch sumber tercatat; transaksi ulang tidak menggandakan stok keluar/charge; partial dispense mempertahankan sisa. |
| FR-PHARM-04 | P0 | Kelola stok obat per lokasi, batch, kedaluwarsa, reservasi, transfer, dan stok opname. | Gudang farmasi, apoteker | Stok tersedia memperhitungkan reservasi/karantina; transaksi bersamaan tidak membuat saldo negatif; penyesuaian stok perlu alasan dan approval sesuai batas kewenangan. |
| FR-PHARM-05 | P0 | Kelola recall, karantina, retur pasien/unit, pemusnahan, dan kedaluwarsa. | Apoteker, supervisor gudang | Batch recall tidak dapat dipilih untuk dispensing; daftar pasien penerima batch dapat ditelusuri; retur hanya menambah stok layak pakai setelah verifikasi. |
| FR-PHARM-06 | P0 | Sediakan pencatatan dan rekonsiliasi obat dengan kontrol khusus, termasuk narkotika. | Apoteker berwenang, auditor | Mutasi dapat ditelusuri dari saldo awal sampai akhir per item/lokasi; penyerahan, koreksi, dan pemusnahan membutuhkan bukti serta otorisasi sesuai kebijakan RS. |
| FR-PHARM-07 | P0 | Dukung rekonsiliasi obat saat admission, transfer, dan pulang serta pelaporan dugaan efek samping. | Dokter, apoteker, perawat | Daftar obat asal, lanjut, berhenti, dan perubahan menyimpan keputusan klinisi; laporan dugaan efek samping tertaut ke obat dan diteruskan ke workflow mutu. |

### FR-SUP — Logistik dan layanan pendukung

Pemilik produk: **Aluraya Supply** untuk pengadaan, ledger seluruh persediaan dan aset/pemeliharaan; **Aluraya Operations** untuk CSSD, linen/laundry, gizi dan housekeeping. Formularium/telaah/dispense tetap dimiliki Pharmacy; mutasi obat/alkes/nonmedis memakai satu ledger Supply.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-SUP-01 | P0 | Kelola permintaan barang, persetujuan, vendor, penawaran, PO, dan penerimaan parsial. | Unit peminta, purchasing, gudang | Approval mengikuti nilai dan unit; penerimaan mengacu baris PO; jumlah berlebih memerlukan otorisasi; status outstanding PO dapat direkonsiliasi. |
| FR-SUP-02 | P0 | Kelola stok alkes/barang, serial dan batch, distribusi unit, stok opname, batas stok, recall dan pemusnahan. | Gudang, unit pemakai, Finance | Permintaan, pengiriman dan penerimaan terpisah. Proyeksi per lokasi menghitung kiriman layak dan sisa PO satu kali. Perubahan fisik dari opname dan pemusnahan mempunyai persetujuan independen serta jejak valuasi. |
| FR-SUP-03 | P0 | Kelola siklus CSSD dari instrumen kotor hingga distribusi set steril. | Petugas CSSD, perawat unit/OK | Identitas set, siklus, indikator hasil, pelaksana, dan lokasi distribusi terlacak; set gagal/expired diblokir; set yang dipakai dapat ditautkan ke tindakan bila kebijakan RS mensyaratkan. |
| FR-SUP-04 | P1 | Kelola linen kotor, pencucian, inspeksi, distribusi, kehilangan, dan penggantian. | Laundry, housekeeping, kepala unit | Kuantitas per serah terima dicatat kedua pihak; linen tidak layak tidak menambah stok siap pakai; selisih memiliki alasan serta tindak lanjut. |
| FR-SUP-05 | P0 | Kelola order diet, alergi terkait makanan, perubahan diet, produksi porsi, dan distribusi makan. | Ahli gizi, perawat, dapur | Daftar produksi mengambil diet aktif dan lokasi pasien pada cutoff; perubahan setelah cutoff ditandai; distribusi mencatat verifikasi pasien/diet dan status penerimaan. |
| FR-SUP-06 | P0 | Kelola aset, alat medis, lokasi, pemeliharaan, kalibrasi, kerusakan, dan work order. | IPSRS, teknisi, unit pemilik | Aset tidak laik ditandai tidak tersedia untuk penjadwalan; work order menyimpan teknisi, downtime, pekerjaan, dan bukti penyelesaian; jatuh tempo memicu tugas. |
| FR-SUP-07 | P0 | Kelola housekeeping ruang/bed dan kebutuhan dukungan layanan. | Housekeeping, kepala ruang | Tiket pembersihan tersambung ke lokasi, pelaksana, dan waktu; konfirmasi hasil dikirim ke ADT melalui alur resmi sehingga status bed konsisten. |

### FR-REV — Billing, kasir, dan klaim

Pemilik produk: **Aluraya Revenue**. Revenue memiliki tarif, charge, invoice, pembayaran pasien, serta klaim; buku besar dan pencatatan AP/AR akuntansi dimiliki Finance.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-REV-01 | P0 | Kelola versi tarif, paket, kontrak penjamin, kelas, diskon, dan masa berlaku. | Manajer tarif, kontrak, keuangan | Charge memakai snapshot tarif saat kejadian sesuai kebijakan; perubahan tarif tidak mengubah invoice final; paket menampilkan komponen termasuk/di luar paket. |
| FR-REV-02 | P0 | Tangkap charge dari tindakan, pemeriksaan, obat, kamar, dan layanan pendukung. | Unit layanan, billing | Setiap charge memiliki source event/transaction ID unik; event ganda tidak menambah tagihan; pembatalan layanan memicu pembalikan yang dapat dilacak. |
| FR-REV-03 | P0 | Kelola invoice, penjamin, cost sharing, deposit, pembayaran, refund, dan pembatalan finansial. | Kasir, billing, supervisor | Nilai tidak memakai floating point; refund mengacu pembayaran asli dan approval; receipt serta closing kas dapat direkonsiliasi; callback payment ganda diterapkan sekali. |
| FR-REV-04 | P0 | Kelola antrean coding diagnosis/prosedur, kelengkapan dokumen, klarifikasi, dan review casemix. | Coder, DPJP, verifikator | Diagnosis/prosedur tetap terhubung bukti klinis; perubahan coding memiliki alasan dan reviewer; berkas tidak lengkap tampil dalam worklist koreksi. |
| FR-REV-05 | P0 | Kelola persiapan grouper aktif RS, berkas E-Klaim, pengajuan, koreksi, dan resubmission dengan aturan yang dapat diberi versi. | Casemix, verifikator, petugas klaim | Sistem menyimpan skema/versi grouper, misalnya INA-CBG atau iDRG sesuai implementasi resmi RS, payload, hasil, dan versi klaim; status submitted hanya setelah dispatch tercatat, acknowledged setelah bukti penerimaan mitra; timeout ambigu direkonsiliasi sebelum retry dan tidak menggandakan pengajuan. |
| FR-REV-06 | P0 | Kelola status klaim BPJS, asuransi, dan korporat sampai rekonsiliasi pembayaran. | Petugas klaim, piutang, keuangan | Status pending/dispute/rejected dibedakan; selisih nilai diajukan, disetujui, dan dibayar dapat ditelusuri; pembayaran parsial tidak menutup sisa piutang. |
| FR-REV-07 | P0 | Kelola penutupan kasir/shift, selisih kas, dan pemisahan kewenangan koreksi. | Kasir, supervisor, keuangan | Closing memuat saldo awal, penerimaan, pengeluaran, dan saldo akhir; pembukaan ulang perlu otorisasi; petugas tidak menyetujui refund miliknya sendiri; aturan maker-checker selalu berlaku untuk refund. |

### FR-FIN — Keuangan dan akuntansi

Pemilik produk: **Aluraya Finance**, atau adapter ERP bila RS memakai sistem keuangan terpisah. Mode native/ERP dipilih saat implementasi sehingga setiap posting memiliki satu pemilik resmi.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-FIN-01 | P0 | Kelola chart of accounts, periode, cost center, sumber dana, dan aturan posting. | Akuntan, kepala keuangan | Akun yang dipakai tidak dapat dihapus; mapping terversi dan diuji; transaksi pada periode tertutup ditolak atau diproses sebagai penyesuaian berotorisasi. |
| FR-FIN-02 | P0 | Bentuk jurnal berimbang dari billing, pembayaran, pembelian, stok, aset, dan payroll. | Akuntan, sistem posting | Total debit sama dengan kredit; source posting key unik; kegagalan atau retry tidak menggandakan jurnal; koreksi menggunakan reversal/adjustment dan mempertahankan jejak awal. |
| FR-FIN-03 | P0 | Kelola AP/AR, aging, pelunasan parsial, memo kredit/debit, dan rekonsiliasi subledger. | AP, AR, akuntan | Saldo per pihak/kontrak cocok dengan transaksi sumber; selisih subledger-GL tampil sebagai exception; uang masuk tidak dihitung dua kali antara kasir dan bank. |
| FR-FIN-04 | P0 | Kelola kas/bank, pembayaran vendor, rekonsiliasi bank, dan otorisasi pembayaran. | Treasury, kepala keuangan | Pembayaran mengacu dokumen yang disetujui; nomor referensi unik; transaksi bank dapat dicocokkan sebagian dan selisih mendapat penjelasan. |
| FR-FIN-05 | P1 | Kelola anggaran, komitmen pembelian, realisasi, dan analisis per unit/cost center. | Manajer unit, anggaran | PO yang disetujui memperbarui komitmen; pembatalan melepaskan komitmen; laporan membedakan anggaran, komitmen, dan biaya aktual. |
| FR-FIN-06 | P0 | Kelola register aset finansial, depresiasi, penutupan periode, dan laporan keuangan. | Akuntan aset, kepala keuangan | Nilai aset terkait ke aset operasional; penutupan memiliki checklist dan approval; laporan dapat ditelusuri sampai jurnal dan dokumen sumber. |

### FR-HR — SDM, jadwal, dan kewenangan klinis

Pemilik produk: **Aluraya People**, atau adapter HRIS yang disepakati. Data pegawai tidak menggantikan akun akses dan kewenangan klinis; ketiganya ditautkan dengan referensi yang jelas.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-HR-01 | P0 | Kelola staf, status hubungan kerja, unit, profesi, dokumen, dan riwayat penempatan. | HR, kepala unit | Data sensitif HR dibatasi dari pengguna klinis; perubahan unit memiliki tanggal efektif; berakhirnya hubungan kerja memicu tugas pencabutan akses. |
| FR-HR-02 | P0 | Kelola credentialing, kewenangan klinis/privilege, masa berlaku, dan review. | Komite medis/keperawatan, HR | Tindakan yang memerlukan privilege memeriksa kewenangan aktif; kedaluwarsa tampil di worklist; override darurat mengikuti aturan RS dan diaudit. |
| FR-HR-03 | P1 | Kelola roster/shift, pertukaran jadwal, cuti, serta kapasitas layanan. | Kepala unit, HR, staf | Jadwal tumpang tindih terdeteksi; perubahan disetujui sebelum memengaruhi jadwal layanan; Frontdesk melihat dokter yang tersedia berdasarkan publikasi jadwal resmi. |
| FR-HR-04 | P0 | Kelola presensi, lembur, koreksi kehadiran, dan rekap payroll. | Staf, HR, supervisor | Koreksi menyimpan nilai awal, alasan, dan approver; periode rekap yang ditutup tidak berubah tanpa alur pembukaan ulang. |
| FR-HR-05 | P0 | Kelola payroll, komponen imbalan, potongan, remunerasi/jasa pelayanan sesuai aturan RS. | Payroll, keuangan | Rumus terversi dan dapat direview; draft dihitung ulang tanpa membayar dua kali; slip hanya dapat diakses pihak berwenang; pembayaran terhubung bukti treasury. |
| FR-HR-06 | P1 | Kelola pelatihan wajib, kompetensi, evaluasi, dan jadwal pembaruan. | HR, kepala unit, komite profesi | Bukti pelatihan/kompetensi terlampir; jatuh tempo memunculkan tugas; laporan memperlihatkan staf belum memenuhi kebutuhan per unit. |

### FR-QUAL — Mutu, keselamatan, dan kepatuhan

Pemilik produk: **Aluraya Quality**. Akses investigasi dan data sensitif dibatasi sesuai peran.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-QUAL-01 | P0 | Kelola laporan insiden keselamatan, verifikasi, investigasi, tindakan, dan penutupan. | Seluruh staf, tim keselamatan | Insiden dapat diajukan dari encounter atau mandiri; identitas pelapor dibatasi; setiap tindakan memiliki pemilik, tenggat, bukti, dan verifikasi efektivitas. |
| FR-QUAL-02 | P0 | Kelola surveilans PPI/HAI, exposure, serta pencatatan follow-up. | Tim PPI, perawat penghubung | Definisi kasus dan periode surveillance terversi; data denominator dan kasus dapat ditelusuri; laporan membedakan dugaan dan kasus tervalidasi. |
| FR-QUAL-03 | P1 | Kelola indikator mutu, audit klinis, numerator/denominator, target, dan hasil review. | Tim mutu, kepala unit | Setiap indikator memiliki definisi dan sumber data; hasil dapat direproduksi untuk periode yang sama; koreksi sumber setelah publikasi ditandai sebagai revisi. |
| FR-QUAL-04 | P1 | Kelola register risiko, penilaian, mitigasi, serta bukti akreditasi. | Manajemen risiko, tim akreditasi | Risiko memiliki penanggung jawab dan status; bukti terkait unit/periode/versi; akses auditor mengikuti scope yang diberikan. |
| FR-QUAL-05 | P1 | Kelola keluhan, survei kepuasan, dugaan efek samping obat, dan tindak lanjut. | Customer service, mutu, farmasi | Laporan masuk diberi nomor kasus; farmakovigilans tertaut ke obat dan kasus klinis bila tersedia; tanggapan serta penutupan menyimpan bukti komunikasi. |
| FR-QUAL-06 | P0 | Kelola dokumen SOP/kebijakan, review, persetujuan, distribusi, dan pencabutan versi. | Document controller, pemilik proses | Hanya versi aktif ditampilkan sebagai acuan; bukti baca dapat dicatat; versi usang tetap tersedia untuk penelusuran kejadian historis. |

### FR-PAT — Portal pasien dan CRM

Pemilik produk: **Aluraya Patient**. Portal mengonsumsi layanan domain terkait; portal tidak memiliki salinan klinis yang dapat diedit terpisah.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-PAT-01 | P0 | Verifikasi akun pasien dan hubungan wali/dependen sebelum menghubungkan akses ke MPI. | Pasien, wali, petugas verifikasi | Kepemilikan nomor telepon saja tidak membuka seluruh rekam medis; relasi wali memiliki bukti, scope, dan masa berlaku; pencabutan menghentikan akses berikutnya. |
| FR-PAT-02 | P0 | Sediakan booking, ubah/batal jadwal, check-in, antrean, dan pengingat. | Pasien, wali | Kuota memakai sumber Frontdesk yang sama; permintaan berulang tidak membuat booking ganda; pembatalan menunjukkan dampak dan konfirmasi yang jelas. |
| FR-PAT-03 | P0 | Tampilkan dokumen, hasil, resep/instruksi, dan riwayat yang telah diizinkan untuk pasien. | Pasien, wali berwenang | Hanya hasil final yang sudah dirilis tampil; data yang membutuhkan penjelasan dapat mengikuti kebijakan rilis RS; akses melalui tautan langsung tetap memeriksa izin. |
| FR-PAT-04 | P0 | Tampilkan tagihan, status pembayaran, kanal pembayaran, dan bukti penerimaan. | Pasien, kasir | Total sama dengan invoice Revenue; status menunggu/berhasil/gagal tidak ambigu; callback diverifikasi backend dan tidak mengandalkan halaman sukses browser. |
| FR-PAT-05 | P1 | Kelola preferensi notifikasi, komunikasi WhatsApp/SMS, call center, feedback, dan survei. | Pasien, customer service | Template membatasi informasi sensitif; preferensi komunikasi tercatat; status terkirim berbeda dari terbaca; keluhan sensitif masuk antrean terbatas. |
| FR-PAT-06 | P1 | Dukung telemedicine bila diaktifkan: jadwal, verifikasi, consent, konsultasi, dan tindak lanjut. | Pasien, dokter, petugas layanan | Sesi terkait encounter; identitas serta consent tercatat; rekaman/media hanya tersedia sesuai kebijakan; kendala sambungan mempunyai alur penjadwalan ulang atau pengalihan layanan. |

### FR-BI — Dashboard dan laporan

Pemilik produk: **Aluraya Insight**. Pelaporan memakai definisi metrik yang disepakati; sumber transaksi tetap menjadi rujukan untuk koreksi.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-BI-01 | P0 | Tampilkan indikator bed dan rawat inap seperti BOR, ALOS, TOI, BTO beserta definisi operasional. | Direksi, manajemen pelayanan | Dashboard menyebut periode, waktu refresh, cakupan bed, numerator/denominator, dan versi rumus; hasil dapat direkonsiliasi dengan ADT. |
| FR-BI-02 | P1 | Tampilkan kunjungan, antrean, waktu tunggu, beban unit, dan waktu penyelesaian layanan. | Kepala unit, manajer operasional | Titik awal/akhir pengukuran didefinisikan; pembatalan dan no-show dipisahkan; pengguna dapat menelusuri sampel transaksi sesuai akses. |
| FR-BI-03 | P0 | Tampilkan pendapatan, kas, piutang, klaim, penolakan/pending, dan rekonsiliasi. | Keuangan, casemix, direksi | Nilai charge, invoice, pendapatan akuntansi, serta kas dibedakan; agregat cocok dengan laporan sumber pada cutoff yang sama. |
| FR-BI-04 | P1 | Tampilkan pemakaian, stok kritis, kedaluwarsa, recall, pengadaan, dan utilisasi aset. | Farmasi, logistik, manajemen | Agregat menyebut lokasi dan satuan dasar; stok karantina tidak dihitung sebagai tersedia; alert dapat ditelusuri ke item/batch/aset. |
| FR-BI-05 | P0 | Sediakan laporan mutu, keselamatan, SDM, dan laporan regulator sesuai format aktif. | Tim mutu, HR, petugas pelaporan | Format dan mapping diberi versi; ekspor memiliki metadata periode dan pembuat; pengiriman eksternal tercatat terpisah dari pembuatan file. |
| FR-BI-06 | P0 | Sediakan filter, ekspor terkontrol, dataset analitik, dan pembatasan data individu. | Analis berwenang, auditor | Scope fasilitas/unit diterapkan di backend; ekspor dicatat serta dibatasi izin; dataset analitik memakai minimisasi/pseudonimisasi sesuai tujuan dan kebijakan. |

### FR-INT — Integrasi, keamanan operasional, dan infrastruktur

Pemilik produk: **Aluraya Connect**, dengan kontrol keamanan bersama dari Core dan operasi platform. Daftar endpoint, versi, hak akses, serta kredensial divalidasi saat onboarding setiap RS.

| ID | Prioritas | Kebutuhan | Aktor utama | Kriteria penerimaan |
|---|---|---|---|---|
| FR-INT-01 | P0 | Kelola koneksi SATUSEHAT, mapping identitas/terminologi, urutan resource, dan status pengiriman per encounter. | Tim integrasi, rekam medis | ID eksternal tersimpan; dependency gagal memblokir item terkait secara terlihat; retry tidak membuat resource duplikat; sandbox dan production memakai konfigurasi terpisah. |
| FR-INT-02 | P0 | Kelola adapter BPJS per produk yang diotorisasi, termasuk VClaim untuk eligibility/SEP serta layanan antrean dan bed yang relevan. | Tim integrasi, pendaftaran, casemix | Kredensial dan fasilitas tidak tertukar; setiap request/status dapat ditelusuri tanpa membocorkan secret; kegagalan eksternal tampil pada worklist rekonsiliasi; adapter E-Klaim Kemenkes dibedakan dari API BPJS. |
| FR-INT-03 | P0 | Hubungkan LIS/RIS/PACS, alat medis, payment gateway, ERP/HRIS, serta notifikasi melalui kontrak adapter. | Tim integrasi, unit pemilik | Pesan memvalidasi identitas, schema, dan sumber; pesan tidak cocok dikarantina; sistem tidak memasukkan hasil ke pasien hanya berdasarkan nama. |
| FR-INT-04 | P0 | Sediakan antrean pengiriman durable, retry terbatas, dead-letter, replay terotorisasi, dan rekonsiliasi. | Operator integrasi | Peristiwa transaksi tersimpan sebelum diproses; timeout ambigu dicek statusnya sebelum resend; replay menyimpan alasan, aktor, serta hubungan ke pesan awal. |
| FR-INT-05 | P0 | Kelola SSO, sesi, MFA untuk peran sensitif, rotasi secret, dan pembatasan akses operasi platform. | Administrator keamanan, operator | Secret tidak tampil di browser/log; pencabutan sesi dapat dilakukan; perubahan secret diuji tanpa menaruh credential di source code; akses operator ke data pasien diaudit. |
| FR-INT-06 | P0 | Sediakan status kesehatan layanan, metrik, alarm, log terstruktur, dan correlation ID lintas proses. | Tim operasi, helpdesk | Gangguan API, backlog, error database, kapasitas storage, dan kegagalan backup terlihat; log menutupi data sensitif; alert memiliki pemilik dan runbook. |
| FR-INT-07 | P0 | Sediakan backup, restore teruji, disaster recovery, mode downtime, dan rekonsiliasi setelah pulih. | Tim operasi, koordinator unit | Restore dapat dibuktikan melalui drill; catatan downtime diberi ID sementara dan direkonsiliasi tanpa duplikasi; waktu mulai/selesai gangguan serta kehilangan data terukur. |
| FR-INT-08 | P0 | Kelola pelaporan eksternal seperti SIRS/RS Online/SIRANAP dan rujukan eksternal sesuai layanan/otorisasi. | Petugas pelaporan, operator integrasi | Dataset sesuai versi format yang dipakai; nilai dapat direkonsiliasi ke sumber internal; status file dibuat, dikirim, diterima, dan ditolak dibedakan. |

### Batas kepemilikan data yang wajib dipertahankan

| Objek | Pemilik resmi | Konsumen dan aturan |
|---|---|---|
| Identitas pasien dan relasi keluarga | Core/MPI | Domain lain menyimpan patient ID dan snapshot minimum untuk bukti transaksi; perubahan identitas dilakukan melalui Core. |
| Encounter, lokasi pasien, dan okupansi bed | Frontdesk/ADT | EMR, Revenue, gizi, housekeeping, dan Insight membaca status atau menerima event; hanya ADT mengubah okupansi. |
| Catatan klinis dan order resep | EMR | Pharmacy memverifikasi/menyerahkan obat; Care memiliki eMAR yang ditampilkan pada workspace EMR. |
| Administrasi obat/eMAR | Care | Pelaksana berwenang mencatat pemberian; penyerahan farmasi tidak otomatis menandai administered. |
| Hasil pemeriksaan final | Diagnostics | EMR/Patient membaca versi yang sudah dirilis; amendemen dilakukan di Diagnostics dan diberitahukan kembali. |
| Mutasi dan saldo obat/alkes/barang nonmedis | Supply | Pharmacy meminta reservasi/keluar/retur lewat interface Supply; satu penerimaan/dispense menghasilkan satu ledger resmi. |
| Register unit dan ketersediaan komponen darah | Diagnostics/bank darah | Satu unit memiliki identitas, alokasi, status kelayakan dan chain of custody khusus; tidak diduplikasi dalam saldo generik Supply. |
| Formularium, telaah resep dan dispensing | Pharmacy | EMR memiliki resep; perubahan jumlah diserahkan memakai use case Pharmacy dan ledger Supply; charge ditulis lewat Revenue. |
| Tarif, charge, invoice, receipt, dan klaim | Revenue | Unit layanan menyatakan kejadian; Revenue menetapkan charge berdasarkan aturan serta sumber unik. |
| Jurnal dan saldo akuntansi | Finance atau ERP terpilih | Satu mode posting resmi per implementasi; Revenue tidak mengedit jurnal langsung. |
| Pegawai, credentialing, dan payroll | People atau HRIS terpilih | Core mengelola akun/akses; penugasan dan privilege disinkronkan melalui kontrak yang disepakati. |
| Identitas eksternal, pengiriman, dan penerimaan API | Connect | Payload dibentuk dari data pemilik domain; kegagalan API tidak mengubah fakta klinis atau menggandakan transaksi internal. |

## 7. Aturan bisnis dan status transaksi

### 7.1 Invariant lintas modul

| ID | Aturan bisnis |
| --- | --- |
| RULE-01 | UUID internal mengidentifikasi pasien; MRN unik per fasilitas dan NIK bersifat atribut terverifikasi/opsional, bukan primary key. Pasien tanpa NIK tetap dapat diregistrasikan |
| RULE-02 | Encounter merupakan konteks layanan; satu pasien dapat memiliki beberapa encounter yang sah. Penutupan satu encounter tidak menutup yang lain |
| RULE-03 | Draft dapat diperbarui dengan pengecekan versi. Dokumen final, hasil tervalidasi dan bukti tanda tangan dipertahankan; koreksi memakai versi baru/addendum dengan referensi asal |
| RULE-04 | Keputusan pulang klinis dan penyelesaian tagihan adalah status terpisah. Proses administratif tidak boleh mengubah keputusan atau catatan klinis |
| RULE-05 | Satu bed hanya memiliki satu penempatan aktif pada satu waktu. Reservation memiliki TTL; bed kotor/blokir tidak tersedia untuk penempatan baru |
| RULE-06 | Stok dan kuantitas dihitung dari ledger; stok layak pakai mengecualikan reserved, expired, karantina, dan recalled. Negative available stock ditolak |
| RULE-07 | Pembayaran, refund, jurnal dan pergerakan stok yang terposting tidak dihapus; pembetulan melalui reversal/adjustment berotorisasi |
| RULE-08 | Satu sumber layanan + jenis charge + versi/komponen tagihan hanya menghasilkan satu charge aktif; koreksi mengikuti reversal/rebill yang dapat ditelusuri |
| RULE-09 | Tarif, paket, penjamin, aturan grouper dan terminologi memiliki versi/tanggal berlaku. Dokumen transaksi menyimpan snapshot yang digunakan, tidak berubah mengikuti edit master baru |
| RULE-10 | Alergi tidak diketahui dibedakan dari tidak ada alergi yang diketahui. Alert, override dan dasar pengetahuan memiliki penanggung jawab dan versi |
| RULE-11 | Role UI hanya membantu navigasi; backend mengotorisasi setiap objek dan aksi. Semua ekspor dan tautan file diperiksa ulang saat diakses |
| RULE-12 | Pengiriman eksternal dibuat setelah transaksi internal committed; kegagalan pengiriman tidak membatalkan rekam layanan yang sudah sah |
| RULE-13 | Respons timeout mitra/payment dapat berarti transaksi berhasil di luar. Status menjadi unknown/pending reconciliation sebelum petugas atau worker mengulangi aksi |
| RULE-14 | Consent akses data, informed consent tindakan, akun wali dan publikasi hasil memiliki ruang lingkup serta pencabutan yang terpisah |
| RULE-15 | Katalog diagnosis/tindakan, formularium dan mapping eksternal memakai code system + code + version. Teks bebas tidak otomatis menjadi kode klaim valid |

### 7.2 Lifecycle minimum

Status di bawah adalah model domain, bukan semua status API mitra. Adapter memetakan status mitra ke status lokal tanpa menghilangkan respons asli yang disimpan secara aman.

| Entitas | Alur normal | Pengecualian / kontrol |
| --- | --- | --- |
| Booking | `booked → confirmed → arrived → fulfilled` | `cancelled`, `no_show`; kapasitas dikembalikan secara atomik |
| Encounter | `registered → in_progress → clinically_completed → closed` | `cancelled` dengan alasan; jenis hasil akhir discharge/referral/death disimpan terpisah |
| Bed | `available → reserved → occupied → cleaning → available` | `blocked`; perpindahan mengunci bed asal/tujuan dalam urutan tetap |
| Dokumen RME | `draft → finalized` | `addendum` berupa dokumen baru terkait; tidak membuka ulang versi final |
| Order | `ordered → accepted → in_progress → completed` | `on_hold`, `cancelled`; pembatalan setelah pelaksanaan memakai koreksi khusus |
| Hasil | `draft → validated → released` | `amended` sebagai versi baru; kirim pemberitahuan koreksi ke penerima |
| Resep / instruksi klinis | `draft → prescribed → active → completed` | `held`, `stopped`, `cancelled`; review farmasi menyimpan status/evidence sendiri dan tidak mengubah instruksi tanpa prescriber |
| Dispense / pemenuhan | `requested → reviewed → prepared → dispensed` | `clarification`, `partial`, `cancelled`, `returned`; beberapa dispense dapat memenuhi satu resep, retur tidak otomatis menghentikan resep |
| eMAR | `scheduled → administered` | `held`, `refused`, `not_given`, `rescheduled`; alasan/aktor/waktu selalu tersimpan |
| Invoice | `draft → issued → partially_paid → paid` | `void` bila belum posting atau `credited` melalui dokumen koreksi sesuai kondisi |
| Payment | `initiated → confirmed → settled` | `failed`, `unknown`, `reversed`; unknown tidak dapat dianggap gagal begitu saja |
| Klaim | `draft → reviewed → submitted → acknowledged → settled` | `returned`, `disputed`, `rejected`; resubmit mempertahankan seluruh versi |
| Pengadaan | `requested → approved → ordered → received → matched → closed` | Partial receipt, retur, selisih, pembatalan sisa |
| Jurnal/payroll | `draft → reviewed → posted` | Koreksi reversal; periode tertutup memerlukan otorisasi reopen/adjustment |
| Integrasi | `pending → processing → delivered` | `retry_wait`, `unknown`, `dead_letter`, `superseded`; retry tidak melewati dependensi resource |

Status pelaksanaan eMAR, status review instruksi/farmasi dan status dokumen dipisahkan. Pemberian aktual dalam pengecualian darurat dapat tercatat sebelum review selesai sesuai SOP-08; sistem tetap menampilkan review yang belum selesai dan tidak mengubah waktu/peristiwa aslinya.

## 8. SOP operasional sistem

Bagian ini adalah rancangan SOP penggunaan sistem untuk divalidasi pemilik proses RS. Keputusan klinis, dosis, batas hasil kritis, tata laksana, dan indikasi tindakan tetap mengikuti pedoman klinis serta kewenangan tenaga kesehatan yang disahkan RS. Setiap SOP perlu diisi dengan PIC bernama, jadwal layanan, SLA, dan jalur eskalasi setempat sebelum digunakan.

Empat gambar pada lampiran memperlihatkan siapa yang melanjutkan pekerjaan setelah langkah sebelumnya selesai. Gunakan pemetaan ini saat menyusun skenario untuk petugas dan menguji perpindahan antarunit. [Buka SOP alur pelayanan beserta empat flowchart](docs/SOP-ALUR-PELAYANAN-ALURAYA.md)

| Gambar | SOP yang menjelaskan langkah petugas | Skenario acuan pada bagian 17.2 |
| --- | --- | --- |
| [1. Alur rumah sakit](docs/SOP-ALUR-PELAYANAN-ALURAYA.md#1-alur-layanan-rumah-sakit) | SOP-01–04 untuk identitas, kunjungan dan catatan layanan. SOP-13–15 untuk tagihan, klaim dan keuangan. | UAT-01 untuk rawat jalan, UAT-02 dan UAT-03 untuk IGD dan rawat inap |
| [2. Pendaftaran dan antrean](docs/SOP-ALUR-PELAYANAN-ALURAYA.md#2-pendaftaran-dan-antrean) | SOP-01 untuk identitas/booking, SOP-14 untuk penjamin, SOP-19 untuk status pertukaran dengan mitra | UAT-01 untuk check-in, UAT-11 saat layanan mitra tertunda |
| [3. Pelayanan klinis](docs/SOP-ALUR-PELAYANAN-ALURAYA.md#3-pelayanan-klinis) | SOP-03–08 untuk RME, order, hasil, obat dan pemberian aktual. SOP-19 untuk pengiriman data klinis. | UAT-04–07 untuk koreksi, hasil kritis, penyerahan dan pemberian obat |
| [4. Billing, klaim dan akuntansi](docs/SOP-ALUR-PELAYANAN-ALURAYA.md#4-billing-klaim-dan-keuangan) | SOP-13 untuk penerimaan uang, SOP-14 untuk klaim dan rekonsiliasi, SOP-15 untuk jurnal dan periode | UAT-09 untuk pembayaran, UAT-10 untuk klaim parsial, UAT-18 untuk periode tertutup |

### Kontrol bersama untuk seluruh SOP

- Setiap transaksi merekam `facility_id`, pasien/encounter bila relevan, pelaku, waktu kejadian, waktu input, sumber, status, alasan perubahan, dan correlation ID.
- Hak akses diperiksa pada backend sesuai profesi, unit, hubungan pelayanan, serta kewenangan tindakan; melihat menu saja tidak memberikan hak melakukan tindakan.
- Dokumen klinis bertanda tangan tidak ditimpa. Koreksi berupa addendum bertaut ke versi sebelumnya dengan alasan, penulis, waktu, dan penandatangan baru.
- Persetujuan yang membutuhkan pemisahan tugas memakai maker–checker; pembuat transaksi tidak menyetujui transaksinya sendiri.
- Perpindahan status penting harus atomik, idempoten, dan terlacak; proses ulang tidak membuat encounter, tagihan, stok, atau klaim ganda.
- Notifikasi berisi informasi minimum. Rekam medis dan hasil sensitif dibuka melalui akses terautentikasi sesuai otorisasi pasien/RS.
- Kegagalan integrasi eksternal masuk antrean penanganan; pelayanan darurat dan pencatatan klinis lokal tetap dapat berjalan melalui alur pengecualian yang diotorisasi.

### SOP-01 — Identifikasi pasien, MPI, booking, dan registrasi

**Tujuan:** menghasilkan satu identitas pasien yang benar dan satu encounter sesuai kunjungan.  
**Pelaku:** pasien/wali, petugas pendaftaran, petugas rekam medis, supervisor pendaftaran.  
**Prasyarat:** master unit, jadwal, tarif, jenis kunjungan, dan penjamin aktif; kanal booking tersedia bila dipakai.

1. Cari pasien melalui nomor rekam medis, identitas, serta kombinasi atribut demografi; tampilkan kandidat duplikat sebelum membuat MPI baru.
2. Verifikasi identitas menggunakan pengenal yang ditetapkan RS; rekam sumber dan tingkat keyakinan verifikasi, kontak, wali, serta preferensi komunikasi.
3. Cocokkan booking dengan jadwal/kuota secara atomik; perubahan jadwal memberi status dan notifikasi yang jelas, termasuk antrean tunggu bila kuota habis.
4. Pilih jenis kunjungan, poli/dokter, rujukan, dan penjamin; catat hasil pengecekan kepesertaan terpisah dari keputusan klinis.
5. Buat encounter, nomor antrean, label/gelang sesuai kebutuhan; pastikan klik ulang tidak menerbitkan kunjungan ganda.
6. Untuk dugaan duplikat, rekam usulan merge beserta bukti; petugas rekam medis berwenang memeriksa, supervisor menyetujui, lalu sistem mempertahankan alias, riwayat, dan pemetaan identitas eksternal.

**Pengecualian:** identitas belum lengkap atau layanan penjamin gagal diberi status pending; pasien darurat memakai identitas sementara tanpa menunggu proses administrasi. Merge tidak dijalankan otomatis hanya karena nama/NIK cocok; kesalahan merge masuk prosedur pemulihan terkontrol.  
**Otorisasi:** koreksi identitas kunci dan merge disetujui supervisor rekam medis sesuai matriks RS.  
**Keluaran/bukti:** MPI, encounter, nomor antrean, catatan verifikasi penjamin, log perubahan identitas, dan laporan merge.

### SOP-02 — IGD, admission, transfer, discharge, dan bed

**Tujuan:** menjaga kontinuitas pelayanan dan posisi pasien/bed yang akurat.  
**Pelaku:** petugas IGD/pendaftaran, perawat, dokter penanggung jawab, admisi, kepala ruang, housekeeping.  
**Prasyarat:** lokasi dan bed terdaftar; status bed membedakan tersedia, dipesan, terisi, dibersihkan, isolasi, dan tidak dapat dipakai.

1. Terima pasien IGD melalui jalur cepat; buat identitas sementara/encounter bila identitas belum diketahui, kemudian perawat mencatat triase sesuai kewenangan.
2. Dokter/perawat mencatat keputusan rawat jalan, observasi, rawat inap, rujuk, atau akhir pelayanan sesuai otorisasi; administrasi menyusul tanpa menghalangi pelayanan mendesak.
3. Admisi mencari bed menurut kebutuhan yang sudah ditentukan petugas klinis; reservasi bed memakai penguncian transaksi agar tidak dialokasikan ke dua pasien.
4. Saat pasien tiba, petugas penerima mengonfirmasi penempatan, waktu, dan serah terima; perpindahan mencatat lokasi asal/tujuan serta penanggung jawab kedua sisi.
5. Dokter mengisi keputusan pulang/rujuk, resume, order lanjutan, dan dokumen terkait; perawat menyelesaikan checklist serah terima dan edukasi.
6. Admisi menutup episode berdasarkan kelengkapan yang dikonfigurasi dan otorisasi pengecualian; bed berubah ke pembersihan sebelum dinyatakan tersedia oleh petugas terkait.

**Pengecualian:** bed penuh menjadi daftar tunggu/eskalasi; transfer batal melepaskan reservasi. Pulang klinis, keluar fisik, penutupan administrasi, dan pelunasan keuangan adalah status berbeda agar tagihan tidak mengunci dokumentasi klinis.  
**Otorisasi:** keputusan klinis oleh tenaga berwenang; alokasi bed oleh admisi/kepala ruang; buka kembali episode oleh supervisor dengan alasan.  
**Keluaran/bukti:** riwayat lokasi/bed, triase, serah terima, resume, waktu pulang, dan alasan pengecualian.

### SOP-03 — Dokumentasi EMR, consent, tanda tangan, dan addendum

**Tujuan:** menghasilkan catatan pelayanan yang lengkap, dapat dipertanggungjawabkan, dan memiliki riwayat versi.  
**Pelaku:** dokter, perawat, tenaga kesehatan lain sesuai privilege, pasien/wali, petugas rekam medis.  
**Prasyarat:** encounter aktif, hubungan pelayanan sah, template disetujui, mekanisme verifikasi penandatangan tersedia.

1. Verifikasi pasien dan encounter dari banner identitas; tampilkan alergi, peringatan, penjamin, serta lokasi pelayanan yang relevan.
2. Isi asesmen, SOAP, vital sign, diagnosis, rencana, dan catatan profesi; simpan draft dengan versi serta status penyimpanan yang terlihat.
3. Untuk tindakan yang memerlukan consent menurut kebijakan RS, rekam penjelasan, ruang lingkup, versi formulir, pemberi/penerima penjelasan, wali, dan bukti persetujuan/penolakan.
4. Penulis meninjau isi dan menandatangani; backend memeriksa privilege, kelengkapan, versi terakhir, identitas penandatangan, dan timestamp.
5. Koreksi sesudah tanda tangan dibuat sebagai addendum; tampilkan catatan asli dan kaitan koreksi dengan jelas, termasuk bila data sudah dikirim ke sistem eksternal.
6. Tim rekam medis memantau kelengkapan dan mengembalikan tugas perbaikan kepada penulis; catatan terlambat menyimpan waktu kejadian serta waktu pencatatan sebenarnya.

**Pengecualian:** konflik edit tidak boleh menimpa perubahan pengguna lain; kegagalan tanda tangan mempertahankan draft. Delegasi input tidak menjadikan petugas delegasi sebagai penandatangan klinis otomatis.  
**Otorisasi:** penulis berprivilege menandatangani catatannya; pihak berwenang mengesahkan template serta pembukaan kembali episode.  
**Keluaran/bukti:** versi catatan, bukti consent, signature metadata, addendum, dan daftar kelengkapan.

### SOP-04 — Order, penjadwalan tindakan, kamar operasi, dan perawatan intensif

**Tujuan:** menghubungkan instruksi klinis dengan pelaksanaan, dokumentasi, sumber daya, serta penagihan.  
**Pelaku:** dokter pengorder, perawat, koordinator OK/ICU, anestesi, unit pelaksana, billing.  
**Prasyarat:** katalog tindakan, privilege, jadwal, ruang/alat, serta checklist per layanan disahkan RS.

1. Dokter membuat order bertaut pasien/encounter dengan prioritas, alasan, penanggung jawab, dan kebutuhan penunjang; sistem menampilkan konflik yang sudah dikonfigurasi.
2. Unit pelaksana meninjau order dan menjadwalkan dokter, perawat, ruang, bed intensif, alat, serta kebutuhan barang tanpa konflik reservasi.
3. Untuk OK/anestesi, rekam verifikasi kelengkapan dokumen dan checklist keselamatan sesuai kebijakan RS sebelum perubahan status ke siap.
4. Petugas mencatat mulai/selesai, tim, tindakan aktual, penggunaan alat/bahan, catatan anestesi/monitoring, serta ketidaksesuaian dari rencana.
5. Serah terima ke ruang pemulihan/ICU/ruang rawat mencatat penerima, status pasien yang disampaikan, dan order lanjutan; ICU/NICU/PICU memiliki charting dan roster sesuai kebutuhannya.
6. Selesaikan order dan terbitkan kejadian untuk charge capture serta stok hanya sekali; tindakan batal mencatat alasan dan melepaskan resource yang belum dipakai.

**Pengecualian:** tindakan darurat mendukung pencatatan retrospektif berotorisasi dengan waktu kejadian asli; pindah jadwal atau tim memerlukan pembaruan checklist yang terdampak.  
**Otorisasi:** order oleh tenaga berprivilege; jadwal oleh koordinator unit; override resource/checklist oleh pejabat klinis yang ditunjuk beserta alasan.  
**Keluaran/bukti:** order, jadwal, checklist, laporan tindakan, monitoring, serah terima, dan daftar konsumsi aktual.

### SOP-05 — Laboratorium, spesimen, patologi, hasil, dan hasil kritis

**Tujuan:** memastikan keterlacakan order–spesimen–hasil–penerima.  
**Pelaku:** dokter, perawat/phlebotomist, analis, dokter penanggung jawab laboratorium/patologi.  
**Prasyarat:** katalog pemeriksaan, jenis spesimen, alat/metode, satuan, rentang referensi, dan aturan hasil kritis ditetapkan unit.

1. Terima order, verifikasi pasien/pemeriksaan, lalu cetak barcode spesimen dari order yang benar.
2. Saat pengambilan, rekam identitas petugas, waktu, jenis spesimen, lokasi, dan status pengambilan; pindai ketika serah terima.
3. Petugas lab menilai kelayakan dan menerima/menolak spesimen dengan alasan; penolakan menghasilkan tugas pengambilan ulang tanpa menyamarkan status awal.
4. Masukkan hasil dari alat atau manual dengan metode/satuan dan QC terkait; flag abnormal diturunkan dari parameter yang disahkan, bukan ditafsirkan sebagai diagnosis otomatis.
5. Verifikator berwenang memvalidasi dan merilis hasil; hasil kritis menghasilkan tugas komunikasi yang merekam penerima, waktu, konfirmasi/read-back sesuai SOP RS, serta eskalasi bila belum diakui.
6. Hasil revisi terbit sebagai versi koreksi, mempertahankan hasil sebelumnya, alasan, dan notifikasi kepada penerima hasil awal; PA melacak tahap spesimen, blok/slide, laporan, dan penanggung jawab.

**Pengecualian:** kegagalan koneksi alat masuk antrean rekonsiliasi; input manual diberi sumber yang jelas. Hasil belum tervalidasi tidak ditampilkan sebagai hasil final di portal pasien.  
**Otorisasi:** penerimaan spesimen oleh petugas lab; rilis/koreksi hasil oleh verifikator sesuai privilege.  
**Keluaran/bukti:** chain of custody, status spesimen, hasil berversi, bukti validasi, dan log komunikasi kritis.

### SOP-06 — Radiologi, RIS/PACS, dan laporan pemeriksaan

**Tujuan:** menjaga keterkaitan order, jadwal, citra, interpretasi, dan hasil.  
**Pelaku:** dokter pengorder, radiografer, radiolog, koordinator radiologi.  
**Prasyarat:** jenis pemeriksaan, modality, jadwal, koneksi PACS, accession number, serta checklist unit tersedia.

1. Terima dan tinjau order; rekam informasi persiapan/skrining sesuai kebijakan radiologi serta konfirmasi kebutuhan pemeriksaan oleh tenaga berwenang.
2. Jadwalkan modality dan petugas; terbitkan accession number unik yang tertaut pasien serta encounter.
3. Cocokkan identitas sebelum pemeriksaan; kirim worklist bila alat mendukung dan rekam status mulai/selesai berikut bahan aktual.
4. Terima referensi studi/citra dari PACS dan verifikasi kesesuaian identitas; citra besar tetap berada di penyimpanan PACS, bukan kolom biner tabel transaksi EMR.
5. Radiolog menulis, meninjau, dan merilis laporan bertanda tangan; temuan yang memerlukan komunikasi segera mengikuti aturan eskalasi unit dengan bukti penerimaan.
6. Publikasikan laporan dan akses viewer yang berotorisasi; koreksi laporan atau pemetaan pasien/studi memakai approval serta jejak versi.

**Pengecualian:** PACS/modality gagal tidak menghasilkan status hasil lengkap palsu; unit menggunakan prosedur downtime dan rekonsiliasi accession setelah pulih.  
**Otorisasi:** kelayakan/perubahan pemeriksaan oleh tenaga klinis berwenang; rilis laporan oleh radiolog; koreksi identitas studi oleh supervisor.  
**Keluaran/bukti:** jadwal, accession, referensi studi, laporan, dan audit akses viewer.

### SOP-07 — E-resep, telaah farmasi, dispensing, retur, dan recall

**Tujuan:** melacak instruksi obat dan penyerahannya dengan stok yang benar.  
**Pelaku:** dokter, apoteker, tenaga teknis kefarmasian, petugas gudang farmasi.  
**Prasyarat:** formularium, satuan, aturan konversi, batch, kedaluwarsa, serta daftar peringatan klinis disahkan.

1. Dokter membuat resep bertaut encounter dengan obat, instruksi, rute, jadwal, dan durasi sesuai keputusan klinis; sistem menampilkan alergi/interaksi yang tersedia untuk ditinjau.
2. Apoteker menelaah resep; klarifikasi/substitusi merekam permintaan, jawaban, serta persetujuan dokter bila diperlukan kebijakan RS.
3. Reservasi stok layak pakai, pilih batch dengan kebijakan FEFO, siapkan racikan/unit dose, dan rekam pemeriksaan penyerahan oleh petugas sesuai kewenangan.
4. Konfirmasi dispensing dengan penerima, waktu, kuantitas, batch, dan label; posting stok serta tagihan idempoten dari transaksi penyerahan aktual.
5. Penyerahan sebagian mempertahankan sisa resep secara eksplisit; retur menaut penyerahan awal dan hanya mengembalikan stok layak setelah pemeriksaan berwenang.
6. Recall mengarantina batch dan menelusuri unit/pasien penerima; obat terkendali dan penyesuaian stok sensitif memerlukan maker–checker serta alasan.

**Pengecualian:** stok kosong membuat tugas klarifikasi/alternatif, bukan penggantian otomatis. Produk kedaluwarsa, karantina, atau recall tidak dapat di-dispense.  
**Otorisasi:** resep oleh prescriber berprivilege; telaah/pelepasan oleh apoteker; retur sensitif, penyesuaian, dan recall oleh supervisor farmasi.  
**Keluaran/bukti:** resep, telaah, label, dispensing/batch, ledger stok, retur, dan daftar tindak lanjut recall.

### SOP-08 — Administrasi obat dan eMAR

**Tujuan:** membedakan obat yang diresepkan, diserahkan, dan benar-benar diberikan.  
**Pelaku:** perawat/tenaga pelaksana berwenang, dokter, apoteker.  
**Prasyarat:** untuk alur rutin, instruksi obat aktif dan tervalidasi, daftar jadwal eMAR, identitas pasien, serta metode pemeriksaan yang ditetapkan RS. Dokumentasi kejadian darurat mengikuti pengecualian berotorisasi di bawah.

1. Susun tugas pemberian dari instruksi aktif; perubahan resep memperbarui tugas mendatang dengan riwayat dan tidak mengubah catatan pemberian terdahulu.
2. Petugas memverifikasi pasien, obat, instruksi, dan elemen pemeriksaan yang dipersyaratkan RS; pindai gelang/barcode bila tersedia.
3. Setelah pelaksanaan, catat diberikan, ditunda, ditolak, tidak tersedia, atau tidak diberikan beserta waktu kejadian, petugas, dan alasan.
4. Catat pemberian aktual hanya setelah tindakan dilakukan; dispensing farmasi tidak otomatis menandai obat sudah diberikan.
5. Peringatan tugas terlambat, order dihentikan, atau ketidaksesuaian masuk review petugas; eskalasi kepada dokter/apoteker bila diperlukan.
6. Koreksi administrasi memakai addendum; pencatatan terlambat menunjukkan waktu pemberian dan waktu input terpisah serta alasan keterlambatan.

**Pengecualian:** verifikasi ganda untuk item yang ditentukan RS merekam dua petugas berbeda; downtime memakai formulir terkendali lalu direkonsiliasi. Bila RS mengadopsi alur obat darurat/late order, petugas yang berwenang dapat mencatat pemberian aktual sebagai `emergency_recorded` dengan status review `pending`, patient/encounter, instruksi/sumber yang tersedia, alasan, pelaksana, waktu kejadian serta waktu input. Sistem tidak memalsukan resep atau verifikasi farmasi terdahulu; prescriber/apoteker meninjau retrospektif dan menautkan instruksi yang dikonfirmasi tanpa menimpa catatan awal. Sumber floor stock/kuantitas ditautkan ke ledger Supply dan selisih masuk rekonsiliasi.  
**Otorisasi:** pemberian oleh tenaga berwenang; perubahan instruksi oleh prescriber; override oleh pejabat klinis sesuai kebijakan.  
**Keluaran/bukti:** eMAR, status tugas, bukti verifikasi, alasan non-administrasi, dan log koreksi.

### SOP-09 — Bank darah dan keterlacakan transfusi

**Tujuan:** menjaga keterlacakan permintaan, pemeriksaan, unit darah, penyerahan, dan pencatatan pemberian.  
**Pelaku:** dokter, petugas bank darah, analis, perawat, dokter penanggung jawab unit.  
**Prasyarat:** jenis komponen, identitas unit/batch, status kelayakan, pemeriksaan, serta checklist sesuai SOP transfusi RS.

1. Dokter mengajukan permintaan komponen berdasarkan keputusan klinis dan menautkannya ke encounter; rekam persetujuan sesuai kebijakan RS.
2. Unit bank darah menerima dan meninjau permintaan, spesimen, serta dokumen identitas; hasil uji dan kompatibilitas dicatat oleh petugas berwenang.
3. Reservasi unit yang memenuhi status kelayakan dan masa berlaku; satu unit tidak dapat dialokasikan ke dua pasien secara bersamaan.
4. Rekam pelepasan, petugas penyerah/penerima, waktu, kondisi, dan tujuan; verifikasi bedside mengikuti checklist serta peran yang ditetapkan RS.
5. Catat mulai/selesai, pemantauan yang diperintahkan, sisa/retur, dan reaksi; temuan reaksi menjadi insiden bertaut dan tugas eskalasi klinis.
6. Rekonsiliasi seluruh unit sebagai digunakan, kembali layak, karantina, atau dimusnahkan dengan otorisasi; pertahankan chain of custody.

**Pengecualian:** pelepasan darurat memakai prosedur dan pejabat klinis yang disahkan RS, dengan alasan serta kelengkapan susulan; sistem tidak menetapkan indikasi atau protokol transfusi.  
**Otorisasi:** permintaan oleh dokter; pelepasan oleh petugas berprivilege; pengecualian oleh pejabat klinis sesuai SOP RS.  
**Keluaran/bukti:** permintaan, hasil uji, identitas unit, serah terima, monitoring, dan rekonsiliasi komponen.

### SOP-10 — Layanan khusus, gizi, rehabilitasi, dan home care

**Tujuan:** menyediakan workflow layanan khusus tanpa kehilangan satu riwayat pasien dan encounter.  
**Pelaku:** tim maternitas, dialisis, onkologi, gigi, jiwa, rehabilitasi, dietisien, home care/ambulans sesuai layanan aktif.  
**Prasyarat:** katalog layanan, template profesi, jadwal/resource, serta rencana layanan disahkan unit masing-masing.

1. Terima rujukan/order dan asesmen sesuai profesi; pilih template spesialis tanpa membuat MPI baru untuk pasien yang sama.
2. Susun rangkaian kunjungan/sesi dan jadwal; rekam otorisasi klinis, paket, penjamin, resource, serta tujuan layanan yang ditetapkan tim.
3. Pelaksana mencatat sesi/tindakan aktual, penilaian, penggunaan bahan, dan tindak lanjut; pembatalan tidak dihitung sebagai sesi terlaksana.
4. Dietisien menerima order diet/alergi, mengonfirmasi versi diet aktif, dan menerbitkan daftar produksi/distribusi bertaut lokasi pasien serta waktu batas yang ditetapkan unit gizi.
5. Maternitas/neonatal menautkan relasi ibu–bayi sambil mempertahankan MPI dan encounter terpisah; home care/ambulans merekam penugasan, perjalanan, serah terima, serta akses minimum tim lapangan.
6. Tim menutup rangkaian dengan evaluasi dan rencana tindak lanjut; charge dan konsumsi barang diturunkan dari kegiatan aktual yang terverifikasi.

**Pengecualian:** perubahan diet setelah distribusi menimbulkan tugas penggantian/konfirmasi; informasi sensitif jiwa dan layanan tertentu mengikuti pembatasan akses yang disahkan RS.  
**Otorisasi:** rencana/perubahan klinis oleh profesi berwenang; penjadwalan oleh koordinator; diet dan distribusi oleh petugas gizi sesuai peran.  
**Keluaran/bukti:** rencana/sesi, rekam spesialis, order diet berversi, daftar distribusi, penugasan, dan serah terima.

### SOP-11 — CSSD, linen, dan dukungan housekeeping

**Tujuan:** melacak paket instrumen, linen, serta kesiapan fasilitas untuk pelayanan.  
**Pelaku:** unit pemakai, CSSD, laundry, housekeeping, supervisor sarana.  
**Prasyarat:** katalog set/instrumen, identitas paket, siklus proses, lokasi, dan kriteria pelepasan disahkan unit.

1. Unit menyerahkan instrumen/linen dengan identitas, jumlah, kondisi, asal, dan penerima; barang bermasalah masuk catatan ketidaksesuaian.
2. CSSD mencatat penerimaan, pembersihan, inspeksi, pengemasan, siklus pemrosesan, mesin, operator, dan hasil kontrol yang dipersyaratkan unit.
3. Verifikator menilai bukti proses dan melepas atau mengarantina paket; status belum lolos tidak dapat didistribusikan sebagai siap pakai.
4. Distribusikan paket ke unit/tindakan dengan pemindaian/konfirmasi dan batas masa pakai sesuai parameter RS; recall menelusuri paket dan kegiatan penggunaannya.
5. Laundry mencatat pengiriman, penerimaan, proses, kehilangan/rusak, serta distribusi; bed/kamar dilepas setelah checklist housekeeping terkait selesai.
6. Rekonsiliasi saldo, kehilangan, rusak, dan downtime mesin; adjustment sensitif membutuhkan petugas kedua serta alasan.

**Pengecualian:** kegagalan kontrol siklus mengarantina seluruh paket terkait dan memicu penelusuran; prosedur ini mencatat proses yang disahkan, bukan menentukan parameter sterilisasinya.  
**Otorisasi:** pelepasan/recall oleh supervisor CSSD; adjustment oleh kepala unit; kesiapan kamar oleh housekeeping sesuai penugasan.  
**Keluaran/bukti:** log siklus/paket, bukti release, distribusi, recall, ledger linen, dan checklist kamar.

### SOP-12 — Pengadaan, gudang, mutasi, stok opname, dan pemeliharaan aset

**Tujuan:** memastikan barang dan alat tersedia dengan pembelian serta perubahan stok yang terkendali.  
**Pelaku:** unit peminta, gudang, procurement, penerima barang, keuangan, teknisi/IPSRS, approver anggaran.  
**Prasyarat:** item/satuan, vendor, gudang, batas approval, cost center, dan rencana pemeliharaan aktif.

1. Unit membuat permintaan; approver memeriksa kebutuhan dan anggaran sebelum procurement menerbitkan PO sesuai batas kewenangan.
2. Penerima mencocokkan PO dengan barang aktual, kuantitas, batch/serial, kedaluwarsa, kondisi, dan dokumen; barang tidak sesuai ditahan/ditolak dengan alasan.
3. Posting penerimaan ke ledger stok dan kewajiban sementara sesuai aturan finance; pencocokan PO–penerimaan–invoice dilakukan sebelum pembayaran.
4. Permintaan unit serta transfer gudang mencatat pengeluaran dan penerimaan terpisah, termasuk status dalam perjalanan; sistem menolak saldo tersedia negatif; kebutuhan darurat memakai workflow pengecualian tanpa memalsukan saldo atau riwayat.
5. Stok opname membekukan snapshot/cutoff, mencatat hitung fisik, membandingkan selisih, lalu adjustment diposting setelah persetujuan petugas berbeda.
6. Aset/alat memiliki lokasi, serial, jadwal pemeliharaan/kalibrasi, tiket kerusakan, work order, dan bukti pengujian; alat berstatus tidak layak tidak dapat dijadwalkan sebagai tersedia.

7. Gudang memeriksa kebutuhan bila stok siap pakai ditambah pasokan terikat tidak melebihi minimum. Petugas mengonfirmasi permintaan sebelum pencadangan anggaran. Tujuan mengikat penerimaan PO.
8. Pemeriksa memeriksa dampak recall lintas lokasi dan menahan pemakaian batch. Pemusnahan memerlukan berita acara, saksi dan persetujuan terpisah. Finance menelusuri selisih dan pemusnahan hingga pembukuan.

**Pengecualian:** penerimaan parsial menyisakan PO terbuka; item sensitif, penghapusan, dan selisih stok material memakai dual control. Pengadaan darurat mencatat pejabat pemberi izin dan dokumen susulan.  
**Otorisasi:** PO oleh approver anggaran; adjustment/penghapusan oleh supervisor; kelayakan alat oleh teknisi/penanggung jawab berwenang.  
**Keluaran/bukti:** permintaan, PO, penerimaan, transfer, ledger, stok opname, register aset, dan work order.

### SOP-13 — Charge capture, kasir, invoice, refund, dan penutupan kas

**Tujuan:** menghasilkan tagihan lengkap dari layanan aktual dan penerimaan/pengembalian uang yang dapat direkonsiliasi.  
**Pelaku:** unit pelaksana, billing, kasir, supervisor kas, penjamin/pasien.  
**Prasyarat:** versi tarif/paket, kontrak penjamin, metode bayar, batas diskon/refund, dan kas shift tersedia.

1. Terima charge dari layanan, dispensing, dan konsumsi aktual; simpan sumber transaksi, harga saat kejadian, pembayar, serta aturan paket tanpa charge ganda.
2. Billing meninjau kelengkapan, alokasi pasien/penjamin, deposit, diskon, dan pengecualian; perubahan tarif master tidak mengubah invoice yang telah diterbitkan.
3. Terbitkan invoice bernomor unik, lalu kasir merekam penerimaan; pembayaran digital menjadi berhasil setelah konfirmasi sah dari provider, bukan hanya redirect browser.
4. Pembatalan/retur layanan membuat reversal/credit note tertaut dokumen awal; jangan menghapus charge bertransaksi atau invoice lunas.
5. Refund diajukan dengan alasan, bukti, nominal, dan tujuan; supervisor berbeda menyetujui sebelum kasir menjalankan pengembalian, dengan pengendalian agar tidak melebihi hak refund.
6. Tutup shift dengan rekonsiliasi uang, pembayaran digital, void, deposit, dan refund; selisih diberi status investigasi sebelum persetujuan tutup kas.

**Pengecualian:** callback pembayaran berulang harus idempoten; status provider tidak pasti masuk rekonsiliasi. Piutang dan pulang administrasi tidak otomatis membatalkan status pulang klinis.  
**Otorisasi:** diskon/void/refund oleh approver sesuai nilai; kasir tidak menyetujui refund miliknya; tutup kas oleh supervisor.  
**Keluaran/bukti:** charge ledger, invoice, kuitansi, credit note, refund, settlement, dan berita acara kas.

### SOP-14 — Penjamin, BPJS/JKN, coding, pengajuan klaim, dan rekonsiliasi

**Tujuan:** menjaga kelengkapan berkas serta status administrasi klaim yang terpisah dari catatan klinis.  
**Pelaku:** admisi, tim JKN/penjamin, coder, verifikator internal, dokter terkait, finance.  
**Prasyarat:** kontrak dan kredensial resmi aktif, katalog terminologi berlaku, daftar dokumen/aturan klaim menurut penjamin.

1. Verifikasi kepesertaan, rujukan, eligibilitas, dan dokumen/SEP sesuai layanan API yang disetujui; simpan respons serta referensi eksternal dengan akses terbatas.
2. Setelah episode memenuhi syarat administrasi, coder meninjau dokumentasi dan mengusulkan kode diagnosis/tindakan; klarifikasi dikirim ke dokter tanpa mengubah diagnosis klinis secara sepihak.
3. Siapkan paket klaim dan dokumen pendukung dari versi catatan yang sah; verifikator memeriksa konsistensi layanan, coding, tarif, serta kelengkapan.
4. Jalankan grouper/export/submit sesuai skema aktif dan penerapan resmi pada RS (misalnya INA-CBG/E-Klaim atau iDRG bila sudah diberlakukan untuk RS tersebut); catat versi aturan, batch, bukti pengiriman, dan nomor klaim eksternal.
5. Pending/dispute/ditolak menjadi tugas dengan alasan, PIC, tenggat, dan bukti perbaikan; pengajuan ulang menaut versi sebelumnya dan mencegah klaim ganda.
6. Rekonsiliasi nilai diajukan, disetujui, koreksi, dan dibayar ke piutang serta rekening penerimaan; selisih dikaji sebelum adjustment berotorisasi.

**Pengecualian:** timeout tidak berarti pengajuan gagal; cek status eksternal sebelum mengulang transaksi. Klaim tidak boleh diasumsikan disetujui hanya karena berhasil dikirim; VClaim BPJS dan E-Klaim/grouper Kemenkes dikelola sebagai konektor berbeda. Perubahan KRIS/RBKP atau skema pembiayaan lain diaktifkan menurut kontrak, versi aturan, tanggal efektif, dan penerapan resmi pada RS; jangan mengasumsikan pilot berlaku nasional.  
**Otorisasi:** coding oleh coder; validasi oleh verifikator internal; perubahan dokumen klinis oleh penulis berwenang; adjustment oleh finance.  
**Keluaran/bukti:** verifikasi eligibilitas, SEP/referensi, coding, batch, versi klaim, status, dispute, dan rekonsiliasi pembayaran.

### SOP-15 — Akuntansi, AP/AR, anggaran, dan penutupan periode

**Tujuan:** menghasilkan buku besar yang seimbang dan dapat ditelusuri ke transaksi sumber.  
**Pelaku:** akuntansi, AP/AR, treasury, kepala keuangan, approver anggaran.  
**Prasyarat:** chart of accounts, cost center, periode, kebijakan pengakuan, serta mapping jurnal disahkan finance.

1. Terima transaksi billing, klaim, procurement, kas, payroll, serta aset melalui kontrak domain; buat jurnal draft bertaut sumber dan pastikan debit sama dengan kredit.
2. Cocokkan AP terhadap PO/penerimaan/invoice dan AR terhadap invoice/penjamin; petugas menindaklanjuti jatuh tempo serta sengketa yang belum selesai.
3. Finance meninjau dan mem-post jurnal; idempotency key mencegah posting ulang dari event atau retry yang sama.
4. Pengeluaran pembayaran memakai usulan, approval terpisah, bukti eksekusi, dan pencocokan rekening; pengecekan saldo anggaran mengikuti aturan cost center.
5. Rekonsiliasi bank, subledger, persediaan, aset, klaim, deposit, serta payroll; daftar selisih dan jurnal penyesuaian disetujui sebelum close.
6. Tutup periode dan kunci posting ke tanggal tersebut; koreksi selanjutnya memakai reversal/adjustment, atau pembukaan periode dengan otorisasi dan alasan.

**Pengecualian:** kegagalan posting tidak menghilangkan transaksi operasional; tampilkan antrean rekonsiliasi yang harus diselesaikan. Selisih tidak ditutup otomatis untuk memaksa balance.  
**Otorisasi:** posting/penyesuaian, pembayaran, dan reopen periode mengikuti pemisahan tugas finance; tutup periode oleh kepala keuangan.  
**Keluaran/bukti:** jurnal/subledger, aging AP/AR, bukti bank, realisasi anggaran, dan checklist close.

### SOP-16 — SDM, roster, credentialing, privilege, dan payroll

**Tujuan:** menyelaraskan penugasan staf, kewenangan layanan, kehadiran, serta pembayaran.  
**Pelaku:** HR, kepala unit, komite/tim credentialing, dokter/staf, payroll, finance.  
**Prasyarat:** data pegawai, kontrak, jabatan, pola shift, aturan komponen payroll, serta proses pemberian privilege ditetapkan RS.

1. HR memverifikasi identitas staf, status kerja, unit, dan dokumen kompetensi; tanggal berakhir dokumen/privilege menghasilkan pengingat kepada penanggung jawab.
2. Tim credentialing meninjau dan mengesahkan privilege per tindakan/unit/periode; akses tindakan klinis mengikuti status privilege yang berlaku, bukan hanya role aplikasi.
3. Kepala unit menyusun roster dengan deteksi bentrok, ketersediaan, dan jadwal layanan; tukar shift memerlukan persetujuan serta pembaruan penugasan.
4. Rekam absensi, izin, cuti, serta koreksi; supervisor menyetujui koreksi sebelum masuk perhitungan.
5. Payroll menghitung dari input yang sudah dikunci, menerbitkan review dan slip terbatas; perubahan komponen menghasilkan versi run baru, bukan mengubah run final diam-diam.
6. Approver payroll dan finance yang berbeda mengesahkan pembayaran; mutasi/keluar kerja memicu perubahan akses dan penutupan penugasan sesuai waktu efektif.

**Pelaksanaan Sprint 8.** [Presensi dan penggajian bulanan](docs/PANDUAN-SDM-PAYROLL.md) memakai tanggal mulai shift dalam WIB. Draf mengunci input, pengembalian membuka koreksi, dan perhitungan ulang menghasilkan versi baru. Pengesahan independen menerbitkan slip terbatas dan satu rekap fasilitas. Keuangan membukukan beban terlebih dahulu, lalu mencocokkan bukti mutasi keluar senilai neto dan membukukan pelunasan. Tarif, jasa medis serta potongan masih mengikuti rekap yang dimasukkan petugas. Transfer ke rekening staf berada di luar aplikasi.

**Pengecualian:** kebutuhan penugasan darurat mengikuti mekanisme otorisasi RS dan tidak memberi privilege permanen otomatis. Rekening/gaji tidak boleh terlihat oleh seluruh pengguna HR klinis.  
**Otorisasi:** privilege oleh pejabat credentialing berwenang; roster oleh kepala unit; payroll oleh HR/finance sesuai pemisahan tugas.  
**Keluaran/bukti:** staf/credential berversi, privilege, roster, absensi, koreksi, run payroll, approval, dan bukti bayar.

### SOP-17 — Insiden keselamatan, PPI, mutu, keluhan, dan kontrol dokumen

**Tujuan:** mendukung pelaporan, investigasi, tindakan perbaikan, dan pengukuran mutu.  
**Pelaku:** pelapor, tim mutu/keselamatan/PPI, kepala unit, pengelola keluhan, pengendali dokumen.  
**Prasyarat:** kategori, akses kerahasiaan, indikator, definisi numerator/denominator, serta jalur eskalasi disahkan RS.

1. Petugas melaporkan insiden/near miss, dugaan infeksi terkait layanan, efek obat, atau keluhan dengan waktu, lokasi, uraian, serta tautan pasien bila relevan.
2. Triage laporan menugaskan PIC dan prioritas menurut kebijakan RS; kondisi yang memerlukan respons segera memicu jalur klinis tanpa menunggu investigasi administratif.
3. Tim menyimpan bukti, kronologi, kajian, serta tindakan korektif/preventif dengan akses terbatas; hindari menyebarkan identitas pada dashboard umum.
4. Setiap tindakan mempunyai pemilik, tenggat, status, dan bukti efektivitas; penutupan memerlukan review penanggung jawab yang berbeda dari pelaksana bila ditetapkan.
5. Indikator mutu/PPI dihitung menggunakan definisi dan periode berversi; dashboard menampilkan sumber, waktu pembaruan, serta status validasi.
6. Dokumen SOP/kebijakan melewati draft–review–approved–effective–retired; pengguna dapat melihat versi efektif dan bukti sosialisasi yang diperlukan.

**Pengecualian:** laporan duplikat ditautkan, tidak dihapus; perubahan definisi indikator tidak menghitung ulang laporan final tanpa label revisi. Data investigasi tidak otomatis dibuka melalui portal pasien.  
**Otorisasi:** klasifikasi/penutupan oleh tim berwenang; publikasi kebijakan oleh pemilik dokumen/approver; perbaikan data sumber melalui domain asal.  
**Keluaran/bukti:** laporan, kajian, tindakan perbaikan, bukti efektivitas, indikator tervalidasi, dan versi dokumen.

### SOP-18 — Portal pasien, akses wali, telemedicine, dan komunikasi

**Tujuan:** memberi pasien akses yang tepat terhadap layanan dan informasi miliknya.  
**Pelaku:** pasien/wali, petugas verifikasi, call center, tenaga kesehatan telemedicine, pengelola CRM.  
**Prasyarat:** akun terverifikasi, relasi akun–MPI, aturan akses wali, kebijakan rilis hasil, serta kanal komunikasi tersedia.

1. Verifikasi identitas sebelum menaut akun ke MPI; pendaftaran hanya dengan nomor rekam medis/NIK yang diketahui tidak cukup untuk membuka rekam medis.
2. Wali/delegasi mengajukan akses dengan hubungan, ruang lingkup, masa berlaku, serta bukti; petugas berwenang menyetujui dan menyediakan mekanisme pencabutan.
3. Booking/ubah/batal menggunakan kuota yang sama dengan Frontdesk; pasien menerima status transaksi serta informasi tindak lanjut yang jelas.
4. Hasil, resume, resep, dan tagihan dirilis sesuai aturan dokumen/unit dan otorisasi; sistem menyajikan final/koreksi secara jelas dan mencatat akses/unduhan.
5. Telemedicine membuat encounter dan penugasan tenaga berwenang, merekam consent serta catatan ke EMR; call center mengakses informasi minimum untuk menyelesaikan permintaan.
6. Kirim pengingat melalui preferensi kanal dan persetujuan terkait; keluhan/survei ditautkan ke workflow mutu, sedangkan detail sensitif dibuka melalui tautan terautentikasi.

**Pengecualian:** salah taut pasien membekukan akses dan memicu investigasi; OTP/kontak berubah menjalani verifikasi ulang. Persyaratan wali dan pembatasan hasil mengikuti kebijakan RS yang dikonfigurasi.  
**Otorisasi:** penautan/delegasi oleh petugas berwenang; rilis hasil oleh unit pemilik; komunikasi kampanye oleh pemilik kanal sesuai preferensi pasien.  
**Keluaran/bukti:** verifikasi akun, grant/revoke wali, booking, consent, encounter telemedicine, dan log komunikasi/akses.

### SOP-19 — Integrasi, outbox, retry, dan rekonsiliasi eksternal

**Tujuan:** mengirim data secara dapat dipulihkan tanpa membuat transaksi eksternal ganda.  
**Pelaku:** worker integrasi, operator integrasi, pemilik data, PIC BPJS/SATUSEHAT/mitra, tim IT.  
**Prasyarat:** kredensial per institusi, endpoint/environment, mapping, kontrak API, hak akses, serta test case konektor disetujui.

1. Simpan transaksi lokal dan outbox dalam satu transaksi database; event berisi referensi serta versi sumber, bukan salinan data sensitif yang tidak diperlukan.
2. Worker mengambil event dengan mekanisme lease/locking, memvalidasi dependensi dan mapping, lalu mengirim dengan identitas organisasi serta credential yang benar.
3. Rekam respons, ID eksternal, timestamp, dan status; respons berhasil baru menandai terkirim, dengan redaksi secret/data sensitif pada log.
4. Timeout/status tidak pasti masuk pemeriksaan status/idempotency eksternal sebelum retry; error sementara memakai backoff dan jitter, sedangkan error data menjadi tugas koreksi pemilik domain.
5. Setelah batas percobaan, pindahkan ke antrean gagal dengan PIC, alasan, dan aksi berikutnya; replay manual memakai pemeriksaan izin dan tidak mengubah catatan klinis bertanda tangan.
6. Jalankan rekonsiliasi lokal–eksternal berkala berdasarkan ID, versi, dan periode; operator menutup selisih setelah ada bukti penyelesaian.

**Pengecualian:** BPJS/SATUSEHAT tidak tersedia tidak membatalkan dokumentasi klinis yang sudah tersimpan; proses administrasi yang benar-benar memerlukan konfirmasi eksternal diberi status pending dan eskalasi, bukan sukses palsu.  
**Otorisasi:** perubahan mapping/kredensial oleh admin integrasi terpisah; koreksi data oleh domain asal; replay berisiko oleh supervisor integrasi.  
**Keluaran/bukti:** outbox, delivery attempts, ID eksternal, antrean gagal, laporan rekonsiliasi, dan audit replay.

### SOP-20 — Akun, role, akses darurat, dan review audit

**Tujuan:** memastikan akses mengikuti penugasan dan dapat ditinjau.  
**Pelaku:** pemohon, atasan/pemilik data, admin IAM, tim keamanan, reviewer klinis.  
**Prasyarat:** matriks role/scope, privilege klinis, daftar approver, metode autentikasi, dan kebijakan break-glass disahkan.

1. Atasan mengajukan akun/scope menurut tugas; pemilik data menyetujui, lalu admin memberi hak minimum dengan tanggal efektif/berakhir bila diperlukan.
2. Pengguna mengaktifkan akun dan faktor autentikasi yang diwajibkan; akun bersama dilarang untuk transaksi yang memerlukan atribusi individu.
3. Backend memeriksa role, institusi, unit, relasi pelayanan, dan privilege pada setiap operasi; pencabutan hak membatalkan sesi/token yang relevan sesuai desain sesi.
4. Untuk kebutuhan darurat, pengguna berwenang memilih break-glass, mengisi alasan serta konteks, dan memperoleh akses terbatas waktu/ruang lingkup sesuai kebijakan; seluruh pembukaan dan akses diberi penanda audit khusus.
5. Reviewer menerima notifikasi break-glass dan meninjau alasan serta data yang diakses; penyalahgunaan menjadi insiden, tanpa menyamarkan akses yang sudah terjadi.
6. Review berkala mencabut akun dorman/keluar serta hak berlebih; pencarian/ekspor audit dibatasi dan diaudit, dengan retensi serta arsip sesuai kebijakan RS.

**Pengecualian:** break-glass tidak memberikan hak mengubah audit, menyetujui refund sendiri, atau menandatangani tindakan di luar privilege. Akses operasional DBA tidak otomatis menjadi akses klinis melalui UI.  
**Otorisasi:** akses oleh pemilik data/atasan; administrasi oleh IAM; review darurat oleh pejabat klinis/keamanan yang ditunjuk.  
**Keluaran/bukti:** permintaan/approval akses, perubahan role, sesi, grant darurat, hasil review, dan log baca/ubah/ekspor.

### SOP-21 — Backup, downtime, pemulihan, dan rekonsiliasi pelayanan

**Tujuan:** memulihkan layanan dan menjaga kesinambungan catatan saat aplikasi/infrastruktur gagal.  
**Pelaku:** incident commander, IT/DBA, kepala unit, petugas klinis, rekam medis, pemilik integrasi.  
**Prasyarat:** target RPO/RTO, kontak eskalasi, formulir downtime, lokasi backup, prosedur restore, dan lingkungan pemulihan diuji.

1. Jalankan backup database, arsip WAL bila digunakan, objek/dokumen, konfigurasi, serta material pemulihan kunci yang relevan; enkripsi dan pantau keberhasilan serta uji restorabilitasnya.
2. Ketika insiden terdeteksi, tetapkan tingkat dampak, hentikan operasi yang memperbesar kerusakan, deklarasikan downtime, dan beri instruksi kepada unit melalui jalur yang tersedia.
3. Unit memakai formulir bernomor/identitas sementara terkendali; catat identitas pasien, waktu kejadian, petugas, tindakan, order, pemberian obat, serta penerimaan uang sesuai kebutuhan layanan.
4. IT memulihkan pada lingkungan terisolasi dari backup tervalidasi; cek integritas database, dokumen, identity mapping, akses, dan antrian sebelum trafik serta worker diaktifkan bertahap.
5. Setelah pemilik layanan menyetujui resume, masukkan/review catatan downtime dengan waktu kejadian asli serta waktu input; lakukan deduplikasi pasien, order, obat, stok, dan pembayaran.
6. Rekonsiliasi outbox terhadap status mitra sebelum replay, cocokkan saldo dan catatan klinis, lalu tutup insiden setelah checklist serta laporan dampak disetujui.

**Pengecualian:** keberhasilan backup tidak dianggap bukti restore berhasil; dugaan kompromi kredensial memerlukan rotasi serta pemeriksaan sebelum koneksi ulang. Waktu/status hilangnya data dilaporkan menurut hasil pemulihan nyata.  
**Otorisasi:** deklarasi/resume oleh incident commander dan pemilik layanan; restore oleh IT/DBA; kelengkapan klinis oleh penanggung jawab unit/rekam medis.  
**Keluaran/bukti:** backup/restore log, hasil drill, formulir downtime, rekonsiliasi, post-incident review, dan capaian RPO/RTO aktual.

### SOP-22 — Impor data, migrasi, cutover, dan pembatalan cutover

**Tujuan:** memindahkan data lama secara terukur tanpa kehilangan identitas, saldo, atau riwayat.  
**Pelaku:** tim migrasi, pemilik data tiap domain, rekam medis, finance, farmasi/gudang, IT, sponsor RS.  
**Prasyarat:** inventaris sumber, kamus mapping, kualitas data awal, cutoff, rencana rekonsiliasi, kriteria go/no-go, serta rencana pemulihan disepakati.

1. Ekstrak data sumber dengan izin dan checksum; simpan asal, versi, serta akses terbatas pada staging agar data belum tervalidasi tidak bercampur dengan produksi.
2. Jalankan validasi format, referensi, duplikasi, satuan, saldo, serta mapping identitas; kesalahan masuk daftar remediasi dan tidak dikoreksi diam-diam.
3. Lakukan dry run, cocokkan jumlah per entitas, sampel relasi pasien/encounter, saldo stok/batch, AP/AR, deposit, dan dokumen sesuai domain; pemilik data menandatangani hasil.
4. Saat cutoff, bekukan perubahan sumber yang disepakati atau catat delta; muat data idempoten dengan external/source ID, lalu ulangi rekonsiliasi dan pemeriksaan akses.
5. Sponsor/pemilik domain memutuskan go/no-go dari bukti; aktifkan kanal per unit bertahap, simpan sumber lama sebagai arsip baca sesuai kebijakan, dan pantau masa stabilisasi.
6. Bila cutover dibatalkan, rekonsiliasi semua transaksi baru lebih dahulu sebelum kembali ke sumber; jangan menimpa transaksi pelayanan yang telah terjadi dengan restore snapshot lama tanpa rencana pemulihan data delta.

**Pengecualian:** data tidak dapat dipetakan masuk arsip terlabel atau remediasi dengan persetujuan pemilik; catatan historis diimpor dengan atribusi sumber dan tidak diberi tanda tangan klinis baru secara massal.  
**Otorisasi:** mapping dan saldo oleh pemilik domain; eksekusi oleh tim migrasi; go/no-go serta pembatalan oleh sponsor RS bersama pemilik layanan.  
**Keluaran/bukti:** mapping, manifest/checksum, laporan error, hasil dry run, rekonsiliasi bertanda persetujuan, keputusan cutover, dan laporan stabilisasi.

## 9. Arsitektur sistem

Lampiran arsitektur menelusuri setiap gambar sampai ke modul yang menyimpan data, batas transaksi lokal, dan pengiriman oleh worker. Saat merancang tombol lintas modul, periksa identitas pasien/kunjungan yang dibawa, siapa yang berwenang mengubah status, serta bukti yang dibutuhkan sebelum layar menyatakan aksi berhasil. [Buka arsitektur alur pelayanan beserta empat flowchart](docs/ARSITEKTUR-ALUR-PELAYANAN-ALURAYA.md)

### 9.1 Topologi logis

```mermaid
flowchart TB
    Staff[Web staf / tablet] --> Edge[Reverse proxy TLS]
    Patient[Portal pasien] --> Edge
    Edge --> Web[Next.js + Chakra UI]
    Web --> API[Go API - modular monolith]
    API --> Domains[Application services per domain]
    Domains --> PG[(PostgreSQL - schema per domain)]
    Domains --> Files[Private object storage]
    PG --> Worker[Go worker - codebase yang sama]
    Worker --> Partner[BPJS / SATUSEHAT / payment / notifikasi]
    Partner --> Callback[Authenticated webhook / adapter]
    Callback --> API
    Domains --> PACS[PACS / LIS bridge / alat medis]
    Worker --> Reports[Read model dan report jobs]
    API --> Obs[Metrics - logs - tracing - audit]
    Worker --> Obs
```

Frontend dan backend merupakan dua aplikasi dalam monorepo. Backend domain tetap satu aplikasi bisnis; proses API dan worker boleh diskalakan terpisah dari binary/codebase yang sama. PostgreSQL menyimpan transaksi dan antrean outbox pada tahap awal. Object storage privat, PACS, penyedia identitas, dan mitra eksternal merupakan komponen pendukung; tidak semua perlu dibangun sendiri.

### 9.2 Frontend: Next.js + Chakra UI

- Gunakan Next.js App Router dan TypeScript. Pilih serta kunci versi Next.js, React, Chakra UI, dan Emotion yang kompatibel pada bootstrap; jangan mengambil versi floating saat deployment.
- Chakra Provider berada pada client boundary yang sesuai. Shared UI mencakup token warna/typography, form, worklist, tabel, patient context bar, status badge, dialog konfirmasi, dan error boundary. Integrasi Provider mengikuti [panduan Chakra untuk Next.js](https://chakra-ui.com/docs/get-started/frameworks/next-app).
- Route dikelompokkan menjadi `(auth)`, `(staff)` dan `(patient)`. Feature folder mengikuti domain, bukan satu folder global berisi seluruh form rumah sakit.
- Next.js menangani presentasi dan server-side session forwarding. Aturan klinis, posting uang/stok, finalisasi, dan otorisasi objek tetap ditegakkan oleh Go meskipun request berasal dari Server Action atau SSR.
- Browser mengakses API melalui origin yang sama/proxy terbatas. Proxy tidak boleh menerima arbitrary upstream URL; header identitas tidak dipercaya tanpa sesi yang diverifikasi Go.
- Gunakan sesi opaque di cookie `HttpOnly`, `Secure`, `SameSite`, dengan expiry/rotation/revocation di server. Bila memakai SSO/OIDC, hasil login ditukar menjadi sesi aplikasi; token mitra tidak sampai browser. Mutasi berbasis cookie memvalidasi CSRF token dan origin.
- Respons yang mengandung data pasien, isi RME, pembayaran atau payroll menggunakan `Cache-Control: private, no-store`, fetch tanpa shared cache, dan tidak diprerender sebagai konten publik. Hilangkan data sensitif dari log build/render, analytics pihak ketiga dan error telemetry.
- Batasi DTO yang dikirim ke Client Components. Data yang tidak diperlukan layar tidak diambil/dikirim. Otorisasi ulang dilakukan pada setiap endpoint/Server Action; layout/menu bukan batas keamanan. [Next.js: data security](https://nextjs.org/docs/app/guides/data-security), [authentication](https://nextjs.org/docs/app/guides/authentication).
- Cache client hanya di memori sesuai sesi; logout, perubahan pasien/unit dan perubahan izin membersihkan state terkait. Export/report besar dikerjakan sebagai job dan unduhan berotorisasi.

### 9.3 Backend: Go + GORM

Setiap domain memiliki `domain`, `application`, `ports`, `infrastructure`, dan `transport`. Domain tidak mengimpor GORM atau transport HTTP. Application service menjalankan use case dan transaction boundary. Repository GORM serta adapter mitra mengimplementasikan port; HTTP handler hanya parsing, autentikasi, validasi input, pemanggilan use case, dan pemetaan error.

Aturan dependensi:

1. Modul lain memanggil kontrak aplikasi pemilik domain melalui interface yang diekspos pada `api` modul; model GORM, tabel dan repository internal tidak diekspor sebagai kontrak.
2. `platform` menyediakan clock, ID generator, session/auth context, database transaction coordinator, audit, outbox, logging dan telemetry. Platform tidak menyimpan aturan bisnis RS.
3. `app` menjadi composition root yang menghubungkan modul. Modul tidak membuat singleton global koneksi/transaksi sendiri.
4. Perubahan yang harus atomik memakai synchronous use case lintas domain melalui interface dengan transaksi yang sama. Perubahan turunan yang boleh tertunda memakai event setelah commit.
5. Report membaca read model/view yang disetujui. Report tidak menulis ke schema transaksi dan tidak menyebabkan query besar di jalur layanan pasien.
6. Semua repository memakai `context.Context`, query parameterized, pagination dan timeout; raw SQL hanya bila dibutuhkan dan ditinjau. Nilai sort/filter dinormalisasi ke allowlist. Nama schema/table GORM berasal dari kode/migration statis, bukan input user atau facility ID; scope fasilitas tetap menjadi predicate/constraint data.
7. Test arsitektur memeriksa import antarmodul dan akses repository. Schema PostgreSQL membantu pengelompokan; satu runtime role yang dapat mengakses semua schema tidak mengisolasi modul secara otomatis. [PostgreSQL schemas](https://www.postgresql.org/docs/current/ddl-schemas.html).

### 9.4 Transaksi, konkurensi, dan outbox

Transaksi GORM per satu write tidak otomatis menjamin keutuhan satu use case. Satu business transaction harus memakai `db.Transaction(...)` dan mengalirkan handle `tx` yang sama ke seluruh repository terkait. Jangan memakai koneksi `db` global di tengah transaksi. [GORM transactions](https://gorm.io/docs/transactions.html).

Contoh dispensing atomik:

1. Validasi permission, status resep dan idempotency key.
2. Kunci baris saldo/batch dengan urutan item-lokasi-batch yang konsisten; cek ulang available stock di dalam transaksi.
3. Buat dispensing melalui Pharmacy; tulis ledger/reservasi melalui service Supply; buat charge sumber melalui Revenue; tulis audit dan outbox.
4. Commit seluruh perubahan atau rollback seluruhnya. Pemanggilan BPJS/SATUSEHAT/notifikasi tidak berada dalam transaksi database ini.
5. Worker mengambil event setelah commit. Jika event dikirim ulang, consumer/inbox menolak efek bisnis duplikat.

Bed allocation memakai lock pada baris anchor bed dan validasi interval reservasi/penempatan yang bertumpang tindih, termasuk input retrospektif dan data impor; constraint occupancy aktif saja tidak cukup. Transfer mengunci bed asal/tujuan dalam urutan tetap dan memeriksa ulang interval sebelum commit. Payment dan charge memakai unique business key; draft memakai `version`/optimistic concurrency. Konflik mengembalikan `409` dengan petunjuk reload, bukan silent overwrite. Deadlock/serialization failure dapat diulang dengan backoff terbatas pada transaksi yang aman/idempotent. [PostgreSQL locking](https://www.postgresql.org/docs/current/explicit-locking.html).

Outbox ditulis bersama transaksi sumber. Worker mengklaim batch job memakai lease/lock singkat (`FOR UPDATE SKIP LOCKED`), melepas transaksi sebelum call jaringan, lalu mencatat hasil. Lease kedaluwarsa dapat direbut worker lain; `event_id` dan idempotency consumer mencegah efek ganda. Jaminan delivery adalah **at least once**. Timeout setelah mitra mungkin berhasil dipisahkan sebagai `unknown`; cek status atau rekonsiliasi sebelum mengulang operasi yang tidak idempotent. [Pola transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html).

### 9.5 Struktur monorepo yang disarankan

```text
aluraya/
├── brand-aluraya.md
├── BRS-ALURAYA.md
├── apps/
│   └── web/
│       ├── src/app/(auth)/
│       ├── src/app/(staff)/
│       ├── src/app/(patient)/
│       ├── src/features/{domain}/
│       ├── src/components/ui/
│       ├── src/theme/
│       └── src/lib/api/
├── backend/
│   ├── cmd/api/
│   ├── cmd/worker/
│   ├── cmd/migrate/
│   ├── go.mod
│   ├── internal/app/
│   ├── internal/platform/{auth,db,audit,outbox,observability}/
│   ├── internal/modules/{domain}/api/
│   ├── internal/modules/{domain}/internal/domain/
│   ├── internal/modules/{domain}/internal/application/
│   ├── internal/modules/{domain}/internal/ports/
│   ├── internal/modules/{domain}/internal/infrastructure/
│   └── internal/modules/{domain}/transport/http/
├── contracts/openapi/
├── contracts/events/
├── migrations/
├── deploy/
├── docs/{adr,runbooks,uat}/
└── tests/{e2e,performance}/
```

Ini struktur target, bukan direktori yang sudah diinisialisasi. `backend/go.mod` menjadi root modul Go; white-box integration test ditempatkan di package/domain terkait di bawah `backend/` agar mematuhi aturan import `internal`. Test root hanya mengakses kontrak HTTP/black-box. Folder `internal` di dalam modul membatasi import implementasi; wiring dibuat di modul sendiri dan diekspos melalui factory/kontrak `api`. Tambahan dependency seperti OIDC provider, object storage, report renderer atau Redis dipilih melalui ADR. Redis/broker bukan dependensi wajib pada baseline outbox PostgreSQL.

### 9.6 Keputusan arsitektur awal

| ADR | Keputusan | Alasan dan konsekuensi |
| --- | --- | --- |
| ADR-001 | Go modular monolith | Transaksi lintas layanan internal lebih mudah; disiplin batas modul harus diuji |
| ADR-002 | PostgreSQL tunggal per instalasi, schema per domain | Konsistensi atomik; migrasi dan query perlu koordinasi |
| ADR-003 | API/worker terpisah proses, satu codebase | Pekerjaan async dapat diskala tanpa memecah domain |
| ADR-004 | Outbox PostgreSQL pada tahap awal | Mengurangi dependensi; perlu lease, retry, deduplikasi dan monitoring backlog |
| ADR-005 | File privat di object storage, imaging di PACS | Database menyimpan metadata; akses file memerlukan otorisasi dan backup terkoordinasi |
| ADR-006 | Satu RS per deployment awal | Isolasi pelanggan lebih sederhana; manajemen armada deployment menjadi kebutuhan berikutnya |
| ADR-007 | Integrasi mitra melalui adapter berversi | Perubahan kontrak/aturan klaim tidak menyebar ke domain klinis |

## 10. Arsitektur data dan model konseptual

### 10.1 Entitas inti dan relasi

```mermaid
erDiagram
    FACILITY ||--o{ PATIENT_IDENTIFIER : scopes
    PATIENT ||--o{ PATIENT_IDENTIFIER : identifies
    PATIENT ||--o{ ENCOUNTER : receives
    ENCOUNTER ||--o{ BED_STAY : occupies
    BED ||--o{ BED_STAY : records
    ENCOUNTER ||--o{ CLINICAL_DOCUMENT : documents
    CLINICAL_DOCUMENT ||--o{ DOCUMENT_VERSION : versions
    ENCOUNTER ||--o{ CLINICAL_ORDER : requests
    CLINICAL_ORDER ||--o{ SPECIMEN : collects
    CLINICAL_ORDER ||--o{ RESULT_REPORT : produces
    CLINICAL_ORDER ||--o{ DISPENSE : fulfills
    DISPENSE ||--o{ STOCK_MOVEMENT : consumes
    CLINICAL_ORDER ||--o{ MEDICATION_ADMINISTRATION : schedules
    ENCOUNTER ||--o{ CHARGE : generates
    INVOICE ||--o{ INVOICE_LINE : contains
    CHARGE ||--o{ INVOICE_LINE : bills
    INVOICE ||--o{ PAYMENT_ALLOCATION : receives
    PAYMENT ||--o{ PAYMENT_ALLOCATION : allocates
    ENCOUNTER ||--o{ CLAIM_VERSION : supports
    JOURNAL ||--|{ JOURNAL_LINE : balances
```

Relasi ini konseptual. Order memiliki tipe/profil; hanya resep memicu dispense/eMAR, dan hanya jenis pemeriksaan tertentu memiliki spesimen. Relasi invoice-line mendukung split penjamin/pasien dengan kontrol jumlah alokasi. Hubungan lintas schema melalui ID stabil; logical FK/physical FK ditetapkan dalam migration berdasarkan konsistensi yang dibutuhkan dan dijaga lewat domain interface untuk perubahan data.

### 10.2 Kelompok data minimum

| Kelompok | Contoh entitas / kolom penting |
| --- | --- |
| IAM | `user`, `role`, `permission`, `role_assignment`, `session`, `access_grant`, `break_glass`, masa berlaku dan scope |
| Identitas | `patient`, `identifier(system,value,verified_at)`, `patient_alias`, `merge_request`, `related_person`, `external_identifier` |
| Jadwal/ADT | `schedule`, `slot`, `booking`, `queue_ticket`, `encounter`, `payer_coverage`, `bed`, `bed_reservation`, `bed_stay` |
| Klinis | `document`, `document_version`, `addendum`, `allergy`, `diagnosis`, `clinical_order`, `prescription_item`, `care_plan`, `consent`, `signature_evidence` |
| Care/penunjang | `medication_administration`, `procedure_case`, `handover`, `specimen`, `accession`, `result_report`, `result_version`, `critical_result_ack`, `blood_component` |
| Obat/persediaan | `dispense`, `dispense_line`, `item`, `batch`, `stock_balance`, `stock_reservation`, `stock_movement`, `recall`, `purchase_order`, `goods_receipt` |
| Operasional/aset | `diet_order`, `meal_delivery`, `sterilization_cycle`, `instrument_set`, `linen_movement`, `service_job`, `asset`, `maintenance_order` |
| Pendapatan/klaim | `tariff_version`, `contract`, `charge`, `invoice`, `invoice_line`, `payment`, `payment_allocation`, `deposit_ledger`, `refund`, `claim`, `claim_version`, `claim_response` |
| Finance/People | `coa`, `journal`, `journal_line`, `budget`, `bank_reconciliation`, `employee`, `employment`, `roster`, `attendance`, `credential`, `privilege`, `payroll_run` |
| Quality/portal | `incident`, `investigation`, `corrective_action`, `surveillance`, `document_control`, `portal_account`, `guardian_grant`, `publication`, `complaint`, `survey` |
| Integrasi/audit | `outbox_event`, `inbox_receipt`, `delivery_attempt`, `mapping_version`, `external_resource_link`, `audit_event`, `export_job` |

### 10.3 Aturan penyimpanan

- Gunakan UUID internal; MRN, nomor SEP, external FHIR ID, nomor resep dan invoice disimpan sebagai identifier dengan scope berbeda. Unique constraint mengikuti scope fasilitas/sistem sumber.
- `facility_id`, actor dan scope unit berasal dari sesi terverifikasi/use case, bukan dipercaya dari JSON klien. Foreign key penting mengikat scope agar relasi tidak menyeberang fasilitas tanpa izin.
- `created_at`, `updated_at`, `version`, actor dan sumber tersedia pada entitas yang dapat berubah; peristiwa klinis menyimpan `occurred_at` dan `recorded_at` secara terpisah untuk input susulan.
- Gunakan `numeric(20,4)` atau presisi yang disepakati untuk nilai finansial dan kuantitas; mata uang serta aturan pembulatan eksplisit. Nominal API berupa string desimal; Go memakai tipe decimal dengan implementasi Scanner/Valuer yang diuji. Nilai final IDR dibulatkan menurut kebijakan transaksi. [PostgreSQL numeric](https://www.postgresql.org/docs/current/datatype-numeric.html).
- Field klinis terstruktur dan kode referensi berada di kolom/relasi terindeks. JSONB dipakai untuk formulir fleksibel atau payload terversi dengan JSON schema, bukan mengganti seluruh model relasional.
- Saldo stok/materialized balance diperbarui atomik bersama ledger; rekonsiliasi dapat membuktikan saldo terhadap seluruh movement. Jurnal harus seimbang debit = kredit per mata uang sebelum posting.
- Unique partial index/constraint melindungi satu occupancy aktif per bed, external transaction ID, source charge, dan consumer-event receipt. Seluruh create/change/import interval reservasi dan bed stay juga mengambil lock baris bed yang sama lalu memvalidasi overlap terhadap kedua jenis interval, termasuk histori/retrospektif; index aktif bukan pengganti kontrol interval. NIK belum terverifikasi/identitas darurat tidak dipaksa unik secara global tanpa workflow koreksi.
- Dokumen final disimpan sebagai versi immutable. Role aplikasi tidak diberi jalur update/delete versi final; kontrol database/trigger menjaga invariant. Hak migrator/DBA dikelola dan diaudit terpisah.
- File memiliki metadata ukuran, MIME, hash, object version, pemilik dan status scan. Upload dikarantina, divalidasi dan dipindai sebelum ditautkan; finalisasi menunggu file siap. Orphan cleanup tidak menghapus bukti yang sudah dirujuk.
- Soft delete hanya untuk master yang boleh dinonaktifkan; tidak dipakai sebagai cara menghapus ledger, hasil final, klaim terkirim atau rekam medis. Kebijakan retensi/pemusnahan/legal hold ditetapkan per jenis data dan berlaku juga bagi backup.
- Indeks awal mengikuti `facility_id`, pasien/encounter, unit/status/waktu dan identifier. Audit/outbox dapat dipartisi menurut waktu setelah volume membenarkan; ukur query sebelum menambah indeks.

### 10.4 Migrasi schema dan data lama

Gunakan SQL migration berversi, review dan checksum. Role `migrator` memiliki DDL; role runtime tidak. `AutoMigrate` tidak dijalankan saat startup produksi. GORM dapat membuat/mengubah objek melalui AutoMigrate, tetapi riwayat perubahan dan kompatibilitas antarversi tetap perlu dikelola oleh migration terkontrol. [GORM migration](https://gorm.io/docs/migration.html).

Data lama diimpor ke staging dengan mapping versi, validasi tipe/kode, pemeriksaan duplikasi, checksum/jumlah baris, saldo awal dan lampiran. Hasil rekonsiliasi disetujui pemilik data sebelum cutover. Impor mempertahankan source ID, sumber, waktu kejadian dan penulis asli bila tersedia; akun migrasi tidak dipresentasikan sebagai penulis klinis asli.

## 11. Kontrak API dan event

### 11.1 Konvensi

- REST JSON berversi di `/api/v1`; kontrak OpenAPI menjadi acuan generator client TypeScript dan contract test. API mitra tidak diekspos mentah sebagai API aplikasi.
- Setiap request memiliki correlation/request ID. Timestamp memakai RFC 3339 dengan offset/UTC. Pagination berbatas dan filter/sort allowlist; daftar berukuran besar memakai cursor.
- Gunakan command endpoint untuk transisi bisnis; tidak mengizinkan client melakukan `PATCH status=paid/finalized` tanpa validasi use case.
- `Idempotency-Key` wajib pada operasi pembayaran, dispense, booking/admission dan aksi lain yang dapat terulang akibat timeout. Kunci di-scope ke operasi+fasilitas+principal; hash payload dan hasil disimpan. Kunci sama dengan isi berbeda ditolak.
- Mutasi draft memakai `If-Match`/version. Error konflik memiliki current version yang aman; sistem tidak otomatis memilih edit terakhir sebagai pemenang.
- Error HTTP: `400` format, `401` sesi, `403` izin, `404` tidak ditemukan/tidak terlihat, `409` konflik, `422` aturan bisnis, `429` rate limit, `5xx` gangguan. Respons tidak membocorkan SQL, token atau isi klinis yang tidak diizinkan.

Contoh envelope error:

```json
{
  "error": {
    "code": "BED_NOT_AVAILABLE",
    "message": "Bed sudah digunakan. Pilih bed lain.",
    "request_id": "req-example",
    "fields": []
  }
}
```

### 11.2 Katalog endpoint inti

| Domain | Contoh endpoint | Kontrol utama |
| --- | --- | --- |
| Sesi/izin | `POST /sessions`, `DELETE /sessions/current`, `GET /me` | Rate limit, MFA, revocation; scope ditentukan server |
| MPI | `GET /patients`, `POST /patients`, `POST /patient-merges` | Matching, reviewer berbeda dan identifier mapping |
| Registrasi | `POST /bookings`, `POST /encounters`, `POST /encounters/{id}/admit` | Kuota, idempotency, fasilitas dan penjamin |
| ADT | `POST /encounters/{id}/transfers`, `POST /encounters/{id}/clinical-completion` | Lock bed, privilege, waktu efektif |
| EMR | `POST /encounters/{id}/documents`, `POST /documents/{id}/finalize`, `POST /documents/{id}/addenda` | Versi, author/privilege, evidence finalisasi |
| Order | `POST /encounters/{id}/orders`, `POST /orders/{id}/cancel` | Profil order, alasan, tindakan yang sudah berjalan |
| Lab/radiologi | `POST /specimens`, `POST /reports/{id}/validate`, `POST /reports/{id}/release` | Identitas, validator dan versi hasil |
| Farmasi/Care | `POST /dispenses`, `POST /medication-administrations` | Resep aktif, stok atomik; dispense berbeda dari administered |
| Revenue | `POST /invoices`, `POST /payments`, `POST /refund-requests` | Decimal, deduplikasi, maker-checker |
| Claims | `POST /claims/{id}/review`, `POST /claims/{id}/submit` | Snapshot berkas/grouper, versi dan rekonsiliasi |
| Supply | `POST /purchase-orders`, `POST /goods-receipts`, `POST /stock-adjustment-requests` | Approval, batch/lot dan ledger |
| Finance/People | `POST /journals/{id}/post`, `POST /payroll-runs/{id}/approve` | Periode, balance dan segregation of duties |
| Integrasi | `GET /integration-deliveries`, `POST /integration-deliveries/{id}/reconcile` | Izin khusus; manual replay tidak mengabaikan unknown outcome |
| Portal | `GET /portal/me/results`, `GET /portal/me/invoices` | Scope dari sesi/wali dan publication policy; bukan patient ID bebas |
| Laporan/file | `POST /report-jobs`, `GET /files/{id}/download` | Minimasi, authorisasi ulang, expiry dan audit |

### 11.3 Event domain minimum

| Event | Produsen | Konsumen / efek |
| --- | --- | --- |
| `patient.identity_updated.v1` | Core/MPI | Mapping integrasi dan pencarian; merge tetap membawa alias |
| `encounter.registered.v1` | Frontdesk | Worklist Care, integrasi encounter, reporting |
| `bed.stay_changed.v1` | Frontdesk | Board unit, Operations/cleaning, pelaporan kapasitas |
| `clinical.document_finalized.v1` | EMR | Kelengkapan klaim, integrasi dan read model |
| `clinical.order_created.v1` | EMR | Worklist Diagnostics/Pharmacy/Care sesuai tipe |
| `diagnostic.report_released.v1` | Diagnostics | EMR timeline, notifikasi berotorisasi, integrasi |
| `pharmacy.dispense_committed.v1` | Pharmacy | Read model dan integrasi; ledger/charge atomik sudah dibuat dalam use case |
| `care.medication_administered.v1` | Care | Timeline dan integrasi; tidak otomatis menduplikasi charge dispense |
| `revenue.payment_confirmed.v1` | Revenue | Posting Finance dan notifikasi minimum; consumer posting idempotent |
| `supply.receipt_posted.v1` | Supply | Finance AP matching, valuasi dan reporting |
| `people.payroll_posted.v1` | People | Finance dan payslip berotorisasi |

Envelope event membawa `event_id`, `type`, `schema_version`, `aggregate_id`, `aggregate_version`, `facility_id`, `occurred_at`, `actor_ref`, `correlation_id`, dan payload minimum. Consumer memeriksa urutan/versi aggregate; payload sensitif disimpan privat atau direferensikan, tidak disalin ke seluruh log. Posting Finance yang async memiliki status `accounting_pending/posted/failed` dan rekonsiliasi terhadap sumber.

## 12. Integrasi eksternal

### 12.1 Katalog integrasi dan prasyarat

| Integrasi | Tujuan / batas | Prasyarat dan penanggung jawab |
| --- | --- | --- |
| SATUSEHAT Platform | Pertukaran data klinis memakai profil FHIR yang relevan; mapping pasien, tenaga kesehatan, fasilitas, lokasi, encounter, order, hasil dan obat | Verifikasi RME/fasyankes, credential per Organization ID, mapping terminologi, dan uji use case; PIC RS + Connect |
| BPJS VClaim | Eligibilitas, rujukan/SEP dan fungsi FKRTL yang diotorisasi pada versi aktif | Credential/hak akses resmi milik RS serta kontrak endpoint yang dikonfirmasi PIC BPJS; admisi/JKN + Connect |
| BPJS Antrean/Mobile JKN dan bed | Jadwal, booking, task/timestamp dan ketersediaan sesuai produk yang diaktifkan | Perjelas arah API: beberapa fungsi memerlukan endpoint RS yang dipanggil BPJS, lainnya RS memanggil BPJS; autentikasi diuji dua arah |
| E-Klaim / grouper Kemenkes | Coding, grouping, berkas klaim, versi aturan dan respons | Adapter terpisah dari BPJS VClaim; versi aplikasi/grouper serta kewenangan instalasi dikonfirmasi casemix |
| SIRS/RS Online/SIRANAP, rujukan eksternal | Pelaporan kapasitas/aktivitas atau rujukan sesuai kebutuhan RS | Format, API/file, jadwal dan hak kirim dikonfirmasi; jangan mengasumsikan semua sistem memiliki API publik |
| LIS/RIS/PACS dan alat | Order, worklist, hasil, accession dan viewer DICOM | Kontrak vendor, protokol yang didukung alat, mapping ID, jaringan alat tersegmentasi dan uji pasien sintetis |
| Payment gateway/bank | Pembayaran, refund, settlement dan rekonsiliasi | Signature webhook, secret rotation, deduplikasi dan external transaction ID; halaman redirect bukan bukti bayar |
| WhatsApp/SMS/email | Pengingat/komunikasi minimum | Provider, template, preferensi dan biaya disepakati; hindari diagnosis/hasil sensitif dalam isi pesan |
| SSO, TTE, ERP/HRIS | Identitas, signature evidence, jurnal atau data staf | Kontrak dan owner data resmi; sandbox, expiry/revocation dan rekonsiliasi |

SATUSEHAT menyediakan sandbox untuk pengembangan, sedangkan production memerlukan proses registrasi/verifikasi serta akses fasilitas yang sah. Credential terikat ke Organization ID; vendor memperoleh akses fasilitas yang memilih/mengotorisasinya. Simpan credential sebagai secret reference per fasilitas dan lingkungan. [Panduan akses SATUSEHAT](https://satusehat.kemkes.go.id/platform/docs/id/api-code/access-production/), [registrasi fasyankes](https://satusehat.kemkes.go.id/platform/docs/id/registration-guide/regis-institution/).

Kontrak detail BPJS harus diperoleh/divalidasi melalui PIC resmi RS; katalog VClaim tidak dapat diakses penuh dalam riset dokumen ini. Karena itu endpoint, signature, parameter dan persyaratan jaringan BPJS belum menjadi kontrak final BRS. [Portal katalog VClaim](https://dvlp.bpjs-kesehatan.go.id/VClaim-Katalog).

### 12.2 Alur SATUSEHAT

1. Pastikan identitas dan mapping sumber tersedia: pasien, practitioner, organization, location serta kode yang diwajibkan use case. [Prasyarat resmi SATUSEHAT](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/onboardings/).
2. Adapter memperoleh token server to server melalui OAuth2 `client_credentials`, menyimpannya di server dengan expiry dan melindungi refresh serentak. Secret tidak ditulis pada payload event atau log. [Autentikasi SATUSEHAT](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/authentication/).
3. Bentuk resource berdasarkan profil/use case dan versi panduan resmi yang aktif, bukan hanya JSON FHIR umum. Validasi terminologi dan dependency sebelum mengirim.
4. Simpan external resource ID, local entity ID, versi sumber, waktu kirim dan hasil. Resource yang bergantung pada ID belum tersedia menunggu dependency; tidak dikirim dengan ID sementara palsu.
5. Gunakan mekanisme update/deduplikasi sesuai kontrak resource. Koreksi hasil/dokumen membentuk pengiriman koreksi yang tertaut versi sebelumnya.
6. Operator memantau backlog per encounter dan fasilitas; pemilik data menyelesaikan error validasi dari domain asal. External accepted tidak disamakan dengan seluruh episode lengkap terkirim.

### 12.3 Versi aturan klaim dan perubahan kebijakan

Aturan kontrak penjamin, kelas/atribut bed, rujukan, coding dan grouping harus memiliki tanggal efektif serta skema/versi. Kemenkes pada September–Oktober 2026 menjelaskan uji coba iDRG, KRIS dan RBKP di wilayah tertentu; ini menjadi alasan desain untuk tidak mengunci model hanya pada INA-CBG atau mengasumsikan perubahan berlaku serentak pada semua RS. Aktivasi skema pada instalasi Aluraya mengikuti penerapan resmi yang dikonfirmasi RS. [Informasi uji coba Kemenkes, 2 Oktober 2026](https://www.kemkes.go.id/eng/makassar-jadi-lokasi-uji-coba-reformasi-jkn-rujukan-pasien-berbasis-kompetensi).

### 12.4 Ketahanan dan keamanan adapter

- Pisahkan sandbox/production: URL, secret, Organization ID, mapping dan data. Startup memvalidasi konfigurasi; tidak ada fallback otomatis ke production.
- Webhook memverifikasi signature/token/mTLS sesuai kontrak, timestamp/replay window dan event ID. IP allowlist dapat menjadi kontrol tambahan, bukan satu-satunya autentikasi.
- Retry memakai exponential backoff dan jitter, batas percobaan, rate limit dan circuit breaker. Error validasi tidak diulang terus tanpa koreksi; `401/403` memicu alur credential/izin.
- Respons terenkripsi/terkompresi atau signature khusus mitra ditangani adapter berversi yang diuji dengan test vector resmi.
- Setiap retry/replay memiliki actor atau worker identity. Payload troubleshooting ditampilkan tersamarkan; akses payload penuh dibatasi, berumur dan diaudit.
- Reconciliation job memeriksa unknown outcome, resource hilang dan selisih nilai/jumlah. Operator tidak mengubah status menjadi berhasil tanpa bukti respons/status resmi.

## 13. Keamanan dan tata kelola data

### 13.1 Kontrol akses dan identitas

| ID | Kebutuhan | Bukti penerimaan |
| --- | --- | --- |
| SEC-01 | RBAC ditambah scope unit/fasilitas, relasi layanan dan privilege; deny by default | Test endpoint langsung, file, ekspor, pencarian dan portal menolak akses di luar scope |
| SEC-02 | MFA untuk admin, keuangan sensitif, akses remote dan role lain sesuai kebijakan; akun personal | Sesi dapat dicabut, tidak memakai akun bersama untuk tindakan yang harus teratribusi |
| SEC-03 | Review akun/role berkala serta workflow joiner–mover–leaver | Perubahan efektif, reviewer dan pencabutan sesi terbukti |
| SEC-04 | Break-glass berbatas pasien/tujuan/durasi dan review retrospektif | Alasan wajib, alert reviewer, audit khusus; tidak membuka akses audit/keuangan atau privilege klinis baru |
| SEC-05 | Sesi cookie aman, CSRF, rate limit, pembatasan percobaan login dan hardening proxy | Security test mencakup session fixation, akses horizontal dan pemalsuan header |

### 13.2 Perlindungan data

- TLS untuk koneksi browser, backend, database dan storage sesuai topologi. Enkripsi disk/object/backup memakai pengelolaan kunci terpisah; rotasi dan pemulihan kunci diuji.
- Secret hanya di secret store atau injeksi runtime aman. Tidak ada credential di Git, `.env.example`, frontend bundle, screenshot, URL query, audit payload atau error log.
- Audit minimal menyimpan actor, action, object reference, scope, waktu, tujuan/alasan dan correlation ID. Audit perubahan tidak menyalin seluruh RME atau secret; rincian sensitif disimpan terbatas bila diperlukan.
- Audit bersifat append-only pada jalur aplikasi, dengan arsip terproteksi dan akses auditor terpisah. Admin aplikasi tidak memiliki menu hapus/ubah audit. Ancaman akun DBA memerlukan kontrol operasional dan pemantauan di luar aplikasi juga.
- Rekam medis final dan signature evidence mempertahankan versi serta hash; hash biasa bukan pengganti tanda tangan elektronik tersertifikasi. Verifikasi sertifikat/revocation mengikuti penyedia bila TTE tersebut diaktifkan.
- Unduhan dokumen klinis/portal melewati streaming proxy backend yang memeriksa sesi, scope/rilis dan grant setiap request, termasuk range request. Signed URL storage hanya digunakan di sisi server dan tidak diberikan sebagai tautan yang dapat dipakai ulang langsung oleh pasien. Pencabutan grant menghentikan request berikutnya; data yang sudah diunduh tidak dapat ditarik kembali. URL/token file tidak ditulis ke analytics.
- Ekspor mencatat tujuan, filter, pemohon, jumlah, masa berlaku dan unduh. Laporan manajemen secara default mengutamakan agregat dan tidak membuka identitas individu tanpa izin tambahan.
- Database produksi tidak disalin ke laptop/staging sebagai dataset bebas. Data pengujian sintetis atau proses deidentifikasi terkontrol digunakan sesuai tujuan.
- Pencabutan consent/grant mengendalikan penggunaan berikutnya menurut kebijakan; tidak menghapus bukti historis pelayanan secara otomatis. Retensi, legal hold dan pemusnahan ditetapkan pemilik tata kelola per kelas data.
- Inventaris pemrosesan data, akses vendor, kontrak processor serta kebijakan insiden diselesaikan saat onboarding RS. Rancangan RME merujuk pada prinsip kerahasiaan/keamanan dalam [Permenkes 24/2022](https://jdih.kemkes.go.id/documents/peraturan-menteri-kesehatan-nomor-24-tahun-2022); status kepatuhan membutuhkan implementasi dan review RS, bukan sekadar dokumen ini.

### 13.3 Isolasi deployment dan fasilitas

Baseline tidak mencampur RS independen dalam database yang sama. Jika shared deployment multi-fasilitas kelak dipilih, diperlukan ADR tenant model, kepemilikan MPI, aturan berbagi rekam medis dan pengujian isolasi. RLS PostgreSQL dapat menjadi pertahanan tambahan dengan runtime role non-owner, tanpa superuser/`BYPASSRLS`, policy yang diuji serta context fasilitas transaction-local pada connection pool. Scope dari client tidak dipercaya. [PostgreSQL row-level security](https://www.postgresql.org/docs/current/ddl-rowsecurity.html).

## 14. Kebutuhan nonfungsional

Angka berikut adalah **target rancangan awal**, bukan SLA yang sudah dijanjikan atau hasil benchmark. Pemilik RS/engineering mengesahkannya setelah uji beban dan biaya infrastruktur. Workload uji awal: 200 sesi staf aktif bersamaan, 50 request API/detik, 100.000 pasien sintetis, satu juta dokumen/hasil, dan pola baca/tulis representatif; concurrency sesi tidak berarti semua sesi menulis pada saat yang sama.

| ID | Kebutuhan / target awal | Cara verifikasi |
| --- | --- | --- |
| NFR-01 | Read endpoint sederhana p95 ≤ 500 ms; pencarian/workspace pasien p95 ≤ 1 detik; write internal p95 ≤ 1 detik | Load test 60 menit steady state pada dataset/workload di atas; tidak termasuk waktu jaringan mitra dan transfer imaging |
| NFR-02 | Layar kerja umum usable p95 ≤ 3 detik pada LAN representatif | Browser test perangkat RS; ukur end to end, bukan API saja |
| NFR-03 | Target availability core 99,9% bulanan termasuk gangguan internal; ketergantungan eksternal dilaporkan terpisah | Synthetic probes dan rekam insiden; pencapaian memerlukan topologi HA yang disepakati |
| NFR-04 | Target RPO ≤ 15 menit dan RTO ≤ 2 jam untuk core beserta lampiran kritis | Restore drill bertimestamp; actual RPO/RTO dilaporkan, tidak hanya jadwal backup |
| NFR-05 | Transaksi duplikat tidak menimbulkan efek uang/stok/bed tambahan | Concurrency dan fault-injection tests, retry/resend event berulang |
| NFR-06 | Backlog integrasi memiliki usia, jumlah, success rate, PIC dan alert | Dashboard serta simulasi mitra down/rate-limit/timeout; target pengurasan ditetapkan per connector |
| NFR-07 | Aksesibilitas alur inti menargetkan WCAG 2.2 AA | Automated checks ditambah review keyboard, screen reader dan kontras |
| NFR-08 | Semua mutasi penting dan akses klinis/ekspor memiliki audit; log aplikasi tidak mengandung secret | Audit sampling dan pemeriksaan redaksi telemetry/URL |
| NFR-09 | Skala API/worker horizontal tanpa state sesi di RAM proses tunggal | Uji dua replica, rolling restart, lease expiry dan session revocation |
| NFR-10 | Laporan umum memiliki waktu refresh terlihat; laporan besar async | Uji job, progress, timeout, pembatalan, akses hasil dan dampak terhadap transaksi |
| NFR-11 | Integrasi rusak tidak membuat core menunggu tanpa batas | Timeout terukur, circuit breaker, antrean persisten dan status pending yang benar |
| NFR-12 | Perubahan schema kompatibel dengan rolling release yang direncanakan | Migration test terhadap snapshot sintetis versi sebelumnya, uji N/N-1 sesuai strategi rilis |
| NFR-13 | Backup memiliki salinan di failure domain berbeda dan restore independen | Drill kehilangan node/storage utama mencakup database, objek, kunci dan konfigurasi |
| NFR-14 | Operasional 24/7 memiliki alert owner, rotasi dukungan dan runbook | Simulasi insiden, eskalasi serta handover; jam respons ditetapkan kontrak operasional |

Sizing CPU, RAM, disk/IOPS, bandwidth serta PACS dihitung dari hasil benchmark, retensi dan volume lampiran; tidak ditentukan hanya dari jumlah bed. Target availability tinggi tidak dapat disahkan dengan satu node tanpa strategi pemulihan yang terbukti.

## 15. Deployment dan operasional teknologi

### 15.1 Lingkungan dan komponen

| Lingkungan | Data / koneksi | Tujuan |
| --- | --- | --- |
| Local | Data sintetis, adapter stub | Pengembangan dan unit/integration tests |
| Development | Dataset sintetis bersama, sandbox mitra | Integrasi feature lintas tim |
| Staging/UAT | Konfigurasi menyerupai produksi, data uji, sandbox/UAT mitra | Uji pemilik proses, migrasi, beban, keamanan dan drill |
| Production | Data RS dan credential production terpisah | Pelayanan nyata; akses terbatas dan terpantau |
| Recovery | Backup tervalidasi dan koneksi keluar dinonaktifkan saat drill | Restore, verifikasi dan latihan failover tanpa mengirim ulang data nyata |

Baseline deployment memakai container terpisah untuk Next.js, Go API, Go worker dan migration job; PostgreSQL serta private object storage memiliki storage persisten/backup. Container platform dapat berupa VM/Compose atau orchestrator sesuai operasi RS. Kubernetes bukan prasyarat modular monolith. Reverse proxy menegakkan TLS, ukuran request, timeout dan routing; database tidak terbuka ke internet.

Untuk target HA, gunakan lebih dari satu replica stateless, koneksi database terkelola/failover yang diuji, load balancer, storage dan backup pada failure domain berbeda. Infrastruktur lokal dapat mempertahankan layanan LAN ketika internet mitra putus; cloud/on-premises/hybrid diputuskan dari kebutuhan konektivitas, operasi dan biaya RS.

### 15.2 Monitoring dan alert minimum

- API: request rate, p95/p99, error rate, saturation, readiness, versi deployment dan correlation ID.
- Database: koneksi/pool, query lambat, lock wait/deadlock, disk/WAL, replication lag jika digunakan, backup age dan restore drill terakhir.
- Worker: backlog/oldest age per connector, retry/unknown/dead-letter, lease kedaluwarsa dan rate-limit mitra.
- Bisnis: pasien tak berlokasi saat transfer, hasil kritis belum diakui, charge tanpa sumber, payment unknown, posting akuntansi gagal, stok negatif/selisih, privilege kedaluwarsa.
- Storage: kapasitas, objek yatim, file scan gagal, latensi PACS dan kegagalan download berotorisasi.
- Security: login gagal berulang, perubahan role, break-glass, unduhan besar dan perubahan secret. Label metric tidak memuat nama pasien/MRN.

Setiap alert memiliki tingkat dampak, PIC, batas eskalasi dan runbook. Readiness core memeriksa dependensi internal yang benar-benar dibutuhkan; outage BPJS/SATUSEHAT tidak membuat semua API core menjadi tidak siap.

### 15.3 Backup dan pemulihan

Gunakan base backup + arsip WAL/PITR sesuai target RPO, backup/versioning object storage dan backup konfigurasi/kunci yang aman. Replikasi bukan pengganti backup. Database yang dipulihkan harus cocok dengan versi objek/file yang direferensikannya; worker dan koneksi eksternal tetap dihentikan sampai reconciliation checkpoint diperiksa. [PostgreSQL continuous archiving/PITR](https://www.postgresql.org/docs/current/continuous-archiving.html).

Jadwal awal: monitoring backup setiap hari, restore sampling bulanan dan drill DR menyeluruh per kuartal atau setelah perubahan infrastruktur besar. Frekuensi final disesuaikan volume, target RPO/RTO dan kemampuan RS. Restore drill mencatat waktu deteksi, titik pemulihan, waktu core usable, kelengkapan lampiran dan selisih transaksi eksternal.

### 15.4 SOP insiden teknologi

1. On-call menilai dampak, menetapkan incident commander dan membuka timeline; bedakan outage core, koneksi mitra, kehilangan data dan dugaan kebocoran.
2. Pemilik layanan mengumumkan alur downtime yang berlaku. Batasi operasi terdampak dan lindungi bukti; jangan menjalankan restore/replay tanpa mengetahui delta.
3. Tim memperbaiki atau memulihkan dari checkpoint tervalidasi; uji akses, identitas pasien, ledger dan lampiran pada jalur prioritas.
4. Buka trafik bertahap, rekonsiliasi transaksi downtime/mitra dan pantau efek ganda. Pemilik domain menyetujui hasil rekonsiliasi.
5. Catat durasi dan kehilangan data aktual, akar masalah, tindakan perbaikan dan penanggung jawab. Kebutuhan pemberitahuan eksternal ditentukan melalui prosedur insiden RS yang berlaku.

## 16. SOP pengembangan dan rilis

### 16.1 SOP-DEV-01 — Dari requirement ke implementasi

1. Product owner memilih FR/aturan bisnis untuk satu increment, melampirkan SOP, aktor, skenario normal/pengecualian dan acceptance criteria.
2. Designer menyusun flow serta state layar, termasuk izin, empty/error, pending mitra, konflik edit, finalisasi dan pemulihan. Pemilik proses RS meninjau alur yang memengaruhi kewenangan/layanan.
3. Engineer mencatat ADR bila mengubah batas modul, kontrak, keamanan atau deployment; definisikan OpenAPI, event, data ownership dan migration sebelum coding.
4. Implementasi mengikuti interface domain, transaksi eksplisit, audit serta otorisasi server. Gunakan data sintetis dan fixture yang dapat diulang.
5. Reviewer mengecek domain invariant, minimal data, query/lock, migration, error path serta risiko perubahan. Bug pada rekam medis/uang/stok memerlukan uji regresi yang membuktikan perbaikannya.
6. QA menghubungkan hasil uji ke requirement. Product owner/pemilik unit menerima increment setelah bukti tersedia; feature yang belum siap tetap tidak aktif untuk operasional.

**Bukti:** issue/backlog ber-ID FR, flow, ADR, pull request, hasil tes dan catatan penerimaan.

### 16.2 SOP-DEV-02 — CI/CD, migration dan rilis

1. Pull request menjalankan format/lint/typecheck, `go test`, test integrasi PostgreSQL, kontrak API, build frontend/backend, dependency/secret scanning dan test relevan.
2. Migration diuji dari versi sebelumnya dan fresh install; gunakan pola expand–migrate–contract untuk perubahan merusak. DDL berisiko dinilai terhadap lock/durasi serta rencana pemulihan.
3. Bangun image immutable dari commit yang diuji, simpan artifact/SBOM, lalu deploy staging dengan konfigurasi lingkungan; credential tidak di-build ke image.
4. QA menjalankan smoke/E2E/UAT yang terpengaruh. Operasional memeriksa backup/restore checkpoint, kompatibilitas versi dan kebutuhan jendela pemeliharaan.
5. Pemilik rilis menyetujui manifest konkret: versi, migration, feature flag, dampak dan bukti uji. Migration dijalankan satu kali oleh role migrator sebelum/bersama rollout sesuai kompatibilitas.
6. Rollout API/web/worker bertahap; hentikan bila error/lock/ledger melebihi ambang yang ditetapkan. Validasi alur prioritas dan pantau backlog/reconciliation setelah rilis.
7. Rollback binary hanya bila schema dan data kompatibel. Untuk perubahan data yang sudah dipakai pelayanan, lakukan forward fix atau pemulihan dengan rekonsiliasi delta; restore snapshot lama bukan rollback universal.

**Bukti:** manifest rilis, checksum migration, persetujuan, hasil smoke, metrik sesudah deploy dan laporan rollback bila ada.

### 16.3 SOP-DEV-03 — Perubahan master, formulir dan aturan

1. Pemilik data mengajukan perubahan beserta sumber, tanggal efektif, data terdampak dan contoh transaksi.
2. Reviewer domain memeriksa kode, satuan/konversi, tarif, formula, alert atau template yang berubah.
3. Uji pada staging dengan kasus lama dan baru; pastikan transaksi historis memakai snapshot/version semula.
4. Publikasikan versi terjadwal; simpan persetujuan dan beritahu unit yang terdampak.
5. Bila terjadi kesalahan, nonaktifkan versi untuk transaksi berikutnya dan koreksi transaksi yang sudah terjadi melalui alur resmi domain. Jangan menulis ulang seluruh histori.

**Bukti:** change request, sumber, mapping/formula version, reviewer, waktu efektif dan daftar transaksi koreksi.

### 16.4 Definition of Done

Satu increment selesai ketika acceptance criteria terkait terpenuhi; permission dan audit diuji; migration/kontrak diperbarui; normal/error/retry/concurrency yang relevan lolos; observability/runbook tersedia; dan pemilik proses menerima perubahan. Kelulusan unit test saja tidak membuktikan alur RS siap digunakan.

## 17. Pengujian dan kriteria penerimaan

### 17.1 Strategi pengujian

| Lapisan | Fokus |
| --- | --- |
| Domain/unit | Tarif/paket, status, pembulatan, privilege, jurnal balance, aturan stok dan versi dokumen |
| Integration PostgreSQL | GORM business transaction, rollback, unique key, lock, race, migration dan lease outbox |
| Contract | OpenAPI/event compatibility, adapter payload/response, signature test vector, error mapping dan webhook |
| Frontend | Validasi form, patient context, draft/conflict, state pending dan komponen aksesibel |
| E2E/UAT | Satu alur lintas modul dengan aktor, scope, data dan exception yang representatif |
| Security | Otorisasi objek, portal wali, CSRF, session revocation, file/export, secret redaction dan break-glass |
| Performance/resilience | Load/soak, restart worker, failure jaringan/mitra, DB lock, backlog dan DR restore |
| Migrasi | Source ID, duplicate identity, jumlah record, batch/ledger, saldo uang dan lampiran |

### 17.2 Skenario penerimaan prioritas dan traceability

| ID | Skenario | Requirement/SOP terkait | Hasil wajib |
| --- | --- | --- | --- |
| UAT-01 | Booking → rawat jalan → RME → lab → resep → bayar | BR-02; FR-FO/EMR/DX/PHARM/REV; SOP-01/03/05/07/13 | Satu identitas/encounter; hasil, dispense, charge dan receipt dapat ditelusuri |
| UAT-02 | Pasien IGD tanpa identitas → admission → identitas ditemukan | FR-CORE-01/02, FR-FO-02/05; SOP-01/02 | Layanan tercatat dengan ID sementara; merge disetujui tanpa hilang jejak |
| UAT-03 | Dua admisi memilih bed terakhir bersamaan | RULE-05, FR-FO-05; SOP-02 | Hanya satu occupancy aktif; pihak lain menerima konflik yang jelas |
| UAT-04 | Dokter/perawat mengedit draft bersamaan dan koreksi setelah final | FR-EMR-06; SOP-03 | Stale write ditolak; dokumen final tidak ditimpa; addendum tertaut |
| UAT-05 | Hasil kritis/revisi laporan | FR-DX-02/07, FR-EMR-08; SOP-05/06 | Validator/versi dan acknowledgment terpisah dari notifikasi terkirim |
| UAT-06 | Dua dispense bersamaan pada batch terakhir; retry request | FR-PHARM-03/04, FR-REV-02; SOP-07 | Stok tidak negatif; satu ledger/charge per transaksi sah |
| UAT-07 | Dispensing selesai tetapi pemberian ditunda/ditolak; dokumentasi obat darurat/late order | FR-EMR-04, FR-CARE; SOP-08 | eMAR tidak otomatis administered; alasan/waktu/pelaksana tercatat. Alur darurat yang diaktifkan RS merekam aktual tanpa verifikasi palsu, memisahkan waktu input, dan masuk review prescriber/apoteker serta rekonsiliasi stok |
| UAT-08 | Return/recall batch yang sudah dipakai pasien | FR-PHARM-05; SOP-07 | Penerima batch terlacak; stok karantina tidak tersedia; refund terotorisasi |
| UAT-09 | Payment timeout lalu webhook ganda; refund | FR-REV-03/07; SOP-13 | Unknown direkonsiliasi, receipt sekali, refund tidak melebihi entitlement dan reviewer berbeda |
| UAT-10 | Klaim pending/koreksi/resubmit dan pembayaran parsial | FR-REV-04/05/06; SOP-14 | Versi berkas/grouper, respons dan sisa piutang tepat; tidak menggandakan klaim |
| UAT-11 | SATUSEHAT/BPJS down lalu pulih; worker restart | FR-INT-01/02/04; SOP-19 | Core tetap mencatat; dependency/unknown ditangani; event dapat terkirim ulang tanpa efek ganda |
| UAT-12B | Uji stok minimum, transfer, pengembalian, opname, recall dan berita acara pemusnahan | FR-SUP-02, FR-FIN-03, SOP-12 | Transit terhitung sekali dan tidak dapat dipakai. Perubahan saldo membatalkan kelayakan persetujuan. Transfer dan selisih nol tidak menambah jurnal. [Latihan gudang](docs/PANDUAN-GUDANG-ANTARUNIT.md) menghasilkan empat jurnal termasuk penerimaan, saldo Rp60 dan selisih buku besar nol. |
| UAT-12A | Daftar alat berseri, uji benturan poli dan radiologi, laporkan kerusakan setelah publikasi, jadwalkan ulang pekerjaan dan periksa hasil | FR-SUP-06, SOP-12 | Alat tidak tersedia saat rusak, pengaju dan pelaksana tidak bisa memeriksa sendiri, hasil gagal tetap diblokir, jurnal penyusutan tidak berubah. Lihat [panduan IPSRS](docs/PANDUAN-ASET-IPSRS.md). |
| UAT-12 | PO parsial, invoice vendor, stock opname dan posting Finance | FR-SUP-01/02, FR-FIN-02/03; SOP-12/15 | Saldo/komitmen/penerimaan cocok; adjustment disetujui dan jurnal sekali |
| UAT-13 | Portal menggunakan patient ID/URL file orang lain | SEC-01, FR-PAT-01/03; SOP-18/20 | Data ditolak termasuk download; revoke wali menghentikan akses |
| UAT-14 | Break-glass dan pencabutan akses staf keluar | FR-CORE-05/06, FR-HR-01; SOP-20 | Grant terbatas, audit/review tersedia, sesi lama kehilangan akses |
| UAT-15 | Backup restore plus input downtime dan external reconciliation | NFR-04/13, FR-INT-07; SOP-21/22 | RPO/RTO aktual terukur, file cocok, delta uang/obat/order tidak hilang atau ganda |
| UAT-16 | OK/ICU, ibu-bayi, HD, rehabilitasi dan bank darah; scan salah pasien/spesimen/unit darah | FR-CARE, FR-DX-01/04; SOP-04/05/09/10 | Resource/identitas/sesi terlacak; data memenuhi template RS. Mismatch memblokir pengaitan/pelaksanaan berikutnya sampai koreksi berotorisasi, tanpa menghilangkan bukti awal |
| UAT-17 | Diet berubah/transfer bed, CSSD gagal, linen selisih, aset rusak | FR-SUP-03/04/05/06/07; SOP-10/11/12 | Distribusi mengikuti perubahan; paket/alat tidak layak diblokir; selisih ditindaklanjuti |
| UAT-18A | Dua staf, izin, koreksi lembur 30 menjadi 45 menit, slip, pencocokan bank dan pembukuan | FR-HR-03/04/05, FR-FIN-02/06, SOP-15/16 | Bruto Rp1.835.000, potongan Rp20.000, neto Rp1.815.000. Tolak persetujuan diri, bukti berbeda nilai dan penggunaan ulang mutasi. Dua jurnal setelah percobaan ulang, tanpa rincian staf di Keuangan. |
| UAT-18 | Payroll, privilege kedaluwarsa dan periode akuntansi ditutup | FR-HR-02/05, FR-FIN-06; SOP-15/16 | Aksi sesuai privilege, payroll/jurnal tidak ganda, data gaji terbatas |
| UAT-19 | Insiden/PPI, audit dan publikasi revisi indikator | FR-QUAL, FR-BI; SOP-17 | Identitas terlindungi, tindakan/versi sumber terlacak, denominator nol ditangani |
| UAT-20 | Rujukan/telemedicine/home care dan notifikasi | FR-CARE-07, FR-PAT-05/06, FR-INT-08; SOP-10/18/19 | Encounter dan consent benar, notifikasi minimum, status pengiriman nyata |

Setiap FR harus memiliki setidaknya satu test case rinci saat modulnya dikerjakan; tabel di atas adalah matriks prioritas lintas modul, bukan pengganti semua test case. Test case mencatat data, langkah, expected/actual, versi build dan bukti. Gunakan pasien sintetis dengan variasi pasien anak/wali, identitas sementara, nama sama, multi-encounter, pembayaran parsial, pembatalan dan kegagalan jaringan.

### 17.3 Gate go-live per unit/domain

- Seluruh P0 pada paket rilis lolos UAT; tidak ada defect terbuka yang dapat menyebabkan salah pasien, kehilangan/kebocoran catatan, uang/stok ganda, atau menghalangi layanan inti.
- Hak akses, master/formulir, tarif/kontrak, privilege, sumber alert dan penanggung jawab telah divalidasi unit terkait.
- Migrasi direkonsiliasi dan disetujui; dry run cutover/rollback delta tersedia. Backup dan restore drill membuktikan target yang disahkan.
- Adapter production yang dibutuhkan memiliki kredensial sah, kontrak endpoint, bukti uji dan PIC; yang belum siap diberi prosedur administratif yang jelas, bukan status sukses simulasi.
- Operator dilatih berdasarkan SOP; helpdesk/on-call, downtime kit, monitoring dan eskalasi aktif.
- Sponsor RS, pemilik domain, IT/security, QA dan product owner menandatangani checklist rilis untuk cakupan yang benar-benar diluncurkan.

## 18. Roadmap implementasi

| Fase | Hasil dan modul | Gate keluar |
| --- | --- | --- |
| 0 — Discovery dan fondasi | Validasi alur RS, brand/product naming, master data, permission model, kontrak integrasi, desain layar, ADR, repo/CI dan schema awal | Pemilik proses menyetujui baseline, scope pilot serta target kapasitas |
| 1 — Pilot rawat jalan | Core/MPI, jadwal/registrasi/antrean, EMR dasar, lab/radiologi dasar atau adapter, resep/dispense, stok dan billing/kasir; outbox/audit/backup sejak awal | UAT alur pilot + transaksi/izin/downtime; integrasi yang dibutuhkan pilot siap |
| 2 — IGD dan rawat inap | ADT/bed/cleaning, keperawatan/eMAR, discharge, bank darah, gizi/CSSD/linen; klaim/casemix dan integrasi episode terkait | Handover, bed race, eMAR, klaim dan penunjang lolos UAT unit |
| 3 — Layanan dan back office lengkap | OK/ICU, maternitas, HD, rehab/gigi/onkologi/jiwa sesuai RS; procurement/aset, Finance, People, Quality | Rekonsiliasi ledger/GL/payroll dan workflow spesialis disahkan |
| 4 — Akses pasien dan optimasi | Portal/CRM, telemedicine/home care, BI/read model, laporan regulator, otomasi dan kapasitas | Uji akses pasien/wali, rilis hasil, beban dan indikator tervalidasi |
| 5 — Perluasan jaringan | Multi-fasilitas/grup sesuai keputusan tenant/MPI dan kebutuhan scale | ADR berbagi data, credential per fasilitas, isolasi dan operasi armada |

Jika pilot melayani JKN, kemampuan eligibility/SEP, berkas klaim dan adapter yang diperlukan masuk Fase 1; tidak ditunda hanya karena modul klaim lengkap ada di Fase 2. Layanan spesialis yang sudah aktif pada unit pilot juga mengikuti gate domainnya. Portal tidak boleh menjadi jalur akses RME sebelum kontrol publikasi dan verifikasi identitas siap.

Tidak ada estimasi waktu/biaya final sebelum kapasitas tim, jumlah unit, kondisi data lama, vendor alat dan kontrak API diketahui. Breakdown backlog mengikuti **FR → flow/UI → use case/API → migration/event → test/UAT → SOP/runbook**. Integrasi production, keamanan, audit dan pemulihan adalah bagian setiap increment yang memerlukannya.

## 19. Risiko, keputusan terbuka, dan persetujuan

### 19.1 Risiko utama

| Risiko | Dampak | Mitigasi / owner |
| --- | --- | --- |
| Duplikasi/salah identitas pasien | Catatan dan hasil tertaut pasien salah | Matching bertahap, dua pengenal, reviewer merge; rekam medis |
| Banyak modul tanpa batas data | Stok/uang/riwayat tidak konsisten | Domain ownership, transaksi, architecture test; tech lead |
| Credential/kontrak mitra belum tersedia | Integrasi terlambat atau tidak sah | Onboarding sejak awal, stub/sandbox, gate production; PIC RS + Connect |
| Perubahan grouper/tarif/rujukan | Klaim salah atau perlu pengerjaan ulang | Adapter dan aturan terversi/tanggal efektif; casemix |
| Kualitas data/formulir/konversi satuan | Migrasi gagal atau catatan tak akurat | Staging, validasi, dry run, sign-off master; pemilik data |
| Race/retry uang, obat, bed | Efek ganda atau kapasitas/saldo salah | Lock, unique key, idempotency, reconciliation; backend/QA |
| Outage LAN/internet/mitra/PACS | Layanan tertunda | Batas timeout, downtime kit, outbox dan restore drill; IT/unit |
| Kebocoran lewat cache/log/export | Kerahasiaan hilang | No-store, minimal DTO, redaction, akses objek dan ekspor; security |
| Alert klinis tidak terkelola | Alarm berlebihan atau rasa aman palsu | Sumber berlisensi/tervalidasi, versi/reviewer dan evaluasi; komite klinis/farmasi |
| Perubahan kebiasaan kerja | Data tidak lengkap dan adopsi rendah | Pilot, training per role, champion unit dan review worklist; product owner RS |
| Dokumen terlalu luas untuk satu rilis | Kualitas dan jadwal tidak terkendali | Gate per domain/fase, cakupan pilot eksplisit; sponsor/product owner |

### 19.2 Keputusan yang perlu dilengkapi saat discovery

| ID | Keputusan | Default dokumen | Pemilik keputusan |
| --- | --- | --- | --- |
| OPEN-01 | Kelas/kapasitas RS, unit dan layanan aktif | Belum ditetapkan; cakupan penuh sebagai katalog | Sponsor/manajemen RS |
| OPEN-02 | On-premises/cloud/hybrid dan kebutuhan offline LAN | Satu RS per deployment, transaksi online ke server internal/aplikasi | IT + manajemen |
| OPEN-03 | Beban nyata, HA, SLA, RPO/RTO serta anggaran | Target sementara pada NFR, perlu benchmark/drill | IT + sponsor |
| OPEN-04 | Vendor LIS/PACS/alat, ERP/HRIS dan bank/payment | Adapter; ownership native atau eksternal dipilih per domain | Unit + procurement + IT |
| OPEN-05 | Versi BPJS, E-Klaim/grouper, SATUSEHAT dan jadwal pelaporan | Kontrak aktif per RS, sandbox/production terpisah | JKN/casemix/rekam medis |
| OPEN-06 | TTE tersertifikasi, sertifikat dan consent | Finalisasi internal dan signature evidence; provider tersertifikasi bila dipilih | Klinis/legal/IT |
| OPEN-07 | Retensi, arsip, legal hold, ekspor, akses wali dan rilis hasil | Kebijakan terversi, belum diisi angka/kriteria lokal | Tata kelola data RS |
| OPEN-08 | Katalog klinis/obat, sumber interaction checking dan critical alerts | Aturan RS yang divalidasi dan sumber pengetahuan jelas | Komite klinis/farmasi/penunjang |
| OPEN-09 | Kebijakan biaya, paket, jasa pelayanan, akuntansi dan payroll | Rumus/mapping terversi, perlu persetujuan finance/HR | Finance + HR |
| OPEN-10 | Warna/logo, detail desain visual, breakpoint dan perangkat | Chakra UI; alur kerja berdasarkan peran | Product owner/designer |

Keputusan terbuka tidak menghalangi pemecahan backlog dan desain logis. Implementasi yang bergantung pada pilihan tersebut menggunakan baseline tertulis hingga pemilik proses menyelesaikannya; perubahan dicatat sebagai revisi BRS/ADR dengan dampak terhadap requirement.

### 19.3 Persetujuan dan kontrol perubahan

| Peran | Area yang disahkan | Status awal |
| --- | --- | --- |
| Sponsor/direksi | Tujuan, cakupan, prioritas dan sumber daya | Menunggu review |
| Pemilik layanan klinis/keperawatan | Alur klinis, privilege, formulir dan SOP terkait | Menunggu review |
| Rekam medis/JKN/casemix | Identitas, coding, kelengkapan dan integrasi/klaim | Menunggu review |
| Farmasi/penunjang/operasional | Resep, stok, hasil, alat dan rantai penyerahan | Menunggu review |
| Finance/HR/Quality | Ledger, closing, payroll, indikator dan kontrol tugas | Menunggu review |
| IT/security | Arsitektur, akses, deployment, pemulihan dan operasional | Menunggu review |
| Product owner/QA | Traceability dan penerimaan increment | Menunggu review |

Perubahan mencatat versi dokumen, ID requirement yang berubah, alasan, tanggal efektif, approver dan konsekuensi pada data/API/SOP/UAT. Status draft ini tidak menyatakan persetujuan dari pihak RS yang belum terlibat.

## 20. Glosarium dan sumber

### 20.1 Glosarium

| Istilah | Arti dalam dokumen |
| --- | --- |
| BRS | Business Requirements Specification; di sini dilengkapi SOP dan arsitektur solusi |
| MPI / MRN | Master Patient Index / nomor rekam medis lokal |
| ADT / encounter | Admission–Transfer–Discharge / konteks satu episode kunjungan layanan |
| EMR / RME | Electronic Medical Record / Rekam Medis Elektronik |
| eMAR | Electronic Medication Administration Record; bukti pemberian obat, berbeda dari dispensing |
| CPOE | Input order pemeriksaan/tindakan/obat oleh pemberi order berwenang |
| LIS / RIS / PACS | Sistem laboratorium / radiologi / penyimpanan dan akses citra |
| DICOM / accession | Standar data imaging / pengenal permintaan-studi pemeriksaan |
| CSSD / PPI / HAI | Central Sterile Supply Department / Pencegahan dan Pengendalian Infeksi / infeksi terkait pelayanan |
| BOR / ALOS / TOI / BTO | Indikator okupansi, lama rawat, interval kosong dan perputaran bed; definisi resmi operasional ditetapkan pemilik laporan |
| DPJP / IPSRS | Dokter Penanggung Jawab Pelayanan / unit pemeliharaan sarana RS |
| AP / AR / GL | Utang usaha / piutang / buku besar |
| FEFO / TTE | First Expired First Out / tanda tangan elektronik |
| FHIR / KFA | Standar interoperabilitas resource kesehatan / Kamus Farmasi dan Alat Kesehatan |
| INA-CBG / iDRG | Skema grouping pembayaran; versi/penerapannya dikonfigurasi menurut ketentuan aktif RS |
| KRIS / RBKP | Kelas Rawat Inap Standar / Rujukan Berbasis Kemampuan Pelayanan |
| Outbox / inbox | Catatan event yang akan dikirim / catatan event diterima untuk kontrol deduplikasi |
| RPO / RTO / PITR | Target kehilangan data / waktu pemulihan / pemulihan ke titik waktu |
| ADR / UAT | Catatan keputusan arsitektur / pengujian penerimaan pengguna |

### 20.2 Referensi resmi yang diperiksa

Referensi diperiksa pada 24 November 2026. Rujukan menjelaskan kontrak/platform/prinsip; pilihan struktur modul, SOP dan target NFR adalah rancangan Aluraya. Versi API/library dikunci kembali saat bootstrap atau integrasi. Katalog BPJS memerlukan konfirmasi akses/kontrak langsung sebagaimana dicatat pada bagian 12.

1. [Permenkes 24/2022 tentang Rekam Medis — JDIH Kemenkes](https://jdih.kemkes.go.id/documents/peraturan-menteri-kesehatan-nomor-24-tahun-2022).
2. [SATUSEHAT — registrasi fasyankes](https://satusehat.kemkes.go.id/platform/docs/id/registration-guide/regis-institution/), [kode akses production](https://satusehat.kemkes.go.id/platform/docs/id/api-code/access-production/), [autentikasi](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/authentication/) dan [resource prasyarat](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/onboardings/).
3. [BPJS — VClaim Katalog](https://dvlp.bpjs-kesehatan.go.id/VClaim-Katalog), sebagai portal yang perlu divalidasi bersama PIC RS/BPJS.
4. [Kemenkes — uji coba reformasi JKN/iDRG, 2 Oktober 2026](https://www.kemkes.go.id/eng/makassar-jadi-lokasi-uji-coba-reformasi-jkn-rujukan-pasien-berbasis-kompetensi).
5. [Next.js — Data security](https://nextjs.org/docs/app/guides/data-security) dan [Authentication](https://nextjs.org/docs/app/guides/authentication).
6. [Chakra UI — Next.js App Router](https://chakra-ui.com/docs/get-started/frameworks/next-app).
7. [GORM — Transactions](https://gorm.io/docs/transactions.html) dan [Migration](https://gorm.io/docs/migration.html).
8. [PostgreSQL — Schemas](https://www.postgresql.org/docs/current/ddl-schemas.html), [Row security](https://www.postgresql.org/docs/current/ddl-rowsecurity.html), [Explicit locking](https://www.postgresql.org/docs/current/explicit-locking.html), [Numeric types](https://www.postgresql.org/docs/current/datatype-numeric.html), dan [Continuous archiving/PITR](https://www.postgresql.org/docs/current/continuous-archiving.html).
9. [AWS Prescriptive Guidance — Transactional outbox pattern](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html); rujukan pola, tidak mewajibkan hosting AWS.
10. [W3C — WCAG 2.2](https://www.w3.org/TR/WCAG22/).
