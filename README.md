# Aluraya Health

Fondasi SIMRS modular dengan Next.js + Chakra UI, Go + GORM, dan PostgreSQL. Implementasi development mencakup platform/master T01–T03, MPI T04, Revenue/Finance T05, rawat jalan T06, RME T07, stok T08, penunjang manual T09, dispensing T10, billing/klaim T11, kendali dan verifikasi rehearsal pilot T12, episode IGD/inap dan ADT/bed T13 serta asuhan keperawatan, handover, eMAR dan clinical pathway T14. Pilot operasional RS tetap memerlukan penerimaan scope, UAT, data, petugas serta integrasi yang dibutuhkan. Buku besar lengkap mengikuti T19. Pencocokan IHS, registrasi, pemeriksaan dokter, diagnosis final dan penutupan Encounter tersedia untuk uji sandbox SATUSEHAT. Verifikasi dengan fasilitas, vendor pembayaran dan BPJS/grouper masih terbuka.

Untuk pengujian Finance hingga migrasi 99, lihat [audit integrasi akuntansi](docs/AUDIT-INTEGRASI-AKUNTANSI-ALURAYA.md), [panduan valuasi persediaan serta HPP farmasi](docs/PANDUAN-VALUASI-PERSEDIAAN.md) dan [panduan utang pemasok](docs/PANDUAN-UTANG-PEMASOK.md).

## Jalankan dengan Docker

Prasyarat: Docker/Compose aktif, Node.js 24 untuk membuat konfigurasi lokal. Development memakai port web **3100**, API **8080**, database **5440** dan ClamAV **3310**, semuanya dipublikasikan pada loopback.

```sh
make env
make up
make status
```

`make env` membuat `.env` dari contoh jika belum ada dan menghasilkan kunci enkripsi identitas acak. Nilai database contoh hanya untuk development. File `.env`, file privat, backup dan data kerja tidak masuk Git. Jangan menjalankan `docker compose config` lalu membagikan hasilnya karena environment teresolusi dapat mengandung secret.

Buka [Aluraya development](http://localhost:3100). ClamAV memerlukan waktu untuk menyiapkan signature pada boot pertama; API tetap berjalan, tetapi berkas tidak dirilis bila scan tidak tersedia.

### Masuk dengan akun demo lokal

Mode ini opsional dan secara bawaan tidak aktif. Untuk menguji login tanpa kode pada akun berakhiran `@aluraya.local`, gunakan `LOCAL_DEMO_PASSWORD_ONLY=true` di `.env` lokal, dengan `APP_ENV=development` dan seluruh `TRUSTED_ORIGINS` mengarah ke loopback. Pertahankan `REQUIRE_ADMIN_MFA=true`. Jalankan `make up` setelah perubahan, lalu buka [login lokal](http://localhost:3100/login). Gunakan hanya dengan data dan akun sintetis.

Mode demo tetap memeriksa kata sandi, status akun dan hak akses. Kunci autentikator dan kode pemulihan tetap tersimpan. Sesi ini tidak membuktikan MFA untuk pengajuan valuasi, dokumen pemasok, transfer penjamin atau pembukuan. Jika perlu melakukan tindakan tersebut, gunakan **Keamanan akun** untuk keluar dan masuk kembali dengan verifikasi, atau buka [login dengan verifikasi](http://localhost:3100/login?verify=1) saat sudah keluar. Untuk mematikan mode demo, ubah flag menjadi `false` dan buat ulang API. Sesi demo tidak berlaku selama mode tersebut dimatikan.

### Demo harian dan perjalanan pasien

Pada fasilitas demo rawat jalan lokal yang sudah memiliki data dasar, jalankan `make demo-outpatient` untuk menyiapkan akun dan prasyarat keuangan sintetis. Di [Loket hari ini](http://localhost:3100/frontdesk), masuk sebagai admin demo dan pilih **Siapkan Demo Hari Ini**. Ikuti [panduan per akun sampai pembukuan](docs/PANDUAN-DEMO-RAWAT-JALAN.md). Ringkasan kunjungan menampilkan **Perjalanan pasien** sesuai hak petugas.

Untuk menguji alur satu konsultasi tunai dengan akun dan database sementara, gunakan `make test-journey`. Uji mencakup persiapan berulang, pendaftaran, antrean, asesmen, RME, tagihan, pembayaran, kas, pemisahan tugas dan pembukuan dua jurnal.

**Sprint 2 · [Demo empat layanan](docs/PANDUAN-DEMO-EMPAT-LAYANAN.md).** Pada fasilitas demo yang sama, `make demo-outpatient-full` mencakup persiapan dasar dan menambahkan tarif serta stok simulasi terpisah. Buka **Siapkan Demo Hari Ini → Latihan empat layanan · Rp350.000**. Ikuti tugas tiap peran di [Ringkasan](http://localhost:3100/workspace) atau dari lonceng notifikasi. Target latihan adalah satu kunjungan, empat sumber biaya, satu invoice lunas, satu mutasi kas masuk dan lima jurnal dibukukan.

Jalankan `make test-journey-full` untuk menguji alur tersebut secara terpisah dengan PostgreSQL lokal. Untuk menyertakan uji tampilan, gunakan Node.js 24, Chromium dan variabel `PLAYWRIGHT_MODULE_URL` berisi URL berkas modul Playwright lokal (`file:///…/playwright/index.mjs`). Jalankan `npm run web:build` lalu `node --env-file=.env tests/outpatient-journey.mjs --complete --ui`.

### Sprint 3 · Pembukuan dan integrasi

Setelah migrasi 100–101, jalankan `make demo-finance` pada fasilitas demo lokal untuk menyiapkan empat akun aset dan periode latihan bulan sebelumnya. Buka [Akuntansi](http://localhost:3100/revenue/accounting?tab=book-closing). Panduan tersedia untuk [tutup buku dan pembukaan kembali](docs/PANDUAN-PERIODE-AKUNTANSI.md), [aset tetap dan penyusutan](docs/PANDUAN-ASET-TETAP.md), serta [arus kas dan umur utang pemasok](docs/PANDUAN-ARUS-KAS-DAN-UTANG.md). Perintah persiapan tidak menutup periode atau membukukan transaksi.

- `make test-finance-cycle` menjalankan skenario empat layanan, dua jurnal aset nonkas, pemeriksaan saldo, penutupan dan pembukaan kembali di basis data sementara. Untuk uji tampilan, gunakan prasyarat di atas dan `node --env-file=.env tests/outpatient-journey.mjs --finance --ui`.
- `make test-integrations-offline` memeriksa jalur BPJS manual, SATUSEHAT dan pembayaran tanpa menghubungi mitra. Lihat [batas pengujian dan opsi konfigurasi](docs/PANDUAN-UJI-INTEGRASI-EKSTERNAL.md).

### Audit hak akses staf

Lihat [audit RBAC Aluraya](docs/AUDIT-RBAC-ALURAYA.md) untuk hasil pemeriksaan 22 akun demo, batas pengujian dan rekomendasi per peran. Dengan prasyarat uji tampilan di atas, jalankan `npm run web:build` lalu `make test-rbac`. Uji memakai fasilitas dan basis data sementara.

### Sprint 8 · SDM, payroll dan pembayaran gaji

Mulai dari [Roster & presensi](http://localhost:3100/people/attendance), lanjut ke [Payroll & slip](http://localhost:3100/people/payroll), lalu cocokkan total di [Akuntansi → Penggajian](http://localhost:3100/revenue/accounting?tab=payroll). Migrasi 115–117 menyediakan empat peran SDM dan payroll dengan verifikasi dua langkah. [Panduan dua staf](docs/PANDUAN-SDM-PAYROLL.md) mencakup koreksi lembur, jasa medis dari rekap manual dan pembukuan satu mutasi bank. Aplikasi hanya mencatat bukti pembayaran. Gunakan `make test-payroll` untuk menguji alur di database sementara.

### Sprint 7 · Gudang, distribusi dan koreksi persediaan

Mulai di [Stok minimum](http://localhost:3100/supply?tab=reorder) atau [Transfer antarunit](http://localhost:3100/supply?tab=transfers) setelah migrasi 112–114. [Panduan uji gudang](docs/PANDUAN-GUDANG-ANTARUNIT.md) mengikuti barang dari gudang ke unit, penghitungan fisik, recall dan pemusnahan sampai valuasi dan jurnal. Latihan kedua menguji usulan pengisian, anggaran dan tujuan penerimaan PO. Jalankan `node tests/t08-smoke.mjs` dan `make test-procurement` pada lingkungan pengembangan.

### Sprint 6 · Aset dan pemeliharaan alat medis

Buka [Aset & IPSRS](http://localhost:3100/supply?tab=equipment) setelah migrasi 109–111. Gunakan [panduan uji IPSRS](docs/PANDUAN-ASET-IPSRS.md) untuk menghubungkan kartu aset dengan register, lokasi, pemeliharaan, kalibrasi, tiket kerusakan, pemeriksaan independen dan jadwal poli atau radiologi. Tinjau jadwal manual sebelum mendaftarkan alat radiologi pertama. `make test-procurement` juga menguji alur alat pada database terpisah.

### Sprint 5 · Perencanaan pembelian dan retur

Mulai di [Anggaran & permintaan](http://localhost:3100/supply?tab=planning) setelah migrasi 106–108. Bandingkan penawaran dan buat PO berdasarkan pilihan pemeriksa. [Panduan uji Sprint 5](docs/PANDUAN-ANGGARAN-DAN-RETUR.md) mengikuti satu permintaan sampai retur stok, nota kredit, pembayaran bersih dan jurnal koreksi. Gunakan `make test-procurement` untuk mengulangnya pada database terpisah.

### Sprint 4 · Pengadaan sampai buku besar

Setelah migrasi 102–105, buka [Pengadaan](http://localhost:3100/supply?tab=procurement) untuk mencatat pemasok, PO dan penerimaan parsial. Di [Jejak pengadaan](http://localhost:3100/revenue/accounting?tab=procurement), Finance dapat membuka valuasi atau kartu aset, mencocokkan faktur dan pembayaran, memeriksa bukti bank serta menelusuri entri buku besar.

Ikuti [panduan peran dan uji manual](docs/PANDUAN-PENGADAAN.md). Jalankan `make test-procurement` untuk menguji siklus lengkap dengan data sintetis di database sementara. Perintah tidak mengubah saldo aplikasi harian.

### Buat administrator pertama

Tidak ada akun/kata sandi bawaan. Tentukan identitas administrator dan scope sintetis development, lalu jalankan bootstrap satu kali:

```sh
export BOOTSTRAP_EMAIL=admin@aluraya.local
export BOOTSTRAP_NAME="Administrator Development"
export BOOTSTRAP_FACILITY_ID=11111111-1111-4111-8111-111111111111
export BOOTSTRAP_UNIT_ID=22222222-2222-4222-8222-222222222222
make bootstrap-admin
```

Helper meminta kata sandi melalui input tersembunyi. Gunakan minimal 12 karakter dan maksimal 72 byte. Bootstrap menolak jika administrator sudah tersedia; administrator berikutnya dibuat oleh admin terautentikasi. ID di atas hanya contoh scope sintetis, bukan identitas fasilitas/tenaga kesehatan SATUSEHAT.

Pada login pertama, aktifkan TOTP di **Keamanan akun**, verifikasi kode dan simpan recovery codes sekali tampil. Aksi administrasi ditolak sampai MFA selesai. Jika memakai environment automation, password dapat diberikan lewat `BOOTSTRAP_PASSWORD` sementara atau mekanisme file/stdin pada CLI backend; jangan simpan kata sandi di source atau argumen command line.

### Pemeriksaan IHS di sandbox SATUSEHAT

Buka **Loket hari ini → Daftarkan pasien**, lalu pilih pasien untuk melihat panel **IHS pasien · SATUSEHAT**. Konfigurasi bawaan `SATUSEHAT_MODE=disabled` memungkinkan alur lokal tetap berjalan. Untuk uji dengan mitra, pada environment `development` atau `test`, isi variabel berikut di konfigurasi privat API dan buat ulang layanan API dengan `docker compose --env-file .env -f deploy/compose.yaml up -d api`. Build perubahan ini terlebih dahulu melalui `make up`.

| Variabel | Nilai untuk uji |
| --- | --- |
| `SATUSEHAT_MODE` | `sandbox` |
| `SATUSEHAT_SANDBOX_FACILITY_ID` | UUID fasilitas internal Aluraya yang akan diuji |
| `SATUSEHAT_SANDBOX_CLIENT_ID` | Client ID sandbox Kemenkes |
| `SATUSEHAT_SANDBOX_CLIENT_SECRET` | Client secret sandbox Kemenkes |

Gunakan satu pasien dari daftar dummy Kemenkes. Nomor IHS yang cocok disimpan dengan penanda sandbox. Akses ke lingkungan produksi memerlukan pekerjaan lanjutan I01. [Pasien uji](https://satusehat.kemkes.go.id/platform/docs/id/fhir/resources/patient/) · [Akses sandbox](https://satusehat.kemkes.go.id/platform/docs/id/api-code/access-sandbox/) · [SOP petugas](docs/SOP-ALUR-PELAYANAN-ALURAYA.md)

### Kedatangan dan mulai pemeriksaan rawat jalan di sandbox

Konfigurasi pencocokan IHS di atas tetap dapat digunakan sendiri. Untuk menguji registrasi, isi juga kelima variabel berikut pada API, lalu buat ulang layanan API. Kelima nilai membatasi pengiriman ke satu pasangan poli dan dokter pada fasilitas uji.

| Variabel | Referensi yang dipakai |
| --- | --- |
| `SATUSEHAT_SANDBOX_ORGANIZATION_ID` | ID Organization induk pada sandbox Kemenkes |
| `SATUSEHAT_SANDBOX_UNIT_ID` | UUID unit/poli di Aluraya |
| `SATUSEHAT_SANDBOX_LOCATION_ID` | ID Location sandbox milik organisasi untuk poli itu |
| `SATUSEHAT_SANDBOX_STAFF_ID` | UUID data staf dokter di Aluraya |
| `SATUSEHAT_SANDBOX_PRACTITIONER_ID` | ID Practitioner dokter uji di sandbox |

Cocokkan IHS pasien dummy lalu lakukan check-in pada poli dan dokter yang dipetakan. Dari tiket buka **Ringkasan kunjungan → Registrasi rawat jalan · SATUSEHAT**. Petugas integrasi dapat meninjau dan mengirim peristiwa kedatangan. Status diterima memerlukan bukti Encounter mitra. Bila respons putus, periksa registrasi dari panel yang sama. Setelah petugas poli mencatat **Mulai layani** pada antrean dokter, gunakan **Pemeriksaan dokter · SATUSEHAT** di ringkasan untuk meninjau waktu mulai pertama dan memperbarui Encounter yang sudah diterima. Bila respons pembaruan terputus, periksa kembali status Encounter di panel itu. Pendaftaran dan antrean lokal bisa terus digunakan dengan konektor nonaktif. [SOP petugas](docs/SOP-ALUR-PELAYANAN-ALURAYA.md) · [Playbook rawat jalan Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/interoperability/rme-rawat-jalan/)

### Diagnosis akhir di sandbox

Pada **Katalog → Diagnosis**, gunakan kode dan nama ICD-10, sumber `ICD-10` atau `http://hl7.org/fhir/sid/icd-10`, serta versi yang dipakai RS. Di kolom **Mapping eksternal (JSON)**, isi objek berikut dengan nilai yang telah diverifikasi penanggung jawab terminologi. Ajukan revisi untuk persetujuan.

```json
{"snomed":{"system":"http://snomed.info/sct","code":"<kode konsep>","display":"<uraian resmi>"}}
```

DPJP memfinalisasi dokumen dan memilihnya saat menyelesaikan kunjungan. Pada **RME → Timeline → Tinjau akhir kunjungan → Diagnosis akhir · SATUSEHAT**, DPJP meninjau pasien serta pasangan kode per diagnosis, lalu mengonfirmasi pengiriman. Konektor menggunakan konfigurasi sandbox registrasi yang sama. [SOP petugas](docs/SOP-ALUR-PELAYANAN-ALURAYA.md) · [Katalog API Condition](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/integrations/apis/condition/)

### Penutupan Encounter di sandbox

DPJP mencatat waktu pasien meninggalkan fasilitas pada panel **Penutupan kunjungan · SATUSEHAT** di tinjauan akhir RME. Setelah awal pelayanan dan seluruh diagnosis terkonfirmasi, DPJP dapat meninjau dan mengirim penutupan untuk Encounter yang sama. Pemeriksaan status tersedia saat respons terputus. Jika catatan waktu kepulangan perlu diperbaiki, gunakan koreksi beralasan pada panel yang sama. Jika penutupan sudah diterima, DPJP dapat meninjau dan mengirim koreksi waktu ke sandbox. Durasi UCUM menit yang sesuai dengan rentang kunjungan ikut disesuaikan bila hasilnya menit bulat. Status dan rekonsiliasi tersedia pada panel yang sama. [SOP petugas](docs/SOP-ALUR-PELAYANAN-ALURAYA.md)

## Kemampuan yang tersedia

- Sesi opaque berbasis database, logout/revocation, CSRF, exact trusted Origin dan rate limit login (10 percobaan per akun, 30 kegagalan per alamat browser per 15 menit; alamat asli dari reverse proxy lewat `TRUSTED_PROXY_HOPS`/`TRUSTED_PROXY_CIDRS`, lihat `deploy/PRODUCTION.md`).
- Administrator, clinician dan viewer dengan izin serta scope fasilitas/unit di backend; perubahan akun mencabut sesi yang terdampak.
- MFA TOTP untuk administrator, proteksi replay dan recovery code sekali pakai. SSO belum dikonfigurasi.
- Audit append-only dengan runtime role yang tidak dapat mengubah/menghapus histori.
- Break-glass patient-specific berbatas waktu, alasan wajib, review admin berbeda dan pencabutan. Saat ini hanya menguji scope sintetis; tidak membuktikan relasi MPI atau privilege klinis dan tidak membuka RME nyata.
- Upload privat → karantina → scan ClamAV → clean/infected/scan_failed; metadata/hash, batas ukuran dan download terotorisasi setiap request.
- Outbox/inbox durable, lease, retry, dead letter, correlation ID dan consumer idempotent. Hanya handler `platform.noop.v1` untuk uji internal yang aktif; tidak ada pengiriman BPJS/SATUSEHAT.
- Health/readiness, log terstruktur, versi migration/checksum, pemisahan role runtime/migrator dan shutdown terkontrol.
- Metrik Prometheus per pola route dan request spans dengan Traceparent tervalidasi. Endpoint `/api/v1/platform/metrics` memerlukan izin admin/MFA; tidak memuat label identitas pasien atau payload. Exporter/collector telemetry eksternal belum dikonfigurasi.
- Master fasilitas, unit/poli, ruang, bed, kelas layanan dan lokasi gudang: kode unik, relasi induk, versi optimistic dan penonaktifan tanpa penghapusan histori.
- Staf/profesi, tautan akun IAM, penugasan bertanggal, credential dan privilege klinis minimum. Persetujuan oleh reviewer berbeda; pemeriksaan akun saat ini mempertimbangkan unit, tindakan, masa berlaku dan pencabutan.
- Katalog diagnosis/tindakan/pemeriksaan/satuan dan formularium minimum milik Pharmacy: sumber/versi kode, mapping, sediaan, kekuatan dan konversi desimal tepat. Draft → review → aktif; perubahan entri terbit melalui revisi baru.
- SOP, template klinis dan konfigurasi: draft → diajukan → disetujui → aktif, snapshot konten ber-hash dan histori revisi. Template merupakan master; belum menjadi dokumentasi RME pasien.
- Intake insiden/keluhan, penugasan PIC dan penutupan oleh tim admin/mutu; clinician melihat laporannya sendiri. Analisis insiden dan PPI lengkap menyusul.
- MPI: patient UUID dan MRN per fasilitas, NIK/identifier alternatif opsional, identitas sementara/bayi, kontak, hubungan keluarga dan bukti. Pencarian berhalaman dan kandidat duplikat memakai POST body; skor merupakan petunjuk pemeriksaan, tanpa auto-merge.
- Koreksi identitas dengan provenance, review petugas berbeda dan snapshot immutable; merge eksplisit dengan versi sumber/tujuan, alias UUID/MRN lama dan pemulihan konservatif. Penggunaan referensi domain berikutnya dicatat dalam transaksi melalui `mpi/api`.
- Penjamin, kontrak, tarif dan paket berversi dengan review independen, tanggal efektif/cutover serta referensi kelas/katalog/formularium melalui pemilik domain. Simulasi IDR memakai desimal tepat, diskon/cap per quote dan split pasien–penjamin.
- Ledger charge/snapshot immutable dan satu sumber aktif per event/komponen; Diagnostics dan Pharmacy memakai kontrak internal dalam transaksi yang sama. Reversal lama ditolak untuk charge yang sudah terikat invoice/paket; koreksi mengikuti workflow billing.
- Mapping akun berversi dan intent Finance berimbang `native_pending`, atomik bersama charge atau transaksi billing/MPI/audit. Posting GL dan pengiriman ERP mengikuti pengembangan Finance berikutnya.
- Sesi dokter/kuota, publish/suspend/cancel, cuti dan daftar booking terdampak; kelayakan dokter diperiksa melalui penugasan/credential/privilege People untuk seluruh interval sesi.
- Booking, konfirmasi, reschedule atomik, cancel/no-show serta check-in idempotent menjadi satu encounter administratif. Antrean loket–poli–dokter menyimpan transisi/histori; display terautentikasi hanya memuat nomor/tahap/status.
- Worklist dan kunjungan pada workspace pasien, rujukan/penjamin serta verifikasi administratif pending/manual/failed/override dengan histori. BPJS/SEP eksternal belum terhubung; registrasi tidak menghasilkan charge klinis.
- Workspace RME dengan konteks pasien asli/kanonis, encounter, dokter dan versi; akses klinis memerlukan hubungan dokter penanggung jawab serta penugasan/credential/privilege aktif. Permission admin saja tidak membuka RME.
- Asesmen/SOAP, diagnosis berkode dan vital sign dengan satuan/waktu, draft server-side, optimistic version, final immutable dengan hash/attestation lokal, addendum dan ekspor final JSON/Markdown terotorisasi. TTE tersertifikasi belum terhubung.
- Review alergi/masalah berversi dan rekonsiliasi riwayat; consent klinis memakai snapshot template terbit, pihak/sumber/bukti lokal, keputusan serta histori pencabutan. Bukti keluarga/portal tetap terpisah.
- Typed order tindakan/konsultasi/lab/radiologi/e-resep dengan sumber aktif, arahan resep eksplisit, idempotensi, consent/privilege tindakan dan review alergi. Submission membuat task pending dan outbox metadata; belum pelaksanaan, dispensing, stok atau charge.
- Kontrak internal penerimaan hasil kritis, permintaan eskalasi dan acknowledgement dokter terpisah. Tidak ada endpoint publik untuk ingestion hasil atau simulasi fulfillment, dan tidak ada klaim delivery eksternal.
- Invoice dari layanan aktual dan paket approved, split pasien/penjamin, piutang, penerimaan parsial, receipt terlindungi, deposit/aplikasi, shift serta rekonsiliasi. Kredit/void/retur/refund memakai reviewer berbeda dan batas sumber uang; approval refund dipisahkan dari eksekusi uang keluar.
- Klaim manual dengan profil skema/grouper berversi, coding dari fakta final, deficiency, packet immutable, review, ekspor/handoff, respons dan koreksi. Status paid berasal dari receipt penjamin neto refund; accepted dan sisa AR tetap dibedakan.
- Protokol gateway bertanda tangan tersedia untuk adapter server. Default nonaktif; callback ganda dan unknown/reconciliation diuji dengan server lokal sintetis. Tidak ada vendor live yang dinyatakan terhubung.
- Episode IGD cepat/identitas sementara dan admission inap tanpa booking fiktif; triase manual serta outcome ditautkan ke RME final milik dokter berwenang. Dokter/unit saat ini mengikuti penempatan dan transfer, dengan sumber registrasi serta histori tetap tersimpan.
- Bed board, waiting list, reservasi ber-expiry, penempatan, transfer dengan penerima berbeda dan inspeksi ready independen. Pemeriksaan seluruh interval melindungi bed/pasien, termasuk histori; clinical outcome, keluar fisik, administrasi dan pembayaran terpisah.
- Charge kamar dari closed occupied segment memakai kebijakan yang direview dan harga as-of awal pemakaian. Reservasi tidak menjadi durasi tagih; keluar fisik tidak mensyaratkan lunas. Kapasitas lokal tersedia sebagai metadata, dengan publikasi eksternal belum terverifikasi.

UI menampilkan data dari API; daftar modul pelayanan adalah peta rencana, bukan fitur yang sudah siap. Tidak ada dataset pasien nyata atau statistik layanan rekaan.

### Mulai menggunakan master T03

1. Login dan selesaikan MFA admin. Buat administrator kedua melalui **Pengguna & akses** agar review dapat dilakukan oleh orang berbeda; admin kedua juga harus mengaktifkan MFA.
2. Pada **Master & formularium → Organisasi & lokasi**, buat fasilitas pada scope akun, lalu unit awal. Isian adopsi ID unit memakai `unit_id` akun bootstrap; unit tambahan memakai ID baru otomatis.
3. Lengkapi ruang, bed, kelas dan lokasi gudang sesuai induknya. Muat ulang halaman setelah membuat referensi baru agar pilihan formulir diperbarui.
4. Buat katalog dan formularium sebagai draft, ajukan lalu minta admin lain meninjau dan mengaktifkan. Entri yang belum efektif/kedaluwarsa tidak dapat diaktifkan. Data obat nyata memerlukan verifikasi apoteker RS.
5. Pada **Staf & privilege**, buat staf yang tertaut akun, penugasan dan credential. Setelah credential disetujui, buat privilege pada unit dan tindakan aktif yang sesuai; uji melalui **Periksa akun saya**.
6. Pada **SOP & template**, siapkan draft, ajukan, setujui dan terbitkan saat efektif. **Lihat snapshot** menampilkan konten terbit beserta SHA-256; **Buat revisi** mempertahankan konten sebelumnya.
7. Gunakan **Laporan mutu** untuk intake dan penetapan PIC. Daftar perubahan dapat ditelusuri pada **Jejak audit**.

Fixture development dan template impor tersedia di `deploy/fixtures/t03-synthetic.json` dan `docs/import-templates/README.md`. Jalankan `node deploy/seed-t03.mjs --validate-only` untuk memeriksa fixture tanpa menulis database. Mode seed memerlukan opt-in serta credential admin eksplisit sebagaimana panduan tersebut; script mempertahankan katalog/formularium/dokumen dalam draft dan tidak mengisi data klinis nyata. CSV merupakan kontrak persiapan impor, belum UI bulk upload.

### Gunakan MPI T04

1. Login sebagai admin yang sudah menyelesaikan MFA, lalu buka **Identitas pasien / MPI** (`/patients`). Pada increment ini hanya admin dengan izin MPI yang dapat mengakses identitas dalam fasilitasnya; clinician/viewer tidak mendapat pencarian bebas.
2. Cari menggunakan MRN, identifier atau kombinasi nama, tanggal lahir dan kontak. Periksa pembeda identitas sebelum memilih pasien. Hasil melalui alias menampilkan MRN lama dan pasien kanonis.
3. Pilih **Pendaftaran baru**, isi data yang diketahui dan periksa kandidat duplikat. NIK dan tanggal lahir dapat kosong. Identitas belum dikenal memakai status sementara; bayi memiliki UUID/MRN sendiri dan dapat ditautkan ke MPI ibu yang sama fasilitasnya. Konfirmasikan pasien baru setelah pemeriksaan. Retry memakai Idempotency-Key per draft agar tidak menerbitkan MRN kedua.
4. Buka detail pasien dan **Ajukan koreksi identitas**. Isi perubahan, alasan serta sumber/bukti. Pasien tetap memakai data sebelumnya sampai petugas lain menyetujui pada **Tinjauan identitas**. Versi lama dan keputusan tetap dapat ditelusuri.
5. Untuk duplikat yang sudah ditelaah, ajukan merge dengan sumber → tujuan, kedua identitas, alasan dan bukti. Reviewer lain membandingkan pengenal, snapshot saat pengajuan dan versi terbaru. Persetujuan diblokir jika data berubah; UUID/MRN sumber tetap dapat diresolusikan ke identitas kanonis.
6. Pemulihan salah merge memakai pengajuan/review terpisah. Sistem menolak jalur otomatis bila ada perubahan versi, merge lanjutan yang bergantung atau penggunaan referensi baru. Penolakan memerlukan penelaahan dan rekonsiliasi manual sesuai SOP, bukan pemindahan balik data berdasarkan tebakan.

Status verifikasi merekam pemeriksaan petugas dari sumber yang dicatat; belum merupakan validasi ke instansi eksternal. Bukti keluarga/wali tidak membuka portal atau memberi consent klinis. Template migrasi pasien: `docs/import-templates/README-MPI.md`. Belum ada bulk import pasien atau seed pasien ke database utama.

### Gunakan tarif dan Revenue T05

1. Siapkan kelas layanan serta katalog/formularium T03 yang telah ditinjau dan efektif. Pada **Tarif & Revenue** (`/revenue`), buat penjamin, kontrak, tarif/paket sebagai admin+MFA. Currency awal IDR; uang/quantity/persentase dikirim sebagai string, contoh `125000.50`, tanpa pemisah ribuan. Cap diskon/tanggungan memakai rupiah utuh dan berlaku per quote.
2. Ajukan draft dan minta admin lain menyetujui. Versi terbit tidak ditimpa; **Buat revisi baru** mengatur cutover bertanggal sambil menjaga harga historis. Paket menyimpan komponen included/excluded; belum ada rekonsiliasi instance paket pelayanan.
3. Buka **Simulasi biaya**. Pilih layanan/tarif/paket, kontrak/kelas, quantity dan waktu kejadian. Hasil memisahkan bruto, diskon, neto sebelum pembulatan, adjustment, pasien dan penjamin serta sumber versinya. Quote immutable berlaku15 menit untuk capture pertama; ini belum estimasi booking layanan mendatang.
4. Pada **Mapping & akuntansi**, siapkan tiga kode akun berbeda dan mintakan review independen setelah waktu efektif. Mapping ini konfigurasi intent pending; belum COA/periode atau buku besar penuh.
5. Pada environment development/test, **Ledger charge → Uji charge sintetis** memakai pasien sintetis, quote valid dan key sumber stabil. Panel menguji kontrak kejadian, deduplikasi, snapshot dan transaksi lintas modul. Data pasien utama tidak diisi otomatis; jangan memakai panel untuk menyatakan layanan nyata terlaksana.
6. Detail charge menampilkan identitas asli/kanonis saat pencatatan. **Tinjau pembalikan penuh** menampilkan dampak negatif; masukkan alasan dan konfirmasi. Ledger asli tetap ada, reversal memakai angka serta mapping original. Rebill memerlukan revisi sumber lebih tinggi setelah reversal penuh. Intent akuntansi tetap menunggu pencatatan native.

SOP, batas dan reproduksi: `docs/uat/t05.md`. Keputusan presisi/versi/charge/Finance: `docs/adr/0004-t05-revenue-foundation.md`. Template penyiapan: `docs/import-templates/README-REVENUE.md`; CSV belum dapat diunggah massal. Kebijakan engineering ini masih memerlukan telaah Revenue/Finance RS sebelum operasional.

### Gunakan Frontdesk T06

1. Siapkan unit/poli, tindakan referensi dan staf dokter T03. Penugasan, credential dan privilege yang telah disetujui harus meliputi seluruh sesi. Buka **Loket hari ini → Jadwal & cuti** (`/frontdesk/schedules`), buat sesi bertanggal dengan kuota lalu publikasikan. Kuota merupakan total sesi, belum appointment per menit.
2. Catat perubahan jadwal/cuti dengan alasan administratif. Periksa booking terdampak; perubahan dokter tidak memindahkan pasien otomatis. Cuti menangguhkan sesi yang tumpang tindih. Pencabutan cuti memerlukan penerbitan ulang dan tindak lanjut booking secara eksplisit.
3. Di **Loket hari ini** (`/frontdesk`), pilih **Daftarkan pasien**. Cari nomor RM, NIK, atau nama dan tanggal lahir. Identitas baru dapat dibuat lewat form MPI dalam alur yang sama setelah memeriksa kandidat duplikat. Pilih sesi hari ini, penjamin dan rujukan, periksa data, lalu simpan booking.
4. Untuk pasien yang sudah memiliki booking, pilih **Check-in booking** atau **Check-in** pada baris pasien. Cocokkan dua pengenal dengan MPI terbaru dan tekan **Konfirmasi check-in**. Layar tiket menampilkan nomor antrean loket yang diterbitkan server. Buka kembali melalui **Lihat nomor antrean**. Penjadwalan ulang, pembatalan dan pengelolaan booking hari lain tersedia di **Kelola booking**.
5. Buka **Kunjungan** untuk worklist/detail administratif atau lihat kunjungan pada workspace MPI pasien. Verifikasi penjamin gagal/pending tetap dapat ditindaklanjuti; bukti manual dan referensi SEP lokal tidak menyatakan keberhasilan API BPJS.
6. Dari tiket, pilih **Ringkasan kunjungan**. Pada **Perjalanan antrean**, panggil → mulai layanan → selesai untuk loket, poli dan dokter. Perawat dan DPJP yang memiliki penugasan aktif dapat membuka ruang kerja profesinya dari ringkasan. Dilewati dapat dipanggil kembali; skip/cancel memerlukan alasan. Tahap berikutnya dibuat satu kali. Setelah antrean selesai, catat penyelesaian administratif tanpa mengubah status klinis atau finansial.
7. **Display antrean** memuat nomor, tahap dan status tanpa nama/MRN/ID pasien. Endpoint tetap membutuhkan akun staf berizin; konfigurasi kiosk/role khusus menyusul sebelum operasional. Dashboard menggabungkan unit dengan nomor harian yang unik per tahap.

SOP dan reproduksi: `docs/uat/t06.md`. Keputusan arsitektur/batas: `docs/adr/0005-t06-frontdesk.md`. Kontrak sumber encounter untuk konsumen T07 ada di `frontdesk/api`; referensi tersebut tidak memberikan akses RME. Role petugas RS, prioritas administratif dan jendela check-in tetap memerlukan penerimaan operasional.

### Gunakan RME T07

1. Buat akun clinician dan tautkan ke staf dokter People. Pastikan penugasan, credential dan privilege tindakan sesi aktif/disetujui. Siapkan diagnosis/pemeriksaan/formularium serta template klinis Governance yang telah ditinjau dan terbit. Lakukan penyiapan melalui admin ber-MFA dan reviewer berbeda sebagaimana T03.
2. Buat booking/check-in T06 dengan dokter tersebut sebagai penanggung jawab. Login memakai akun dokter lalu buka **Rekam medis / RME** (`/emr`). Worklist hanya memuat kandidat kunjungan yang hubungannya dan kewenangannya masih sah. Admin tanpa binding dokter yang sesuai tidak dapat membuka catatan klinis.
3. Buka workspace dan cocokkan nama/MRN serta DOB bila diketahui pada bar konteks. Periksa identitas asal/kanonis, encounter dan versinya. Pada **Alergi & masalah**, rekonsiliasi riwayat dengan sumber/waktu; bedakan belum diketahui, tidak ditemukan setelah ditinjau dan temuan positif. Jangan menganggap kolom kosong sebagai review negatif.
4. Pada **Dokumen klinis**, susun asesmen/SOAP, diagnosis berkode dan pengukuran bersatuan. Simpan draft server, tinjau lalu finalisasi sebagai penulis. Dokumen final terkunci; perubahan selanjutnya melalui addendum beralasan. Hash dan attestation akun lokal dapat ditelusuri; ini belum TTE tersertifikasi. Ekspor final memeriksa hak akses setiap request dan belum merupakan release otomatis ke pasien/portal.
5. Pada **Consent**, catat keputusan pasien/wakil dengan tindakan, template terbit, sumber kewenangan, bukti lokal dan waktu. Histori mempertahankan keputusan awal dan pencabutan. Submission order tindakan ditolak bila consent yang sesuai tidak granted atau sudah dicabut; privilege untuk kode tindakan juga diperiksa.
6. Pada **Order & e-resep**, pilih jenis dan referensi aktif. Saat mengganti jenis, referensi lama dibersihkan sampai pilihan baru termuat. Isi instruksi/quantity; e-resep juga memerlukan dosis, satuan, rute, frekuensi, durasi, satuan dispensing serta versi review alergi. Tidak ada rekomendasi atau kalkulasi dosis otomatis. Ajukan hanya setelah mengonfirmasi konteks serta isi.
7. Periksa **Task & hasil kritis**. Task baru tetap pending sampai modul pelaksana terhubung. Pembatalan sebelum diterima domain tujuan memerlukan alasan; pelaksanaan yang sudah berjalan memakai permintaan koreksi. Hasil kritis diterima melalui kontrak internal sumber terverifikasi; penerimaan, eskalasi dan acknowledgement dicatat terpisah. Layar tidak membuat hasil klinis contoh otomatis.

SOP: `docs/uat/t07.md`; keputusan: `docs/adr/0006-t07-clinical-record.md`; checklist pilot: `docs/import-templates/README-EMR.md`. Baseline T07 berfokus pada dokter penanggung jawab rawat jalan. Penerimaan klinis RS, role profesi lain, co-sign, time-window dokumentasi, eMAR dan pathway mengikuti gate terkait.

Pada kunjungan rawat jalan, perawat berwenang dapat membuat dan memfinalkan **Asesmen awal**. Dokter melihat asesmen final beserta addendum di timeline RME, lalu menggunakan pintasan pemeriksaan dan order. **Tinjau akhir kunjungan** menyimpan penyelesaian klinis dan rencana untuk pekerjaan tertunda. Hasil yang datang kemudian tetap tersedia di RME.

Untuk tindakan poli yang telah dilakukan, DPJP membuka rincian order tindakan yang sudah dikirim dan memilih **Catat tindakan terlaksana**. Isi waktu dan bukti pelayanan, lalu simpan. Tarif dapat dipilih saat tindakan dicatat atau oleh petugas pada **Billing & kasir → Tindakan tertunda**. Billing dapat memilih charge pada kunjungan yang sama.

### Gunakan stok dan persediaan T08

1. Login sebagai admin ber-MFA lalu buka **Stok & persediaan** (`/supply`). Siapkan gudang aktif Master dan, untuk obat, formularium Pharmacy aktif yang telah ditinjau. Item obat menyalin identitas/satuan/konversi sumber, bukan membuat master obat klinis baru. Item consumable mempunyai satuan dasar eksplisit; satuan/source tidak dapat diganti setelah item dibuat.
2. Buat lokasi rak/bin yang merujuk gudang aktif, lalu batch dengan identitas, expiry dan status awal. Item serial memerlukan nomor unik dan satu unit utuh per serial. Kuantitas selalu string desimal dalam satuan dasar, maksimum empat pecahan; faktor konversi6dp adalah metadata, bukan perhitungan dosis atau konversi otomatis.
3. Catat saldo awal dengan waktu kejadian, cutoff dan bukti, atau penerimaan baru dengan source key stabil. Opening hanya sekali sebelum ada mutasi batch/lokasi; receipt berikutnya tidak boleh dibukukan pada/sebelum cutoff. Untuk penerimaan PO gunakan **Pengadaan** agar dokumen pemasok dan lokasi terhubung.
4. Periksa saldo fisik, reserved, available dan blocked pada **Saldo**. Reservasi mengurangi available tanpa memindahkan barang; release tidak mengubah on-hand. Karantina, recall, expiry atau sumber lokasi nonaktif membuat stok tidak tersedia, sementara saldo/reservasi terdampak tetap terlihat untuk rekonsiliasi.
5. **Transfer antarunit** mencatat permintaan, pengiriman oleh pemeriksa lain dan penerimaan oleh petugas selain pengirim. Pengiriman mengurangi saldo asal. Penerimaan atau pengembalian menutup transit dan menambah saldo di lokasi yang dikonfirmasi.
6. Simpan saldo acuan sebelum hitung fisik di **Stok opname**. Pemeriksa lain menyetujui koreksi. Ulangi penghitungan jika saldo, reservasi atau versi batch berubah. **Batch & recall** menampilkan dampak di semua lokasi. **Pemusnahan** memerlukan berita acara, saksi dan pemeriksaan terpisah. Lanjutkan koreksi bernilai ke **Valuasi persediaan**.
7. Periksa movement dan rekonsiliasi ledger/reservasi per halaman/filter. Pharmacy T10 memakai kontrak Reserve/Release/Issue/Return dari resep yang sah; tidak ada tombol issue/retur tanpa sumber pelayanan pada HTTP Supply. Retur masuk quarantine dan jumlahnya dibatasi issue asli. Trace penerima, recall dan pemusnahan farmasi tersedia melalui pelayanan T10.

SOP/bukti: `docs/uat/t08.md`; arsitektur: `docs/adr/0007-t08-inventory-ledger.md`; penyiapan pilot: `docs/import-templates/README-SUPPLY.md`; OpenAPI: `contracts/openapi/t08.yaml`. Role gudang/farmasi, pengelolaan obat khusus, penerimaan saldo awal, SOP inspeksi/recall dan kapasitas masih memerlukan penerimaan RS.

### Gunakan laboratorium dan radiologi T09

1. Siapkan kode examination, unit dan kode procedure kewenangan validasi yang aktif pada Master. Buat profil penunjang di **Lab & radiologi** (`/diagnostics`) dengan metode, spesimen, satuan/rentang sumber eksplisit. Submit dan approval memakai dua akun berbeda; jangan memakai rentang contoh sebagai data klinis resmi.
2. Petugas teknis memakai admin ber-MFA pada baseline development. Validator juga harus tertaut dokter People dengan assignment, credential dan privilege aktif sesuai unit/action profil; admin tanpa binding tersebut tidak dapat merilis hasil. Siapkan tarif examination dan mapping Finance approved agar transaksi rilis dapat lengkap. Tarif tanpa contract/guarantor tidak menerapkan manfaat penjamin secara otomatis.
3. Dokter mengajukan order lab/radiologi melalui RME. Pada **Order menunggu**, cocokkan pasien/MRN, encounter, versi dan profil, lalu terima satu kali untuk membuat kasus/accession serta task accepted. Label Code39 SVG tersedia melalui route terotorisasi dengan pengenal pasien minimum.
4. Pada lab, catat pengambilan dan penerimaan spesimen dengan token label, waktu dan bukti. Salah scan menyimpan mismatch serta blokir pemrosesan; actor berbeda meninjau konteks yang sama. Penolakan dan recollect mempertahankan spesimen/label lama dan membuat token baru, tanpa memindahkan histori pasien.
5. Pada radiologi, catat modality/jadwal tanpa bentrok dan referensi UID/kode arsip, atau status PACS unavailable dengan bukti downtime. Referensi manual bukan verifikasi koneksi PACS. Route viewer memeriksa otorisasi dan menyatakan adapter unconfigured; tidak ada URL viewer bebas, citra atau hasil alat yang dibuat otomatis.
6. Mulai pemeriksaan melalui konfirmasi/pindai accession dan bukti kesiapan. Catat performed hanya setelah pelaksanaan dibuktikan. Isi draft hasil manual bersumber, metode/satuan/rentang dan waktu. Actor lain melakukan validasi teknis; dokter validator berwenang kemudian merilis dengan tarif pemeriksaan yang sesuai. Nilai dan interpretasi tidak ditentukan otomatis oleh sistem.
7. Rilis pertama menyimpan hasil final/hash, publication RME, task completed, satu charge/intent native_pending, hasil kritis bila ditandai, MPI reference-use, histori, audit dan outbox dalam transaksi yang sama. Error Finance/publisher/task membatalkan seluruhnya. Amendemen memakai parent/alasan baru dan mempertahankan versi lama tanpa charge kedua.
8. Catat penerima/kanal/waktu/read-back komunikasi aktual atau permintaan eskalasi, termasuk koreksi hasil amendemen. Acknowledgement dokter tetap aksi terpisah pada RME. Dokter penanggung jawab membaca hasil released dan amendemen melalui tab **Hasil penunjang**; draft penunjang belum dipublikasikan di sana.

SOP/bukti: `docs/uat/t09.md`; keputusan: `docs/adr/0008-t09-diagnostics.md`; penyiapan: `docs/import-templates/README-DIAGNOSTICS.md`; kontrak: `contracts/openapi/t09.yaml`. Hardware barcode, QC, batas waktu, terminologi/rentang, matriks profesi, clinical downtime dan integrasi vendor tetap memerlukan penerimaan unit RS. Tidak ada TTE tersertifikasi atau release portal pasien otomatis.

### Gunakan pelayanan farmasi T10

1. Siapkan formularium aktif dengan klasifikasi kontrol, gudang/lokasi/batch dan saldo yang diterima. Buat tarif obat serta mapping Finance approved. Akun apoteker harus tertaut staf People aktif dengan assignment, credential dan privilege unit/tindakan sesuai kebijakan.
2. Di **Pelayanan farmasi** (`/dispensing`), buat kebijakan yang merujuk template keselamatan published; ajukan dan setujui melalui dua akun berbeda. Dokter mengajukan resep dari RME, kemudian petugas mencocokkan pasien/MRN, encounter dan versi untuk menerima resep.
3. Catat telaah alergi/interaksi manual beserta sumber dan temuan. Bukti keselamatan RME terkini dan riwayat positif ditampilkan. Risiko atau status belum diketahui memerlukan klarifikasi dokter. Perubahan/substitusi dan racikan disetujui dokter penanggung jawab melalui kasus resep; resep RME asli dipertahankan.
4. Pilih jumlah output parsial/penuh, batch FEFO dan instruksi label. Racikan harus merujuk komponen/total/yield yang disetujui dokter; kebutuhan bahan dihitung proporsional tepat. Konversi satuan yang memerlukan pembulatan stok ditolak. Persiapan mereservasi stok; pembatalan melepaskannya.
5. Apoteker kedua memverifikasi persiapan. Penyerahan dilakukan verifier yang sama dengan penerima, waktu aktual, tarif per bahan dan bukti; obat kontrol khusus memerlukan referensi saksi. Commit menghubungkan stok, biaya/intent, jumlah output, task RME, MPI, histori dan audit/outbox secara atomik. Parsial mempertahankan task started sampai seluruh output sah diserahkan.
6. Retur merujuk line issue dan masuk karantina batch. Retur tidak membuka ulang jatah resep; koreksi biaya menunggu review T11, tanpa refund otomatis. Telusuri penerima batch, catat recall, dan ajukan pemusnahan stok terblokir melalui reviewer berbeda beserta bukti saksi.
7. Catat rekonsiliasi obat admission/transfer/pulang sebagai dokumentasi. Laporan dugaan efek samping membuat insiden Quality dalam transaksi yang sama. Dokumentasi ini belum menjalankan ADT atau pemberian obat eMAR.

SOP/bukti: `docs/uat/t10.md`; arsitektur: `docs/adr/0009-t10-pharmacy-dispensing.md`; penyiapan: `docs/import-templates/README-DISPENSING.md`; kontrak: `contracts/openapi/t10.yaml`. Sumber interaksi/dosis/BUD, pencampuran fisik/QC, perangkat label, matriks profesi dan SOP obat khusus tetap memerlukan penerimaan RS. Belum ada mesin interaksi, pelaporan regulator otomatis, TTE atau pengiriman BPJS/SATUSEHAT pada increment ini.

### Gunakan billing dan klaim T11

1. Siapkan tarif/penjamin dan mapping AR T05 serta mapping kas/bank/deposit/diskon pada tab Finance `/billing`. Draft, submit dan approval memakai dua petugas berbeda.
2. Pilih pasien dan periksa sumber aktual Diagnostics/Pharmacy. Kelompok paket hanya menerima komponen yang benar-benar selesai dengan jumlah sesuai; tanggal harga mengikuti penyelesaian layanan. Telaah bagian pasien/penjamin, buat draft dan terbitkan invoice.
3. Buka shift sendiri untuk uang tunai. Catat penerimaan aktual parsial/penuh atau terima deposit dan aplikasikan ke piutang pasien. Receipt, alokasi, saldo dan intent Finance dicatat bersama.
4. Ajukan diskon/credit note/void untuk reviewer berbeda. Retur farmasi memakai bukti owner; credit note tidak mengeluarkan uang. Refund membutuhkan persetujuan, lalu eksekusi tunai atau bukti provider; saldo deposit yang sudah diaplikasikan tidak dibuka ulang.
5. Di `/claims`, siapkan profil skema/grouper dan buat kasus dari invoice penjamin. Lengkapi coding dari fakta final, dokumen dan hasil grouper manual, lalu buat/review packet. Ekspor dan handoff mencatat pengiriman operator, tanpa menyatakan API eksternal berhasil.
6. Review respons melalui petugas berbeda. Unknown tetap menunggu rekonsiliasi; koreksi membentuk versi packet baru. Settlement memakai penerimaan penjamin neto refund, dengan sisa AR dan selisih tetap terlihat. Tutup shift berdasarkan hitung kas aktual dan review independen.

SOP/bukti: `docs/uat/t11.md`, `docs/uat/t11-claims.md` dan `docs/uat/t11-ui.md`; arsitektur: `docs/adr/0010-t11-billing-claims.md`; panduan pilot: `docs/import-templates/README-BILLING.md` dan `README-CLAIMS.md`; kontrak: `contracts/openapi/t11-billing.yaml` dan `t11-claims.yaml`.

Gateway default `disabled`. Driver `signed_gateway_v1` adalah kontrak server HMAC yang memerlukan adapter provider tersendiri; konfigurasi opsional dijelaskan dalam `.env.example`. Dispatch pending/unknown tidak dianggap uang diterima. Integrasi vendor pembayaran, VClaim, E-Klaim/grouper live dan GL production belum dikonfigurasi.

### Siapkan pilot T12

1. Buka **Kesiapan pilot** (`/pilot`), buat paket unit/periode dan pilih tujuan latihan engineering atau pilot operasional. Catat kontak bantuan, rollback, kapabilitas, requirement parsial/pengecualian dan SOP efektif.
2. Submit membekukan scope. Tambahkan bukti untuk sepuluh gate dengan sumber, hash, waktu dan masa berlaku. Review bukti dilakukan pengguna berbeda; hasil engineering tidak menggantikan penerimaan RS atau mitra.
3. Catat masalah dan bukti penyelesaiannya. Risiko salah pasien, catatan/privasi, stok/uang atau ketersediaan inti memblokir GO; blocker/high juga perlu diselesaikan. Resolver berbeda dari pelapor.
4. Reviewer keputusan berbeda dari pembuat/editor/submitter. NO-GO mencatat hambatan yang tersisa. GO latihan hanya berlaku bagi rehearsal; GO operasional perlu runtime production dan seluruh gate sesuai scope. Manifest menyimpan snapshot keputusan, sementara readiness saat ini tetap dapat berubah karena kedaluwarsa bukti/SOP/kondisi sistem.
5. Modul ini mencatat kendali penerimaan, tanpa menjalankan deployment atau aktivasi unit. Gunakan matriks serta runbook cutover/training untuk penerimaan dan pelaksanaan oleh pemilik RS.

`make pilot-check` menjalankan tes alat operasi serta skenario sintetis terisolasi. `make pilot-dry-run` memvalidasi manifest contoh tanpa menulis database; ganti `PILOT_MANIFEST` untuk file persiapan yang ditelaah. Drill recovery terisi hanya menerima sumber test quiesced dan tujuan baru, sebagaimana panduan operasi; jangan gunakan database utama sebagai fixture.

Acuan: `docs/adr/0011-t12-pilot-release.md`, `docs/uat/t12.md`, `docs/uat/t12-ui.md`, `docs/uat/t12-operations.md`, `docs/releases/T12-PILOT-MATRIX.md`, `docs/import-templates/PILOT-MIGRATION.md`, `PILOT-CUTOVER-TRAINING.md` dan `contracts/openapi/t12.yaml`. Workload lokal, input terlambat dari sumber downtime dan restore aplikasi sudah diperiksa secara sintetis; kapasitas, latihan petugas serta recovery production tetap memerlukan bukti RS.

### Gunakan IGD, episode inap dan bed T13

1. Siapkan Master unit/ruang/bed/kelas aktif, penugasan–credential–privilege dokter serta protokol triase yang diterbitkan melalui Governance. Cari pasien di MPI; gunakan identitas sementara bila diperlukan. Registrasi IGD tidak memerlukan NIK, booking atau pembayaran lengkap.
2. Buka **IGD & rawat inap** (`/acute`) untuk membuat episode emergency dengan pasien, unit dan dokter/action yang sesuai. Pada detail episode, dokter mencatat triase manual melalui assessment RME, memfinalisasi lalu menautkan sumber finalnya. Kategori mengikuti protokol terbit; aplikasi tidak menghitung keputusan triase otomatis.
3. Untuk rawat inap, buat episode inpatient berstatus waiting dan tautkan parent rawat jalan/IGD bila ada. Buka **Bed & ADT** (`/beds`), buat permintaan unit/kelas, reservasi dengan expiry bila perlu, lalu catat penempatan aktual. Bed operasional baru blocked; ready memerlukan bukti inspeksi dari petugas berbeda.
4. Transfer membuat hold tujuan sambil mempertahankan source occupied. Penerima berbeda melakukan receive dengan waktu efektif; lokasi/dokter saat ini diperbarui atomik dan bed lama cleaning. Muat ulang konteks pasien/versi sebelum melanjutkan RME.
5. Dokter mencatat outcome melalui RME final, kemudian menautkannya ke episode. IGD admitted harus menunjuk child inpatient pasien yang sama dengan penempatan aktif. Pulang/rujuk/meninggal, keluar fisik dan penyelesaian administrasi dicatat terpisah; invoice unpaid tidak menghalangi keluar fisik.
6. Setelah occupied segment ditutup oleh transfer/exit, capture biaya kamar memakai policy active yang direview serta tarif/class yang sesuai. Durasi berasal dari occupied, harga as-of awal occupied; sumber yang sama hanya dibebankan sekali. Lanjutkan invoice/koreksi melalui Billing. Inspeksi ready berikutnya tetap terpisah dari keluarnya pasien.

Baseline migration T13 mencapai **35**; gunakan `make migrate` pada stack lokal sebelum menjalankan kode baru. Owner episode/ADT berada di [`frontdesk/api/episodes.go`](backend/internal/modules/frontdesk/api/episodes.go) dan [`frontdesk/api/adt.go`](backend/internal/modules/frontdesk/api/adt.go); fakta klinis tetap milik RME, referensi bed milik Master dan ledger biaya milik Revenue/Finance. SOP/bukti: [`docs/uat/t13.md`](docs/uat/t13.md), [`t13-episodes.md`](docs/uat/t13-episodes.md) dan [`t13-adt.md`](docs/uat/t13-adt.md); arsitektur: [ADR-0012](docs/adr/0012-t13-acute-adt.md); kontrak: [`t13-episodes.yaml`](contracts/openapi/t13-episodes.yaml) dan [`t13-adt.yaml`](contracts/openapi/t13-adt.yaml).

T13 dan Care/eMAR T14 adalah fondasi engineering. Operations/housekeeping lengkap T17 serta penerimaan alur klinis, protokol, biaya, petugas dan aktivasi unit RS tetap menjadi gate rawat inap production. Metadata kapasitas lokal belum membuktikan delivery BPJS/SATUSEHAT.

### Gunakan asuhan, handover dan eMAR T14

1. Siapkan perawat/bidan tertaut akun dengan assignment, credential dan privilege People yang aktif. Pada **Keperawatan & eMAR** (`/care`), petugas administrasi berizin mencatat penugasan unit/interval shift. Role atau penugasan saja tidak menggantikan pemeriksaan profesi; pencabutan/akhir shift dan perpindahan unit memengaruhi akses berikutnya.
2. Perawat/bidan yang ditugaskan membuka worklist unit lalu `/care/encounters/{id}`. DPJP saat ini dapat menelaah asuhan dari Care atau tab **Asuhan & eMAR** pada RME. Admin teknis tanpa hubungan profesi tidak dapat membaca atau menulis catatan klinis.
3. Catat asesmen, observasi, rencana asuhan, evaluasi atau ringkasan pulang dengan waktu kejadian dan sumber. Penulis berwenang memfinalisasi draft; koreksi berikutnya memakai addendum yang mempertahankan isi/hash final asal.
4. Handover menyimpan masalah/tugas dan snapshot instruksi serta status task aktual dari owner RME, termasuk instruksi yang telah dipenuhi Pharmacy. Penerima berbeda memeriksa konteks serta kewenangannya lalu mengakui penerimaan. Handover tidak memindahkan pasien, mengubah resep atau meng-ack hasil kritis dokter secara otomatis.
5. Terapkan pathway dari template Governance published dengan ID/hash/versi yang dipilih. Penyelesaian tugas, deviasi serta evaluasi harus merujuk bukti catatan final pada encounter yang sama; checklist tidak mengarang tindakan selesai. Template/protokol dan target klinis ditetapkan RS.
6. Jadwalkan eMAR rutin secara manual dari instruksi RME aktif dan penyerahan Pharmacy yang benar-benar direview, diverifikasi serta diserahkan. Telaah dosis/rute/satuan sumber dan checks kebijakan RS; bila diwajibkan, petugas kedua yang masih berwenang memeriksa sebelum pemberian aktual. Catat administered, held, refused, not_given atau unavailable beserta alasan/waktu. Penyerahan farmasi tidak otomatis administered dan pemberian patient-dispensed tidak mengeluarkan stok kedua kali.
7. DPJP menghentikan instruksi melalui RME secara terpisah dari status fulfillment Pharmacy. Rekonsiliasi eMAR menghentikan tugas mendatang dari instruksi stopped/berubah, tanpa mengubah catatan pemberian lama; proses Pharmacy baru tidak dapat meneruskan instruksi yang sudah dihentikan. Stop task eMAR sendiri tidak menghentikan resep medis.
8. Dokumentasi darurat/late order hanya memakai kebijakan published yang mengaktifkannya. Simpan kejadian aktual serta waktu input terpisah, sumber instruksi yang tersedia dan alasan; event tetap emergency_recorded dengan review prescriber/apoteker pending. Kedua profesi menelaah secara terpisah, tanpa mengklaim validasi terdahulu. Apoteker menggunakan `/care/medication-review` untuk satu sumber emergency yang berwenang, bukan seluruh catatan keperawatan. Floor stock memakai Reserve/Issue Supply dalam transaksi yang sama; sumber unreconciled ditautkan kemudian melalui rekonsiliasi tanpa menulis ulang event asal.
9. Catat penerimaan, acknowledgement dan eskalasi hasil kritis sebagai bukti yang terpisah. Catatan perawat, notifikasi internal dan acknowledgement dokter mempunyai sumber masing-masing; delivery eksternal tidak dinyatakan berhasil hanya karena event tercatat.

Baseline migration T14 mencapai **39**:36 Care,37 eMAR,38 penghentian instruksi RME dan39 penguatan guard evidence eMAR. Gunakan `make migrate` sebelum menjalankan kode baru; migration yang sudah applied tidak ditulis ulang. Sumber nursing/MAR berada di [`care/api/context.go`](backend/internal/modules/care/api/context.go) dan [`care/mar/model.go`](backend/internal/modules/care/mar/model.go), dengan transaksi bersama owner MPI/RME/Pharmacy/Supply. Aplikasi tidak menghitung dosis, interaksi atau keputusan terapi otomatis.

Acuan: [ADR-0013](docs/adr/0013-t14-care-emar.md), [SOP/UAT terpadu](docs/uat/t14.md), [SOP Care](docs/uat/t14-care.md), [SOP eMAR](docs/uat/t14-emar.md), [panduan layar](docs/uat/t14-ui.md), serta kontrak [`t14-care.yaml`](contracts/openapi/t14-care.yaml) dan [`t14-emar.yaml`](contracts/openapi/t14-emar.yaml). Bukti engineering tetap terpisah dari penerimaan alur, profesi, protokol, perangkat, workload/downtime/recovery dan keputusan operasional RS. T17 serta layanan penunjang yang diperlukan unit tetap menjadi prasyarat aktivasi rawat inap.

## Perintah development

| Perintah | Fungsi |
| --- | --- |
| `make env` | Buat/pelengkapi konfigurasi lokal tanpa menimpa kunci yang sudah ada |
| `make up` | Build dan jalankan stack development |
| `make down` | Hentikan container tanpa menghapus volume |
| `make status` | Status service |
| `make logs` | Ikuti log API/worker/web |
| `make migrate` | Terapkan SQL migration melalui role migrator |
| `make db-check` | Buktikan pembatasan role runtime |
| `make check` | Lint/typecheck/test/build web dan vet/race tests Go |
| `make check-integration` | Siapkan database test dan jalankan Go integration/race tests pada PostgreSQL |
| `make test-db` | Siapkan database terpisah untuk integration tests sesuai helper |
| `make bootstrap-admin` | Buat admin pertama dengan credential eksplisit |
| `make seed-t03-check` | Validasi fixture sintetis T03 tanpa login/perubahan database |
| `make seed-t03` | Seed development dengan opt-in dan credential admin eksplisit |

Tidak ada target yang menghapus seluruh volume database. Jangan mengubah isi migration yang sudah applied; tambahkan migration baru.

### Menjalankan proses pada host

```sh
npm ci
make db
make migrate
# Ekspor variabel environment lokal yang diperlukan ke proses Go.
make api
# Terminal lain, environment Go yang sama:
make worker
# Terminal frontend:
PORT=3100 INTERNAL_API_URL=http://127.0.0.1:8080 npm run web:dev
```

API host memerlukan `DATABASE_URL`, `IDENTITY_ENCRYPTION_KEY` dan `TRUSTED_ORIGINS` dari konfigurasi lokal; file `.env` root tidak otomatis dimuat oleh `go run`. Gunakan environment loader yang menjaga secret atau ekspor dari shell lokal tanpa mencetak nilainya. Worker memerlukan database dan konfigurasi worker. Jangan jalankan proses host pada port yang sedang digunakan container.

ClamAV host memakai `CLAMAV_ADDR=127.0.0.1:3310`; API container memakai alamat service `clamav:3310`. File privat pada host berada di `backend/data/files` jika API dijalankan dari folder backend; container memakai volume privat terpisah.

## Pengujian

```sh
npm run web:lint
npm run web:typecheck
npm run web:test
npm run web:build
cd backend
go vet ./...
go test -race ./...
```

Tes integrasi PostgreSQL memerlukan `TEST_DATABASE_URL` ke database khusus dengan suffix `_test`; tes migration juga memakai `TEST_MIGRATOR_DATABASE_URL`. Tanpa variabel tersebut tes integrasi dilewati, sehingga hasil unit test saja tidak membuktikan integrasi database. Tes scanner sungguhan memakai `TEST_CLAMAV_ADDR`. Gunakan helper `make test-db`, lalu berikan environment test yang sesuai tanpa menaruh DSN dalam log.

Tes end to end melalui Next.js proxy berada di `tests/platform-smoke.mjs` dan dijelaskan di `docs/uat/platform-smoke.md`. Script memakai database/proses terisolasi; baca prasyaratnya sebelum menjalankan. Tes tidak memakai akun development utama.

`node tests/t03-smoke.mjs` menguji seluruh irisan T03 melalui Next proxy → Go → PostgreSQL pada database baru terpisah, termasuk dua admin dengan MFA, review, privilege, snapshot dan intake mutu. Kontrak berada di `contracts/openapi/t03.yaml`; reproduksi/batasnya di `docs/uat/t03.md`.

`T04_API_PORT=8086 node tests/t04-smoke.mjs` menguji MPI, koreksi, merge dan recovery pada database sintetis baru melalui proxy yang sama. Port default script 8084 dapat diganti bila sudah dipakai aplikasi lain. Kontrak T04 terbagi pada `contracts/openapi/t04-core.yaml` dan `t04-merges.yaml`; SOP, reference-use, hasil dan batas verifikasi ada di `docs/uat/t04.md`.

`node tests/t05-smoke.mjs` menguji master/review/cutover/quote, charge–reversal/rebill, source concurrency, MPI snapshot/reference-use dan mapping/intent Finance melalui proxy pada database sintetis baru. Default port API8087/web3104. Kontrak: `contracts/openapi/t05-masters.yaml` dan `t05-charges.yaml`; Finance berada pada kontrak charges. Bukti di `docs/uat/t05.md`.

`node tests/t06-smoke.mjs` menguji jadwal/privilege, kuota terakhir, replay, reschedule, salah pasien/check-in, antrean tiga tahap, cuti/pergantian dokter, penjamin pending dan batas fasilitas melalui Next proxy pada database sintetis baru. Default API8088/web3105, tanpa menyentuh API8084/aplikasi3000. Mode `--ui-review` membuat handoff privat sementara setelah smoke lulus; lihat `docs/uat/t06.md`.

`node tests/t07-smoke.mjs` menguji hubungan dokter/privilege nyata, konteks salah pasien/versi, parallel edit, final/addendum/export, consent/revoke, lima typed order/e-resep, pending task, audit/outbox minimum dan revoke privilege melalui Next proxy pada database sintetis baru. Default API8089/web3106. Kontrak: `contracts/openapi/t07-core.yaml` dan `t07-orders.yaml`; hasil dan reproduksi di `docs/uat/t07.md`.

`node tests/t10-smoke.mjs` menguji resep RME → telaah/FEFO → dispense parsial/racikan → ledger/charge/intent/task pada owner aktual, termasuk rollback harga bahan kedua, retur/recall/pemusnahan dan Quality. Default API8092/web3109. Mode `--ui-review` menyiapkan fixture privat sementara untuk uji browser opsional `tests/t10-ui.mjs`; dependency Playwright lokal dipilih melalui `PLAYWRIGHT_MODULE_URL`. Kontrak/SOP: `contracts/openapi/t10.yaml` dan `docs/uat/t10.md`.

`node tests/t11-smoke.mjs` menguji invoice dari Pharmacy/Diagnostics aktual, paket/void, penerimaan/deposit/retur/refund/shift, provider bertanda tangan lokal serta klaim manual dan settlement receipt. Default API8093/web3110, database baru sintetis. Mode `--ui-review` menyiapkan fixture privat bagi `tests/t11-ui.mjs`; kredensial sementara dihapus saat proses selesai. Server gateway lokal merupakan bukti protokol engineering, belum integrasi vendor.

CI GitHub berada di `.github/workflows/ci.yaml`: web checks serta Go vet/race/integration tests memakai PostgreSQL dengan role terpisah. Workflow tersedia lokal; belum ada push atau hasil CI remote pada repository ini.

## Backup dan pemulihan development

```sh
docker compose --env-file .env -f deploy/compose.yaml stop api worker
# Set BACKUP_PASSPHRASE melalui input tersembunyi atau secret environment.
BACKUP_WRITERS_QUIESCED=1 make backup
make restore-check BACKUP_DIR=backups/ID_BACKUP
docker compose --env-file .env -f deploy/compose.yaml start api worker
```

Pastikan proses host yang dapat menulis database/file juga dihentikan sebelum memberi acknowledgment `BACKUP_WRITERS_QUIESCED=1`. Backup offline mengenkripsi dump database, file privat dan konfigurasi pemulihan dengan AES-256-GCM. Simpan passphrase terpisah. Restore check memakai database tujuan terpisah dan tidak menimpa database layanan. Script ini merupakan dasar development, belum implementasi HA, WAL/PITR, offsite storage atau SLA/RPO/RTO production pada BRS.

Jika rollback melibatkan transaksi pelayanan baru pada tahap berikutnya, rekonsiliasi delta terlebih dahulu. Mengembalikan snapshot lama bukan pengganti prosedur tersebut.

## Struktur kode

```text
apps/web/                 Next.js App Router, Chakra UI, proxy same-origin
backend/cmd/              API, worker, migration runner, admin bootstrap
backend/internal/app/     Composition root
backend/internal/modules/identity/  Sesi, role, MFA dan scope platform
backend/internal/modules/master/    Organisasi, katalog dan kontrak referensi
backend/internal/modules/pharmacy/  Formularium klinis minimum
backend/internal/modules/people/    Staf, penugasan, credential dan privilege
backend/internal/modules/mpi/       Identitas, koreksi, merge/recovery dan kontrak referensi
backend/internal/modules/revenue/   Harga, quote, charge dan reversal
backend/internal/modules/finance/   Mapping dan accounting intent native_pending
backend/internal/modules/frontdesk/ Jadwal, booking, antrean, episode IGD/inap dan ADT/bed
backend/internal/modules/care/      Penugasan keperawatan, asuhan, handover, pathway dan eMAR
backend/internal/modules/emr/       Konteks klinis, dokumen, consent, order dan task
backend/internal/modules/supply/    Item/batch, saldo, reservasi, movement dan stock count
backend/internal/modules/diagnostics/ Profil, accession, spesimen/studi, hasil dan komunikasi
backend/internal/modules/governance/ Dokumen terversi dan intake Quality
backend/internal/platform/         Config, DB, HTTP, audit, outbox, files
migrations/               SQL versioned; migrator terpisah dari runtime
contracts/openapi/        Kontrak API platform
deploy/                   Compose, role initialization, backup/restore helper
docs/adr/                 Keputusan arsitektur dan batas scope
docs/uat/                 Bukti/prasyarat pengujian
tests/                    Smoke test HTTP/proxy dari luar backend
```

Domain berikutnya menggunakan identitas/scope dan transaction boundary yang sama. Modul lain mengakses domain pemilik melalui service/interface, bukan menulis tabelnya langsung. PostgreSQL schema membantu organisasi data, tetapi tidak menggantikan kontrol package, izin aplikasi dan test arsitektur.

## Acuan dan langkah berikutnya

- `BRS-ALURAYA.md`: kebutuhan lengkap, SOP dan arsitektur target.
- `TAHAP-PENGEMBANGAN-ALURAYA.md`: 25 tahap dan dependensinya.
- `docs/adr/0001-platform-baseline.md`: keputusan engineering pada increment ini.
- `docs/IMPLEMENTATION-STATUS.md`: hasil verifikasi dan pekerjaan yang belum selesai.

T12 engineering menyediakan alur terintegrasi, kontrol paket/bukti dan hasil rehearsal lokal; T13 menambahkan episode IGD/inap, ADT/bed dan sumber biaya kamar, lalu T14 menghubungkan asuhan, handover, pathway serta pemberian obat ke sumber instruksi/dispensing aktual. Gate T00/RS untuk scope, UAT, migrasi data nyata, integrasi production, workload, pelatihan dan aktivasi unit tetap terbuka. Tahap pengembangan berikutnya adalah **T15: bank darah, patologi dan penunjang khusus**. T17 serta penerimaan operasional layanan yang diperlukan unit tetap berlaku sebelum aktivasi rawat inap production.
