# ADR-0005 — Jadwal, booking, encounter administratif dan antrean

Tanggal: 24 November 2026. Scope: T06 development, rawat jalan dengan data sintetis. Kebijakan operasional dan kewenangan petugas perlu ditetapkan bersama RS sebelum digunakan untuk pelayanan.

## Pemilik data dan batas tahap

Frontdesk menjadi pemilik sesi jadwal dokter, kuota, cuti yang memengaruhi ketersediaan pelayanan, booking, encounter administratif dan antrean. MPI tetap memiliki identitas pasien; Master memiliki unit/katalog; People memiliki staf, penugasan, credential dan privilege; Revenue memiliki penjamin/kontrak/kelas harga. Root composition memasang kontrak pemilik melalui `*/api` dan fungsi resolver, tanpa penulisan tabel domain lain.

Stack tetap Next.js + Chakra UI, Go + GORM dan PostgreSQL dalam modular monolith. Migration16 memuat jadwal/cuti/histori jadwal; migration17 memuat workflow kunjungan, antrean, histori dan idempotensi. Role migrator menerapkan skema, runtime memakai izin terbatas. Data yang sudah ada tidak di-reset dan tidak diisi pasien/admin default.

```mermaid
flowchart LR
  MPI[MPI: identitas asli dan kanonis] --> Book[Booking]
  Master[Master: unit dan tindakan] --> Schedule[Sesi dokter terpublikasi + kuota]
  People[People: penugasan / credential / privilege] --> Schedule
  Leave[Cuti / perubahan jadwal] --> Schedule
  Schedule --> Book
  Revenue[Revenue: referensi penjamin / kontrak / kelas] --> Book
  Book --> Check[Check-in idempotent + konfirmasi identitas]
  Check --> Encounter[Encounter administratif]
  Encounter --> R[Antrean loket]
  R --> C[Antrean poli]
  C --> D[Antrean dokter]
  D --> Admin[Penyelesaian administratif]
  Encounter -. tahap T07 .-> EMR[RME dan otorisasi klinis]
```

Registrasi tidak menyatakan tindakan klinis sudah terlaksana dan tidak menghasilkan charge. Harga/charge T05 dipakai domain pelayanan setelah ada kejadian sah; invoice/kasir mengikuti T11. Status administratif, klinis dan finansial dipisahkan. Penyelesaian administratif tidak menutup tagihan atau menggantikan keputusan klinis pulang. IGD, rawat inap, ADT/bed dan rujukan klinis lengkap mengikuti tahap berikutnya.

## Jadwal dan cuti

Baseline memakai sesi dokter bertanggal dengan kuota gabungan per sesi. Ini belum appointment per menit atau generator recurrence/roster penuh. Timestamp dikirim RFC3339; kalender hari kunjungan memakai Asia/Jakarta dan input UI diberi label WIB.

Sesi memiliki kode, nama, unit, dokter, tindakan referensi, awal/akhir serta kuota1–500. Awal sesi baru/terbit harus di masa depan dan durasi maksimal24 jam. Draft → published, published → suspended/cancelled, suspended dapat diterbitkan ulang setelah validasi; cancelled terminal. Setiap perubahan memakai optimistic version, dan perubahan sesi terbit memerlukan alasan serta tindakan eksplisit terhadap booking terdampak.

Penerbitan, booking dan check-in memeriksa ulang unit aktif serta dokter dengan profesi dokter, penugasan aktif, credential dan privilege disetujui yang meliputi **seluruh interval** sesi. Snapshot minimum mencatat referensi serta versi sumber; nomor dokumen credential tidak disalin ke workspace pendaftaran. Perubahan/revoke People berikutnya dapat membuat sesi tidak lagi layak menerima booking/check-in walau sebelumnya terpublikasi.

Sesi published untuk dokter yang sama tidak boleh bertumpang tindih dalam fasilitas. Cuti bertanggal merupakan catatan ketersediaan pelayanan, bukan sistem persetujuan HR/payroll. Cuti aktif menangguhkan sesi terpublikasi yang bertumpang tindih dan mengubah booking sebelum check-in menjadi `needs_reschedule` dalam transaksi yang sama. Encounter yang sudah tercatat mempertahankan riwayatnya. Alasan cuti bersifat administratif; rincian diagnosis staf tidak diperlukan.

Edit dokter/waktu/lokasi sesi tidak diam-diam memindahkan pasien. Booking terdampak tetap terlihat untuk ditindaklanjuti petugas dan menyimpan snapshot/revisi sebelumnya. Pencabutan cuti tidak menerbitkan ulang sesi atau memindahkan booking otomatis. Notifikasi pasien eksternal belum dikirim; daftar terdampak menjadi worklist tindak lanjut lokal.

## Kuota, transaksi dan idempotensi

Semua mutasi Frontdesk mengambil advisory lock fasilitas yang dinormalisasi terlebih dahulu, lalu row lock domain. Keputusan ini sengaja menyederhanakan konsistensi kuota, cuti, reschedule dan urutan antrean pada baseline. Write throughput per fasilitas terserialisasi; belum merupakan bukti kapasitas produksi. Uji beban dan pemecahan lock yang menjaga invariants menjadi pekerjaan sebelum rollout berskala besar.

Booking mengunci sesi dan menghitung reservasi pada transaksi yang sama. Dua transaksi pada kuota terakhir menghasilkan satu pemenang; pihak lain menerima konflik. Reschedule memeriksa target dan duplikasi sebelum memindahkan reservasi; kegagalan membatalkan seluruh perubahan. Pembatalan/no-show sebelum check-in membebaskan reservasi. Pelayanan yang sudah check-in tetap tercatat sebagai penggunaan kuota, bukan slot yang dapat dijual ulang setelah selesai.

Duplikasi diperiksa berdasarkan pasien kanonis, dokter, unit dan hari Jakarta; resolusi alias MPI juga diperiksa agar merge setelah booking tidak melewati pagar duplikasi. Baseline mencegah booking/kunjungan aktif ganda dalam lingkup itu. Kebutuhan kunjungan ulang khusus pada dokter/unit/hari yang sama harus diputuskan dalam kebijakan RS dan pengembangan workflow terkait.

Mutasi workflow memakai idempotency key stabil yang di-scope fasilitas, actor dan operasi. Payload di-hash dan hasil sukses tersimpan immutable bersama transaksi. Retry identik mengembalikan hasil yang sudah commit, termasuk setelah versi/status berubah; key sama dengan isi berbeda ditolak. UI mempertahankan key dan payload aksi sampai hasilnya jelas, lalu memuat keadaan terkini. Optimistic version tetap berlaku bagi aksi baru. Satu booking memiliki paling banyak satu encounter melalui constraint database.

## Identitas pasien dan encounter

Petugas mencari pasien lewat MPI, membandingkan pengenal dan mengonfirmasi identitas secara eksplisit. Create booking dan check-in menyertakan expected canonical patient version. Check-in memeriksa pasien booking asli/kanonis; data pasien lain tidak dapat mengganti booking. Identitas yang berubah meminta petugas memuat ulang dan mengonfirmasi lagi. Tidak ada auto-merge berdasarkan nama.

Booking/check-in/reschedule mencatat MPI reference-use di transaksi pemilik Frontdesk, lalu melakukan resolusi dan snapshot di bawah lock yang sama. Snapshot minimum berisi UUID/MRN/nama/DOB/sex/status/versi asli serta kanonis; kontak, NIK dan bukti keluarga tidak disalin. Semua error dari MPI, resolver, queue, histori atau audit harus membatalkan perubahan dan catatan idempotensi.

Check-in diizinkan pada hari Jakarta sesi dan sebelum akhir sesi. Baseline mengizinkan check-in lebih awal pada hari yang sama; belum ada jendela arrival per unit. `no_show` hanya dicatat petugas setelah akhir sesi dengan alasan, tanpa job otomatis yang menebak ketidakhadiran. Walk-in administratif dapat memakai pemilihan sesi berkuota → booking → check-in yang sama; tidak melewati kapasitas atau verifikasi identitas.

Encounter menyimpan booking, snapshot jadwal, identitas, rujukan dan penjamin. Worklist serta panel kunjungan pada workspace pasien membaca data ini. `frontdesk/api.Resolver.LookupEncounter` menyediakan referensi administratif minimum di dalam transaksi untuk konsumen T07; lookup ini tidak memberikan consent, relasi perawatan atau hak akses klinis. Konsumen klinis tetap harus memeriksa actor, privilege, encounter, patient binding dan MPI reference-use untuk dokumen baru.

## Rujukan dan penjamin

Rujukan administratif direkam sebagai self/internal/external, sumber dan referensi. Ini belum pertukaran rujukan elektronik atau validasi keaslian surat. Revenue memvalidasi fasilitas, penjamin aktif, kontrak bertanggal bila dipilih dan kelas layanan. Penjamin tanpa kontrak dapat dicatat sebagai `pending_contract` untuk ditindaklanjuti; tidak diberi manfaat/harga berdasarkan tebakan.

Hasil lokal memakai `pending`, `manual`, `failed` atau `override`, dengan sumber, referensi, alasan dan waktu server. `manual` berarti petugas menelaah bukti lokal. `override` memerlukan alasan minimum10 karakter dan kewenangan administratif. Semua status lokal tetap terpisah dari adapter eksternal yang `unconfigured`/`not_configured`. Referensi SEP yang diketik petugas bukan bukti SEP diterbitkan atau disetujui API.

Kegagalan/pending penjamin tidak memalsukan keberhasilan dan tidak menghapus booking/encounter. Catatan kegagalan dapat ditindaklanjuti melalui pembaruan verifikasi encounter dengan histori immutable. T06 belum mempunyai adapter BPJS; tes status gagal/unconfigured membuktikan alur lokal, bukan koneksi atau fault injection terhadap layanan BPJS nyata.

## Antrean dan display

Antrean berjalan melalui loket (`registration`) → poli (`clinic`) → dokter (`doctor`). Nomor diterbitkan atomik per fasilitas/hari/stage, dengan unit tetap tersimpan pada tiket; nomor tidak bertabrakan bila display menggabungkan poli. Status waiting/skipped → called → serving → finished; called/serving dapat skipped dengan alasan. Pembatalan memerlukan alasan dan mematuhi keadaan encounter. Selesainya satu tahap membentuk tepat satu tiket tahap berikutnya. Setiap transisi memiliki waktu server dan histori actor; retry tidak menggandakan tiket.

Prioritas merupakan pilihan administratif beralasan oleh petugas berwenang. Sistem tidak menghitung triase klinis otomatis. Penyelesaian encounter administratif menunggu tahapan antrean yang disyaratkan; pembatalan tidak mengubah tindakan klinis yang mungkin akan didokumentasikan pada T07.

Display menyediakan proyeksi hanya `{number,stage,status}`, waktu pembuatan respons dan metadata pagination/has_more. Default memuat antrean aktif, mengutamakan called/serving, dengan batas maksimal100; finished/cancelled dapat dipilih eksplisit. Tidak ada nama, MRN, UUID pasien/encounter, narasi, penjamin atau prioritas. Endpoint dan layar tetap memerlukan sesi berizin `frontdesk.display`; ini bukan link publik anonim. Pemakaian layar bersama memerlukan konfigurasi perangkat/role kiosk khusus sebelum produksi. Pilih stage/status untuk mempersempit display.

## Akses dan validasi

Permission awal admin+MFA: `frontdesk.read`, `frontdesk.schedule.write`, `frontdesk.write`, `frontdesk.queue`, `frontdesk.display`. Clinician/viewer tidak memperoleh daftar pasien Frontdesk bebas. Pemetaan petugas jadwal, pendaftaran, loket/poli dan supervisor khusus mengikuti keputusan RS; role admin development tidak menggantikan matriks profesi/otoritas operasional.

Scope fasilitas diturunkan dari sesi. Filter identitas pasien memakai POST body; URL pencarian tidak memuat nama/MRN. Proxy memiliki allowlist tindakan, CSRF/Origin/MFA tetap berlaku, respons private/no-store. Audit mencatat actor/action/object dan bukan snapshot pasien, alasan rujukan atau payload penjamin. Histori domain serta hasil request yang mengandung identitas tetap berada di database aplikasi dengan akses staf terotorisasi.

Bukti tes, SOP dan batas hasil dicatat di `docs/uat/t06.md` dan `docs/IMPLEMENTATION-STATUS.md` setelah verifikasi. Engineering T06 tidak menyatakan gate operasional/klinis/BPJS production telah diterima.
