# Aluraya — Brand & Product Structure

**Status:** Draft v1  
**Tanggal:** 24 November 2026

## 1. Nama Brand

### Nama utama

**Aluraya**

`Aluraya` memadukan gagasan tentang *alur* layanan yang tertata dengan cakupan layanan kesehatan yang menyeluruh. Nama ini dirancang agar terdengar profesional untuk rumah sakit, mudah diucapkan dalam Bahasa Indonesia, dan tetap relevan jika produk berkembang ke klinik, laboratorium, atau jaringan fasilitas kesehatan.

### Descriptor

**Aluraya Health**  
*Healthcare Operations Platform*

Gunakan descriptor ini pada materi korporat, situs web, dan komunikasi awal agar konteks kesehatannya langsung jelas. Dalam pemakaian sehari-hari, cukup gunakan **Aluraya**.

### Nama produk utama

**Aluraya HIS**  
*Hospital Information System*

Aluraya HIS adalah suite SIMRS modular yang menyatukan data, alur kerja, dan integrasi layanan rumah sakit.

## 2. Positioning

**Aluraya menyatukan alur layanan kesehatan—dari kedatangan pasien hingga pelaporan—dalam satu platform yang aman, modular, dan terintegrasi.**

### Nilai yang harus terasa dari brand

- **Terpercaya:** tepat, aman, dan dapat diandalkan untuk operasional kritis.
- **Terhubung:** mengurangi silo antara unit klinis, operasional, dan keuangan.
- **Tertata:** membuat proses rumah sakit yang kompleks lebih jelas dan mudah dijalankan.
- **Berpusat pada pasien:** teknologi mendukung tenaga kesehatan untuk memberi layanan yang lebih baik.

### Tagline utama

> **Menyatukan alur layanan kesehatan.**

Alternatif untuk kampanye atau materi produk:

- *Satu alur untuk setiap layanan.*
- *Care, connected.*
- *Operasional rumah sakit, dalam satu alur.*

## 3. Aturan Penamaan

- Gunakan **Aluraya** sebagai satu kata, dengan huruf kapital pada awal kata.
- Gunakan pola `Aluraya + nama kemampuan` untuk produk dan modul.
- Nama modul harus singkat, jelas, dan tidak perlu selalu memakai istilah teknis.
- Hindari memakai nama regulator atau mitra sebagai bagian dari brand, misalnya BPJS atau SATUSEHAT.
- Gunakan nama teknis seperti `EMR`, `HIS`, atau `FHIR` hanya sebagai descriptor ketika dibutuhkan oleh audiens profesional.

## 4. Struktur Produk

```text
Aluraya Health
└── Aluraya HIS
    ├── Aluraya Core
    ├── Aluraya Frontdesk
    ├── Aluraya EMR
    ├── Aluraya Diagnostics
    ├── Aluraya Pharmacy
    ├── Aluraya Revenue
    ├── Aluraya Supply
    ├── Aluraya Patient
    ├── Aluraya Connect
    └── Aluraya Insight
```

### Aluraya Core

Fondasi bersama untuk seluruh suite: master pasien/MPI, organisasi dan unit, pengguna, role & access control, audit trail, consent, master tarif, serta konfigurasi sistem.

### Aluraya Frontdesk

Alur kedatangan pasien: booking, jadwal dokter, antrean, registrasi, rujukan, verifikasi penjamin, admission–transfer–discharge, dan manajemen ruang/bed.

### Aluraya EMR

Rekam Medis Elektronik: triase, asesmen, SOAP, catatan perawat, vital sign, diagnosis, order, e-resep, resume pulang, consent, dan dokumen klinis.

### Aluraya Diagnostics

Pelayanan penunjang: order dan hasil laboratorium/LIS, radiologi/RIS–PACS, patologi, bank darah, serta koneksi ke alat medis bila diperlukan.

### Aluraya Pharmacy

Manajemen farmasi: formularium, resep, dispensing, racikan, stok farmasi, batch dan kedaluwarsa, narkotika, serta pengelolaan obat per unit.

### Aluraya Revenue

Pendapatan dan klaim: charge capture, tarif dan paket, kasir, invoice, deposit/refund, coding, klaim BPJS/asuransi/korporat, dan rekonsiliasi.

### Aluraya Supply

Operasional non-klinis: gudang, persediaan alat kesehatan, permintaan barang, pembelian, vendor, penerimaan barang, aset, dan pemeliharaan alat.

### Aluraya Patient

Pengalaman pasien: portal atau aplikasi pasien untuk booking, antrean, jadwal dokter, hasil pemeriksaan yang diizinkan, tagihan, notifikasi, dan umpan balik.

### Aluraya Connect

Lapisan integrasi: SATUSEHAT, BPJS/JKN, LIS/RIS/PACS, alat medis, payment gateway, notifikasi, SSO, API mitra, monitoring pengiriman, dan penanganan error integrasi.

### Aluraya Insight

Dashboard dan analitik: indikator operasional RS, pendapatan dan klaim, kualitas layanan, stok, laporan manajemen, data warehouse, dan business intelligence.

## 5. Arsitektur Produk

Aluraya HIS tampil sebagai satu ekosistem bagi pengguna, tetapi dibangun sebagai **modular monolith** pada tahap awal. Setiap modul memiliki batas domain dan tanggung jawab data yang jelas, sementara identitas pasien, keamanan, audit, dan integrasi menjadi kemampuan bersama.

Alur utama yang harus konsisten di seluruh modul:

```text
Registrasi → Encounter/RME → Order & hasil → Obat/tindakan → Billing/klaim → Laporan
```

Modul yang membutuhkan skala atau siklus rilis berbeda—misalnya PACS, integrasi eksternal, notifikasi, dan analitik—dapat dipisahkan menjadi layanan mandiri pada tahap berikutnya tanpa mengubah pengalaman pengguna.

## 6. Pemeriksaan Sebelum Peluncuran

Sebelum nama digunakan secara publik atau didaftarkan sebagai merek:

1. Lakukan pencarian dan clearance merek pada PDKI sesuai kelas barang/jasa yang relevan.
2. Periksa ketersediaan domain utama, terutama `aluraya.id` dan `aluraya.com`.
3. Periksa username media sosial dan nama aplikasi di App Store/Google Play.
4. Tetapkan pemilik legal brand serta pedoman penggunaan logo dan nama produk.

