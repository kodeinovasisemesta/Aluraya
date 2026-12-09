# T14 — SOP dan UAT eMAR

Tanggal: 1 Desember 2026. Lingkup engineering Next.js/Chakra UI, Go/GORM dan PostgreSQL. Pemilik eMAR adalah Care; resep tetap milik RME, review/penyerahan milik Pharmacy, ledger floor stock milik Supply, identitas milik MPI dan lokasi episode milik Frontdesk/ADT. Dokumen ini mendampingi SOP-08; penerimaan profesi, kebijakan dan alur klinis RS tetap diperlukan.

## Sumber dan kewenangan

Semua akses memakai sesi/izin serta pemeriksaan akun, kewenangan People, relasi episode dan penugasan Care saat ini. Perawat/bidan harus mempunyai penugasan aktif pada unit/shift pasien. DPJP saat ini dapat menelaah eMAR dan melakukan review prescriber. Admin teknis tanpa hubungan profesi tidak berwenang mencatat pemberian. Pindah unit/dokter, penugasan dicabut atau credential/privilege tidak berlaku mengubah akses saat ini; snapshot historis dipertahankan.

Alur rutin memerlukan instruksi RME `instruction_status=active`, versi instruksi aktual dan penyerahan Pharmacy yang sudah benar-benar committed dengan review serta verifikasi penyerahan yang sah. Pharmacy task completed tidak berarti instruksi sudah dihentikan, dan instruksi submitted tidak berarti obat sudah diberikan. Penjadwalan/verifikasi/pemberian rutin menolak episode waiting, physical-exited atau inpatient tanpa placement aktual. Dokumentasi kejadian terlambat tetap dipisahkan dari tindakan rutin baru.

Template Governance published berjenis clinical_template/application-json harus berisi purpose `medication_administration`, daftar `checks` RS, `double_check_required` serta `emergency_recording_enabled`. ID/hash dan sumber penuh disimpan. Aplikasi tidak menyediakan protokol/dosis/rute terapi bawaan atau menghitung keputusan medis. Pengguna menyalin dosis/rute/satuan dari instruksi efektif yang telah ditelaah Pharmacy dan menentukan waktu aktual sesuai kejadian.

## SOP alur rutin

1. Buka encounter pada Care, cocokkan MPI/MRN, current unit/dokter dan versi konteks. Pencarian sumber dibatasi pada encounter yang berwenang; exact UUID lookup tersedia bila sumber tidak berada di halaman pertama.
2. Telaah resep aktif, versi instruksi, review farmasi, penyerahan aktual, jumlah output bersih dan kebijakan RS. Jadwal hanya dibuat dari sumber penyerahan yang sesuai pasien/order tersebut.
3. Buat jadwal manual dengan waktu, dosis/rute/unit sesuai sumber dan jumlah output yang dialokasikan untuk satu kejadian. Jumlah menggunakan string exact4dp; jumlah output tidak disamakan otomatis dengan dosis atau jumlah bahan racikan.
4. Bila kebijakan mewajibkan dua petugas, perawat/bidan lain dengan penugasan/kewenangan aktif mencatat pemeriksaan sumber jadwal/versi yang sama. Pemeriksaan belum berarti obat diberikan. Pelaksana berbeda menautkan bukti yang dibuat sebelum waktu pemberian aktual; aplikasi menolak pembuatan bukti retrospektif yang berpura-pura terjadi sebelumnya.
5. Cocokkan pasien, obat, instruksi serta seluruh checks RS. Setelah kejadian, catat administered, held, refused, not_given atau unavailable; alasan dan bukti wajib. Waktu aktual berbeda dari waktu input server. Baseline engineering meminta alasan keterlambatan ketika pencatatan lebih dari15menit setelah kejadian; ketentuan lokal ini perlu diterima/dikonfigurasi sesuai SOP RS sebelum operasional.
6. Held menyimpan kejadian dan membuat versi jadwal baru tanpa menutup kesempatan mencatat hasil berikutnya. Pemeriksaan kedua dari versi terdahulu tidak dapat digunakan kembali. Administered/refused/not_given/unavailable terminal; peristiwa lama tidak ditimpa untuk mengubah status.
7. Administered mengonsumsi jatah output patient-dispensed dalam ledger Care. Stock telah keluar pada penyerahan Pharmacy sehingga eMAR tidak melakukan issue Supply kedua. Akumulasi pemberian tidak boleh melebihi output bersih penyerahan. Guard Pharmacy menolak retur output yang sudah dipakai; racikan tidak menggunakan konversi klinis otomatis ketika bahan dikembalikan.
8. Bila instruksi dihentikan DPJP melalui RME, status fulfillment Pharmacy tetap tersimpan. Reconcile eMAR menghentikan pending/held task yang bersumber dari instruksi stopped/berubah. Stop task eMAR sendiri bukan perintah menghentikan resep. Jadwal/kejadian terdahulu serta hash-nya dipertahankan.

## SOP dokumentasi darurat, late order dan downtime

1. Jalur ini hanya tersedia bila template RS published mengaktifkannya. Catat tindakan yang benar-benar telah terjadi, sumber instruksi yang tersedia, pasien/encounter, obat/dosis/rute/jumlah, pelaksana, waktu kejadian, waktu input, alasan dan bukti. Jangan membuat resep atau verifikasi farmasi terdahulu fiktif.
2. Catatan asli selalu `emergency_recorded`; review prescriber/apoteker dimulai pending. Snapshot menyatakan bahwa validasi resep/farmasi sebelum kejadian tidak diklaim. Pencatatan ini tidak memberikan instruksi terapi baru.
3. Pilih floor_stock bila batch/lokasi/saldo aktual telah ditelaah. Owner Supply memvalidasi obat dari snapshot formularium, eligibility dan versi saldo. Reserve lalu Issue berada dalam transaksi yang sama dengan event; kegagalan salah satu membatalkan semuanya. Kontrak ledger Supply memakai source domain `care.consumption` dan source key UUID event eMAR; pemilik catatan klinis tetap Care/eMAR. Base quantity wajib merupakan jumlah unit dasar yang benar-benar digunakan, tanpa perhitungan otomatis dari dosis atau konversi klinis.
4. Bila sumber stok belum dapat dibuktikan, pilih unreconciled tanpa mengklaim movement. Tugas rekonsiliasi tetap terlihat. Setelah sumber actual ditelaah, catat rekonsiliasi yang menghubungkan satu movement Supply ke event asli; jangan menulis ulang sumber awal atau mengeluarkan stok dua kali.
5. DPJP saat ini menelaah sumber instruksi actual untuk encounter/pasien yang sama dan mencatat confirmed/rejected beralasan. Apoteker lain dengan binding akun dan assignment/credential/privilege unit yang berlaku melakukan review pharmacist terpisah. Reviewer harus berbeda dari pelaksana dan satu sama lain.
6. Akses review apoteker terbatas pada satu sumber emergency yang diminta, dengan staff/action aktual; akses ini tidak membuka seluruh catatan keperawatan. Kedua reviewer menautkan order yang sama. Konfirmasi memeriksa kecocokan sumber obat/dosis/rute; ketidaksesuaian tetap memerlukan rekonsiliasi.
7. Projection review menjadi reviewed hanya setelah kedua peran confirmed. Rejected menghasilkan reconciliation_required; review yang belum lengkap tetap pending. Catatan asli, actual_at, recorded_at, performer dan hash tidak berubah; review retrospektif tidak dianggap verifikasi sebelum pemberian.
8. Gunakan source_key stabil dari sumber kejadian/formulir downtime dan key idempotensi per draft. Retry payload sama mengembalikan receipt sama; penggunaan key dengan payload lain ditolak. Rekonsiliasi sumber kertas-ke-aplikasi tetap merupakan tanggung jawab RS.

## Koreksi dan rekonsiliasi

Koreksi berupa addendum immutable yang menautkan hash event asli, alasan, teks, pelaku dan waktu input. Addendum tidak membalik dosis, menghapus kejadian, membuka kembali jatah dispensing atau memalsukan saldo. Koreksi uang tetap melalui owner Billing/Finance; koreksi stok mengikuti Supply serta rekonsiliasi sumber actual. T14 floor stock mencatat konsumsi; tidak mengklaim adanya charge/dosis terapi otomatis dari catatan darurat.

Rekonsiliasi setiap event dengan instruksi, source Pharmacy, jatah output Care, movement Supply bila ada, review retrospektif dan addendum. Audit/outbox umum hanya metadata objek, tanpa narasi klinis/pasien. Event notifikasi internal belum merupakan delivery eksternal atau acknowledgement dokter. Tugas/hasil kritis Care mempunyai workflow penerima/ack/escalation sendiri; menyimpan event eMAR tidak meng-ack hasil kritis.

## UAT engineering

| Skenario | Ekspektasi |
| --- | --- |
| Admin teknis, petugas tak ditugaskan, foreign facility, versi MPI berubah | Ditolak tanpa efek klinis/stock |
| Inpatient waiting/physical exit | Jadwal, verifikasi dan pemberian rutin ditolak; sumber historis tetap ada |
| Source dosis/rute/versi salah, resep stopped | Pemberian rutin ditolak; tidak ada default/koreksi sumber diam-diam |
| Tiga retry key sama | Satu jadwal/event/stock effect; payload berbeda konflik |
| Held lalu administered | Histori held tetap ada; versi dan pemeriksaan kedua diperbarui |
| Dua pemberian paralel pada output terakhir | Total tidak melebihi jumlah output bersih Pharmacy |
| Dispensing committed | Tidak otomatis administered; tidak issue stok lagi pada pemberian |
| Darurat dengan injected Supply failure | Event, sumber stock dan outbox baru rollback bersama |
| Darurat saat review belum lengkap | emergency_recorded/pending, tanpa klaim validasi terdahulu |
| Review oleh performer atau peran sama | Ditolak; DPJP dan pharmacist berbeda |
| Late order/downtime | actual_at terjaga, recorded_at terpisah, alasan wajib dan review pending |
| Rekonsiliasi stock/addendum | Sumber baru ditautkan sekali; event/hash asli tidak berubah |

Migration37 menambah ledger eMAR dan lifecycle SQL. Migration39 additive memperbaiki trigger evidence antar-layout record tanpa mengubah migration37 yang sudah applied. Migration38 terpisah milik RME menyimpan penghentian instruksi tanpa menghapus fulfillment. Kontrak HTTP: `contracts/openapi/t14-emar.yaml`, termasuk source bridge RME stop.

Tes package membedakan PostgreSQL/IAM/MPI actual dari callback People/Frontdesk/RME/Pharmacy/Supply/Governance yang terkontrol. Komposisi HTTP actual dan pemeriksaan UI dicatat pada SOP terpadu T14. Penerimaan protokol, petugas, perangkat, workload, downtime/recovery dan aktivasi RS tidak digantikan tes sintetis.

## Bukti package aktual

`go test -race ./internal/modules/care/mar -count=1 -v` dengan `TEST_DATABASE_URL` khusus `_test` selesai exit0 pada schema39:8 kelompok PostgreSQL serta tes unit sumber kebijakan lulus, durasi2.335detik. Log `work/t14-emar-pg.log`; Go vet package bersih. Tidak ada reset database aplikasi atau seed ke database utama.

IAM/MPI serta transaksi PostgreSQL/reference-use/audit/outbox/lifecycle pada tes ini actual. Kewenangan klinis, konteks encounter, instruksi/dispensing, kebijakan dan inventory menggunakan callback yang terkontrol; fake Supply sengaja menulis outbox dalam caller transaction sebelum injected failure agar rollback sumber dapat dibuktikan. Pengujian ini tidak diklaim sebagai bukti bridge Pharmacy/Supply nyata; bukti tersebut mengikuti HTTP komposisi.

Kelompok yang lulus mencakup concurrent replay dan key conflict/current-scope denial, double check serta held→administered tanpa issue kedua, capacity race output bersih, sumber instruksi stopped/reconcile tanpa rewrite, emergency rollback/pending, dua peran review retrospektif, late/unreconciled stock/addendum serta SQL immutable/source guards. Pengujian awal menemukan generic trigger mengakses field record dari layout tabel berbeda; migration39 memperbaikinya secara additive, dan seluruh kelompok diulang hingga lulus. Komposisi HTTP kemudian menemukan domain sumber ledger tidak cocok dengan kontrak Supply; caller Reserve/Issue diperbaiki ke `care.consumption`, assertion stub diperketat untuk kedua fase, dan suite PostgreSQL/race serta vet diulang hingga lulus. Allowlist owner Supply tidak diperluas.

OpenAPI final memuat18 path/18 operasi,167 local refs dan29 schema yang dapat diurai; referensi lokal divalidasi secara struktural. Satu path adalah bridge penghentian instruksi RME milik owner RME;17 path lainnya milik Care/eMAR.
