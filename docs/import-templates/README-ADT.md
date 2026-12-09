# Penyiapan pilot ADT dan bed T13

Tanggal: 1 Desember 2026. Panduan ini menyiapkan data dan keputusan untuk penelaahan RS. Tidak ada bulk importer, seed ready bed, tariff default atau aktivasi rawat inap otomatis.

| Data/keputusan | Pemilik | Pemeriksaan minimum |
| --- | --- | --- |
| Unit, room dan bed | Master/admisi/kepala ruang | Satu facility aktif, bed→room→unit, kode unik serta pemetaan yang disahkan |
| Kelas layanan | Admisi/Finance | Kelas aktif dan hubungan terhadap bed/tarif; perubahan tidak menulis ulang segmen historis |
| Petugas | Kepala unit/People | Admin teknis, pengirim/penerima/inspektor terpisah; dokter tertaut akun dengan assignment/credential/privilege unit tujuan |
| Identitas/episode | MPI/IGD/admisi | Pasien sementara tetap ber-UUID/MRN; current context/version dan alias; sumber rujukan/registrasi terdahulu |
| Inspeksi dan cleaning | Kepala ruang/Operations | Bukti, waktu aktual, inspector berbeda, kondisi blocked serta downtime |
| Reservasi/transfer | Admisi/kepala ruang | Expiry<=24jam, kapan physical occupancy dicatat, receiver berbeda, jalur expiry/cancel/source conflict |
| Biaya kamar | Finance/pemilik tarif | Kebijakan ceil jam atau elapsed24jam yang diterima, as-of occupied-start, split pasien/penjamin, room/class serta prosedur sumber belum tertagih |
| Outcome dan physical exit | Dokter/admisi | Bukti RME final, hasil klinis terstruktur, physical exit tanpa syarat paid dan administrasi terpisah |
| Data lama/import | Rekam medis/admisi/QA | Cutoff, interval historis yang tidak overlap, alias, provenance dan rekonsiliasi; tidak hanya mengisi kolom occupancy aktif |

Urutan rehearsal: register bed blocked → cleaning/inspection ready → episode inpatient waiting → permintaan bed → reserve → actual placement → rencana transfer → independent receive/cancel → clinical outcome → physical exit/cleaning → independent ready. Tunjukkan kejadian keluar saat billing masih terbuka. Pilih closed segment untuk charge berdasarkan kebijakan approved; jangan menagih hold atau menandai pembayaran sukses dari status bed.

Rekonsiliasi setiap episode terhadap allocation ranges, location/doctor history, room source charge, invoice/AR serta bukti cleaning. Simpan defect salah pasien/overlap/uang ganda sebagai blocker. Readiness dan hasil test engineering belum menjadi penerimaan profesi, tarif atau keselamatan RS.

Acuan: `docs/uat/t13-adt.md`, kontrak OpenAPI T13 ADT, SOP Episode T13 dan matriks rilis/pilot T12. Aktivasi rawat inap tetap memerlukan kesiapan T14/T17 serta layanan pendukung unit terkait.
