# T13 — SOP ADT, bed, transfer dan biaya kamar

Tanggal: 1 Desember 2026. Lingkup: fondasi engineering ADT pada domain Frontdesk. Episode IGD/inap dan outcome klinis dirujuk melalui owner Episode/RME; pasien tetap memakai MPI. Penerimaan kebijakan dan operasional unit RS dicatat terpisah.

## SOP-13.1 — Konfigurasi bed dan siap pakai

1. Siapkan Master facility → unit → room → bed yang aktif, serta kelas layanan aktif. Daftarkan Master bed sekali sebagai bed operasional ADT; pemetaan dan snapshot sumber disimpan. Bed baru berstatus blocked.
2. Petugas mencatat blocked/cleaning dengan waktu aktual, alasan serta referensi bukti. Tidak ada aktivasi default atau seed bed siap pakai pada database utama.
3. Petugas berbeda dari pengubah fisik terakhir mencatat inspeksi ready. Aplikasi merekam pemeriksaan petugas; ia belum memverifikasi proses sterilisasi/housekeeping fisik atau menjalankan layanan T17.
4. Bed dengan hold atau penempatan aktif tidak dapat diubah kesiapannya. Penonaktifan atau perubahan lineage Master memblokir pemakaian baru; fakta historis tidak ditulis ulang.
5. Board membedakan state fisik blocked/cleaning/ready dan availability reserved/occupied. Pada read, expiry dihitung dari clock tanpa mengubah ledger/histori. Referensi Master, board dan worklist berhalaman; seluruh halaman pada scope perlu ditelaah.

## SOP-13.2 — Permintaan dan reservasi

1. Buat episode inpatient waiting melalui owner Episode, dengan MPI dan penanggung jawab yang berwenang. Pasien sementara/tanpa NIK tetap dapat mempunyai episode; penjamin dan pelunasan bukan syarat meminta bed.
2. Catat permintaan bed untuk episode, unit dan kelas. Cocokkan identitas kanonis serta versi pasien/episode sebelum mutasi; setelah koreksi/merge, muat ulang konteks.
3. Pilih bed operasional yang sesuai unit/kelas dan siap. Hold mulai pada waktu server, dengan expiry maksimal24jam. Hold tidak menjadi penempatan fisik atau biaya kamar.
4. Satu permintaan tidak mempunyai dua hold aktif. Dua petugas yang meminta bed terakhir tidak boleh menjadi dua pemenang. Key yang sama untuk intent yang sama mengembalikan sumber yang sama; key dengan isi berbeda ditolak.
5. Expiry tidak dihapus dari sejarah. Acknowledgement expiry atau pembatalan melepaskan interval bebas berikutnya; interval ketika hold pernah berlaku tetap tersimpan. Jangan memakai waktu backdated untuk menghidupkan hold yang sudah expired.

## SOP-13.3 — Penempatan aktual

1. Catat waktu pasien benar-benar ditempatkan, bukan saat permintaan dibuat. Waktu harus setelah registrasi episode dan inspeksi ready terakhir.
2. Bila ada hold sendiri yang masih berlaku, penempatan mengonsumsi allocation yang sama. Awal hold dan awal occupied dipisahkan; hanya occupied yang menjadi sumber unit kamar.
3. Tanpa hold, penempatan langsung tetap memerlukan bed siap dan pemeriksaan seluruh interval. Database GIST menolak overlap bed pada histori, juga overlap physical stay untuk pasien/episode. Unique occupancy aktif saja tidak dipakai sebagai satu-satunya pengaman.
4. Aktifkan episode serta unit/kelas/dokter melalui owner Episode dalam transaksi yang sama dengan allocation, MPI reference-use, history, audit dan outbox. Kegagalan dependency menggagalkan seluruh perubahan yang harus atomik.
5. Bed tidak dapat diisi oleh dua anggota kelompok identitas MPI yang sama pada interval bersamaan. Konflik data lama atau alias perlu direkonsiliasi, bukan diatasi dengan menulis ulang source identifier.

## SOP-13.4 — Transfer dan penerimaan

1. Pengirim membuat rencana transfer dari allocation occupied ke bed tujuan yang siap. Tujuan di-hold sementara; sumber tetap occupied dan relasi dokter/unit belum berubah.
2. Pilih dokter dan action unit tujuan. Kewenangan People terkini diperiksa saat commit oleh owner Episode; rencana transfer tidak membuktikan dokter tujuan masih berwenang saat penerimaan.
3. Penerima berbeda dari pengirim mengonfirmasi kejadian aktual dengan waktu serta bukti. Hold tujuan harus masih valid pada saat pencatatan dan mencakup waktu efektif.
4. Commit menutup sumber, membuka occupied tujuan pada batas waktu yang sama, mengubah unit/kelas/dokter episode dan membuat bed lama cleaning. History dan snapshot lama tetap tersedia; relasi RME baru membaca versi episode terkini.
5. Jika dibatalkan atau target expired, hanya hold tujuan dilepas. Sumber tidak ditutup, tidak ada perpindahan fisik atau biaya yang dipalsukan. Hold yang sudah di-acknowledge expired dapat direkonsiliasi menjadi transfer expired tanpa membuka atau mengubah sumber.
6. Transfer backdated yang melanggar chronology, inspeksi atau interval lain ditolak. Mekanisme ini tidak menjadi importer bebas; sumber/import aktual memerlukan rekonsiliasi serta otorisasi tersendiri.

## SOP-13.5 — Keluar fisik dan administrasi

1. Dokter yang masih mempunyai hubungan pelayanan mencatat outcome klinis melalui RME/Episode dengan bukti final. Outcome pulang/rujuk/meninggal berbeda dari pergerakan pasien keluar.
2. Batalkan atau rekonsiliasi transfer pending. Petugas mencatat physical exit setelah outcome dan setelah awal occupied. Tidak ada query pelunasan yang memblokir kejadian fisik tersebut.
3. Physical exit menutup allocation dan mengubah bed menjadi cleaning, tanpa otomatis menyatakan ready. Biaya, administrasi dan pembayaran tetap jalur terpisah.
4. Selesaikan administrasi melalui owner Episode ketika syarat administratifnya terpenuhi. Tagihan terbuka tetap ditampilkan dan ditindaklanjuti melalui Billing; bukan alasan mengubah atau menghilangkan catatan klinis.
5. Inspeksi ready berikutnya membutuhkan petugas berbeda dari pengubah fisik terakhir. Peristiwa cleaning/ready adalah jembatan dasar untuk Operations/housekeeping, belum penerimaan penuh T17.

## SOP-13.6 — Kebijakan dan charge kamar

1. Buat kebijakan bernama dengan mode `per_hour_ceiling` atau `elapsed_24h_ceiling`. Submit lalu minta reviewer berbeda dari pembuat/submitter. Kebijakan approved immutable; jangan menganggap mode contoh sebagai kebijakan tarif RS yang telah disahkan.
2. Pastikan cara bayar telah lengkap pada ringkasan episode. Penjamin dan kontrak berasal dari episode. Pilih allocation occupied yang sudah ditutup, kebijakan approved serta tarif owner yang sesuai room/class sumber. Quantity dihitung dari durasi occupied saja dengan ceiling jam atau24jam secara exact; ia bukan kalender tanggal, malam inap atau hold reservasi.
3. Harga memakai as-of awal occupied, dengan bukti actual exited sebagai fakta segmen selesai. Transfer menghasilkan segmen terpisah dan mempertahankan room/class awal tiap segmen. Perlakuan tariff cutover/cap/split perlu diterima Finance RS.
4. Capture berjalan melalui Revenue/Finance dalam transaksi pemanggil. Satu closed stay hanya dapat menghasilkan satu binding source kamar; retry tidak menambah charge/intent. Missing mapping atau owner error membatalkan seluruh efek charge baru.
5. Charge kamar terpisah dari physical exit. Sumber biaya yang belum dapat direkonsiliasi tetap pending untuk review finansial; jangan membuka ulang stay atau menahan pencatatan pasien keluar demi menyembunyikan selisih.
6. Billing hanya menerima source `frontdesk.adt.room` yang actual closed, mempunyai charge binding, quantity dan versi owner. Invoice, receipt/refund serta posted GL tetap mengikuti pemilik Billing/Finance; intent native_pending bukan bukti buku besar selesai.

## SOP-13.7 — Kapasitas dan publikasi

Board dan capacity hanya menyimpulkan bed operasional yang didaftarkan pada scope. Metadata perubahan kesiapan/allocation disimpan pada outbox tanpa nama pasien. `external_publication_verified=false` tetap terlihat: belum ada delivery kapasitas ke BPJS/SATUSEHAT atau mitra yang diverifikasi hanya karena event internal dibuat.

## Bukti engineering package

`work/t13-adt-pg.log` mencatat PostgreSQL nyata dengan race detector pada database khusus `_test`, hasil akhir8 kelompok workflow serta exact quantity pada schema35. Run final2.923detik. Adapter paging referensi menjaga batas owner100 dengan probe halaman berikutnya yang terbatas; bridge referensi aktual juga diuji melalui HTTP composition root.

Skenario: lineage/inspeksi independen; dua permintaan bed terakhir satu pemenang dan durable retry; transfer cancel/expired/explicit expiry lalu acknowledgement, penerima berbeda dan rollback kewenangan dokter; SQL exclusion historical bed/patient/episode dan penempatan sebelum inspeksi; outcome klinis/physical exit saat not_invoiced; kebijakan dua pihak/ceil durasi/rollback owner; expiry read-derived dan histori interval; source/history immutable, current inactive actor serta late caller rollback.

MPI dan Episode merupakan owner aktual pada package test. Master/People/clinical proof dan CaptureRoom memakai callback terkontrol dengan transaksi yang sama; pengujian HTTP composition root membuktikan bridge owner aktual. Callback Finance failure disuntikkan sesudah menulis efek outbox dalam caller transaction dan tidak meninggalkan source charge/history/outbox/request baru.

Kontrak `contracts/openapi/t13-adt.yaml` tervalidasi:24 path,28 operasi,302 local refs,46 schema. SQL32 tetap utuh sesudah diterapkan. Additive35 menegakkan chronology/inspektor siap pakai, deadline hold immutable ketika reserved, konsumsi hanya di interval hold asal, cancel tidak memperpanjang hold dan expiry mempertahankan deadline. Negative SQL langsung ditolak23514 dan tidak mengubah sumber. Bukti HTTP/browser/Docker terkomposisi dicatat oleh pemeriksaan root pada SOP/status T13 utama; jumlah package test tidak dinyatakan sebagai UAT operasional RS.

## Batas operasional

Baseline ADT memakai admin ber-MFA; clinical outcome memerlukan dokter terkait dan kewenangan People aktif. Matriks admisi, kepala ruang, penerima, petugas housekeeping, batas waktu hold, source downtime/import serta tarif/kebijakan satuan RS belum otomatis disahkan oleh implementasi. Detail mempunyai batas200 kejadian/alokasi dengan kegagalan eksplisit bila terlampaui; daftar sumber berhalaman. Capacity agregat maksimal10000bed per scope; volume lebih besar perlu dipersempit dan diuji.

T13 belum menjalankan nursing worklist, eMAR, handover perawat atau pathway T14, juga belum housekeeping penuh T17, HA/PITR atau integrasi kapasitas eksternal. Gate production inpatient membutuhkan T14/T17 dan seluruh layanan pendukung unit yang diperlukan, selain penerimaan SOP, data, profesi, downtime dan pilot RS.
