# T14 — Panduan layar keperawatan, handover, pathway dan eMAR

Tanggal: 1 Desember 2026, Asia/Jakarta. Lingkup: antarmuka development yang terhubung ke API owner. Dokumen ini menjelaskan pencatatan dan pemeriksaan engineering; protokol, kompetensi, instruksi serta penerimaan alur klinis tetap milik RS.

## Ruang kerja dan kewenangan

| Layar | Isi | Batas akses |
| --- | --- | --- |
| `/care` | Pasien/tugas per unit serta penugasan shift | Worklist hanya memperlihatkan relasi pelayanan yang masih sah. Pengelolaan penugasan memerlukan `care.assign` |
| `/care/encounters/{id}` | Asesmen, observasi, handover, pathway, eMAR dan hasil kritis | Perawat/bidan yang ditugaskan dan masih berwenang, atau dokter penanggung jawab yang masih berwenang |
| `/care/medication-review` | Review apoteker atas satu kejadian darurat tertentu | Akun tertaut staf apoteker, assignment/credential/privilege pada unit kejadian; bukan akses umum ke seluruh catatan pasien |

Role teknis tidak menggantikan profesi atau hubungan pelayanan. Server memeriksa akun, fasilitas, pasien/MPI, unit, versi encounter dan penugasan saat ini pada tiap tindakan. Akhir shift, pencabutan penugasan atau perpindahan unit dapat mengubah akses. Penerimaan handover tidak otomatis memindahkan bed atau memberi privilege baru.

## Persiapan dan worklist

1. Siapkan Master unit dan tindakan serta staf perawat/bidan yang tertaut akun. Assignment People, credential dan privilege harus aktif. Dokter penanggung jawab serta apoteker memakai kewenangan owner masing-masing.
2. Koordinator berizin membuka **Penugasan shift** → **Catat penugasan shift**, memilih staf tertaut akun, unit, tindakan, interval shift, alasan dan bukti. Akhir shift harus sesudah awal dan interval paling lama36jam. Pencabutan dicatat dengan alasan serta versi sumber.
3. Pada **Pasien & tugas**, pilih unit yang akan ditelaah. Worklist memuat halaman pasien berdasarkan sumber encounter serta hubungan pelayanan saat ini. Bila pengenal kunjungan tersedia dari alur sumber, gunakan **Buka sumber kunjungan**; pengenal tersebut tidak melewati pemeriksaan server.
4. Periksa pasien/MRN, unit, profesi, assignment dan versi pada detail kunjungan. Muat ulang konteks bila sumber berubah sebelum tindakan.

## Asesmen, observasi dan catatan asuhan

1. Pilih **Buat catatan asuhan**, lalu jenis asesmen/observasi/catatan/evaluasi/ringkasan pulang, judul, hasil, waktu kejadian serta alasan/bukti. Isi alasan terlambat/downtime bila kejadian dicatat kemudian.
2. Simpan sebagai draft, telaah kembali, lalu penulis asli memilih **Telaah dan finalisasi catatan**. Hash final dan waktu input disimpan terpisah dari waktu kejadian.
3. Koreksi catatan final menggunakan **Tambah addendum asuhan**. Isi asal/hash tetap tersedia. Frontend tidak menyediakan perubahan narasi final atau finalisasi otomatis oleh penerima handover.
4. Catatan evaluasi/ringkasan pulang final dapat menjadi bukti evaluasi rencana. Catatan final yang sesuai juga dapat menjadi bukti tugas selesai atau deviasi.

## Handover

1. Pengirim membuka **Handover** → **Kirim handover asuhan**, memilih perawat/bidan penerima tertaut akun, unit/kewenangan, ringkasan masalah, instruksi aktif/pekerjaan lanjutan, waktu serta bukti.
2. Snapshot owner memperlihatkan instruksi aktif serta pekerjaan yang masih perlu dilaksanakan pada waktu kirim. Status instruksi dan fulfilment order dipisahkan; Pharmacy completed tidak berarti administered. Sumber handover yang sudah dikirim tidak berubah ketika instruksi kemudian dihentikan.
3. Pengiriman mempunyai status tersendiri. Penerima yang dituju, berbeda dari pengirim dan masih berwenang, membuka **Telaah dan terima handover** dan mencatat waktu penelaahan serta bukti.
4. Cocokkan seluruh order/tugas yang perlu diteruskan. Penerimaan tidak menyatakan obat telah diberikan atau dokter telah membaca hasil kritis.

## Rencana asuhan dan clinical pathway

1. Publikasikan template RS melalui Governance sebagai `clinical_template` JSON dengan purpose `clinical_pathway` dan daftar tasks berkode/judul/target. Tidak ada pathway medis bawaan atau keputusan terapi otomatis.
2. Pilih **Terapkan pathway atau rencana**, template terbit dan judul rencana. Versi/hash sumber disimpan pada rencana.
3. Untuk tugas, pilih **Catat pelaksanaan atau deviasi**, hasil completed/held/deviated/escalated, catatan, waktu serta bukti. Selesai dan deviasi memerlukan catatan final kunjungan yang sama; checklist tidak membuat bukti tindakan.
4. Buat dan finalisasi catatan evaluasi atau ringkasan pulang. Pilih **Evaluasi rencana asuhan**, bukti final tersebut dan apakah rencana tetap terbuka atau diselesaikan. Penyelesaian ditolak bila masih ada tugas pending/held/escalated. Riwayat tugas serta evaluasi tetap ditampilkan.

## Jadwal dan pemberian obat rutin

1. Pada **Pemberian obat**, pilih **Buat jadwal dari sumber farmasi**. Sumber harus resep aktif yang benar-benar ditelaah dan diserahkan melalui Pharmacy. Dosis/rute/satuan ditampilkan dari instruksi efektif; aplikasi tidak menghitung dosis atau konversi terapi.
2. Pilih jumlah output untuk jadwal, waktu serta kebijakan eMAR terbit. Kebijakan JSON purpose `medication_administration` memuat daftar checks RS dan penanda pemeriksaan kedua. Membuat jadwal belum mencatat administered.
3. Bila diwajibkan, perawat/bidan kedua memeriksa sumber melalui **Periksa sebagai petugas kedua**. Bukti terikat versi jadwal; pelaksana memakai bukti petugas yang berbeda pada versi saat ini.
4. Setelah kejadian sebenarnya, pilih **Catat pemberian / tidak diberikan**. Catat administered/held/refused/not_given/unavailable, waktu aktual, nomor kejadian/formulir kendali, penjelasan serta bukti. Konfirmasikan pasien, obat, instruksi dan seluruh pemeriksaan kebijakan yang ditampilkan. Pencatatan terlambat mempertahankan waktu asli dan alasan.
5. Held mempertahankan tugas yang belum selesai; pemeriksaan versi baru diperlukan sebelum kejadian berikutnya bila kebijakan mewajibkannya. Pelaksanaan dari obat yang sudah diserahkan tidak mengurangi stok Supply untuk kedua kali.
6. **Hentikan jadwal ini** menghentikan tugas pemberian tersebut. Perubahan instruksi prescriber tetap milik RME. **Rekonsiliasi jadwal dengan instruksi** menutup tugas mendatang yang sumbernya dihentikan/berubah tanpa mengubah pemberian historis.
7. Koreksi kejadian memakai **Tambah addendum pemberian**. Addendum tidak membatalkan dosis, konsumsi stok atau hash bukti asal secara diam-diam.

Jadwal/kejadian ditampilkan berhalaman20 sumber. Picker sumber memuat paling banyak100 referensi. Untuk penyerahan atau kebijakan yang belum tampil, gunakan pemeriksaan pengenal sumber eMAR; server membaca sumber aktual pada kunjungan yang sama. Review prescriber juga menerima pengenal resep aktual yang ditelaah bila belum ada di daftar.

## Proyeksi Care pada RME dokter

Dokter penanggung jawab dapat membuka tab **Asuhan & eMAR** pada RME kunjungan. Catatan asuhan, jadwal serta kejadian pemberian dibaca dari owner Care; waktu kejadian dan input serta hash asal tetap ditampilkan. Penyerahan farmasi yang selesai tidak ditafsirkan menjadi administered.

Pada **Penghentian instruksi obat oleh DPJP**, dokter menelaah instruksi aktif, alasan keputusan, bukti dan konfirmasi, lalu mencatat penghentian. Instruksi berikutnya menjadi stopped tanpa menulis ulang fulfilment farmasi atau pemberian terdahulu. Tim asuhan menjalankan rekonsiliasi jadwal setelah perubahan tersebut. Penghentian instruksi berbeda dari penghentian satu tugas jadwal pada Care.

## Dokumentasi darurat, late order dan floor stock

1. Gunakan **Catat kejadian darurat / late order** hanya bila kebijakan terbit RS mengaktifkan jalur tersebut. Pilih kebijakan, periksa kode obat ke owner formularium dan konfirmasikan obat aktual.
2. Pilih sumber stok floor_stock atau unreconciled. Untuk floor stock, periksa batch/rak melalui owner Supply, telaah obat, expiry, status, saldo serta versinya lalu gunakan sumber yang ditelaah. Isi jumlah unit dasar aktual secara eksplisit; tidak ada konversi dosis otomatis.
3. Isi dosis/rute/jumlah/satuan aktual, waktu asli, nomor kejadian/formulir kendali, sumber instruksi yang tersedia, alasan keterlambatan bila ada, catatan dan bukti. Hasil `emergency_recorded` tetap menunggu review; sistem tidak membuat resep atau verifikasi farmasi terdahulu.
4. Konsumsi floor stock dibukukan atomik dengan kejadian. Jika sumber belum direkonsiliasi, gunakan **Rekonsiliasi sumber floor stock** setelah sumber Supply ditelaah. Kejadian asal tetap dipertahankan.
5. Dokter penanggung jawab menelaah kejadian melalui **Telaah sebagai prescriber** dan menautkan resep aktual bila dikonfirmasi. Apoteker membuka `/care/medication-review`, memasukkan pengenal kejadian/staf/kewenangannya lalu menelaah sumber terbatas tersebut. Keputusan confirmed/rejected dan alasan dicatat terpisah bagi kedua profesi.

## Hasil kritis dan komunikasi

Tab **Hasil kritis & eskalasi** membaca sumber aktual dari RME. Tim asuhan mencatat received terlebih dahulu untuk versi sumber tersebut, kemudian acknowledged atau escalated dengan penerima/komunikasi/waktu/tindak lanjut. Catatan Care tidak mengubah acknowledgement dokter pada RME atau menganggap notifikasi telah dibaca.

## Kendali formulir dan batas

Waktu isian menggunakan WIB dan dikirim sebagai UTC. Jumlah/dosis tetap string desimal, bukan perhitungan floating point. Form membawa versi sumber/identitas serta kunci retry stabil, mencegah submit ganda dan menjaga isian saat pindah tab/tautan. Versi basi, sumber berhenti, status stok, hak akses atau sumber berbeda ditolak untuk penelaahan ulang.

Tidak ada data pasien, jadwal, obat, pathway atau transaksi rekaan pada database utama. Hash/attestation lokal belum merupakan TTE tersertifikasi. Pelatihan, perangkat, protokol RS, downtime/recovery, workload, penunjang serta gate Operations T17 dan aktivasi RS tetap memerlukan penerimaan terpisah.

## Bukti verifikasi

Hasil aktual: **PASS13 kelompok UI**, Chromium desktop1440/mobile390, database sintetis terisolasi `aluraya_t14_1796065424668_6bec7fe7_test`. Seluruh perubahan dilakukan melalui UI; API GET dipakai untuk memeriksa sumber/hash. Runner memakai checkpoint terikat database untuk melanjutkan pemeriksaan pada fixture yang sama. Login MFA aktual dilakukan sebelum sesi browser privat yang sah dipakai kembali pada kelanjutan; empat file sesi0600 telah dihapus setelah bukti selesai. Tidak ada perubahan data utama.

| Kelompok | Bukti aktual |
| --- | --- |
| MFA/worklist/login tanpa JavaScript | Login aktor aktual dan worklist pasien sesuai scope; login tanpa JavaScript tetap method POST, submit disabled dan Enter tidak memasukkan credential ke query |
| Catatan asuhan | Perawat membuat observasi lalu memfinalisasi dengan hash sumber |
| Addendum asuhan | Teks tambahan tidak menimpa catatan/hash final asal |
| Handover | Snapshot instruksi owner aktual, fulfilment terpisah, pengirim dan penerima berbeda |
| Pathway dan evaluasi | Versi template terbit, tugas memakai bukti final, evaluasi final terpisah dan penyelesaian rencana |
| Jadwal rutin | Resep aktif, instruction version dan sumber penyerahan farmasi aktual; belum menjadi administered |
| Pemeriksaan dan held | Petugas kedua memeriksa versi sumber, kejadian ditunda tetap terpisah |
| Pemberian aktual | Pemeriksaan baru untuk versi jadwal terkini, lalu administered |
| Addendum obat | Hash/jumlah kejadian pemberian asal dipertahankan |
| Darurat/floor stock | Owner formularium dan batch/saldo aktual ditelaah; konsumsi atomik, review masih pending |
| Review susulan | Prescriber dan apoteker yang berwenang menelaah terpisah; event/hash asal tetap |
| RME dan penghentian | Tab Asuhan & eMAR membaca catatan/event aktual, DPJP menghentikan instruksi lalu nurse merekonsiliasi; hash pemberian historis tetap |
| Responsif dan gambar | Lima tab Care sesuai390px; capture1440 menunggu sumber termuat, scroll0, diperiksa secara visual |

Pemeriksaan menemukan frontend menyamakan SKU persediaan dengan kode formularium. Pencocokan diperbaiki memakai `stock.source_snapshot.code` sesuai owner Supply; label membedakan obat formularium, SKU/batch, unit dasar dan unit output. Alur floor stock kemudian lulus melalui UI aktual.

Pemeriksaan juga menemukan form login SSR dapat melakukan GET sebelum handler client terpasang. Root memperbaiki method menjadi POST serta menonaktifkan submit sampai hydration siap. Konteks browser dengan JavaScript dinonaktifkan membuktikan submit disabled dan tombol Enter tidak menambah query credential; hasil `work/t14-login-nojs.log`. Rate limiter autentikasi tetap aktif. Karena login baseline/HTTP/extension dan percobaan browser menghabiskan kuota fixture, hanya counter `iam.login_limits` pada database sintetis tersebut direset untuk kelanjutan; konfigurasi/counter/data production tidak diubah. Root mencatat scope penyiapan ulang pada `work/t14-test-login-rehearsal.json`. Kelanjutan menggunakan sesi MFA privat yang terikat database, tanpa login tambahan.

Run sukses mencatat **0 runtime error, 0 failed API request dan 0 console error**. Kedua gambar final diperiksa: sumber/catatan/kejadian serta review terlihat, tidak sedang loading dan tidak terpotong. Gambar:

- `/Users/rly/Documents/Codex/2026-11-23/bua/outputs/ALURAYA-KEPERAWATAN-T14.png`
- `/Users/rly/Documents/Codex/2026-11-23/bua/outputs/ALURAYA-EMAR-T14.png`

Bukti: `work/t14-ui.log`, `work/t14-ui-report.json`, checkpoint privat tanpa credential `work/t14-ui-state.json`. Lint/TypeScript/production build final dicatat pada `work/t14-web-lint.log`, `work/t14-web-typecheck.log` dan `work/t14-web-build.log`. Runner tidak menulis marker pelepasan otomatis; root melepas fixture setelah pemeriksaan UI/visual dan extension terpisah selesai. Empat file browser session privat telah dibersihkan; credential fixture utama mengikuti cleanup root.

Hasil engineering ini tidak menggantikan UAT profesi, protokol RS, Operations T17 atau keputusan aktivasi unit.
