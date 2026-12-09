# ADR-0012 — T13 episode IGD, ADT, interval bed dan sumber biaya kamar

Tanggal: 1 Desember 2026. Status: keputusan implementasi engineering. Acuan: T06/T07, hasil rehearsal T12, FR-FO-02/05/06/07 dan SOP-02. Penerimaan operasional RS serta gate rawat inap tetap terpisah.

## Masalah dan keputusan

Rawat jalan T06 mempunyai sumber booking/jadwal. IGD membutuhkan registrasi yang dapat dicatat ketika identitas/administrasi belum lengkap, sedangkan rawat inap membutuhkan riwayat lokasi, reservasi dan penempatan aktual. Satu status selesai tidak dapat mewakili keputusan medis, pasien keluar, administrasi, kesiapan bed dan uang.

T13 memperluas owner Frontdesk dengan episode emergency/inpatient dan ADT. Encounter tetap menjadi pengenal kanonis untuk RME, penunjang, farmasi dan billing. Episode baru tidak membuat jadwal atau booking fiktif. Episode inpatient waiting merupakan permintaan admission; permintaan bed, hold dan occupied dicatat sebagai objek ADT tersendiri.

RME tetap memiliki assessment triase serta outcome final. Master memiliki hierarki lokasi dan kelas, People memiliki kewenangan dokter, MPI memiliki identitas/alias, dan Revenue/Finance memiliki charge serta intent. Bed board bukan pemilik data klinis atau pembayaran.

```mermaid
flowchart LR
  MPI["MPI: identitas dan alias"] --> EP["Frontdesk: episode / encounter"]
  P["People: dokter dan kewenangan"] --> EP
  G["Governance: protokol published"] --> RME["RME: assessment dan outcome final"]
  EP <--> RME
  M["Master: facility / unit / room / bed / class"] --> ADT["Frontdesk ADT: hold, stay dan transfer"]
  EP <--> ADT
  ADT -->|"closed occupied segment"| REV["Revenue: charge kamar sekali"]
  REV --> FIN["Finance: native_pending"]
  REV --> BILL["Billing: invoice, receipt dan koreksi"]
  ADT --> CAP["Outbox: metadata kapasitas"]
```

Diagram menggambarkan kontrak owner di modular monolith. Pemanggil meneruskan transaksi SQL yang sama untuk efek yang harus atomik; diagram tidak menyatakan pengiriman eksternal.

## Identitas objek dan sumber

| Objek | Arti dan batas |
| --- | --- |
| Episode ID / Encounter ID | ID yang sama untuk episode IGD/inap dan konteks klinisnya; sumber outpatient lama tetap menggunakan booking/jadwal |
| Parent encounter | Hubungan ke rawat jalan/IGD asal dengan pasien atau kelompok alias MPI yang sama; sumber historis tidak dialihkan |
| Master bed ID | Referensi katalog lokasi aktif; dipakai saat mendaftarkan bed operasional |
| ADT bed ID | Record operasional yang merujuk Master bed, room, unit dan class; dipakai pada hold/placement/transfer |
| ADT admission | Permintaan bed untuk episode inpatient waiting, unit dan kelas tertentu |
| Allocation / stay ID | Sumber interval klaim bed dan, bila benar-benar occupied, segmen pemakaian kamar |
| Transfer ID | Rencana dengan source occupied, target hold, pengirim dan penerima; rencana belum menjadi perpindahan |

Snapshot awal identitas, unit dan dokter tetap tersedia pada encounter/riwayat. Resolusi kanonis saat ini berasal dari MPI. Owner encounter untuk episode acute mengembalikan unit, dokter dan versi episode saat ini; worklist menampilkan lokasi saat ini tanpa mengganti snapshot registrasi.

Lookup encounter acute mengunci row episode yang menjadi authority saat ini. Ia tidak menahan lock encounter lalu meminta episode dengan urutan berlawanan dari mutasi episode. Jalur outpatient tetap mempertahankan lock/source booking lama. Rute admin-status/verification outpatient menolak episode acute agar tidak melewati lifecycle atau membuat versi owner berbeda.

## Batas klinis dan kewenangan

Registrasi IGD menerima referensi MPI sementara/tanpa NIK atau tanggal lahir bila workflow MPI mengizinkannya. Penjamin dan uang bukan syarat pencatatan episode. Sumber yang belum diketahui tetap diberi status yang sesuai; sistem tidak mengarang verifikasi instansi.

Penanggung jawab harus dokter tertaut akun, assignment, credential dan privilege yang aktif. Role admin saja tidak membuka tindakan klinis. Baseline triase memakai dokter berwenang; pemetaan perawat/tenaga lain serta workflow Care mengikuti T14 dan matriks RS.

Triase adalah assessment RME final dengan `Content.Triage`: ID/hash protokol clinical_template published, kategori yang memang terdapat pada protokol, sumber manual dan snapshot protokol. Protokol lokal harus mempunyai purpose `emergency_triage` dan daftar kategori yang sah. Sistem memvalidasi sumber/versi serta keputusan yang dimasukkan dokter; sistem tidak menghitung severity, menetapkan kategori atau merekomendasikan terapi.

Outcome berasal dari dokumen final RME dengan kode, waktu kejadian dan tujuan yang sesuai. Owner RME memeriksa kembali dokter saat ini, konteks encounter/MPI, status final dan kesesuaian kode/waktu. Frontdesk menyimpan minimum ID/hash/metadata sumber, tanpa menyalin isi assessment ke audit/outbox umum.

`admitted` adalah disposition IGD ke episode inpatient aktif yang benar-benar menjadi child-nya, pasien/alias sama dan mempunyai bukti penempatan ADT. Tujuan harus sama dengan sumber final RME. Permintaan waiting tidak cukup. Waktu keputusan medis boleh mendahului penempatan fisik; source/urutan registrasi dan bukti child aktif tetap diperiksa sebelum disposition dilekatkan.

Pulang/rujuk/meninggal/admitted, keluar fisik, penyelesaian administrasi dan keadaan finansial disimpan terpisah. Keluar fisik tidak meminta pelunasan invoice. Keluar IGD setelah admitted tidak menutup episode rawat inap child. Pasien yang sedang menempati bed keluar melalui ADT sehingga penutupan interval dan cleaning terjadi bersama.

## Interval dan lifecycle bed

Master membuktikan seluruh hierarki bed → room → unit → facility aktif pada fasilitas yang sama serta class aktif. Registrasi operasional dimulai blocked. State fisik blocked/cleaning/ready berbeda dari availability reserved/occupied yang dihitung dari klaim pada waktu sekarang.

Reservasi mempunyai waktu mulai server dan deadline terbatas; hold tidak menjadi okupansi atau unit biaya kamar. Penempatan yang mengonsumsi hold mempertahankan sumber awal hold dan mencatat `occupied_at` tersendiri. Penempatan langsung tetap memerlukan inspeksi ready dan interval yang sah.

PostgreSQL menggunakan `btree_gist` dan exclusion `tstzrange` pada seluruh histori klaim bed. Constraint untuk physical occupied intervals juga membatasi episode/pasien; pemeriksaan owner MPI memperhitungkan kelompok alias. Interval `[start,end)` memperbolehkan batas transfer bersambung tanpa menempatkan dua pasien pada rentang yang sama. Pengaman ini mencakup data historis, bukan hanya unique index untuk occupancy yang masih aktif.

Cancelled/expired tidak menghapus interval ketika hold pernah berlaku. Expiry pada read merupakan derived state, tanpa menulis source/histori. Aksi expiry/pembatalan mempertahankan deadline atau memendekkan interval sesuai lifecycle; ia tidak dapat memperpanjang hold lama atau menghidupkannya kembali melalui backdate. Penempatan sebelum inspeksi ready terakhir ditolak sebagai baseline konservatif; rekonsiliasi/import historis memerlukan prosedur tersendiri.

Transfer dimulai dengan hold tujuan sambil source tetap occupied. Penerima berbeda dari pengirim memeriksa current Master/People, sumber dan periode target, lalu menutup source, membuka occupied tujuan, memperbarui konteks episode dan menjadikan bed lama cleaning secara atomik. Cancel/expiry melepaskan target tanpa membuat perpindahan fiktif.

Physical exit membuat bed cleaning. Ready berikutnya memerlukan pemeriksaan petugas berbeda dari pengubah state terakhir. Migration35 memperkuat chronology, deadline hold dan independent-ready pada batas SQL. Pencatatan inspeksi merupakan bukti petugas, belum verifikasi pekerjaan housekeeping fisik atau penerimaan penuh Operations T17.

## Sumber biaya kamar dan koreksi

Charge berasal dari allocation occupied yang telah ditutup, dengan snapshot room/class serta awal/akhir pemakaian aktual. Hold reservasi tidak ikut dihitung. Kebijakan bernama `per_hour_ceiling` atau `elapsed_24h_ceiling` harus draft → submit → reviewer berbeda sebelum dipakai. Kedua mode menghitung ceiling durasi elapsed; kebijakan tanggal kalender, malam inap atau accrual berjalan tidak disimpulkan dari mode ini.

Revenue menerima source domain `frontdesk.adt.room`, source key stay ID dan satu revisi sumber untuk segmen tersebut. Harga memakai as-of awal occupied; exited membuktikan segmen selesai. Quantity tepat, policy/source snapshot, quote, charge, MPI reference-use, Finance intent dan receipt owner berada dalam transaksi pemanggil. Kegagalan owner atau persistence menggagalkan seluruh efek baru.

Receipt kamar append-only membuat satu binding per stay. Billing menerima charge hanya jika owner ADT membuktikan closed stay, charge ID, quantity, kode, waktu sumber dan versi yang cocok. Source yang belum lengkap tetap perlu rekonsiliasi. Intent Finance berstatus `native_pending`, belum posted GL atau settlement bank.

Legacy reversal untuk charge `frontdesk.adt.room` ditolak, termasuk sebelum invoice. Membalik hanya ledger Revenue akan meninggalkan binding stay/receipt immutable ke charge lama dan tidak menyediakan rebill owner yang sah. Koreksi menggunakan workflow Billing yang direview; pengembangan reverse/rebill owner yang atomik harus mempertahankan hubungan sumber jika diperlukan kemudian. Invoice void/kredit tidak menulis ulang bukti pasien benar-benar memakai kamar.

## Transaksi, audit dan publikasi

Urutan lock bersama sebelum MPI adalah EMR → Pharmacy dispensing → Supply → Diagnostics → Billing → Claims → Frontdesk → ADT. Versi optimistis, current actor/context dan key idempotensi persisten diperiksa pada mutasi/replay. Error hook tidak ditelan; caller transaction menjadi batas commit bersama.

Histori episode/ADT, source receipt, keputusan klinis final dan ledger mengikuti proteksi lifecycle/append-only. Audit/outbox umum menyimpan metadata minimum objek/aksi/versi. Event kapasitas tidak memuat nama pasien. Board/capacity serta event lokal tetap menyatakan `external_publication_verified=false`; tidak ada bukti kapasitas telah dikirim atau diterima BPJS/SATUSEHAT hanya karena outbox ada.

## Migrasi dan verifikasi

Migration31 memperluas canonical encounter dan episode;32 menambah bed/interval/transfer/policy;33 menyimpan receipt kamar Revenue;34 menambah admitted disposition yang terikat child;35 memperkuat interval/inspeksi. Migration yang telah applied tidak ditulis ulang. Main development tidak diberi seed pasien, bed ready, transaksi atau akun sintetis otomatis.

Bukti package, komposisi HTTP, browser dan Docker dicatat di `docs/uat/t13.md`, disertai provenance database/schema serta perbedaan actual owner dan callback terkontrol. ADR ini menjelaskan keputusan arsitektur, bukan pengesahan use case klinis/operasional RS.

## Gate rawat inap

T13 adalah fondasi episode/lokasi. Rawat inap production masih memerlukan Care/keperawatan/eMAR T14, dukungan Operations/housekeeping T17, penunjang/layanan terkait, matriks profesi, protokol/terminologi, kebijakan tarif/class/biaya, data nyata, kapasitas, downtime/recovery, integrasi yang diperlukan serta penerimaan pilot RS. Tidak ada aktivasi unit otomatis dari selesainya engineering atau keputusan rehearsal T12.
