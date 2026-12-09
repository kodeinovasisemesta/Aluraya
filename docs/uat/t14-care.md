# T14 — SOP dan UAT Care / keperawatan

Tanggal: 1 Desember 2026, Asia/Jakarta. Lingkup: engineering dokumentasi keperawatan, shift, handover, pathway dan receipt hasil kritis. eMAR mempunyai kontrak serta bukti tersendiri. Dokumen ini tidak menetapkan dosis, terapi, kategori risiko, atau protokol klinis RS.

## Kepemilikan dan sumber

Care mempunyai penugasan shift, catatan keperawatan, handover, plan/task/evaluasi dan receipt Care hasil kritis. Identitas/alias tetap MPI, encounter/lokasi/DPJP tetap Frontdesk/ADT, profesi serta credential/privilege tetap People, template published tetap Governance, order dan hasil kritis tetap RME. Care tidak menulis tabel milik owner tersebut.

Semua mutasi menggunakan transaksi SQL nyata, versi optimistis, key UUID idempotensi persisten, penelusuran MPI, histori, audit dan outbox. Kegagalan owner membatalkan seluruh efek baru. Audit/outbox umum hanya memuat metadata objek/versi; isi catatan berada pada sumber klinis Care yang berotorisasi. Request/replay memeriksa kembali akun, penugasan serta kewenangan saat ini sebelum mengembalikan hasil terdahulu.

Urutan lock sebelum MPI: EMR → dispensing → Supply → Diagnostics → Billing → Claims → Frontdesk → ADT → Care. Helper `care/api.LockFacility` digunakan bersama eMAR.

## Kewenangan dan shift

1. Koordinator admin ber-MFA dengan izin `care.assign` memilih nurse/midwife yang benar-benar tertaut akun aktif pada People. Pilih unit serta action/privilege yang sesuai.
2. Isi awal/akhir shift; baseline engineering membatasi satu shift maksimum36jam dan menolak interval tumpang tindih untuk petugas/unit yang sama. Ini pembatasan teknis, bukan rekomendasi jadwal kerja klinis.
3. Pembuatan penugasan memvalidasi akun/staf/unit/action, penugasan People, credential dan privilege. Tindakan berikutnya memvalidasi ulang pada waktu saat ini; snapshot awal bukan izin permanen.
4. Worklist dibaca menurut unit/paging. Setiap pasien harus mempunyai konteks encounter saat ini yang dapat diakses petugas. Care assignment unit lama tidak membuka pasien setelah transfer ke unit baru. Shift kedaluwarsa/dicabut serta kewenangan People tidak aktif langsung menutup scope, termasuk retry.
5. DPJP saat ini dapat membaca/mencatat bila binding serta kewenangan dokter masih berlaku. Role admin saja tidak membuka isi Care. Daftar assignment koordinator tidak memuat narasi atau daftar pasien.

Penugasan Care bukan pengganti penetapan profesi/kompetensi dan matriks unit RS. Baseline role teknis admin/clinician tetap perlu pemetaan jabatan serta penerimaan RS. UUID encounter atau referensi pasien saja tidak memberikan hak akses.

## Catatan asesmen, observasi dan asuhan

1. Buka konteks pasien/encounter, cocokkan MRN, unit, DPJP, versi identitas dan penugasan shift.
2. Pilih jenis `assessment`, `observation`, `care_note`, `evaluation`, atau `discharge_summary`. Isi judul, narasi hasil kejadian dan waktu aktual. Tidak ada asesmen atau nilai klinis bawaan yang dianggap sudah dilakukan.
3. Simpan draft. Baseline menyimpan draft sumber yang dibuat; tidak menyediakan pengeditan draft umum. Telaah sebelum finalisasi. Draft yang belum layak tidak boleh difinalisasi sebagai bukti selesai.
4. Hanya penulis yang masih berwenang dapat memfinalisasi. Dokumen final menyimpan SHA-256 konten, sumber konteks, waktu kejadian dan waktu input/finalisasi; tidak dapat ditulis ulang.
5. Koreksi final memakai addendum oleh penulis yang masih berwenang, alasan/bukti dan waktu kejadian. Catatan lama serta hash asal tetap utuh. Setelah kehilangan kewenangan, petugas tidak dapat menggunakan addendum untuk membuka kembali scope; eskalasi operasional mengikuti pemilik RS.
6. Waktu kejadian tidak boleh mendahului registrasi encounter atau berada di masa depan. Pencatatan yang tertunda lebih dari satu jam meminta alasan terlambat minimum10karakter. Ambang ini meminta provenance, bukan batas sah klinis yang ditetapkan sistem.

Attestation/hash lokal belum merupakan tanda tangan elektronik tersertifikasi. Pencatatan kondisi pasien sebelum penempatan bed dapat tersedia sebagai dokumentasi; keberadaan Care note tidak membuktikan bed occupied, dispensing atau pemberian obat.

## Handover

1. Pengirim dengan scope saat ini menelaah pasien, masalah, tugas serta order aktif. Tulis rangkuman masalah dan hasil telaah order; narasi penulis dibedakan dari snapshot owner.
2. Pilih penerima perawat/bidan berbeda dengan binding/qualification unit tujuan. Owner RME menyediakan snapshot order submitted yang aktif, ID/status/versi serta instruksi; resep dihentikan tidak dihitung sebagai instruksi aktif. Maksimum200 order; sumber berlebih gagal dengan permintaan rekonsiliasi, tanpa diam-diam memotong.
3. Kirim handover. Status tetap `sent`, dengan pengirim, target unit/petugas, waktu kejadian dan sumber snapshot. Pengiriman tidak berarti penerima telah membaca atau menerima.
4. Penerima yang ditunjuk harus mempunyai shift/kewenangan aktif dan berada pada unit pasien saat ini. Acknowledgement hanya oleh penerima berbeda dari pengirim. Transfer fisik dan penugasan tidak diciptakan otomatis oleh handover.
5. Catat waktu penerimaan setelah pengiriman/kejadian yang sesuai. Snapshot pengiriman tetap tersedia; penerimaan menjadi histori versi baru. Acknowledgement Care tidak menyatakan dokter membaca hasil kritis RME.

Untuk handover antarunit, ADT terlebih dahulu membuktikan lokasi aktual tujuan sebelum target menerima. Pengirim unit lama kehilangan scope setelah pasien berpindah; histori tetap dapat dibaca petugas tujuan yang berwenang.

## Pathway, tugas, deviasi dan evaluasi

1. RS menerbitkan Governance `clinical_template` bertipe `application/json`. Body harus berisi `purpose: "clinical_pathway"` dan1–50 `tasks`, masing-masing `code` unik, `title`, serta target opsional. Tidak ada pathway/dosis/keputusan terapi default.
2. Pilih template serta content hash yang ditelaah. Care memanggil owner published, memeriksa ID/hash/tipe/body dan menyimpan versi/snapshot tersebut. Plan baru memerlukan encounter administratif registered.
3. Semua tugas dimulai `pending`. Kode/judul/target sumber tetap immutable walaupun Governance kemudian menerbitkan versi lain. Penerapan versi baru merupakan plan sumber baru, tidak menulis ulang plan terdahulu.
4. Catat `held`, `deviated`, `escalated`, atau `completed` setelah kejadian sebenarnya, disertai narasi/alasan, petugas dan waktu. Selesai atau deviasi memerlukan ID catatan Care final dari encounter yang sama dengan hash sah. Checklist saja tidak dapat menyatakan tindakan selesai.
5. Catatan task mempertahankan setiap status terdahulu. Tugas completed tidak dibuka kembali melalui status edit. Koreksi fakta klinis memakai sumber/addendum dan telaah operasional; jangan menghapus histori untuk memperbaiki tampilan.
6. Evaluasi memerlukan catatan `evaluation` atau `discharge_summary` final dari encounter yang sama. Evaluasi biasa tidak otomatis menutup plan.
7. Penutupan eksplisit `complete:true` hanya setelah seluruh task completed atau mempunyai deviasi yang terdokumentasi. Pending/held/escalated menghalangi penutupan. Deviasi tetap ditampilkan sebagai deviasi, tidak diubah menjadi tindakan performed.

Care plan/task mendokumentasikan protokol RS dan bukti pelaksanaan; penerapannya tidak membuat resep, order, issue stok, charge, atau keputusan terapi otomatis.

## Hasil kritis: receipt Care terpisah dari RME dokter

1. Setelah otorisasi encounter, baca hasil kritis aktual melalui owner RME, termasuk source ID/revisi, versi dan status RME saat ini.
2. Catat `received` untuk penerimaan Care sumber versi tersebut. Langkah ini tidak menyatakan acknowledgement dokter.
3. Actor yang telah menerima versi sama dapat mencatat `acknowledged` atau `escalated` di Care dengan bukti/waktu/narasi. Sumber dengan encounter atau versi berbeda ditolak. Sumber versi baru harus ditelaah dan diterima ulang.
4. Output selalu menyatakan `acknowledgement_scope: care_receipt_only` dan `doctor_acknowledgement_unchanged: true`. Status dokter tetap melalui workflow RME dokter yang berwenang. Notifikasi/outbox biasa bukan bukti baca.
5. Eskalasi Care mencatat fakta komunikasi/permintaan petugas; konektor pesan eksternal belum dinyatakan mengirim atau diterima hanya karena event internal tersimpan.

## Kontrak dan batas baca

API: `contracts/openapi/t14-care.yaml`;15path/16operasi/22schema/101localrefs tervalidasi secara struktural. Mutasi klinis memerlukan Origin/CSRF sesi, key idempotensi, alasan/bukti, patient ID/version, encounter version serta identity confirmation. Versi stale/foreign scope/sumber tidak sah ditolak; tidak ada pemaksaan sukses ketika dependency gagal.

Worklist/references memakai limit1–100 dan offset0–100000. Worklist memfilter kandidat owner sesudah otorisasi saat ini; `has_more` menandai kemungkinan halaman berikutnya. Detail klinis dibatasi500 sumber perjenis dan gagal jelas bila lebih besar, bukan diam-diam menampilkan histori lengkap yang sebenarnya terpotong. Arsip/volume produksi memerlukan keputusan paging dan rekonsiliasi RS.

## Verifikasi engineering

- Unit kontrak pathway: purpose, sumber ID/hash/tipe, tugas kosong dan kode duplikat.
- PostgreSQL/race:8 kelompok IAM/MPI/shift/current authority; retry paralel dan immutable final/addendum/rollback owner; waktu kejadian serta penulis; handover penerima terpisah; pathway/evidence/evaluasi; receipt kritis terpisah; revoke/transfer/current People; guard SQL dan audit tanpa narasi.
- Run aktual: `TEST_DATABASE_URL` melalui wrapper `node --env-file=.env` menjalankan `go test -race ./internal/modules/care -count=1 -v`, exit0 dalam2.430detik pada `aluraya_test`, migration_count/max38.8kelompok PostgreSQL serta1unit pathway lulus; log `work/t14-care-pg.log`. `go vet` Care/API lulus, log `work/t14-care-vet.log`; schema provenance `work/t14-care-schema.log`. MPI/IAM dan transaksi PostgreSQL aktual; encounter/qualification/Governance/order/critical callback terkontrol pada package test. Komposisi owner penuh, HTTP, UI dan Docker dicatat pada SOP terpadu T14 oleh root; callback terkontrol tidak dianggap sebagai pengujian integrasi mitra atau protokol klinis RS.

## Gate sebelum operasional

Penerimaan profesi, credential, staffing/shift, protokol, handover, respon hasil kritis, formulir downtime, koreksi/retensi, data nyata, perangkat identifikasi, integrasi, workload/recovery, layanan unit dan aktivasi RS tetap diperlukan. Care/eMAR T14 melengkapi fondasi ADT T13; Operations T17 dan dukungan unit terkait tetap bagian gate rawat inap. Engineering test tidak mengesahkan penggunaan klinis.
