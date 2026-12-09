# T05 — Penyiapan master Revenue dan mapping Finance

CSV berikut adalah **template persiapan dan tinjauan data**, bukan berkas yang dapat diunggah langsung. T05 belum menyediakan endpoint unggah CSV atau bulk import. Pemilik Revenue dan Finance meninjau baris, memetakan referensi, lalu memasukkannya melalui layar atau API terotorisasi. Template ini tidak menjalankan pemasukan, pengajuan, persetujuan, charge, atau posting akuntansi.

Seluruh contoh `DEMO_*` bersifat sintetis. Harga dan kebijakan contoh bukan tarif RS, manfaat penjamin, ketentuan BPJS, atau chart of accounts resmi. Jangan menambahkan data pasien, MRN, NIK, kredensial, token, atau transaksi layanan ke template master ini. Tanggal contoh perlu disesuaikan sebelum digunakan.

| Berkas | Pemilik / pemeriksaan utama |
| --- | --- |
| [revenue-guarantors.csv](revenue-guarantors.csv) | Revenue memeriksa kode unik, jenis penjamin dan status aktif. |
| [revenue-contracts.csv](revenue-contracts.csv) | Pemilik kontrak memeriksa penjamin, mata uang, diskon, tanggungan, cap dan masa berlaku. |
| [revenue-tariffs.csv](revenue-tariffs.csv) | Pemilik tarif memeriksa layanan sumber, kelas, revisi kontrak, harga dan masa berlaku. |
| [revenue-packages.csv](revenue-packages.csv) | Pemilik paket memeriksa harga tetap, jumlah komponen, serta komponen termasuk dan di luar paket. |
| [finance-mappings.csv](finance-mappings.csv) | Finance memeriksa tiga akun berbeda, sumber COA resmi dan waktu efektif mapping. |

## Format angka, tanggal dan nilai kosong

- Gunakan UTF-8, pemisah koma dan header tetap. Field JSON yang mengandung tanda kutip atau koma memakai escaping CSV seperti pada contoh paket.
- **Harga, persentase, cap dan jumlah unit tagih harus dipertahankan sebagai teks desimal.** Tanpa pemisah ribuan; titik hanya untuk pecahan. Contoh `125000.5000` berarti seratus dua puluh lima ribu Rupiah dengan pecahan `0.5000`, sedangkan `125.000` berarti seratus dua puluh lima Rupiah. Jangan memakai `125.000,50`, `125,000.50`, simbol `Rp`, notasi eksponen, atau hasil perhitungan floating point.
- Saat membuka CSV di spreadsheet, impor kolom nominal, persentase, jumlah dan kode sebagai **Text**, bukan angka otomatis. Tanda kutip CSV saja tidak menjamin spreadsheet mempertahankan skala. Saat membentuk JSON API, kirim nominal sebagai string, misalnya `"price": "125000.5000"` dan `"quantity": "1.0000"`.
- Harga tidak negatif; jumlah komponen harus positif. Harga, persentase dan jumlah unit tagih mendukung maksimal empat angka pecahan. Persentase berada dalam rentang `0` sampai `100`.
- `coverage_cap` dan `discount_cap` pada baseline T05 harus **Rupiah bulat**: `1000` dan `1000.0000` valid; `1000.5000` tidak valid. Kosong berarti tanpa batas, sedangkan `0` adalah batas nol yang disengaja.
- Cap diskon dan tanggungan diterapkan mandiri **per quote**. Template ini tidak membentuk saldo manfaat kumulatif per encounter atau tahun; pastikan pemilik kontrak menerima arti kebijakan tersebut.
- Semua contoh memakai `currency=IDR`. Pembulatan dan alokasi pasien/penjamin dihitung server, bukan di CSV. Periksa hasil simulasi untuk nilai sebelum pembulatan, penyesuaian, neto akhir dan split.
- `effective_from` dan `effective_until` memakai `YYYY-MM-DD`, dengan batas tanggal inklusif dalam Asia/Jakarta. Tanggal akhir kosong berarti tanpa batas; jika terisi harus sama dengan atau sesudah tanggal mulai. Cutover `superseded_from` dari server merupakan batas eksklusif bagi versi sebelumnya.
- `effective_at` mapping Finance memakai RFC3339 dengan zona waktu, misalnya `2026-11-24T00:00:00+07:00`. Kosong pada create berarti waktu pembuatan. Mapping hanya dapat diaktifkan setelah waktunya efektif.
- Kosong tidak ditulis sebagai string `null`. Saat membentuk JSON, kosong pada referensi atau tanggal akhir opsional dipetakan ke `null` atau dihilangkan sesuai kontrak endpoint. Boolean CSV `true`/`false` menjadi boolean JSON, bukan string.
- `review_status=pending` adalah kontrol lembar tinjauan, **bukan field API** dan bukan persetujuan. Jangan mengirim kolom ini ke endpoint.

## Prasyarat referensi T03

Siapkan master dari [panduan T03](README.md) terlebih dahulu. Seed T03 membuat katalog dan formularium sebagai **draft**; menjalankan seed saja belum membuat sumber tersebut layak dipakai T05. Pemilik domain harus memeriksa, mengajukan dan memperoleh persetujuan petugas berbeda sampai sumber aktif, dengan masa berlaku yang mencakup tanggal efektif tarif/paket serta waktu simulasi.

| `service_kind` | Sumber `service_code` | Referensi contoh |
| --- | --- | --- |
| `procedure` | Kode katalog Master jenis `procedure` | `DEMO_PROCEDURE_001` |
| `examination` | Kode katalog Master jenis `examination` | `DEMO_EXAMINATION_001` |
| `drug` | Kode formularium Pharmacy yang diverifikasi | `DEMO_FORMULARY_001`; contoh sintetis ini bukan obat untuk pelayanan |
| `room` | **Kode** ruang organisasi Master, bukan UUID ruang | `DEMO_ROOM` |
| `support` | Kode katalog Master jenis `procedure` pada baseline ini | `DEMO_PROCEDURE_001` |

Fasilitas, unit, ruang `DEMO_ROOM` dan kelas `DEMO_CLASS` harus tersedia dan aktif. Kelas merupakan node organisasi `service_class`; kode kelas dipetakan ke UUID saat membentuk `service_class_id`. Katalog/formularium mengikuti review T03, sedangkan organisasi mengikuti kontrol aktif dan hierarki induknya. Semua lookup dan hasil UUID harus berada dalam fasilitas akun yang sama.

## Pemetaan CSV ke API

Path di bawah adalah API backend dengan awalan `/api/v1`. Layar tersedia pada `/revenue` dan `/revenue/accounting`; akses memerlukan akun admin dengan izin Revenue/Finance terkait serta kontrol sesi yang berlaku.

| Template | Payload create / pemetaan |
| --- | --- |
| Penjamin | `POST /revenue/guarantors`: `code`, `name`, `kind`, optional `active`. Jenis: `self_pay`, `bpjs`, `insurance`, `corporate`. Penjamin tidak memakai workflow draft. |
| Kontrak | `POST /revenue/contracts`: `code`, `name`, `currency`, `coverage_percent`, `coverage_cap`, `discount_percent`, `discount_cap`, `effective_from`, `effective_until`; ubah `guarantor_code` menjadi `guarantor_id` hasil lookup penjamin aktif. |
| Tarif | `POST /revenue/tariffs`: `code`, `name`, `service_kind`, `service_code`, `currency`, `price`, `effective_from`, `effective_until`; ubah `service_class_code` menjadi optional `service_class_id`, dan pasangan `contract_code` + `contract_revision` menjadi optional `contract_id` versi kontrak yang tepat. Kode layanan tetap dikirim sebagai kode, bukan UUID. |
| Paket | `POST /revenue/packages`: `code`, `name`, `currency`, `price`, `effective_from`, `effective_until`; parse `components_json` menjadi array `components`. Setiap komponen berisi `service_kind`, `service_code`, `quantity` string dan `included` boolean. |
| Mapping Finance | `POST /finance/mappings`: `code`, `name`, `patient_ar_account`, `payer_ar_account`, `unbilled_revenue_account`, optional `effective_at`. Ketiga kode akun harus berbeda; karakter kode yang diterima adalah huruf/angka, `_`, `.`, `-`, panjang 1–64. Akun `DEMO_*` bukan COA operasional. |

Jangan mengirim `guarantor_code`, `service_class_code`, `contract_code`, `contract_revision`, `components_json`, atau `review_status` sebagai field literal ke API. Itu kolom persiapan yang perlu dipetakan. UUID, `lineage_id`, `revision`, `version`, pembuat dan reviewer diterbitkan server. Simpan hasilnya pada log rekonsiliasi; jangan menebak UUID atau mengambil revisi kontrak pertama yang kebetulan ditemukan dari kode yang sama.

Paket menerima 1–100 komponen tanpa duplikat pasangan jenis/kode dan setidaknya satu komponen `included=true`. Harga paket adalah harga tetap; harga tidak diperoleh dengan menjumlahkan tarif komponen di CSV. Komponen `included=false` harus tetap terlihat sebagai pengecualian, dan tidak otomatis menimbulkan charge tambahan.

## Urutan tinjauan dan pemasukan

1. **Sahkan sumber T03.** Rekonsiliasi kode, status aktif dan tanggal katalog/formularium, hierarki ruang, serta UUID kelas. Selesaikan review sumber sebelum menggunakan tarif atau paket yang merujuknya.
2. **Siapkan penjamin.** Tinjau baris penjamin, cari berdasarkan kode dalam fasilitas, lalu buat hanya jika belum ada. Simpan kode → UUID dan versi hasil. Jangan menimpa baris yang sudah ada karena namanya terlihat mirip.
3. **Siapkan kontrak.** Petakan penjamin, buat draft, cocokkan nominal dan tanggal, lalu `POST /revenue/contracts/{id}/submit` serta `/approve` dengan `{ "version": <versi-terbaru> }`. Approver harus berbeda dari pembuat, editor dan pengaju.
4. **Siapkan tarif dan paket.** Pilih revisi kontrak secara eksplisit. Periksa pasangan layanan/kelas/kontrak dan periode yang tumpang tindih, serta pengecualian paket. Buat draft, ajukan dan setujui melalui endpoint jenis masing-masing dengan versi terbaru.
5. **Siapkan mapping Finance.** Verifikasi tiga akun terhadap COA resmi RS, buat draft, lalu `/finance/mappings/{id}/submit` dan `/approve` memakai versi terbaru. Reviewer berbeda dari pembuat, editor dan pengaju; satu mapping aktif berlaku untuk intent baru. Mapping aktif diperlukan sebelum charge dapat menghasilkan intent akuntansi secara atomik.
6. **Periksa simulasi.** Gunakan `/revenue/quote` atau `POST /revenue/quotes` untuk memeriksa layanan/revisi, waktu kejadian, jumlah unit tagih, diskon, cap, pembulatan dan alokasi. Simulasi tidak otomatis membuat charge. Jangan menggunakan data pasien untuk validasi template master ini.
7. **Rekonsiliasi hasil.** Cocokkan jumlah baris, kode, UUID referensi, lineage/revisi/versi, nilai desimal, masa berlaku dan bukti persetujuan. Catat konflik/penolakan per baris dan keputusan pemiliknya. Jangan melanjutkan baris bergantung yang referensinya gagal.

Versi Revenue memakai `draft → submitted → active`; versi yang digantikan menjadi `retired` dan tetap dapat dipakai secara historis sesuai jendela tanggal serta `superseded_from`. Tanggal mulai pengganti harus setelah awal pendahulunya dan tidak lebih awal dari hari persetujuan di Asia/Jakarta; cutover berlaku surut ditolak. Pengganti dengan tanggal mulai mendatang tidak membuat harga baru berlaku lebih awal. Nilai yang telah disetujui tidak diedit langsung: `POST /revenue/{contracts|tariffs|packages}/{id}/revise` membuat draft baru. Kode/penjamin kontrak serta kunci layanan/kelas/kontrak tarif tetap dalam lineage; perubahan kunci memakai master baru yang ditinjau pemiliknya.

Mapping Finance memakai `draft → submitted → active/retired`; draft pengganti dibuat lewat `POST /finance/mappings/{id}/revisions`. PATCH draft dan transisi selalu memakai `version` terbaru. Kode mapping dan kode penjamin tidak diubah melalui PATCH. Snapshot charge serta intent yang sudah tercatat mempertahankan harga dan akun asalnya.

## Batas pekerjaan impor

Template tidak menghasilkan charge, pembalikan, invoice, receipt, pembayaran, klaim, GL terposting atau pengiriman ERP. T05 menyediakan fondasi intent berimbang berstatus `native_pending`; pemasukan mapping bukan bukti posting akuntansi. Importer massal berikutnya masih memerlukan dry run, validasi/idempotensi sumber, review konflik, audit, rekonsiliasi serta rencana pemulihan tersendiri.
