# ADR-0011 — T12, bukti integrasi dan kendali kesiapan pilot

Tanggal: 1 Desember 2026. Status: baseline engineering untuk persiapan pilot rawat jalan.

## Keputusan

T12 menghubungkan kemampuan T01–T11 menjadi paket yang dapat ditelaah. Paket disimpan pada domain Governance, terpisah dari transaksi pelayanan. Keputusan go/no-go mencatat penilaian suatu scope, unit dan jendela waktu; keputusan tersebut tidak menjalankan deployment, membuka akses profesi atau mengaktifkan integrasi mitra.

Ada dua tujuan paket: `engineering_rehearsal` dan `operational_pilot`. Rehearsal berjalan pada development/staging dengan data sintetis. Pilot operasional memerlukan runtime production yang sesuai, bukti RS/mitra dan seluruh gate aktif. Hasil engineering tidak diubah menjadi persetujuan RS melalui label atau pilihan antarmuka.

## Scope dan bukti

Paket menyimpan unit, periode, kapabilitas, status requirement, acceptance criteria, alasan batas, dependency integrasi, SOP efektif, kontak bantuan dan rencana rollback. Requirement parsial tetap parsial. Kapabilitas JKN secara wajib bergantung pada VClaim dan E-Klaim, pembayaran digital pada gateway vendor, serta PACS/SATUSEHAT pada adapter masing-masing. Menghapus dependency melalui body permintaan ditolak.

Sepuluh gate tetap adalah otorisasi scope, alur menyeluruh, UAT, migrasi, integrasi, beban, restore, downtime, pelatihan dan cutover. Bukti menyimpan sumber, referensi, SHA-256, ringkasan, waktu pengamatan, kedaluwarsa dan hash scope. Hash membantu penelusuran integritas referensi; hash tidak membuktikan isi berkas eksternal telah diverifikasi oleh aplikasi.

Bukti baru perlu review pengguna berbeda. Bukti hilang, ditolak, kedaluwarsa, berasal dari scope lama atau memiliki jenis sumber yang tidak sesuai tidak memenuhi gate. Bukti engineering diterima untuk rehearsal. Pada paket operasional, gate RS memerlukan `rs_attestation`, gate mitra memerlukan `partner_attestation`, dan gate teknis memakai engineering sesuai katalog. Petugas bertanggung jawab memeriksa dokumen sumber; attestation merupakan catatan petugas, bukan tanda tangan tersertifikasi atau verifikasi otomatis instansi.

Issue blocker/high dan setiap risiko salah pasien, privasi catatan, stok/uang atau ketersediaan inti memblokir GO tanpa memandang label severity yang lebih rendah. Penyelesaian issue dilakukan petugas berbeda dengan bukti. Pemilik RS masih harus menerima matriks tugas dan limit persetujuan sebelum produksi; baseline role aplikasi memakai administrator ber-MFA.

## Lifecycle dan histori

Draft dapat diubah dengan versi optimistis. Perubahan scope mengubah hash dan membuat bukti scope lama tidak lagi berlaku. Submit membekukan scope. Bukti, review, issue, resolusi, histori dan keputusan ditambahkan tanpa menghapus sumber lama. Seluruh mutasi memakai key idempotensi persisten, actor aktif dan scope fasilitas saat ini, termasuk pada replay.

Reviewer keputusan berbeda dari pembuat/editor/submitter. NO-GO dapat dicatat ketika gate belum lengkap tanpa menyatakan otorisasi operasional. GO ditolak bila readiness tidak terpenuhi dan acknowledgement harus sesuai tujuan. Keputusan menutup paket dengan snapshot/hash immutable. Revisi membentuk draft baru dengan parent/lineage, tanpa mewarisi penerimaan bukti sebagai persetujuan baru.

Manifest mempertahankan keadaan saat keputusan. Readiness saat ini dihitung ulang secara read-only dari versi SOP, masa berlaku bukti, periode dan fakta runtime. Karena itu GO historis tidak disamakan dengan kesiapan saat ini. Tidak ada tombol deploy, force-go atau pengiriman BPJS/mitra pada modul ini.

## Fakta runtime dan batas integrasi

Composition root memasok environment dan versi schema dari proses/database aktual. Informasi konfigurasi gateway hanya menyatakan driver tersedia. Semua adapter vendor yang belum mempunyai bukti delivery tetap `verified=false`, termasuk driver HMAC generik yang diuji dengan server lokal. Body permintaan, laporan upload atau attestation tidak dapat mengganti fakta runtime ini.

Governance mengakses unit melalui owner Master; modul tidak menulis tabel pasien, klinis, stok atau keuangan. Lock fasilitas pilot menyerialisasi perubahan paketnya sendiri. Audit/outbox umum hanya memuat metadata objek/status/versi, bukan ringkasan bukti atau kontak/narasi bebas. Migration30 menegakkan lifecycle serta sifat append-only pada artefak keputusan.

## Bukti engineering dan recovery

Harness T12 memakai skenario klinis/finansial T11 yang sudah ada pada database sintetis baru, kemudian memeriksa release control, akses, workload, scanner dan restart worker. Skenario GO positif memakai bukti fixture yang secara eksplisit berlabel uji workflow; ia tidak menjadi bukti UAT RS. Hasil aktual terpisah dicatat pada SOP T12.

Validator migrasi bekerja tanpa koneksi database dan tidak menerapkan data. Drill recovery memakai sumber `_test` yang telah berhenti ditulis, backup terenkripsi, database restore baru serta direktori berkas terpisah. Hash/count/sequence/metadata dan akses aplikasi diperiksa sebelum hasilnya digunakan. Backup offline lokal tersebut belum merupakan HA, PITR, offsite recovery atau bukti RTO/RPO production.

Penerimaan data nyata, petugas, workload representatif RS, mitra production, latihan downtime, pelatihan dan aktivasi unit tetap memerlukan paket bukti serta keputusan pemilik proses RS. T12 engineering tidak menutup gate operasional tersebut.
