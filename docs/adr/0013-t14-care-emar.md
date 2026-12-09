# ADR-0013 — T14 Care, handover, pathway dan eMAR bersumber

Tanggal: 1 Desember 2026, Asia/Jakarta. Status: keputusan implementasi engineering. Acuan: FR-CARE-01, FR-EMR-04/05/08, SOP-08, ADT T13, RME T07 serta dispensing/stock T08/T10. Keputusan ini tidak mengesahkan protokol klinis atau aktivasi operasional RS.

## Masalah dan keputusan

Instruksi dokter, hasil telaah farmasi, obat yang diserahkan, pasien menempati bed, dan obat benar-benar diberikan merupakan fakta berbeda. Dokumen RME atau dispensing completed tidak membuktikan pemberian. Shift dan perpindahan pasien juga dapat mengubah siapa yang berhak membaca atau mencatat.

T14 menambah owner Care dalam modular monolith. Package Care memiliki penugasan shift, catatan asuhan, handover, pathway/task/evaluasi serta receipt Care hasil kritis. Subpackage `care/mar` memiliki jadwal pemberian, verifikasi kedua bila diperlukan, event pelaksanaan, review retrospektif, addendum dan rekonsiliasi sumber stok. Keduanya menggunakan konteks dan urutan lock yang sama, dengan kontrak owner eksternal melalui API/interface.

```mermaid
flowchart LR
  IAM["IAM dan People: akun, profesi, kewenangan"] --> C["Care: shift, konteks dan asuhan"]
  MPI["MPI: identitas dan alias"] --> C
  ADT["Frontdesk / ADT: encounter, lokasi dan DPJP"] --> C
  GOV["Governance: protokol / policy published"] --> C
  C --> MAR["eMAR: jadwal dan pelaksanaan aktual"]
  GOV --> MAR
  RME["RME: instruksi aktif, stop, hasil kritis"] --> MAR
  PH["Pharmacy: review dan penyerahan aktual"] --> MAR
  MAR -->|"floor stock reserve + issue sekali"| SUP["Supply: ledger stok"]
  MAR -->|"pemakaian bersumber untuk batas retur"| PH
  RME -->|"source kritis aktual"| CR["Care receipt: terima / ack / eskalasi"]
  C --> CR
```

Diagram menunjukkan sumber dan kontrak transaksi, bukan layanan terpisah atau bukti pengiriman mitra. Tidak ada algoritme dosis, interpretasi frequency, atau keputusan terapi otomatis.

## Identitas, scope dan kewenangan

Care memakai encounter kanonis yang sudah ada, identitas asli/hubungan alias MPI dan konteks lokasi/DPJP saat ini. Tidak ada pasien atau encounter bayangan untuk memenuhi kebutuhan Care. Snapshot yang tersimpan menjelaskan fakta ketika kejadian dicatat, sementara otorisasi berikutnya memakai sumber terkini.

Penugasan Care mengikat nurse/midwife ke akun, staf, unit, action serta rentang shift. Koordinator admin ber-MFA dapat mengelola assignment melalui `care.assign`; role admin sendiri tidak membuka narasi klinis. Setiap akses pasien kembali memeriksa IAM aktif, profesi, penugasan People, credential dan privilege serta shift Care saat ini. DPJP saat ini melewati binding dan kewenangan dokter. Penggantian unit/DPJP oleh ADT tidak mengalihkan snapshot sejarah, tetapi mengubah authority saat ini.

Worklist dimulai dari kandidat administratif unit milik Frontdesk. Care mengotorisasi setiap kandidat sebelum mengembalikan identitas/isi klinis. UUID atau referensi owner bukan grant akses. Shift dicabut/kedaluwarsa, binding akun berubah, atau pasien berpindah unit dapat menutup akses segera, termasuk durable replay.

Dokumentasi asesmen dapat tersedia saat permintaan rawat inap masih waiting. Untuk alur eMAR rutin, composition root memeriksa encounter registered; episode acute benar-benar active dan belum keluar fisik; inpatient harus mempunyai actual active placement ADT. Waiting tidak dianggap occupied.

## Catatan, pathway dan handover

Catatan Care menyimpan jenis, judul, narasi, waktu kejadian, waktu input, penulis/staf dan context snapshot. Baseline draft dibuat sekali, kemudian hanya penulis yang masih berwenang dapat memfinalisasi. Finalisasi menyimpan SHA-256 dan mengunci sumber. Addendum append-only menjaga teks/hash asal. Tidak ada draft edit umum, auto-finalization atau penghapusan catatan lama. Attestation/hash lokal belum TTE tersertifikasi.

Pathway berasal dari Governance clinical_template published, content type application/json, purpose clinical_pathway dan daftar1–50 task berkode unik. Plan menyimpan ID/hash serta snapshot versi itu. Tugas dimulai pending. Completed/deviated memerlukan actual final Care note dari encounter sama dengan hash sah; held/escalated tetap merupakan tugas yang perlu ditelaah. Evaluasi memakai note evaluation/discharge_summary final, dan penutupan plan harus diminta eksplisit setelah seluruh tugas completed atau deviasi terdokumentasi. Deviasi tidak diubah menjadi tindakan performed. Menerapkan pathway tidak membuat resep, order, issue stok atau charge.

Handover menyimpan pengirim, target staf/unit, masalah/telaah manusia dan snapshot aktual order RME. Pengiriman dan acknowledgement berbeda. Target berbeda dari pengirim harus mempunyai shift/qualification aktif pada lokasi pasien saat ini sebelum menerima. ADT dan penugasan tidak dibuat otomatis oleh handover. Snapshot order dibatasi200; sumber berlebih gagal jelas agar handover tidak mengklaim lengkap setelah pemotongan diam-diam. Status fulfilment dan instruksi harus ditelaah sesuai metadata owner; teks telaah manusia tetap dibedakan dari sumber order.

## Instruksi aktif dan dispensing sebagai sumber rutin

RME mempunyai resep/order serta event penghentian instruksi append-only. `order.status=submitted` dan task dispensing completed tetap merupakan bukti order/fulfilment. `instruction_status`, `instruction_version` serta stopped_at merupakan bukti apakah instruksi masih aktif untuk pemberian mendatang. Stop tidak menulis ulang event pemberian, penyerahan, stok atau uang yang sudah terjadi.

Owner Pharmacy membuktikan preparation committed, telaah approved, petugas verifikasi, handover aktual, effective plan/hash serta output tersedia setelah retur. Dosis, rute dan satuan sumber eMAR berasal dari effective prescription plan yang ditelaah farmasi. Compound dengan retur bahan atau perubahan effective plan memerlukan rekonsiliasi konservatif; Care tidak mengubah rumus racikan.

Jadwal eMAR dibuat manual dari resep/instruksi aktif serta preparation terverifikasi milik pasien/encounter yang sama. Server memeriksa versi instruksi/order/preparation dan kesamaan obat/dosis/rute/satuan terhadap sumber aktual. Frequency/duration berupa instruksi manusia; aplikasi tidak mengubahnya menjadi jadwal/dosis otomatis. Satu jadwal tidak mengklaim telah diberikan.

Sebelum administered, server kembali memeriksa current assignment/authority, lokasi aktif, versi instruksi dan dispensing, waktu setelah handover serta akumulasi pemakaian. Jumlah diberikan tidak boleh melampaui output dispensing bersih. Kuantitas memakai string desimal exact, tanpa inferensi dosis-ke-kuantitas atau konversi klinis.

## Pelaksanaan dan verifikasi berbeda

Event rutin dapat administered, held, refused, not_given atau unavailable. Held dapat dilanjutkan dengan event berikutnya; event lama tetap ada. Status terminal tidak ditulis ulang menjadi jenis pelaksanaan lain. Pencatatan memerlukan sumber kejadian stabil, konfirmasi pasien/obat/instruksi/checks policy RS, alasan/bukti serta waktu aktual dan input. Dispensing tidak membuat event administered otomatis.

Policy published mempunyai purpose medication_administration, daftar checks RS, double_check_required dan emergency_recording_enabled. Daftar checks tidak disuplai aplikasi sebagai protokol klinis default. Jika policy mewajibkan double check, petugas kedua berbeda harus memverifikasi sumber/versi yang sama sebelum waktu pemberian. Akun serta penugasan/kewenangannya kembali diperiksa ketika event direkam. Verifikasi tidak mengklaim pelaksanaan.

Perubahan/stop instruksi membuat sumber lama tidak layak untuk administered baru. Jadwal pending/held dapat dihentikan secara eksplisit dan sumber baru ditelaah, tanpa menghapus riwayat. Addendum event mempertahankan hash asal serta tidak membalik kuantitas/stok otomatis. Pembetulan stok/uang merupakan rekonsiliasi owner yang sah, bukan edit histori pelaksanaan.

## Darurat, late order dan downtime

Jika policy published RS mengaktifkannya, nurse/midwife yang berwenang dapat mencatat kejadian aktual sebagai emergency_recorded. Input mempertahankan pasien/encounter, obat/dosis/rute/quantity, instruksi tersedia, pelaksana, waktu kejadian/input dan alasan terlambat. Tidak dibuat resep fiktif atau bukti verifikasi farmasi terdahulu. Status pelaksanaan tetap emergency_recorded meskipun kemudian ditelaah.

Review prescriber dan pharmacist tersimpan sebagai fakta terpisah dari event. Reviewer berbeda dari pelaksana dan kedua peran ditinjau petugas berbeda; keduanya menautkan resep aktual yang sama. Prescriber harus DPJP berwenang, pharmacist mempunyai binding dan kewenangan unit saat ini. Confirmed memeriksa kesesuaian sumber obat/dosis/rute. Dua confirmed menghasilkan review_state reviewed; salah satu rejected menghasilkan reconciliation_required; belum lengkap tetap pending. Review kemudian tidak mengubah waktu atau menyatakan verifikasi telah ada sebelum kejadian.

Sumber stock floor_stock memanggil owner Supply untuk lookup exact batch/lokasi, validasi item obat, versi/status/available, kemudian Reserve dan Issue dalam transaksi yang sama dengan event. Satu event/source key menimbulkan satu efek stok. Event patient_dispensed rutin tidak meng-issue stok lagi karena issue sudah dimiliki penyerahan Pharmacy.

Sumber unreconciled mendokumentasikan fakta klinis tanpa mengklaim ledger sebelum sumber tersedia. Rekonsiliasi kemudian membuat satu receipt dan Reserve/Issue actual Supply tanpa mengubah event awal. Dosis, output diberikan dan base quantity stok tetap fakta berbeda yang harus diterima RS; sistem tidak menyimpulkan faktor konversi klinis.

Pharmacy meminta `UsedDispensedQuantity` sebelum retur. Jumlah return ditambah actual administered tidak dapat melampaui sumber penyerahan biasa; racikan dengan pemakaian aktual menolak retur bahan umum dan meminta rekonsiliasi. Addendum tidak membuka kembali kuantitas untuk pemakaian/retur kedua.

## Hasil kritis dan notifikasi

Care membaca critical result actual RME setelah otorisasi encounter, lalu mencatat receipt received, acknowledged atau escalated miliknya. ID/revisi/versi sumber dan aktor dipertahankan. Acknowledgement/escalation Care memerlukan receipt Care actor pada source version yang sama.

Receipt Care tidak menulis status acknowledgement dokter pada RME. Output membedakan care_receipt_only dan doctor_acknowledgement_unchanged. Pengiriman notifikasi internal/outbox juga tidak dianggap bukti dokter membaca atau bukti kanal eksternal berhasil. Dokter memakai workflow RME yang berwenang untuk acknowledgement-nya.

## Transaksi, SQL dan migrasi

Semua Care/eMAR mutation meneruskan transaksi SQL yang sama kepada owner untuk identity reference-use dan efek stok. Kegagalan dependency/persistence menggagalkan seluruh efek baru. Urutan lock fasilitas: EMR → dispensing → Supply → Diagnostics → Billing → Claims → Frontdesk → ADT → Care, sebelum MPI/row locks. Versi optimistis dan idempotensi durable diperiksa bersama authority saat ini; generic audit/outbox hanya menyimpan metadata minimum.

Migration36 menambah nursing/shift/note/handover/plan/task/critical receipt;37 menambah sumber eMAR;38 menambah prescription stop RME;39 merupakan perbaikan additive guard eMAR setelah pemeriksaan PostgreSQL. Migration applied tidak ditulis ulang. Runtime tidak mempunyai DELETE/TRUNCATE pada sumber domain dan append-only histories/receipts tidak dapat diperbarui. Trigger lifecycle melindungi final source, penugasan, handover dan task.

Main development tidak diberi seed pasien, shift, protokol/dosis, obat, penempatan atau kejadian pemberian otomatis. Data uji memakai database _test terisolasi dan uang/obat/pasien sintetis. Source critical/order/dispensing tetap actual owner; callback terkontrol pada package test harus disebut terpisah dari bukti komposisi HTTP.

## Batas engineering dan gate RS

Baseline shift maksimum36jam, policy checks1–30, manual schedule paling jauh90hari, worklist/reference limit1–100, offset sampai100000, handover order maksimum200 dan Care detail500sumber perjenis adalah batas teknis. Nursing late note lebih dari1jam dan eMAR input lebih dari15menit meminta provenance tambahan; keduanya bukan rekomendasi validitas atau batas klinis RS. eMAR mempertahankan toleransi clock server kecil; itu bukan izin mencatat kejadian masa depan.

Kewenangan profesi/petugas, protokol dan policy, identifikasi pasien/obat, interpretasi instruksi, kebutuhan double check, proses darurat/downtime, formularium/data, floor stock, rekonsiliasi, workload, recovery, perangkat dan integrasi tetap memerlukan penerimaan RS. Operations T17 dan dukungan unit terkait tetap diperlukan untuk inpatient production. T14 engineering serta rehearsal T12 tidak mengaktifkan unit otomatis.

Bukti package, komposisi HTTP, browser dan Docker terdapat pada `docs/uat/t14.md`, `t14-care.md` dan dokumen eMAR terkait. ADR ini menjelaskan keputusan sumber dan arsitektur, bukan bukti bahwa seluruh gate operasional selesai.
