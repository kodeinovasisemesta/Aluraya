# T12 — Dry run migrasi dan rekonsiliasi sumber

Tanggal: 1 Desember 2026. Pemilik proses: rekam medis, master data, gudang, Finance, PIC integrasi dan penanggung jawab pilot RS.

`deploy/pilot/validate.mjs` memeriksa paket persiapan JSON tanpa koneksi database, penulisan pasien/master/saldo, atau pengiriman mitra. Hasil `validation_passed` berarti struktur dan rekonsiliasi lokal lolos. `applied=false` dan `ready_for_apply=false` selalu dipertahankan; hasil ini belum menjadi persetujuan impor atau penerimaan data RS.

## Persiapan dan eksekusi

1. Tetapkan pemilik sumber, fasilitas, cutoff dan cakupan pasien/master/saldo. Simpan sumber asli dan pemetaan kolom pada penyimpanan terbatas. Pisahkan data sintetis dari data operasional.
2. Transformasikan sumber CSV/legacy secara terkontrol ke format JSON di bawah. Template lama pada folder ini tetap merupakan panduan tinjauan; validator T12 tidak mengimpor CSV atau menebak pemetaan.
3. Cocokkan pasien terhadap MPI dan master terhadap owner masing-masing. Local ID merupakan kunci rekonsiliasi sumber, bukan UUID baru yang boleh dipaksakan ke API. `target_id` opsional hanya mencatat kandidat UUID hasil mapping untuk diperiksa, tanpa menautkan otomatis.
4. Jalankan validator pada salinan privat. Tujuan laporan harus file baru; helper menolak overwrite. Laporan tidak berisi nama pasien, MRN, external ID, UUID fasilitas atau nilai baris yang ditolak.

```sh
node --test tests/t12-ops.test.mjs
node deploy/pilot/validate.mjs deploy/pilot/fixtures/migration-synthetic.json \
  --output work/pilot-migration-report-baru.json
```

CLI mencetak ringkasan jumlah, status dan SHA-256 isi laporan. File laporan dibuat dengan mode0600. Masukan dibatasi10MiB/100.000 baris; daftar kesalahan laporan maksimal100 dengan jumlah total dan penanda truncation. Nilai asli tidak disalin ke pesan kesalahan. Masukan nyata tetap mengandung data terbatas dan harus dijaga sesuai kebijakan RS.

## Format paket

| Bagian | Isi dan pemeriksaan |
| --- | --- |
| Identitas paket | `schema_version=ALURAYA_PILOT_MIGRATION_V1`, `data_classification=synthetic` atau `restricted`, `facility_id` UUID, `cutoff_at` timestamp dengan zona waktu |
| `patients` | `local_id`, `mrn`, `name`, `birth_date` tanggal valid atau null, `sex=male/female/other/unknown`; opsional `target_id`. Local ID, MRN dan target UUID tidak boleh bertabrakan dalam ruang lingkupnya |
| `master` | Local ID, kind, code, name, opsional parent dan target UUID. Kind baseline: facility/unit/room/bed/service_class/warehouse/stock_location/catalog/drug/stock_item/payer/account. Parent harus ada, tanpa siklus; stock_location memerlukan parent warehouse |
| `opening_stock` | Local ID, item/location local ID, batch, unit, quantity exact maksimal4 pecahan, value rupiah utuh, expiry opsional dan status available/quarantine/recall. Satu item–lokasi–batch tidak boleh ganda; stok kedaluwarsa sebelum tanggal cutoff WIB tidak dinyatakan available |
| `opening_finance` | Local ID, pasien, kind patient_ar/payer_ar/deposit, amount rupiah utuh, referensi sumber; payer_ar memerlukan payer master. Nilai ini masih saldo deklaratif sumber, belum transaksi invoice/deposit atau jurnal owner |
| `external_ids` | owner_kind patient/master, local ID, namespace, external ID, verification unverified/operator_attested dan bukti attestation bila dipakai. External ID unik per namespace; satu owner tidak memiliki dua mapping pada namespace sama |
| `control_totals` | Jumlah pasien/master sebagai string, stock_units array `{unit_code,quantity}`, stock_value, patient_ar, payer_ar dan deposit. Quantity direkonsiliasi per unit; rupiah dan quantity tidak memakai floating point |

Contoh lengkap yang hanya sintetis: `deploy/pilot/fixtures/migration-synthetic.json`. Nilai besar di atas presisi aman JavaScript sengaja digunakan untuk menguji aritmetika tepat, bukan tarif atau saldo nyata.

Per unit bukan konversi otomatis antara BOX, UNIT, botol atau unit dasar. Mapping item dan konversi resmi tetap diperiksa Pharmacy/Supply; kesamaan nama unit belum membuktikan kesamaan kemasan. Saldo stok dan nilai sumber perlu diperiksa per item/batch/lokasi oleh pemilik gudang, kemudian memakai owner API dan approval yang sesuai.

## Arti laporan dan bukti pilot

Laporan menyimpan `source_sha256` dari isi paket kanonis dan `tool_sha256` dari validator yang benar-benar dijalankan. Jumlah serta total dibentuk ulang dari baris sumber, lalu dibandingkan kontrol. `reconciled_stock_units.input_index` menunjuk urutan kontrol unit pada masukan privat; kode unit tidak disalin ke laporan. Kesalahan menggunakan lokasi baris dan kode, tanpa nilai asli.

`operator_attested` berarti petugas memiliki referensi bukti manual. `external_api_verified=false` tetap berlaku; validator tidak memanggil SATUSEHAT, BPJS, grouper, payment gateway atau registry. Pemeriksaan kesesuaian external ID, namespace, versi skema, kepesertaan/SEP dan layanan aktif harus dilakukan melalui owner/integrasi yang benar serta PIC berwenang.

Catat reference dan hash laporan final sebagai evidence gate `migration` pada paket pilot dengan origin `engineering`, lalu review oleh pengguna berbeda. Untuk pilot operasional, persetujuan RS, rekonsiliasi sumber→target, master/saldo approved dan bukti impor terotorisasi tetap terpisah. Laporan dapat ditolak bila cutoff, fasilitas, sumber atau cakupannya berbeda dari scope pilot meskipun pemeriksaan lokal lolos.

## Rekonsiliasi setelah impor yang disetujui

1. Jalankan impor melalui owner API yang telah disiapkan dan disahkan untuk scope, dengan key sumber/baris yang persisten. Jangan menulis tabel domain langsung atau melewati review.
2. Simpan mapping local ID→UUID aktual, versi, status dan hasil diterima/ditolak per baris pada sumber privat. MRN server, alias lama, hubungan pasien dan keputusan pencocokan dipertahankan.
3. Cocokkan jumlah sumber/diterima/ditolak/ditunda, jumlah per jenis master, quantity per item–batch–lokasi–unit, serta nilai AR/deposit menurut pasien/penjamin. Tindak lanjuti selisih sebelum cutover.
4. Verifikasi data historis dan external ID dengan pemiliknya. Saldo awal tidak menggandakan invoice, receipt, deposit atau ledger yang sudah ada.
5. Simpan bukti penerimaan dan rencana koreksi/rollback. Dry run ini belum menyediakan bulk importer atau rollback transaksi klinis/uang otomatis.
