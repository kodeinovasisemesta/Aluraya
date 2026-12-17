# Arsitektur alur pelayanan Aluraya

**Panduan pengembangan lintas modul · Acuan engineering T14 · 1 Desember 2026**

Gunakan empat gambar berikut untuk menentukan layar yang membuka suatu pekerjaan, modul yang berwenang menyelesaikannya, dan bukti yang perlu ditampilkan kepada petugas berikutnya. Penanda **T14** mencakup kemampuan yang tersedia sampai tahap tersebut. Penanda **Rancangan** menunjukkan pekerjaan pengembangan. [SOP alur pelayanan](SOP-ALUR-PELAYANAN-ALURAYA.md) · [Rekomendasi menu dan form](REKOMENDASI-MENU-DAN-FORM-ALURAYA.md)

## 1. Alur layanan rumah sakit

![Pendaftaran bercabang ke rawat jalan, IGD dan rawat inap. RME menghubungkan penunjang dan farmasi dengan billing, kasir, klaim dan akuntansi.](referensi-flowchart/01-alur-rumah-sakit.png)

**T14.** Alur berjalan di satu modular monolith. Next.js dan Chakra UI menyajikan halaman per tugas. Web memanggil proxy satu origin di `/api/backend/`, lalu proxy meneruskan rute yang diizinkan ke API Go di `/api/v1/`. API memeriksa sesi, fasilitas, izin dan, untuk tindakan klinis, hubungan petugas dengan pasien. Go dan GORM menjalankan transaksi di PostgreSQL. API dan worker memakai kode modul yang sama. Komposisi ada di `backend/internal/app`, sementara kontrak HTTP per tahap ada di `contracts/openapi`.

| Data atau kejadian | Modul yang berwenang | Batas penulisan |
| --- | --- | --- |
| Identitas, jadwal, kunjungan dan bed | MPI menyimpan identitas. Frontdesk menyimpan booking, encounter, antrean dan ADT. Master menyimpan unit/lokasi. | Check-in merujuk pasien kanonis dan menyimpan snapshot registrasi. Perpindahan aktual memperbarui penempatan dan unit. |
| Asuhan, instruksi dan pelaksanaan | Care menyimpan catatan perawat dan eMAR. RME menyimpan dokumen dokter, order dan resep. Diagnostics serta Pharmacy menyimpan pelaksanaan. Supply memiliki mutasi stok. | Tiap profesi mencatat melalui modulnya. Hasil dan status di RME merujuk bukti dari unit pelaksana. |
| Biaya, tagihan, klaim dan akuntansi | Revenue mencatat biaya serta mengelola Billing dan Claims. Finance menyimpan mapping, permintaan pencatatan, jurnal, entri dan pembalikan. | Invoice memakai biaya yang dapat ditelusuri. Pembayaran, respons penjamin dan posting mempunyai bukti terpisah. |

**Rancangan.** Bangun **Ringkasan kunjungan** sebagai tampilan baca yang menghimpun status melalui kontrak modul. Gunakan ID kunjungan sebagai konteks tautan. Tampilkan dua pengenal pasien, unit, waktu pembaruan dan aksi yang diizinkan untuk petugas. Kunjungan rawat inap yang berasal dari IGD mempertahankan ID sendiri dan tautan ke episode asal. Bila sumber bermasalah, tandai bagian terkait untuk dimuat ulang. Batasi informasi klinis dan keuangan sesuai wewenang termasuk pada daftar dan penghitung.

**Uji pengembangan.** Buka dua kunjungan dari pasien yang sama. Setiap tautan harus membuka kunjungan yang dipilih. Setelah transfer diterima, petugas lama kehilangan akses sesuai penugasan dan petugas tujuan memperoleh konteks terbaru.

### Tarif tindakan dan biaya kamar IGD/rawat inap · migrasi 000087

- `POST /api/v1/frontdesk/episodes` menerima `coverage` opsional. Pilihan `mode` mencakup `pending`, `self_pay`, `payer` dengan `guarantor_id` dan `contract_id` opsional, serta `inherit` untuk rawat inap dari IGD. `service_class_id` awal bersifat opsional. Revenue memeriksa fasilitas dan periode kontrak saat registrasi. Pilihan warisan memeriksa ulang penjamin pada tanggal masuk tanpa menyalin kelas IGD.
- Frontdesk menyimpan bukti awal pada encounter. Untuk `not_selected` dan `pending_contract`, petugas `episodes.write` dapat memanggil `POST /api/v1/frontdesk/episodes/{id}/coverage` satu kali dengan identitas dan versi, alasan, referensi bukti serta kunci idempotensi. Tabel `frontdesk.episode_coverage_confirmations` menyimpan penetapan terpisah yang terhubung ke versi riwayat episode. Setiap episode memiliki konfirmasinya sendiri.
- Frontdesk mencari kelas pada riwayat registrasi, penempatan dan transfer terakhir yang telah efektif saat tindakan. Reservasi tidak mengubah kelas. RME menyimpan referensi terbatas pada `emr.outpatient_procedures.coverage_snapshot`. Penagihan tertunda mempertahankan kelas itu dan hanya melengkapi penjamin yang masih tertunda. Tindakan lama tanpa snapshot memakai riwayat waktu layanan. Daftar tarif kosong saat penjamin belum pasti. Penetapan biaya dengan penjamin belum pasti ditolak.
- ADT menyaring `GET /api/v1/frontdesk/adt/allocations/{id}/tariffs` untuk segmen tertutup, berdasarkan kode ruang, kelas segmen, kontrak episode serta awal okupansi. Data yang dikirim ke petugas hanya ID, kode dan nama tarif. Revenue memeriksa ulang tarif pada saat mencatat biaya. Biaya terdahulu dan invoice terbit tidak dihitung ulang melalui alur ini.

## 2. Pendaftaran dan antrean

![Alur loket mencari identitas, memilih penjamin, memeriksa rujukan dan SEP bila relevan, lalu mencatat antrean poli dan status Antrean JKN.](referensi-flowchart/02-pendaftaran.png)

**T14.** Layar `/patients`, `/frontdesk/bookings` dan `/frontdesk/queue` memakai MPI serta Frontdesk. `POST /api/v1/mpi/patients/search` mencari identitas. `POST /api/v1/frontdesk/bookings/{id}/check-in` memeriksa booking, identitas, versi dan kondisi sesi sebelum membuat kunjungan beserta antrean. Status penjamin menyimpan asal serta bukti pemeriksaan lokal. IGD dan rawat inap memakai `/acute` dan `/beds`. IGD mendukung identitas sementara. Kontrak terkait tersedia pada `t04-core.yaml`, `t06-workflows.yaml`, `t13-episodes.yaml` dan `t13-adt.yaml`.

**Implementasi awal loket.** `/frontdesk` menampilkan booking pada tanggal pelayanan WIB. `/frontdesk/daftar` memakai pencarian dan pembuatan MPI yang sama dengan menu identitas. Pencarian pasien dan filter booking per pasien mengirim identitas di badan POST. Sebelum menyimpan booking, form memeriksa reservasi pasien untuk unit, dokter, dan tanggal yang sama. Pemeriksaan kuota dan keunikan akhir tetap dilakukan di Go/PostgreSQL dalam transaksi booking. Jadwal dan cuti tersedia di `/frontdesk/schedules`.

Konfirmasi di `/frontdesk/bookings/[id]/check-in` memuat booking dan identitas kanonis terkini. Perintah check-in memakai versi dan kunci idempotensi. Setelah transaksi membuat kunjungan serta tiket tahap registrasi, halaman `/frontdesk/encounters/[id]/tiket` mengambil nomor dari daftar tiket kunjungan tersebut. Bila respons check-in terputus, layar memeriksa kembali booking dan menggunakan kunjungan yang sudah terbentuk. Booking web pasien dan pencocokan dengan kanal eksternal mengikuti T22 serta jalur integrasi terkait.

### I01 · Pencocokan identitas pasien di sandbox SATUSEHAT

Web membaca `GET /api/v1/mpi/patients/{id}/ihs` sesuai sesi fasilitas dan izin `mpi.read`. Tindakan petugas memanggil POST pada rute yang sama dengan CSRF, izin `mpi.write`, versi pasien dan revisi pemeriksaan. MPI mengambil NIK aktif di server. Pasien yang memenuhi syarat memiliki satu NIK dari daftar pasien uji resmi. Panggilan HTTP ke Kemenkes hanya melalui adapter Go untuk fasilitas yang dikonfigurasi. [Kontrak MPI](../contracts/openapi/t04-core.yaml) · [Resource Patient Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/fhir/resources/patient/)

1. Transaksi pertama mengunci baris pasien, memeriksa status dan versi, lalu mencatat revisi baru di `mpi.ihs_checks`. Setelah commit, adapter menggunakan OAuth dan melakukan pencarian FHIR Patient berdasarkan NIK. Koneksi ke mitra memiliki batas waktu total lima detik.
2. Adapter menerima satu Patient aktif bila identifier NIK cocok persis dan identifier IHS sesuai dengan ID resource. Hasil ambigu atau tersamarkan menghasilkan status perlu telaah. Kegagalan teknis menghasilkan status layanan belum tersedia. Backend menyimpan status dan waktu pemeriksaan. Audit hanya mencatat referensi internal dan kejadian.
3. Transaksi akhir memeriksa kembali revisi, versi pasien, status aktif dan sumber NIK. Ikatan dalam `mpi.ihs_bindings` unik per pasien serta per nomor IHS dalam fasilitas dan lingkungan tersebut. Penggabungan atau koreksi MPI tidak otomatis memindahkan ikatan. Konflik memerlukan telaah dan alur persetujuan tersendiri sebelum pengalihan. Perubahan selama panggilan membatalkan penerapan hasil lama.
4. Permintaan berulang dengan revisi lama mendapat konflik. Setelah respons browser terputus, GET menampilkan hasil yang telah dicatat. Jika proses API berhenti di tengah permintaan, pemeriksaan yang masih menggantung dapat diulangi setelah dua menit. Registrasi Encounter menggunakan ikatan IHS terkini pada langkah berikutnya.

### I01 · Registrasi Encounter rawat jalan di sandbox

Frontdesk menyediakan `GET /api/v1/frontdesk/encounters/{id}/satusehat` untuk melihat status dan prasyarat. POST pada rute yang sama menerima tindakan `send` atau `reconcile` beserta token tinjauan. Sesi, fasilitas, izin loket dan integrasi diperiksa di server. Respons menggunakan cache privat `no-store`. [Kontrak API](../contracts/openapi/t06-workflows.yaml)

Saat operator mengonfirmasi pengiriman, Frontdesk memuat registrasi rawat jalan. MPI membaca ikatan IHS pasien kanonis di transaksi yang sama. API meninjau ulang versi sumber serta pemetaan fasilitas, poli dan dokter, lalu menyimpan data yang hendak dikirim dan status percobaan secara atomik. Panggilan ke mitra dilakukan sesudah commit. Payload FHIR memakai UUID kunjungan dalam sistem identifier organisasi, referensi Patient, Practitioner, Location dan Organization, kelas AMB serta waktu kedatangan dalam UTC. [Playbook rawat jalan Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/interoperability/rme-rawat-jalan/)

Setelah respons hilang, proses terhenti, atau ada lebih dari satu kemungkinan kecocokan, pemulihan memakai pencarian Encounter berdasarkan subjek. Adapter mencocokkan identifier organisasi dan kunjungan, pasien, poli, dokter dan waktu kedatangan dengan data pengiriman awal. Adapter mengikuti halaman berikutnya hanya bila tautan mitra mempertahankan tujuan dan subjek yang sama. Batas pencarian sandbox adalah delapan halaman, 500 resource, 1 MiB per halaman, 4 MiB total dan lima detik termasuk OAuth. Hasil kosong, berulang, melebihi batas, atau tidak lengkap mempertahankan kebutuhan rekonsiliasi. Penerimaan yang terkonfirmasi menyimpan ID mitra dan versi bila tersedia. Check-in menyimpan kunjungan dan tiket pertama dalam satu transaksi lokal. Pengiriman ke mitra dilakukan terpisah. Migrasi 44 menyimpan riwayat di `frontdesk.sandbox_encounter_attempts` serta bukti penerimaan di `frontdesk.sandbox_encounter_receipts`. Satu kunjungan memiliki paling banyak satu bukti penerimaan. Setelah dua menit tanpa hasil tersimpan, percobaan yang terputus dapat direkonsiliasi. [Katalog API Encounter Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/integrations/apis/encounter/)

### I01 · Waktu mulai pemeriksaan dokter

Frontdesk membaca peristiwa pertama `called → serving` pada tiket dokter kunjungan tersebut. Ini memungkinkan pelayanan yang sempat dijeda memakai waktu mulai yang sama ketika dilanjutkan. Rute `GET /api/v1/frontdesk/encounters/{id}/satusehat/in-progress` membaca status lokal. POST memeriksa token tinjauan, kewenangan serta kecocokan sumber registrasi dengan identitas dan pemetaan terkini. Sumber pembaruan mengikat ID kunjungan mitra pada bukti kedatangan, ID peristiwa dokter dan waktu mulai aktual. Migrasi 45 menyimpan percobaan pada `frontdesk.sandbox_progress_attempts` dan bukti yang terkonfirmasi pada `frontdesk.sandbox_progress_receipts`. [Kontrak API Frontdesk](../contracts/openapi/t06-workflows.yaml)

Adapter membaca Encounter berdasarkan ID dari bukti kedatangan. Untuk memperbarui kedatangan yang masih cocok, adapter mengirim PATCH pada status dan riwayat status dengan syarat versi `If-Match`. Riwayat kedatangan berakhir ketika layanan dokter dimulai. Konfirmasi memerlukan ID, waktu, riwayat dan versi yang sesuai. Setelah respons meragukan, tindakan rekonsiliasi membaca kembali ID yang sama. Dukungan syarat versi oleh sandbox fasilitas perlu diuji ketika kredensial mitra tersedia. [Katalog API Encounter](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/integrations/apis/encounter/) · [Aturan versi FHIR R4](https://hl7.org/fhir/R4/http.html#patch)

### I01 · Diagnosis pada dokumen akhir rawat jalan

RME memeriksa penugasan DPJP, kewenangan klinis, pasien kanonis, dokumen final dan hash yang dipilih saat penutupan klinis. Frontdesk membaca bukti registrasi sandbox dalam transaksi yang sama dan memeriksa kembali pemetaan organisasi, poli, dokter serta ikatan IHS. Diagnosis dapat dikirim saat ada bukti Encounter yang cocok. Pengiriman tiap diagnosis mempunyai token tinjauan, riwayat percobaan dan bukti penerimaan sendiri. Rute `GET /api/v1/emr/encounters/{id}/satusehat/conditions` menyajikan status lokal. POST menerima `diagnosis_key`, `review_token` dan tindakan `send` atau `reconcile`. [Kontrak API RME](../contracts/openapi/t07-core.yaml)

Master memasukkan kode dan uraian dari `mapping.snomed` ke dalam snapshot diagnosis dengan sistem `http://snomed.info/sct`. Dokumen final menyimpan kode ICD-10, versi katalog dan padanannya. Validasi layanan memeriksa format dan sumber yang disetujui. Pemilik terminologi RS memeriksa kesesuaian klinis dan keanggotaan konsep pada cakupan *clinical finding* di pedoman Kemenkes. Peran diagnosis utama atau sekunder tersimpan di RME untuk penautan saat penutupan Encounter. [Pedoman rawat jalan, bagian 13](https://satusehat.kemkes.go.id/platform/docs/id/interoperability/rme-rawat-jalan/)

Saat pengiriman dikonfirmasi, RME menyimpan percobaan sebelum memanggil mitra. Adapter membaca ulang Encounter mitra sebelum POST Condition. Payload mengikat identifier diagnosis lokal pada organisasi serta memuat kelas diagnosis kunjungan, dua kode beserta uraian, pasien, Encounter, dokter pencatat dan waktu finalisasi UTC. Setelah hasil meragukan, adapter mencari Condition berdasarkan pasien dan Encounter serta mencocokkan identifier dan data transaksi asal. Riwayat percobaan dan bukti tersimpan pada `emr.sandbox_condition_attempts` dan `emr.sandbox_condition_receipts` melalui migrasi 46. Bukti tetap merujuk pada dokumen dan diagnosis semula setelah addendum. [Katalog API Condition Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/integrations/apis/condition/)

### I01 · Penutupan Encounter sandbox

DPJP mencatat waktu kepulangan pasien setelah selesai klinis. Waktu kepulangan disimpan di `emr.outpatient_departures` dan menjadi `Encounter.period.end`. Waktu keputusan selesai klinis tetap tersimpan pada `emr.outpatient_completions.completed_at`. Penutupan memeriksa bukti registrasi, awal pelayanan dokter serta seluruh diagnosis final dan ID Condition yang diterima.

Alur pengiriman menyimpan sumber dan percobaan sebelum menghubungi mitra. Adapter membaca Encounter dan setiap Condition berdasarkan ID, memeriksa kecocokan sumber, lalu melakukan PUT bersyarat versi. Data tambahan yang sudah ada pada Encounter dipertahankan. Setelah respons terputus, petugas memeriksa status pada ID yang sama. Migrasi 47 menyimpan waktu kepulangan, riwayat upaya dan bukti penerimaan. Keluhan, durasi, kondisi saat keluar dan rencana tindak lanjut memerlukan pemetaan use case lanjutan dan pengujian bersama fasilitas. [Panduan Encounter Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/fhir/resources/encounter/) · [Panduan rawat jalan bagian 28](https://satusehat.kemkes.go.id/platform/docs/id/interoperability/rme-rawat-jalan/)

### Koreksi waktu kepulangan

Data awal pada `emr.outpatient_departures` menjadi revisi 1. Migrasi 48 menambahkan `emr.outpatient_departure_corrections` sebagai riwayat tambahan dengan revisi, waktu pengganti, alasan dan petugas. Sesi DPJP, relasi klinis, rentang waktu dan token tinjauan diperiksa dalam transaksi yang memakai lock RME. Nilai terbaru digunakan saat penutupan baru. API `GET/POST /api/v1/emr/encounters/{id}/satusehat/departure/corrections` menyediakan riwayat dan koreksi. [Kontrak RME](../contracts/openapi/t07-core.yaml)

Setelah penolakan definitif mitra, pengiriman dapat memakai waktu terbaru. Jika hasil sebelumnya belum pasti, rekonsiliasi tetap memakai snapshot yang dikirim. Setelah koreksi lokal, peringatan `partner_correction_required` menunjukkan perbedaan antara waktu yang terakhir terkonfirmasi di mitra dan waktu lokal.

DPJP dapat meninjau dan mengirim koreksi setelah penutupan asal terkonfirmasi. Adapter membaca Encounter dan memeriksa ID, versi, riwayat, diagnosis dan waktu sebelumnya. Pembaruan bersyarat versi mempertahankan data lainnya serta menyelaraskan waktu selesai dan riwayat status. Upaya dan bukti koreksi mitra disimpan pada migrasi 49. Bila respons hilang, rekonsiliasi membaca ID dan sumber upaya yang sama. Durasi UCUM menit pada Encounter dapat disesuaikan jika waktu datang dan kedua waktu kepulangan menghasilkan menit bulat, nilai lama cocok dengan rentang kunjungan dan bentuk datanya dapat diverifikasi. Adapter menyimpan ekspektasi durasi sebelum mengirim dan memeriksa kembali hasil ketika rekonsiliasi. Bentuk durasi lain serta akhir periode kelas maupun lokasi memerlukan telaah. Dukungan pemeriksaan versi pada sandbox fasilitas tetap perlu diuji bersama mitra. [Katalog Encounter Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/api-catalogue/integrations/apis/encounter/) · [FHIR R4](https://hl7.org/fhir/R4/http.html#concurrency)

### Ringkasan kunjungan dan perpindahan antarmodul

Halaman `/frontdesk/encounters/[id]` membaca `GET /api/v1/frontdesk/encounters/{id}/summary`. Backend mengambil identitas dan poli dari snapshot saat pendaftaran rawat jalan. Care dan RME memeriksa relasi dan kewenangan saat permintaan berlangsung. Setiap modul mengembalikan status dan waktu catatan terakhir untuk sumber yang dapat dibaca. Billing menambahkan referensi invoice terakhir bagi pembaca berizin. Metadata konfigurasi membedakan VClaim, Antrean JKN dan SATUSEHAT. Backend mencatat audit pembacaan dan mengirim respons privat dengan `no-store`.

**Perjalanan pasien rawat jalan.** Properti opsional `journey` menambah ringkasan lama tanpa mengganti `invoice`. Satu transaksi `REPEATABLE READ` memakai fasilitas dari sesi dan ID kunjungan yang sudah diperiksa. Setiap modul mengembalikan data sesuai otorisasinya. UI menggabungkan ringkasan ini dengan tiket antrean yang dimuat terpisah dan difilter untuk kunjungan yang sama.

- `orders` merangkum tindakan, lab, radiologi dan farmasi. Relasi DPJP dan izin layanan menentukan jenis serta cakupan draf. Konten SOAP dan hasil klinis tetap di ruang kerja berwenang.
- `billing` memerlukan `billing.read` pada pengguna yang sudah berhak membuka ringkasan. Referensi biaya dari tindakan, hasil penunjang dan penyerahan obat menghubungkan kunjungan ke tagihan. Billing menghitung biaya tertunda, invoice, sisa pasien dan penjamin, serta kuitansi pembayaran langsung.
- `finance` juga memerlukan `finance.read`. Finance menggunakan ID sumber biaya dan invoice dari Billing untuk mencari penerimaan tertaut, jurnal aktif, entri dan pembalikan. Indikator pembukuan memerlukan bukti entri aktual. Pelunasan invoice atau persetujuan jurnal saja belum cukup.
- Pembacaan ringkasan tidak mengubah transaksi sumber. Penautan kas, persetujuan dan pembukuan tetap melalui API pemilik dengan kontrol peran, versi dan pengulangan yang sesuai.

**Persiapan lokal.** `POST /api/v1/frontdesk/daily-demo` menerima objek JSON kosong pada lingkungan development dengan mode demo lokal. Sesi admin demo, izin terkait dan CSRF diperiksa. Dalam transaksi dengan penguncian per fasilitas, layanan memilih tanggal WIB, memakai kembali atau membuat jadwal dan penugasan perawat yang sesuai, mencari pasien simulasi atau booking aktif, memeriksa kesiapan lalu mencatat audit. Jadwal yang bertentangan menghasilkan konflik. Data dasar akun dan keuangan disiapkan terpisah melalui `make demo-outpatient`. Lihat [kontrak](../contracts/openapi/t06-workflows.yaml) dan [panduan uji](PANDUAN-DEMO-RAWAT-JALAN.md).

**Paket empat layanan.** `make demo-outpatient-full` menyiapkan tarif dan batch sintetis terpisah dari layanan contoh awal. Respons persiapan harian dapat menyertakan bagian `services` untuk memeriksa kesiapan dan kode paket. Data uji transaksi dibuat terpisah oleh `make test-journey-full`. Lihat [skenario dan pemeriksaan](PANDUAN-DEMO-EMPAT-LAYANAN.md).

Petugas berizin Frontdesk memuat tiket dan bukti pendaftaran dari endpoint detail administratif. Perintah panggil, mulai, lewati, batal dan selesai tetap menggunakan versi tiket dan kunci idempotensi. Ketika koneksi terputus, klien membaca ulang tiket. Penyelesaian tahap dan penerbitan tiket berikutnya berada pada transaksi Frontdesk. Dokumen asuhan, finalisasi RME dan penerimaan pembayaran memiliki siklus hidup masing-masing.

| Perpindahan | Referensi dan otorisasi |
| --- | --- |
| Episode IGD ke admisi | Permintaan memuat referensi episode asal. Backend memeriksa pasien, versi dan status sumber. Episode anak menjadi konteks daftar tunggu ADT. Pemeriksaan akses diulang saat membuka asal atau tujuan. |
| Worklist ke kasus penunjang | Parameter `kind=lab` atau `kind=radiology` memilih layanan. Tab dan jenis layanan dikembalikan ke daftar setelah membuka kasus. Pemilik kasus memeriksa akses pada pembacaan data. |
| Invoice ke kasir atau klaim | Form pembayaran memakai saldo invoice yang dipilih. Casemix mencari kasus dengan ID invoice dan menyaring profil aktif berdasarkan jenis penjamin pada snapshot invoice. Setiap mutasi memeriksa ulang sumber dan izin. Tautan balik menggunakan referensi entitas yang dibaca dari server. |

Bedakan tiga pertukaran data di layar. **SATUSEHAT/I01** mencocokkan identitas dan menyimpan referensi IHS. **VClaim/I02** mencatat eligibilitas, rujukan dan SEP sesuai kontrak RS. **Antrean JKN/I02** mengaitkan booking eksternal dan waktu kejadian antrean lokal. Simpan status, sumber, waktu dan referensi per operasi. Kerjakan panggilan mitra melalui adapter server. Jika permintaan penerbitan SEP mengalami timeout, simpan hasil sementara sebagai *belum diketahui*, periksa melalui mekanisme mitra, lalu tentukan tindak lanjut. Bukti manual diberi label dan penanggung jawab. Jalur klinis IGD tetap dapat mencatat pelayanan ketika administrasi tertunda.

**Uji pengembangan.** Dua pengiriman check-in untuk booking yang sama menggunakan satu kunjungan. Pencocokan IHS tertunda tetap terlihat terpisah dari status lokal. Pengujian adapter mencakup pencocokan booking lintas kanal dan pemulihan respons SEP yang terlambat.

### Dasbor per peran dan notifikasi antarunit

- [GET /api/v1/workspace/tasks](../contracts/openapi/platform.yaml) memeriksa sesi dan token CSRF. Fasilitas, pengguna dan izin mengikuti sesi. Endpoint menolak parameter pencarian. Modul asal menentukan cakupan tiap kelompok, termasuk unit loket, penugasan dan shift perawat, DPJP dan kewenangan klinis, jenis penunjang, wewenang Billing serta pemisahan pengaju dan peninjau jurnal.
- API membaca data dalam satu transaksi PostgreSQL `REPEATABLE READ` dengan batas delapan detik dan mencatat audit `workspace.tasks.read`. Kegagalan pembacaan tidak menghasilkan angka nol. Tidak ada tabel pesan atau status baca tambahan. Sumber yang telah dibukukan atau dibalik mengikuti tautan ke jurnal dan entri buku besar.
- Respons `as_of` dan `items` memuat satu baris per jenis dengan `key`, `count`, waktu pembaruan terakhir `updated_at` dan, bila tersedia, `target_id`. Web membentuk tautan dari daftar rute lokal. Satu sasaran yang valid dapat dibuka langsung. Kelompok dengan lebih dari satu pekerjaan membuka daftar. Pembukaan detail tetap memeriksa akses di modul asal.
- Lonceng dan panel Ringkasan berbagi data selama sesi aktif. Web menyegarkan saat dibuka, setiap 60 detik selama tab terlihat dan ketika pengguna kembali. Data tidak disimpan dalam cache peramban. Hasil penunjang dihitung sekali per order untuk kunjungan DPJP yang masih terbuka. Revisi memperbarui kelompok yang sama. Komunikasi kritis dan tindak lanjut sesudah penutupan tetap berada di alur klinis masing-masing.

## 3. Pelayanan klinis

**Pengisian tarif.** [RME](../contracts/openapi/t07-orders.yaml) dapat meminta pratinjau melalui `GET /api/v1/emr/orders/{id}/procedure-tariffs?occurred_at=…`. Jika ada satu tarif berlaku yang cocok dengan layanan dan konteks pembayaran, `auto_tariff` berisi pilihan serta nilai dan token pemeriksaan. Saat konfirmasi otomatis, klien mengirim waktu yang sama, `tariff_id` dan `auto_tariff_token` ke perintah pelaksanaan. Server memeriksa ulang pilihan. Konflik 409 mewajibkan pemuatan dan peninjauan ulang. Pemilihan manual serta penundaan tarif ke Billing tetap tersedia.

Untuk [penunjang](../contracts/openapi/t09.yaml) dan [farmasi](../contracts/openapi/t10.yaml), web memeriksa `base_tariff_eligible`, tanggal referensi `priced_on` dan kelengkapan pilihan. Pemilihan awal dibatasi pada rawat jalan umum tanpa penjamin khusus, kontrak atau kelas, satu tarif cocok dan tanggal layanan yang sesuai. Rilis pertama dan serah obat aktual tetap melalui validasi server. Membaca tarif tidak menghasilkan tagihan atau mutasi persediaan.

![Asesmen perawat dan pemeriksaan dokter dapat menghasilkan order lab, radiologi atau resep. Akhir kunjungan menghubungkan tindak lanjut klinis, billing dan pengiriman SATUSEHAT.](referensi-flowchart/03-pelayanan-klinis.png)

**T14.** Halaman `/care/encounters/[id]` merekam asuhan naratif. RME di `/emr/encounters/[id]` menampilkan dokumen, hasil penunjang dan asuhan sesuai kewenangan. Order yang dikirim membuat tugas untuk unit tujuan. Saat rilis hasil pertama, Diagnostics merangkai bukti pelaksanaan, publikasi hasil, pembaruan tugas dan biaya dalam satu transaksi. Saat penyerahan obat, Pharmacy merangkai verifikasi, mutasi stok Supply, biaya dan pembaruan tugas dalam satu transaksi. Jika salah satu penulisan wajib gagal, seluruh transaksi dibatalkan. Pemberian obat kepada pasien memiliki catatan eMAR tersendiri.

**Rancangan.** Tambahkan data terstruktur keluhan, observasi/TTV bersatuan, waktu kejadian dan riwayat alergi pada kontrak Care, berikut versi dan pencatat. RME membaca hasil asesmen dan menyediakan rekonsiliasi dokter. Pertahankan pembacaan catatan naratif lama saat skema baru mulai dipakai. Form order menggunakan pasien dan kunjungan aktif serta menampilkan hasil yang telah dirilis. Penutupan klinis rawat jalan membutuhkan kontrak baru dengan pemeriksaan kewenangan DPJP, dokumen final, hasil kritis dan petugas penanggung jawab tindak lanjut. Penyelesaian administrasi yang sudah ada di Frontdesk tetap dicatat tersendiri. Untuk IGD/rawat inap, gunakan kembali disposisi dan status keluar fisik pada episode.

**Asesmen dan selesai klinis rawat jalan.** Care menyimpan asesmen terstruktur bersama catatan dan waktu pengukuran pada `care.notes`. Dokter yang masih berwenang membaca asesmen final beserta addendum. RME menerima permintaan tinjauan melalui `GET /api/v1/emr/encounters/{id}/completion` dan konfirmasi melalui POST pada path yang sama. Tinjauan menyertakan versi identitas dan kunjungan, dokumen, order, task, hasil dan hasil kritis. Server memeriksa ulang hash tinjauan di transaksi, mengikat dokumen final serta menyimpan snapshot dan penanggung jawab sekali per kunjungan. Data sumber yang berubah meminta tinjauan ulang. Hasil penunjang dan addendum sesudah selesai tetap dapat dicatat, dan panel menampilkan perubahan setelah snapshot.

**Bukti tindakan poli.** RME mencatat pelaksanaan dari order tindakan tersubmit untuk DPJP dengan kewenangan dan consent yang masih berlaku. Task RME maju sampai selesai bersama bukti pelaksanaan yang immutable. Jika tarif dipilih, Revenue menangkap charge dalam transaksi yang sama. Jika tarif tertunda, petugas Billing mencocokkan pasien dan memilih tarif yang berlaku pada waktu tindakan melalui daftar biaya tertunda. Ikatan charge tersimpan terpisah dan unik per bukti. Sumber `care.procedure` memiliki satu bukti untuk satu order. Billing memeriksa ulang bukti, pasien, jumlah, waktu dan charge sebelum memasukkannya ke invoice. Pengulangan dengan kunci yang sama dan kegagalan transaksi mempertahankan satu efek.

**Perpindahan laboratorium dan radiologi.** Order RME menghasilkan task; Diagnostics mengikatnya ke kasus setelah unit menerima order. Untuk task dengan `source_domain` yang cocok dan ID kasus valid, RME menyediakan tautan ke kasus jika akun memiliki `diagnostics.read`. Endpoint Diagnostics tetap memeriksa akses dan konteks sendiri. Dokter tanpa izin tersebut membaca hasil yang telah dirilis pada tab Hasil penunjang sesuai kewenangan RME; penerimaan order saja belum mempublikasikan hasil. Rilis pertama menerbitkan hasil, menyelesaikan task dan membentuk satu charge secara atomik. Amendemen menjaga revisi hasil dan tidak membuat charge kedua, termasuk bila invoice telah dibayar. Hasil yang muncul setelah selesai klinis tetap terikat kunjungan dan ditampilkan sebagai perubahan sesudah snapshot penyelesaian.

Pada kasus penunjang yang telah dirilis dan memiliki charge valid, petugas dengan izin Revenue atau Billing dapat membuka sumber charge atau Billing. Billing tetap mencocokkan pasien dan encounter; tautan tidak menyatakan invoice telah dibuat. Radiologi menyimpan jadwal modality dan status studi atau referensi manual beserta bukti. Status `unavailable` tidak menghasilkan klaim keberadaan citra, akses viewer atau koneksi PACS.

**Perpindahan resep dan farmasi.** Order resep yang diajukan membentuk task RME dan kasus Pharmacy ketika diterima. Dokter pengorder dapat membuka klarifikasi terkait melalui hubungan pelayanan yang diperiksa server. Telaah keselamatan dan reservasi stok memakai referensi Pharmacy dan Supply terkini. Verifikasi mensyaratkan apoteker yang berbeda dari penyiap. Commit penyerahan mencatat issue stok, charge Revenue dan perubahan task dalam satu transaksi; pengulangan dengan kunci yang sama mempertahankan satu efek. Billing memakai charge aktual setelah penyerahan, sementara pemberian kepada pasien tetap merupakan catatan eMAR tersendiri. Intent Finance belum berarti posting buku besar.

**Perpindahan retur farmasi ke Billing.** Retur diteruskan sebagai referensi, bukan transaksi finansial. Lookup kandidat di owner Billing memerlukan `billing.read`, mengambil sumber dari owner Pharmacy, memeriksa fasilitas, pasien kanonis, encounter dan binding charge aktif, serta mencatat audit. Hasil dapat kosong dan belum membuktikan kelayakan kredit. Valuasi owner pada invoice memeriksa kembali sumber dan kuantitas; retur paket memerlukan penilaian manual dan review terpisah. Role `billing_viewer` hanya memiliki `billing.read`; MFA mengikuti kebijakan yang diwajibkan untuk administrator dan perubahan role mencabut sesi aktif. Role `billing_return_maker` dan `billing_return_reviewer` memperoleh izin khusus yang terpisah. Route khusus memvalidasi jenis credit dan identitas retur saat pengajuan dan di bawah lock sebelum keputusan atau replay; owner Billing memeriksa ulang valuasi, identitas serta reviewer yang berbeda. Keduanya tidak memperoleh izin pembayaran atau refund. Antrean Billing membaca referensi retur tanpa keputusan melalui port owner Pharmacy, lalu menggabungkan status pengajuan kredit dan kandidat invoice dalam snapshot yang sama. Daftar berhalaman, dibatasi fasilitas dan diaudit; identitas minimum berupa nomor RM, tanpa rincian klinis. Penolakan kredit mengembalikan retur ke antrean tanpa pengajuan aktif, sedangkan keputusan finansial mengeluarkannya dari daftar. Tidak ada kredit, refund, reversal charge atau perubahan stok akibat pencarian atau navigasi.

**Penyiapan invoice oleh petugas terbatas.** Role `billing_invoice_officer` memakai izin Billing baca dan izin invoice khusus, dengan MFA. Petugas memilih charge dari worklist dan mengambil identitas kanonis terkini melalui konteks sumber owner Billing, terbatas pada data pencocokan pasien dan kunjungan; tidak memerlukan akses MPI umum. Route khusus hanya menerima charge langsung dan menolak invoice paket sebelum penerbitan atau replay. Owner Billing tetap memeriksa identitas, versi, sumber, kunjungan, binding dan audit secara atomik; kunci idempotensi berbagi namespace dengan route sebelumnya. Pembayaran memakai kewenangan terpisah. Petugas invoice dapat mengajukan void draft langsung miliknya; role `billing_invoice_void_reviewer` memutuskan hanya draft langsung yang belum pernah diterbitkan dan harus berbeda dari pembuat invoice serta pengaju. Guard jenis, identitas dan kewenangan berjalan di dalam transaksi sebelum replay, sedangkan mutasi baru mensyaratkan status draft. Antrean scoped menampilkan seluruh void pending per fasilitas sebelum pagination dan mengklasifikasikan kelayakan bagi reviewer; kasus yang memerlukan kewenangan lain tetap terlihat. Status antrean merupakan petunjuk saat dibaca, bukan otorisasi; detail dan keputusan memeriksa kembali sumber, serta pembacaan antrean diaudit. Di bawah lock transaksi, owner menolak pengajuan void pending ganda dan penerbitan selama ada void pending. Binding dilepas hanya pada persetujuan; replay scoped tetap memeriksa pemilik, belum pernah terbit dan jenis sumber.

**Pencarian nomor RM untuk Billing.** Petugas invoice dan kasir memiliki endpoint terpisah sesuai izin aksinya. Nomor RM eksak dikirim dalam body, dipetakan melalui port owner MPI ke identitas kanonis minimum dan tidak dicatat dalam URL atau detail audit. Kecocokan yang ambigu ditolak. Daftar sumber/invoice memfilter seluruh kelompok identitas terkait sebelum pagination; pemilihan sumber dan tindakan keuangan tetap memeriksa versi identitas terkini. Pencarian tidak membuat invoice atau penerimaan.

**Penerimaan tunai dan shift.** Role `billing_cashier` memakai endpoint khusus untuk membuka dan mengajukan penutupan shift sendiri serta menerima tunai bagian pasien dari invoice terbit. Role `billing_shift_reviewer` menyetujui penutupan shift oleh petugas berbeda. Payload dibatasi pada pasien, invoice dan tunai sebelum pemrosesan; owner Billing tetap memeriksa identitas, saldo, waktu, shift serta menyimpan receipt, alokasi dan intent Finance secara atomik. Kunci idempotensi dibagi dengan route Billing lama untuk menjaga satu efek bila akun berubah role. Penerimaan ini tidak mengizinkan deposit, penjamin, digital atau refund. Reviewer berbeda dapat mengembalikan hasil penutupan ke status `recount_pending` dengan alasan; status tersebut tetap mengunci pergerakan tunai dan menjaga keunikan shift aktif. Pemilik menghitung ulang dan mengajukan kembali, dengan expected cash tetap dan validasi ulang total. Riwayat Billing append-only menyimpan snapshot hitung dan keputusan; pembaca berizin dapat melihatnya secara berhalaman dengan audit. Migrasi 58 hanya mengganti guard shift dan mempertahankan guard tabel Billing lain.

**Pengiriman.** Simpan perubahan sumber dan event outbox yang diperlukan dalam transaksi lokal. Worker dapat mengambil kembali event setelah gangguan. Adapter SATUSEHAT yang dikembangkan merakit data dari sumber berwenang, memeriksa prasyarat identitas, mengaitkan revisi lokal dengan ID/versi mitra dan merekonsiliasi hasil. Gunakan tahapan use case mulai pendaftaran Encounter sampai pembaruan akhir serta sumber diagnosis dari RME. Simpan bukti respons sebelum menampilkan status *diterima mitra*. Outbox umum menyimpan metadata minimum.

**Uji pengembangan.** Uji kunjungan tanpa order dan dengan beberapa order paralel. Hasil terlambat serta amendemen harus tetap dapat ditelusuri ke kunjungan dan revisi asal. Ulangi proses rilis dan periksa jumlah biaya. Kontrak sumber tertera di `t07-orders.yaml`, `t09.yaml`, `t10.yaml`, `t14-care.yaml` dan `t14-emar.yaml`.

## 4. Billing, klaim, dan keuangan

![Billing membagi kewajiban pasien dan penjamin, menghubungkan kasir atau proses klaim dengan penerimaan uang, jurnal, buku besar dan laporan.](referensi-flowchart/04-keuangan.png)

**T14.** Billing membentuk invoice dari biaya sah. Sumber yang sudah didukung meliputi hasil penunjang saat rilis pertama, penyerahan obat, dan segmen kamar yang selesai ditempati serta dihitung menurut kebijakan tarif. Invoice membekukan porsi pasien dan penjamin. Porsi tersebut dapat muncul bersamaan. Penerimaan tunai memerlukan shift aktif dan menghasilkan bukti penerimaan serta alokasi ke tagihan bila relevan. Nilai *accepted* pada klaim bersumber dari respons terdokumentasi. Rekonsiliasi pembayaran memakai bukti penerimaan penjamin dan dapat meninggalkan sisa piutang.

**Pemilihan sumber klaim.** Petugas berizin dapat memilih pasien melalui MPI pada layar Klaim dan melihat invoice terbit yang difilter di server berdasarkan kelompok identitas pasien. Pilihan invoice dibaca ulang dari owner Billing dan diperiksa terhadap pasien serta versi identitas sebelum form pembentukan kasus dibuka. ID invoice manual tetap didukung. Pembayaran pasien dan penjamin memakai alokasi masing-masing; settlement klaim berdasarkan receipt penjamin. `paid` pada klaim menunjukkan nilai accepted telah direkonsiliasi, sedangkan saldo invoice pasien dan penjamin tetap diperhitungkan terpisah.

**Antrean penelaahan Finance.** `/revenue/accounting` menyajikan dua daftar berhalaman secara terpisah: `GET /finance/intents` untuk charge dan pembalikan serta `GET /finance/settlements` untuk penerimaan dan koreksi. Rincian mempertahankan akun dan nilai pada snapshot sumber, serta menautkan charge atau invoice bila ID dan izin tujuan sesuai. Pembacaan masing-masing daftar dan detail mencatat audit dengan identitas aktor, fasilitas dan objek minimum tanpa nominal atau data pasien; kegagalan audit menghentikan pembacaan. Kedua endpoint belum memberikan total maupun `has_more`, sehingga jumlah pada satu halaman tidak menyatakan total antrean. Antrean ini read-only; `native_pending` bukan status posting GL atau delivery ERP.

**Fondasi master COA.** Finance memiliki katalog akun per fasilitas melalui `/finance/accounts`, dengan kategori, saldo normal yang dipilih secara eksplisit, versi dan review independen. Draft dapat diajukan, dikembalikan reviewer untuk koreksi, disetujui, lalu dinonaktifkan dengan alasan. Perubahan akun, histori tiap versi dan audit disimpan bersama; database mempertahankan kode unik dan membatasi perubahan atau penghapusan. Validasi COA berlaku saat aktivasi mapping dan pemeriksaan baris jurnal. Migrasi tidak mengubah mapping atau snapshot intent yang sudah ada. Keputusan pemilik GL, struktur COA resmi, integrasi mapping, periode dan posting mengikuti T19. Acuan kontrak: `contracts/openapi/t19-coa.yaml`, [ADR-0014](adr/0014-t19-coa-foundation.md).

**Pemeriksaan mapping terhadap COA.** Pemeriksaan baca saja menampilkan akun dan alasan ketidaksesuaian. Migrasi 89 juga memeriksa kategori, saldo normal, fasilitas dan status saat aktivasi, pencatatan alokasi nonnol dan pembukuan. Snapshot lama dipertahankan. Lihat [panduan COA](PANDUAN-COA-ALURAYA.md).

**Keputusan pemilik buku besar.** Setiap fasilitas memilih Aluraya native atau ERP melalui persetujuan independen. Hanya keputusan native yang sudah disetujui yang dapat digunakan untuk pembukuan. Pengiriman ERP belum tersedia.

**Ikatan pemilik.** Perintah pembukuan mengunci keputusan pemilik, menyimpan ikatan dan entri dalam satu transaksi. Adanya ikatan mencegah pembukaan kembali keputusan tersebut.

**Fondasi Cash & Bank.** Master per fasilitas dan catatan saldo awal mengikuti draft, pengajuan, review independen, versi dan audit. COA aset bersaldo normal debit diperiksa pada transaksi terkait; data rekening dibatasi nama bank dan empat digit terakhir. Ini belum membuat jurnal, saldo berjalan atau integrasi bank. Keputusan: [ADR-0029](adr/0029-t19-cash-bank-foundation.md).

**Kaitan penerimaan tunai ke kas.** Finance memilih master kas aktif untuk receipt invoice tunai yang sesuai dengan sumber Billing dan snapshot akun settlement. Kaitan dibatasi satu aktif per settlement, diaudit dan dapat dibatalkan reviewer berbeda; daftar menautkan ke sumber/jurnal bila tersedia. Penerimaan bruto bukan saldo atau bukti bank; refund, deposit dan digital ditangani terpisah. Keputusan: [ADR-0030](adr/0030-t19-cash-bank-receipt-link.md).

**Kaitan refund tunai dan aktivitas kas parsial.** Refund invoice langsung yang terkonfirmasi dapat ditautkan berdasarkan bukti ke kas pengeluaran dengan validasi sumber Billing, snapshot settlement/COA, idempotensi dan pembatalan independen. Daftar kaitan aktif penerimaan dan refund dibaca pada satu snapshot, per halaman, tanpa saldo atau jumlah bersih. Keputusan: [ADR-0031](adr/0031-t19-cash-refund-link.md).

**Cutoff saldo awal kas.** Penetapan waktu eksplisit yang ditinjau secara independen direferensikan oleh klasifikasi aktivitas dalam snapshot yang sama. Tepat pada cutoff termasuk pada/setelah. Ini belum membuktikan cakupan saldo awal atau menghasilkan saldo/posting. Keputusan: [ADR-0032](adr/0032-t19-cash-opening-cutoff.md).

**Pemeriksaan cakupan sumber kas.** Ringkasan dan halaman dibaca pada satu snapshot, berdasarkan settlement tunai yang snapshot kode COA-nya cocok; status membedakan kaitan, sumber tidak didukung dan ketidaksesuaian sumber. Cutoff hanya memberi relasi waktu, dan kode COA tidak membuktikan kas tujuan. Keputusan: [ADR-0033](adr/0033-t19-cash-source-coverage.md).

**Kaitan deposit tunai.** Guard sumber, daftar kandidat dan activity mengenali penerimaan deposit tunai serta refund terkait, dengan pemeriksaan alokasi jika refund ke invoice dari deposit. Penerapan deposit ke invoice tidak menambah penerimaan kas. Keputusan: [ADR-0034](adr/0034-t19-cash-deposit-links.md).

**Kaitan digital ke rekening bank.** Penerimaan dan refund digital terkonfirmasi dapat ditautkan secara eksplisit berdasarkan bukti ke master bank, dengan pemeriksaan sumber Billing, bukti provider dan snapshot akun bank. Cutoff kas tidak berlaku bagi bank dan hasil bukan settlement atau rekonsiliasi bank. Keputusan: [ADR-0035](adr/0035-t19-bank-digital-links.md).

**Cutoff saldo awal rekening bank.** Rekening aktif menggunakan lifecycle cutoff yang ditinjau; klasifikasi berdasarkan waktu kejadian provider dan bukan waktu mutasi rekening koran. Tidak ada saldo, posting, atau rekonsiliasi otomatis. Keputusan: [ADR-0036](adr/0036-t19-bank-opening-cutoff.md).

**Bukti mutasi rekening koran manual.** Baris per rekening mempunyai review independen dan kaitan opsional satu-ke-satu ke sumber digital searah dan senilai. Foreign key mengunci pembatalan kaitan selama bukti aktif; pencabutan beralasan melepas kunci dengan histori. Ini bukan verifikasi live bank, saldo atau posting. Keputusan: [ADR-0037](adr/0037-t19-bank-statement-evidence.md).

**Antrean rekonsiliasi bank.** Ringkasan dan halaman satu snapshot membedakan bukti dengan/tanpa kaitan sesuai status dan kaitan aktif tanpa bukti. Laporan hanya mencakup sumber lokal yang ada, bukan kelengkapan atau saldo. Keputusan: [ADR-0038](adr/0038-t19-bank-reconciliation-worklist.md).

**Pencocokan bank gabungan.** Bukti mutasi disetujui tanpa kaitan dapat dikaitkan ke grup 2–50 sumber digital searah dengan jumlah tepat. Klaim universal dan foreign key menjaga satu pemakaian sumber lintas pencocokan tunggal/grup serta lifecycle pembatalan; antrean menyajikan status grup. Tidak menyatakan settlement bank atau posting. Keputusan: [ADR-0039](adr/0039-t19-bank-batch-match.md).

**Biaya provider grup penerimaan.** Grup dapat menyimpan biaya eksplisit dan snapshot COA beban dengan bukti, sehingga bruto dikurangi biaya sama dengan nominal mutasi. Persetujuan grup menghasilkan sumber jurnal yang dibukukan secara terpisah. Lihat [ADR-0040](adr/0040-t19-bank-provider-fee.md).

**Buku besar native.** Entri dan pembalikan memiliki identitas terpisah serta tidak dapat ditimpa. Status review jurnal dan rekaman sumber tetap utuh. Rekonsiliasi memakai ID entri dan pembalikan untuk membedakan status dibukukan, dibalik dan menunggu pembukuan.

**Pembukuan.** `POST /api/v1/finance/journals/{id}/post` menerima versi dan kunci permintaan. Identitas sesi diverifikasi ulang di transaksi. Pemeriksaan mencakup kewenangan, pemisahan tugas, pemilik, periode, tanggal WIB, akun dan sumber. Fungsi PostgreSQL membentuk entri dari jurnal yang disetujui dan menulis ikatan, bukti permintaan serta audit secara atomik. Peran runtime tidak memiliki hak tulis langsung ke tabel ledger.

**Pembalikan native.** Entri baru merujuk entri asal, mempertahankan akun serta dimensi dan menukar debit dengan kredit. Pembalikan mengikuti tanggal dan periode yang disetujui. Sistem memeriksa referensi koreksi dari Billing untuk mencegah koreksi ganda atas biaya atau penyesuaian paket.

**Rekonsiliasi teknis per entri.** Rincian ledger dapat memeriksa hubungan dan nilai historis entri, jurnal/sumber, ikatan pemilik, periode serta pembalikan terkait pada snapshot konsisten dengan audit gagal-tertutup. Tidak adanya pembalikan adalah tidak berlaku; periode pembalikan diperiksa sendiri, dan perubahan status akun setelah pencatatan tidak otomatis merusak kecocokan historis. Pemeriksaan tidak membuktikan kelengkapan fasilitas, saldo atau rekonsiliasi kas/bank/ERP. Keputusan: [ADR-0024](adr/0024-t19-ledger-reconciliation.md).

**Rekonsiliasi struktural fasilitas.** Ringkasan sumber `native_pending` membedakan progres normal dari temuan hubungan data; pencarian temuan memindai balik jurnal, entri native, ikatan native dan pembalikan. Jumlah merupakan seluruh cakupan fasilitas, bukan halaman, dan satu objek dapat menghasilkan beberapa temuan. Ikatan ERP tidak dinyatakan sebagai entri native yang hilang. Counts, halaman dan audit dibaca dalam satu snapshot; rincian nominal dan snapshot tetap ditelaah melalui pemeriksaan per entri. Ini bukan saldo, kelengkapan seluruh transaksi atau rekonsiliasi kas/bank/ERP. Keputusan: [ADR-0025](adr/0025-t19-facility-ledger-reconciliation.md).

**Mutasi akun per periode.** Laporan baca saja mengelompokkan debit/kredit entri dan pembalikan secara terpisah menurut akun pada periode masing-masing, dengan jumlah presisi numeric untuk seluruh periode dan rincian baris berhalaman. Metadata nama/status akun adalah kondisi katalog saat ini. Data yang tidak valid menggagalkan laporan; snapshot dan audit dicatat untuk setiap permintaan. Mutasi bukan saldo awal/akhir atau laporan resmi dan tidak mencakup ERP, kas/bank maupun kelengkapan fasilitas. Keputusan: [ADR-0026](adr/0026-t19-account-movements.md).

**Peran Finance.** Izin efektif mengendalikan menu dan API. Pembaca, pembuat, pemeriksa dan petugas pembukuan memerlukan MFA. Perintah posting dan pembalikan memerlukan peran khusus pada fasilitas yang sama. Lihat [panduan peran](PANDUAN-ROLE-FINANCE.md).

**Usulan pembalikan native.** Petugas menyiapkan usulan beralasan dari entri ledger dan reviewer berbeda menelaah; setiap versi memiliki histori dan audit. Persetujuan belum mengeksekusi reversal atau mengubah sumber, jurnal dan ikatan. Kondisi periode dan akun dapat berubah setelah review dan wajib diperiksa lagi secara atomik saat petugas melaksanakan pembalikan. Keputusan: [ADR-0027](adr/0027-t19-reversal-proposals.md).

**Pelaksanaan usulan pembalikan.** `POST /api/v1/finance/reversal-proposals/{id}/execute` mengeksekusi usulan yang telah disetujui. Validasi ulang pemilik, periode, versi dan akun mendahului pencatatan pembalikan, bukti pelaksanaan dan audit dalam satu transaksi. Lihat [kontrak API](../contracts/openapi/t19-native-ledger.yaml).

**Kalender periode Finance.** Tanggal awal dan akhir mengikuti kalender WIB dan bersifat inklusif. Periode terbuka dan tertutup berbagi batasan non-overlap per fasilitas. Pembatalan memeriksa jurnal, pekerjaan aset, permintaan tutup buku dan pembalikan terkait. Laporan neraca saldo dan arus kas menggunakan filter `status=reportable` untuk kedua status. Pemilihan periode saat mencatat jurnal dan pembalikan hanya memuat periode terbuka.

**Tutup buku dan pembukaan kembali · migrasi 000101.** [Kontrak kalender](../contracts/openapi/t19-periods.yaml) menyediakan `book-check`, pengajuan, pengembalian dan persetujuan untuk kedua arah. Selama menunggu, status asal tetap berlaku. Setiap perubahan memeriksa fasilitas, izin, MFA, pemisahan pengaju dan pemeriksa, versi, alasan dan status. Persetujuan kalender dan perubahan status buku memakai kunci transaksi per fasilitas lalu mengunci baris periode. Pemrosesan jurnal, aset dan pembalikan juga memeriksa baris periode terbuka. Persetujuan penutupan diproses sesudah tanggal akhir WIB dan dari periode yang paling lama. Urutan pembukaan kembali dibalik untuk menjaga saldo bawaan.

**Pemeriksaan sebelum perubahan.** Sistem memeriksa pemilik native, validitas dokumen buku besar, keseimbangan neraca saldo, jurnal tertunda, sumber tanpa jurnal, usulan pembalikan, dokumen pemasok dan aset serta penyusutan. Tanggal akuntansi dipakai untuk jurnal. Bagi sumber tanpa jurnal, tanggal sumber mengikuti waktu pencatatan biaya atau waktu transaksi penyelesaian. Pengajuan dan persetujuan menghitung ulang kondisi dan membandingkan sidik ringkasan saldo, jumlah dokumen, pemilik native dan identitas periode. Pemeriksa dapat mengembalikan permintaan yang sudah berubah. Keputusan dicatat dalam `finance.period_history` dan audit bersama perubahan periode. Penguncian tidak membuat jurnal alokasi laba atau mengubah bukti asal.

**Aset tetap · migrasi 000100.** Dokumen `asset_opening` dan `asset_depreciation` yang disetujui menghasilkan sumber nonkas sekali per dokumen melalui `finance.settlement_intents`. Tanggal jurnal terikat tanggal dokumen. Tampilan jadwal menghitung nilai buku dari entri yang sudah dibukukan dan mengusulkan penyusutan garis lurus berikutnya dengan presisi empat desimal. Akun yang masih dipakai dilindungi dan jurnal aset tidak dapat dibalik terpisah. Lihat [kontrak aset](../contracts/openapi/t19-fixed-assets.yaml).

**Arus kas dan umur utang.** [Dua laporan](../contracts/openapi/t19-cash-flow-and-supplier-aging.yaml) menggunakan sumber berbeda. Arus kas menggunakan dimensi kas atau bank dari baris buku besar tervalidasi, menetralkan transfer internal per dokumen dan memasukkan pembalikan pada tanggalnya sendiri. Umur utang merekonstruksi persetujuan faktur, pembayaran dan nota kredit pada batas akhir hari WIB serta memisahkan saldo yang ditahan. Laporan ini tidak melakukan posting. Notifikasi mengikuti jadwal penyusutan, pengajuan aset, dokumen pemasok dan permintaan perubahan status buku yang perlu ditelaah.

**Jurnal draft dari intent.** Finance dapat membentuk draft dari satu intent charge/pembalikan atau settlement, dengan periode terbuka, tanggal akuntansi yang dipilih, alasan dan bukti. Baris debit/kredit bernilai positif bersumber dari intent dan mengikat snapshot akun aktif serta versi periode. Sumber dan baris disimpan immutable; indeks unik mencegah lebih dari satu jurnal aktif per sumber; status cancelled dan withdrawn tidak lagi mengikat sumber. Perubahan, review independen, pengembalian dan pembatalan draft memiliki histori/audit. Pembuatan jurnal dan pembatalan periode memakai urutan lock yang sama; periode tidak dapat dibatalkan selama dirujuk jurnal aktif. Jurnal approved dapat dimintakan penarikan dan diputuskan reviewer berbeda; status withdraw_pending tetap mengikat sumber dan periode, sedangkan withdrawn melepas keduanya. Riwayat, audit dan bukti review awal tetap terjaga. Tahap review tetap terpisah dari bukti pembukuan dan status sumber. Kontrak: `contracts/openapi/t19-journals.yaml`, [ADR-0016](adr/0016-t19-journal-preparation.md), [ADR-0017](adr/0017-t19-journal-withdrawal.md).

**Penelusuran sumber ke jurnal.** Rincian intent charge atau settlement membaca jurnal aktif langsung berdasarkan jenis, ID sumber dan fasilitas melalui `GET /api/v1/finance/sources/{kind}/{id}/journal`, bukan menyimpulkan dari halaman daftar jurnal. Respons menyertakan waktu pemeriksaan dan identitas serta status jurnal aktif jika ada; pembacaan dicatat dalam audit dan gagal tertutup jika audit tidak tersimpan. Status `draft`, `submitted`, `approved` dan `withdraw_pending` mengikat sumber; `cancelled` dan `withdrawn` tidak. Antarmuka memeriksa ulang sebelum membuka jurnal atau menyiapkan draft, dan database tetap menegakkan keunikan jika terjadi perubahan bersamaan. Penelusuran ini bukan posting buku besar. Kontrak: `contracts/openapi/t19-journals.yaml`.

**Antrean rekonsiliasi sumber–jurnal.** Ringkasan baca saja memadukan intent charge dan settlement berstatus `native_pending` dalam fasilitas pengguna. Jumlah berdasarkan kondisi jurnal aktif dihitung dari seluruh sumber fasilitas, sedangkan filter jenis dan status hanya membatasi daftar berhalaman. `cancelled` dan `withdrawn` tidak mengikat sumber; `withdraw_pending` tetap mengikat. Waktu pemeriksaan berlaku untuk satu snapshot database dan audit dicatat pada transaksi yang sama; kondisi dan posisi halaman dapat berubah setelah pembacaan. Akses memerlukan `finance.read`; data identitas pasien dan nominal tidak dimasukkan dalam ringkasan. Pengguna membuka sumber atau jurnal untuk menelaah rincian dan status terkini. Ini tidak membukukan atau menyatakan kelengkapan akuntansi.

**Pemeriksaan teknis pra-posting.** Rincian jurnal menyediakan pemeriksaan baca saja terhadap status, intent/snapshot, tanggal dan periode terbuka, akun aktif beserta versi/snapshot, dan keseimbangan baris terhadap sumber. Pembacaan memakai snapshot database konsisten dan audit; hasil memuat waktu serta versi jurnal, dapat dijalankan ulang, dan bukan otorisasi posting atau validasi kebijakan Finance. Tidak mengubah jurnal atau intent. Keputusan: [ADR-0018](adr/0018-t19-journal-precheck.md).

**Rancangan.** Dari `/billing/invoices/[id]`, bawa ID invoice ke aksi **Siapkan klaim** atau **Buka kasus**. Gunakan konteks terbaru dari `GET /api/v1/revenue/billing/invoices/{id}/context` dan kontrak kasus `/api/v1/revenue/claims/cases`. Server memeriksa status invoice, porsi penjamin, pasien dan profil yang sesuai. Untuk menambah biaya tindakan poli, tetapkan modul pencatat pelaksanaan, tindakan/komponen unik, waktu serta aturan koreksi sebelum menghubungkannya ke Revenue. Gunakan kunci sumber unik untuk mencegah biaya ganda.

| Bagian gambar | Bukti pada baseline | Target pengembangan |
| --- | --- | --- |
| Pembayaran dan kuitansi | Receipt dan alokasi tercatat untuk penerimaan terkonfirmasi. Hasil digital yang belum pasti masuk rekonsiliasi. | Aktifkan kanal digital I05 sesuai kapabilitas provider dan uji callback berulang, refund dan settlement. |
| Coding, grouping, verifikasi dan sengketa | Kasus, hasil grouper manual, versi paket, bukti handoff dan respons terdokumentasi. | Hubungkan E-Klaim/grouper melalui I03. Untuk sengketa, sediakan PIC, alasan, bukti dan riwayat pengajuan. Rekonsiliasi uang mengikuti transaksi Billing. |
| Jurnal, COA, buku besar dan laporan | Jurnal yang disetujui dapat dibukukan oleh petugas terpisah dengan MFA bila Aluraya menjadi pemilik buku besar. | Telusuri ID entri, pembalikan, jurnal dan sumber. Neraca saldo memakai pembukuan native. Umur piutang berasal dari Billing. Penutupan periode mengunci pencatatan baru. Pengiriman ke ERP belum tersedia. |

**Uji pengembangan.** Dari satu invoice dengan dua pembayar, catat pembayaran pasien dan kasus penjamin. Ulangi permintaan, lanjutkan dengan penerimaan sebagian dan telusuri setiap saldo ke sumbernya. Pada T19, verifikasi posting ganda, periode tertutup dan koreksi sebelum laporan diterbitkan. Kontrak saat ini ada di `t11-billing.yaml`, `t11-claims.yaml`, serta komposisi `backend/internal/app/billing_claims.go`.

## Urutan implementasi

1. **Navigasi dan tautan kontekstual.** Mulai dari loket, antrean per profesi, pintasan Lab/Radiologi, IGD ke admisi, dan invoice ke klaim. Gunakan rute dan kontrak yang sudah tersedia. Perluas allowlist proxy hanya untuk rute yang disepakati.
2. **Kontrak baru untuk celah data.** Spesifikasikan ringkasan kunjungan, asesmen terstruktur, penyelesaian klinis rawat jalan dan bukti tindakan poli. Uji izin lintas unit, data lama, versi yang berubah dan pengulangan permintaan sebelum memindahkan formulir ke kontrak baru. T15 dapat memakai pola order/hasil untuk penunjang khusus.
3. **Integrasi dan keuangan.** Uji I01, I02, I03 dan I05 per fasilitas serta lingkungan. T19 menyelesaikan akuntansi sesuai dependensi T05/T08/T11/T18. Penerimaan oleh unit RS, T17 untuk operasional rawat inap, serta bukti rekonsiliasi dan pemulihan menjadi bagian keputusan penggunaan operasional.

### Laporan dan pemeriksaan setelah pembukuan

Neraca saldo menghitung mutasi dan saldo kumulatif dari entri beserta pembalikan, termasuk pemeriksaan sumber dan keseimbangan pada satu snapshot PostgreSQL. Umur piutang memakai saldo Billing saat ini. Kas & Bank menampilkan saldo dari sumber yang tertaut dan dibukukan sejak cutoff. Pratinjau alokasi penjamin membaca bukti mutasi serta kelayakan invoice pada satu snapshot, tanpa membuat pembayaran. Klasifikasi stok unit meninjau jumlah neto setelah retur melalui persetujuan terpisah. Lihat [batas integrasi dan prosedur uji](AUDIT-INTEGRASI-AKUNTANSI-ALURAYA.md).

### Transfer penjamin dan biaya penyedia

- Finance memiliki mutasi, pengajuan dan pemeriksaan transfer. PostgreSQL menjamin pemakaian tunggal satu mutasi lintas grup digital dan pengajuan penjamin. Penolakan melepaskan mutasi. Konfirmasi mempertahankan kaitan ke mutasi yang disetujui.
- Pratinjau memanggil `PayerInvoices`. Saat konfirmasi, `PayerBankReceiver` memeriksa ulang faktur, penjamin, reservasi pembayaran dan paket klaim dengan kunci transaksi Billing. Persetujuan memakai sesi MFA petugas lain. Kunci permintaan terikat pada fasilitas, petugas dan isi permintaan.
- Billing menghasilkan satu pembayaran `bank_transfer` per invoice, alokasi, kuitansi, referensi MPI, audit dan peristiwa outbox. Finance memakai waktu penerimaan aktual dan mapping piutang historis untuk sumber `bank_receipt`. Semua keluaran harus cocok sebelum transaksi dapat disimpan. Kegagalan satu baris menggagalkan pengajuan persetujuan seluruhnya.
- Grup penerimaan digital berbiaya menghasilkan satu sumber `provider_fee` saat disetujui. Waktunya mengikuti persetujuan grup. Jurnal biaya menjalani alur pembukuan yang sama seperti sumber lainnya. Pengurangan saldo tertaut mensyaratkan seluruh penerimaan terkait dan biaya memenuhi cutoff serta dibukukan tanpa pembalikan.
- [Kontrak transfer](../contracts/openapi/t19-payer-remittances.yaml) dan [kontrak grup digital](../contracts/openapi/t19-bank-statement-groups.yaml) menjelaskan batas akses dan respons. Pencatatan menggunakan bukti manual tanpa instruksi pemindahan dana ke bank atau perubahan otomatis keputusan klaim.

### Valuasi persediaan dan harga pokok

- [Migrasi 96](../migrations/000096_inventory_valuations.up.sql) mencatat urutan mutasi Supply di `supply.valuation_order` di bawah kunci transaksi fasilitas. Mutasi lama diurutkan menurut waktu pencatatan. Saat waktunya sama, saldo awal dan penerimaan mendahului mutasi lain, retur berada terakhir dan ID menjadi pembeda akhir. Mutasi transfer internal dan jumlah nol dikecualikan.
- Satu batch per fasilitas memiliki satu saldo kuantitas dan nilai lintas lokasi. `finance.inventory_cost_basis` memerlukan persetujuan mutasi sebelumnya. Saldo awal, penerimaan dan penyesuaian positif menggunakan total bukti. Pengeluaran menggunakan nilai tercatat sebelumnya dikali jumlah keluar dibagi kuantitas sebelumnya. Pembulatan dilakukan sekali ke empat desimal pada total mutasi.
- Retur merujuk pengeluaran yang disetujui dalam batch dan domain yang sama. Nilai retur baru sama dengan biaya asal prorata untuk jumlah kumulatif yang dikembalikan, dibulatkan, lalu dikurangi nilai retur terdahulu. Batas kuantitas, akun dan dimensi pengeluaran asal diperiksa kembali di database.
- [API Finance](../contracts/openapi/t19-inventory-valuations.yaml) menyediakan daftar, ringkasan, riwayat dan aksi `submit`, `approve`, `return`. Otorisasi menggunakan sesi MFA dan izin fasilitas. Server memeriksa versi, identitas pengaju dan pemeriksa serta kunci permintaan yang terikat ke pelaku, fasilitas dan isi. Riwayat keputusan disimpan per versi.
- [Migrasi 97](../migrations/000097_inventory_journal_sources.up.sql) menghasilkan sumber internal `inventory_cost` dalam transaksi persetujuan bernilai positif. Kunci `supply:inventory_cost:<movement_id>` mencegah duplikasi. Sumber memakai waktu kejadian mutasi dan snapshot akun. Tidak ada pembuatan invoice, utang pemasok, pembayaran atau pembukuan langsung. Nilai otomatis nol tetap memperbarui kuantitas tanpa jurnal.
- Rekonsiliasi memakai jumlah nilai mutasi disetujui bertanda dikurangi debit neto baris `inventory` dari entri native yang terhubung ke sumber tersebut dan akun persediaan yang sama. Ringkasan berlaku untuk seluruh fasilitas lintas periode dan terpisah dari filter daftar. Pembalikan langsung diblokir untuk menjaga kesesuaian dengan subbuku. Batas operasional dijelaskan di [panduan petugas](PANDUAN-VALUASI-PERSEDIAAN.md).

### Pengadaan dan pencocokan tiga dokumen

```mermaid
flowchart LR
  CC[Pagu tahunan per pusat biaya] --> PR[Cadangan permintaan]
  PR --> Q[Perbandingan penawaran]
  Q --> W[Pemilihan pemasok]
  W --> A[Pemasok dan PO]
  A --> B{Persetujuan terpisah}
  B --> C[Penerimaan parsial]
  C --> D[Mutasi dan valuasi stok]
  C --> E[Kartu aset per serial]
  D --> F[Faktur sesuai PO dan penerimaan]
  E --> F
  F --> G[Utang pemasok]
  G --> R[Retur persediaan dan penahanan saldo]
  R --> V[Valuasi retur]
  V --> N[Nota kredit pemasok]
  N --> G
  V --> J
  N --> J
  G --> H[Pembayaran kas atau bank]
  H --> I[Pencocokan bukti bank atau kas]
  D --> J[Sumber jurnal]
  E --> J
  G --> J
  I --> J
  J --> K[Persetujuan dan pembukuan independen]
```

- [Perencanaan](../contracts/openapi/t18-planning.yaml) memakai `supply.purchase_budget_summary` untuk memisahkan cadangan, komitmen dan penerimaan bruto per pusat biaya dan tahun WIB. `requisition_id` unik menautkan permintaan ke PO. Pemeriksaan saldo dan pemilihan penawaran berjalan di bawah kunci fasilitas. PO langsung tidak memiliki tautan permintaan.
- [Retur](PANDUAN-ANGGARAN-DAN-RETUR.md) memakai `supply.purchase_returns` dan satu mutasi negatif `supply.purchase_return` saat persetujuan. Valuasi mendebit akun penampung faktur dan mengkredit persediaan. Dokumen `supplier_credit` memerlukan valuasi yang disetujui, mendebit utang dan mengkredit penampung. Satu retur hanya memiliki satu nota aktif. Sumber jurnal lahir saat persetujuan dan mengikuti alur posting yang sudah ada.
- `finance.supplier_balances` menghitung sisa utang dari pembayaran serta kredit yang disetujui. Saldo tersedia menahan pembayaran yang masih diperiksa dan nilai retur yang belum dikreditkan tepat sekali. Umur utang mengikuti waktu persetujuan hingga akhir hari WIB. Daftar penghalang tutup buku mencakup retur yang belum diselesaikan. Retur dan pembayaran di Jejak pengadaan berlaku untuk seluruh faktur.
- [Supply](../contracts/openapi/t18-procurement.yaml) memiliki master pemasok, PO, baris dan penerimaan. Dalam satu transaksi fasilitas, layanan memeriksa versi, kewenangan dan sisa PO di bawah kunci stok. Penerimaan persediaan menghasilkan mutasi `supply.purchase` dengan ID yang sama. Aset memiliki ID penerimaan sendiri dan satu serial yang tidak boleh masuk stok. Pengulangan perintah dengan kunci yang sama mengembalikan hasil tersimpan.
- [Migrasi 102](../migrations/000102_purchase_orders.up.sql) menyediakan tampilan baca `supply.procurement_receipts`. [Migrasi 103](../migrations/000103_fixed_asset_purchases.up.sql) memakai `asset_opening` dengan `receipt_id` untuk pembelian, mendebit aset dan mengkredit `purchase_clearing`. Penyusutan memakai jadwal yang sama dengan aset lama. Penguncian kalender mencegah penerimaan dalam periode tertutup dan menahan penutupan selama penerimaan belum diakui.
- [Migrasi 104](../migrations/000104_procurement_matching.up.sql) menghubungkan klaim faktur ke valuasi stok atau kartu aset dengan kunci asing. Kolom API `movement_ids` memuat ID mutasi stok atau ID penerimaan aset. Nominal, identitas pemasok dan akun penampung wajib cocok. Alur manual untuk data tanpa PO tetap terpisah. [Migrasi 105](../migrations/000105_supply_roles.up.sql) menambah dua peran tanpa mengubah penugasan akun.
- [Jejak pengadaan](../contracts/openapi/t19-supplier-documents.yaml) membaca `GET /api/v1/finance/procurement` untuk satu fasilitas. Satu baris mewakili satu penerimaan. Daftar pembayaran berlaku per faktur. Status cocok memakai pemeriksaan sumber yang sama dengan Kas & Bank. Tautan mutasi membawa ID rekening dan ID mutasi. Entri buku besar ditelusuri dari sumber persetujuan tiap dokumen.
- [Uji lintas modul](../backend/internal/modules/finance/procurement_test.go) dan [SOP pengadaan](PANDUAN-PENGADAAN.md) memeriksa jalur stok serta aset hingga jurnal dan saldo akhir.

### Penerimaan, koreksi harga dan utang pemasok

- [Migrasi 98](../migrations/000098_supplier_documents.up.sql) membuat dokumen pemasok dalam modul Finance. Supply tetap memiliki mutasi fisik. Finance memakai nilai yang disetujui, bukti dan COA dari fasilitas yang sama. [API dokumen pemasok](../contracts/openapi/t19-supplier-documents.yaml) menampilkan daftar dokumen, penerimaan dan sumber dana. Sesi MFA dan izin petugas diperiksa ulang pada keputusan. Pengulangan permintaan terikat pada aktor, fasilitas, kunci dan isi.
- Pengajuan menahan penerimaan melalui `supplier_receipt_claims`. Koreksi hanya dapat memakai penerimaan tanpa PO yang bebas yang belum dipakai valuasi berikutnya. Koreksi tertunda menahan valuasi lanjutan. Persetujuan menghasilkan jurnal sebesar selisih dan memutakhirkan nilai efektif untuk faktur dan biaya berikutnya. Persetujuan awal serta kuantitas fisik tidak diubah.
- Faktur menggabungkan hingga 50 penerimaan penuh dengan satu akun penampung. Nilai saat pengajuan tersimpan bersama identitas mutasi. Pemeriksa tidak dapat mengubah isi. Pengembalian melepaskan penerimaan, sedangkan persetujuan mempertahankan kaitannya. Kode pemasok dan nomor faktur aktif unik per fasilitas sebagai satu pasangan.
- Ketersediaan memperhitungkan pembayaran yang diajukan atau disetujui dan retur yang belum ditolak. Kunci transaksi fasilitas dan baris faktur mencegah dua alokasi melebihi saldo. Untuk bank, `bank_statement_uses` mencegah pemakaian bersamaan oleh pembayaran pemasok, grup dan transfer penjamin. Mutasi harus keluar, bebas kaitan dan disetujui. Referensi, tanggal WIB, nominal dan rekening harus cocok.
- [Migrasi 99](../migrations/000099_supplier_journals.up.sql) menyiapkan sumber `price_correction`, `supplier_invoice` dan `supplier_payment` dalam transaksi persetujuan. Waktu sumber mengikuti pencatatan koreksi, tanggal faktur WIB atau waktu pembayaran. Persetujuan dokumen dan pembukuan jurnal adalah dua langkah terpisah. Sumber tidak menyertakan identitas pasien dan tidak mengubah Billing.
- Ringkasan fasilitas membandingkan sisa faktur disetujui dengan kredit neto baris `supplier_payable` pada jurnal yang dibukukan. Ringkasan persediaan juga memperhitungkan selisih harga disetujui dan pembukuannya. Saldo tertaut memperhitungkan pengeluaran sesuai waktu bukti dan master kas atau bank setelah pembukuan. Lihat [SOP operasional](PANDUAN-UTANG-PEMASOK.md).

### Satu register alat untuk IPSRS, poli dan radiologi

Migrasi 109–111 diterapkan bersama. Alur [SOP-12](PANDUAN-ASET-IPSRS.md) memakai tiga pemilik data.

```mermaid
flowchart TD
    F[Kartu aset disetujui] --> R[Registrasi dan bukti awal]
    F --> GL[Jurnal dan penyusutan Finance]
    R --> V{Pemeriksa independen}
    V -->|Disetujui| A[Periksa lokasi, batch dan tenggat]
    V -->|Ditolak| D[Tidak laik]
    A -->|Memenuhi syarat| S[Periksa interval bersama]
    S --> P[Sesi poli]
    S --> X[Studi radiologi]
    P --> C[Periksa ulang saat layanan dimulai]
    X --> C
    A -->|Jadwal pemeliharaan atau kalibrasi| W[Perintah kerja]
    A -->|Tiket kerusakan| D
    D --> W
    W --> T{Hasil uji}
    T -->|Lulus| V
    T -->|Gagal| D
```

- Finance memiliki kartu pembukaan dan dokumen penyusutan. `supply.equipment_candidates` hanya menyajikan identitas kartu yang disetujui dan belum terikat alat. Kartu dan penyusutannya membaca kondisi operasional melalui ID kartu pembukaan. Tidak ada penyalinan harga ke perintah kerja.
- Supply memiliki identitas alat berseri dan riwayat versi `supply.equipment_events`. Setiap perintah memerlukan izin, kunci idempotensi dan versi yang sesuai. Pemindahan lokasi mempertahankan lokasi awal penerimaan. Fungsi `supply.equipment_independent` menolak pengaju dan semua pelaku pada nomor pekerjaan terkait. Tampilan `supply.equipment_register` menghitung status saat dibaca dan menyediakan ringkasan untuk tugas, tanpa proses harian pengubah status.
- Frontdesk dan Diagnostics memiliki reservasi. Keduanya mengambil kunci transaksi persediaan per fasilitas sebelum membaca ulang syarat. Perubahan jadwal dan kerusakan diserialkan melalui kunci yang sama. Interval awal inklusif dan akhir eksklusif. `supply.equipment_available` memeriksa seluruh interval terhadap tenggat WIB serta waktu mulai pekerjaan. `frontdesk.equipment_schedulable` dan `diagnostics.equipment_issue` memeriksa kedua kalender dan mengecualikan reservasi yang sedang diubah. PostgreSQL memvalidasi kembali saat penyimpanan.
- Pembacaan daftar pemesanan dengan `status=published` mengabaikan sesi terkendala. `equipment=blocked` menampilkan sesi terbit yang belum berakhir dan perlu tindakan petugas. Penggantian alat pada sesi terbit mengikuti mekanisme penangguhan dan penjadwalan ulang booking. Kerusakan tidak membatalkan kunjungan atau mengubah catatan medis secara otomatis.
- Daftar tugas memuat `equipment_due`, `equipment_damaged`, `equipment_review` dan `equipment_blocked` sesuai izin. Rincian IPSRS menunjukkan jumlah jadwal terdampak tanpa identitas pasien. Akses ulang ke sumber tetap memerlukan hak modul tujuan.

Kontrak tersedia untuk [IPSRS](../contracts/openapi/t18-equipment.yaml), [poli](../contracts/openapi/t06-scheduling.yaml), [radiologi](../contracts/openapi/t09.yaml), [aset](../contracts/openapi/t19-fixed-assets.yaml) dan [tugas](../contracts/openapi/platform.yaml).

### SOP-12 · Gudang antarunit dan valuasi persediaan

```mermaid
flowchart TD
    A[Permintaan transfer] --> B{Pemeriksa lain}
    B -->|Tolak| X[Ditutup tanpa mutasi]
    B -->|Kirim| C[Keluar dari asal dan masuk transit]
    C --> D{Petugas selain pengirim}
    D -->|Terima| E[Masuk tujuan]
    D -->|Kembalikan| F[Masuk kembali ke asal]
    C --> G[Proyeksi per barang dan lokasi]
    E --> G
    F --> G
    G -->|Proyeksi sampai batas minimum| H[Usulan pengisian]
    H -->|Konfirmasi dan periksa ulang| I[Permintaan beranggaran]
    I --> J[Penawaran dan PO]
    J --> K[Penerimaan di tujuan terikat]
    K --> G
    L[Saldo acuan dan hitung fisik] --> M{Persetujuan gudang}
    N[Berita acara pemusnahan] --> M
    M -->|Selisih atau pemusnahan| O[Mutasi stok]
    M -->|Selisih nol| P[Riwayat tanpa mutasi]
    O --> G
    O --> Q[Valuasi Finance]
    Q -->|Nilai disetujui di atas nol| R[Sumber jurnal]
    R --> S[Pemeriksaan dan pembukuan]
```

- **Batas modul.** Supply mengelola kuantitas dan bukti. Master menyediakan gudang, Farmasi menangani pemusnahan obat dan Finance memiliki valuasi serta pembukuan. Web membaca data fasilitas dari sesi. Setiap perintah membawa kunci idempotensi dan setiap keputusan atas dokumen terbuka membawa versi. Daftar tugas membaca status dokumen sesuai wewenang tanpa menciptakan transaksi.
- **Migrasi 112.** `supply.transfer_requests` dan `supply.transfer_actions` menyimpan permintaan serta keputusan terpisah. `supply.transfer_register` menyajikan status dan penghalang. Pengiriman mencatat satu `transfer_out`. Penerimaan atau pengembalian mencatat satu `transfer_in` dengan `group_id` yang sama. Stok serial dalam perjalanan tetap dihitung dalam kepemilikan. Pasangan lama tetap pada ledger. Transfer internal tidak masuk perhitungan nilai perolehan.
- **Migrasi 113.** `supply.counts` menyimpan saldo acuan beserta versi saldo, reservasi dan versi batch. `supply.disposals` menyimpan nomor dokumen dan referensi saksi. Penguncian berlaku selama transaksi penyimpanan atau keputusan. Perubahan di antara kedua langkah menggugurkan persetujuan. Persetujuan dengan selisih menghasilkan satu `adjustment` bersumber dari `supply.count`. Pemusnahan menghasilkan satu `destruction` bersumber dari `supply.disposal`. Catatan lama tanpa versi batch perlu ditutup dan dihitung ulang bila masih tertunda.
- **Migrasi 114.** `supply.reorder_rules` unik per fasilitas, barang dan lokasi. `supply.reorder_queue` menghitung stok siap pakai ditambah kiriman layak dan sisa pembelian terikat. Permintaan tanpa PO hanya dihitung pada tahun anggarannya di WIB. PO aktif mengurangi sisa berdasarkan seluruh penerimaan. Permintaan ditolak, PO dibatalkan dan pesanan tanpa ikatan lokasi tidak menambah proyeksi. Bila aturan dan referensi aktif serta proyeksi tidak melebihi minimum, usulan adalah target dikurangi proyeksi. Pemeriksaan ulang saat pengajuan memakai kunci transaksi Supply per fasilitas. Penerimaan di tujuan berbeda ditolak di API dan database.
- **Finance.** Filter `status=corrections` menunjukkan valuasi opname dan pemusnahan gudang yang belum disetujui. Untuk satu mutasi gunakan `movement_id` dan `status=all`. Metadata memuat hasil hitung atau nomor berita acara. Akun lawan mengikuti dimensi `stock_variance` atau `stock_loss`. Pemeriksaan valuasi, sumber jurnal, persetujuan dan pembukuan memakai alur Finance yang sudah ada.

Kontrak terkait meliputi [transfer](../contracts/openapi/t18-transfers.yaml), [kontrol stok](../contracts/openapi/t18-stock-control.yaml), [stok minimum](../contracts/openapi/t18-reorder.yaml), [perencanaan](../contracts/openapi/t18-planning.yaml), [penerimaan](../contracts/openapi/t18-procurement.yaml) dan [valuasi](../contracts/openapi/t19-inventory-valuations.yaml). Lihat [latihan UAT-12B](PANDUAN-GUDANG-ANTARUNIT.md).

### SOP-16 dan SOP-15 · Presensi, payroll dan bank

Migrasi 115–117 mempertahankan pemisahan People dan Finance di dalam aplikasi. Kontrak tersedia untuk [shift dan presensi](../contracts/openapi/t20-attendance.yaml), [penggajian](../contracts/openapi/t20-payroll.yaml) serta [beban dan pembayaran](../contracts/openapi/t19-payroll.yaml). Lihat [panduan UAT-18A](PANDUAN-SDM-PAYROLL.md).

```mermaid
flowchart TD
    A[Staf dan penugasan unit] --> B[Shift disetujui]
    B --> C[Presensi, izin dan lembur diperiksa]
    C --> D[Draf bulanan mengunci presensi]
    D -->|Dikembalikan| C
    D -->|Disahkan| E[Slip terbatas di People]
    E -->|Rekap fasilitas| F[Beban gaji dan utang]
    F --> G[Jurnal beban dibukukan]
    G --> H[Cocokkan pembayaran]
    I[Mutasi bank keluar disetujui] --> H
    H --> J[Jurnal pelunasan dibukukan]
    J --> K[Rekonsiliasi dan arus kas]
    G --> L[Buku besar dan pemeriksaan tutup buku]
    J --> L
```

- **115.** `people.shift_events` menyimpan keputusan secara berurutan. `current_shifts` menyajikan kondisi terbaru dan `payroll_attendance` menandai kelengkapan input. Penulisan presensi dan payroll diserialkan per fasilitas. `payroll_locks` mengunci bulan mulai shift dalam WIB.
- **116.** Peran SDM dan payroll memerlukan verifikasi dua langkah. `payroll_runs` dan `payroll_lines` menyimpan versi rumus, jumlah menit, versi shift, komponen rupiah dan bukti. Permintaan membawa versi terkini dan sidik data input. Perhitungan ulang menggantikan versi aktif tanpa menghapus yang lama. Pengesahan memeriksa hubungan pemeriksa dengan penerima dan kalender penutupan di dalam transaksi. `people.payroll_payables` menyajikan rekap final. Payload outbox `people.payroll_posted.v1` hanya memuat `run_id`. Status final People belum berarti jurnal telah dibukukan.
- **117.** `finance.payroll_queue` menurunkan tahap dari rekap, dokumen dan jurnal. Persetujuan dokumen di `finance.payroll_documents` membentuk sumber `payroll_accrual` atau `payroll_payment`. Setiap sumber harus melalui pemeriksaan dan pembukuan jurnal native. Satu mutasi keluar hanya boleh dipakai sekali, termasuk lintas pembayaran pemasok dan payroll. Tanggal akuntansi masing-masing mengikuti akhir bulan gaji dan tanggal buku bank.
- **Konsistensi.** Pengajuan identik dengan kunci permintaan yang sama mengembalikan hasil terdahulu. Perbedaan isi untuk kunci yang sama atau versi yang tertinggal ditolak. Petugas memuat ulang dokumen sebelum mencoba lagi. Rekap final yang belum diakui dan pembayaran yang belum tuntas diperiksa saat penutupan. Draf di People belum menjadi sumber jurnal.
