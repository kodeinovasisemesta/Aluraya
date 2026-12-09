# ADR-0008 — T09 diagnostik manual, spesimen, studi dan hasil rilis

Tanggal: 24 November 2026. Status: baseline engineering development. Stack modular monolith tetap Next.js/Chakra UI, Go/GORM dan PostgreSQL. SOP/terminologi, kewenangan profesi, unit/perangkat pilot, downtime dan penerimaan operasional tetap gate RS.

## Pemilik data dan referensi

Diagnostics memiliki profil pemeriksaan, accession, kasus, spesimen/custody, jadwal/studi, hasil berversi dan catatan komunikasi. Order/task tetap milik EMR; identitas/alias milik MPI; penugasan/credential/privilege milik People; kode/unit milik Master; harga/charge milik Revenue dan intent milik Finance. Tidak ada penulisan tabel owner lain dari implementasi Diagnostics. Composition root menghubungkan API/interface dengan transaksi caller yang sama.

EMR menyediakan read boundary minimum order lab/radiology, task, current encounter version dan snapshot identitas minimum. Reference tersebut bukan pemberian akses RME bebas kepada petugas. Ruang teknis T09 memakai role admin ber-MFA dengan permission diagnostics.read/write/review sebagai baseline development. Rilis klinis juga mewajibkan akun tertaut dokter aktif, assignment, credential dan privilege spesifik pada profil yang disetujui. Role admin sendiri tidak menggantikan kewenangan profesi. Pembacaan hasil di RME tetap melalui relasi dokter penanggung jawab serta pemeriksaan kewenangan terkini.

## Profil yang disetujui

Profil mengikat kind lab/radiology, examination code, service unit dan kode procedure untuk kewenangan validasi. Metode, jenis spesimen, satuan dan rentang rujukan merupakan metadata eksplisit dari unit; tidak ada nilai normal atau interpretasi otomatis yang dibuat sistem. Maker dan reviewer berbeda; konten setelah submit/approval tidak dapat ditukar. Klien tidak bebas memilih kode privilege yang lebih mudah saat release karena pemeriksaan memakai profil yang telah disetujui dan disnapshot pada kasus.

Sumber pemeriksaan/unit/action diperiksa melalui owner Master. Daftar dokter dan tarif hanya kandidat pilihan, bukan bukti credential, kesesuaian tarif atau manfaat penjamin. Pemeriksaan final dilakukan lagi dalam transaksi rilis. Master RS, formulir, metoda dan rentang referensi harus diterima pemilik proses sebelum operasional.

## Order sampai pelaksanaan

Satu submitted order mempunyai satu kasus/accession dan satu binding source key pada task EMR. Accept mengubah task pending menjadi accepted. Context pasien asli/kanonis, versi MPI, versi encounter dan konfirmasi eksplisit diperlukan pada mutasi; sumber order, kind, kode dan quantity berasal dari owner EMR. Histori tidak dipindahkan ke pasien lain. Start memakai barcode yang benar dan kesiapan spesimen/jadwal, lalu task menjadi started. Performed mencatat bukti serta waktu pelaksanaan nyata; tidak dihasilkan hanya karena order atau jadwal tersedia. Task menjadi completed pada release hasil pertama, setelah semua penulisan terkait berhasil.

Accession dan spesimen mempunyai token Code39 unik, label SVG terotorisasi, serta pengenal manusia minimum yang di-escape. Scanner berupa keyboard wedge dapat memasukkan token ke formulir. Pola mesin diuji dengan decoder independen, bukan hanya membandingkan SVG dengan implementasi pembuatnya. Label/snapshot lama dipertahankan; kebijakan label operasional/dua pengenal dan perangkat cetak/pemindai tetap perlu UAT RS.

## Custody, mismatch dan recollect

Pengambilan, penerimaan, penolakan dan pengambilan ulang menyimpan actor, waktu, sumber/bukti serta alasan. Scan salah harus menghasilkan bukti mismatch dan blokir kasus yang tetap committed; rollback error biasa akan menghilangkan bukti yang justru harus ditelaah. Karena itu respons mismatch menyatakan blocked/mismatch secara eksplisit dan tidak berarti spesimen diterima.

Sementara blocked, start/performed/hasil/rilis ditolak. Penyelesaian mismatch memerlukan pemeriksaan ulang pasien/kasus yang sama, alasan/bukti dan actor berbeda; tidak ada reassignment identitas diam-diam. Recollect membuat spesimen/token baru dari spesimen rejected dan mempertahankan objek serta label sebelumnya. Reference-use MPI dicatat per revisi spesimen/studi/komunikasi agar recovery identitas tidak melewati penggunaan klinis yang telah committed.

## Radiologi dan PACS

Jadwal radiologi menggunakan modality serta interval bertanggal dengan guard overlap pada fasilitas. Studi mereferensikan accession/order, UID DICOM dan kode arsip; satu binding arsip/UID tidak dapat dipakai untuk kasus berbeda bahkan setelah metadata tampilan diganti. Nilai manual_reference adalah referensi yang dicatat petugas, bukan hasil verifikasi koneksi PACS.

Kegagalan PACS dicatat unavailable dengan evidence/downtime eksplisit. Jalur manual dapat menyimpan laporan berdasarkan pelaksanaan yang dibuktikan; status PACS tidak berubah menjadi berhasil secara simulasi. T09 tidak menerima URL viewer bebas atau mengambil citra dari alamat yang dikirim klien. Route viewer memeriksa akses pasien/encounter sebelum menyatakan adapter belum dikonfigurasi. Tidak ada citra DICOM, MWL alat, signed external viewer, kredensial vendor atau hasil alat otomatis yang diklaim terhubung; hal tersebut mengikuti integrasi I04/pilot yang disahkan.

## Hasil, validasi dan amendemen

Draft hasil menyimpan metode, satuan/rentang sumber, nilai/interpretasi atau laporan, waktu observasi dan sumber manual. Lab memerlukan field terstruktur; radiologi memerlukan laporan dan metode. Perubahan draft dibatasi penulis dan versi. Validasi teknis memerlukan actor berbeda, lalu konten dibekukan. Release klinis oleh dokter berwenang mempertahankan snapshot validator, waktu dan hash SHA-256 canonical JSON dengan urutan key stabil serta angka JSON dipertahankan. Evidence akun lokal bukan TTE tersertifikasi.

Final tidak ditimpa. Amendemen menunjuk hasil final terakhir dan alasan, menjalani draft/validasi/release sendiri dan mempertahankan semua versi sebelumnya. EMR hanya menerima publication hasil released, bukan draft/validated. Source domain/key/revision tetap terikat order/task dan publication hash. RME menampilkan hasil pada encounter yang diotorisasi, lengkap dengan versi, alasan koreksi, nilai/metode/rentang, waktu dan validator. Ekspor/release ke portal pasien belum diaktifkan oleh tahap ini.

## Atomisitas rilis dan biaya

Semua mutasi mengambil lock emr:facility terlebih dahulu, kemudian diagnostics:facility, sebelum lock domain/MPI. Urutan ini mencegah proses Diagnostics memegang lock pasien lalu menunggu task EMR yang berlawanan dengan cancel/order dokter. Write per fasilitas terserialisasi sebagai baseline konsistensi development, belum benchmark kapasitas produksi.

Release pertama setelah performed membuat snapshot harga melalui Revenue dengan examination code/quantity/patient dari order owner dan waktu pelaksanaan dari kasus. Tarif wajib dipilih, coverage opsional harus eksplisit. Pilihan tanpa contract/guarantor tidak mengklaim manfaat penjamin. Harga dan Finance mapping diperiksa kembali; quote, charge, intent native_pending, source receipt, EMR publication, task completed, hasil kritis bila ditandai, reference-use, histori, audit dan outbox berada dalam satu transaksi. Error mana pun membatalkan keseluruhannya, termasuk quote/charge jika publication atau critical recorder kemudian gagal.

Source slot stabil per kasus/examination membentuk satu charge, dan durable performed receipt menghindari pembuatan quote baru pada retry yang identik. Payload berbeda ditolak. Amendemen tidak memanggil capture atau menyelesaikan task kedua. Ini pencatatan charge dan intent pending, bukan invoice, pembayaran, posted GL atau klaim BPJS. Penetapan payer/contract/kelas tidak memverifikasi kepesertaan/manfaat eksternal.

## Hasil kritis dan komunikasi koreksi

Flag critical ditetapkan petugas/validator dari sumber yang ditelaah, tanpa sistem menebak ambang klinis. Release menyampaikan critical receipt melalui owner EMR dengan waktu kejadian/penerimaan terpisah. Catatan komunikasi aktual menyimpan penerima, role, kanal, waktu, evidence dan read-back; escalation adalah permintaan/tindak lanjut tercatat, bukan bukti pesan terkirim. Acknowledgement dokter tetap aksi terpisah di RME.

Komunikasi juga tersedia untuk hasil amendemen yang sudah released meskipun versi koreksi tidak lagi critical, agar koreksi hasil awal dapat ditelusuri. Hal tersebut tidak menghapus atau mengubah acknowledgement versi critical sebelumnya. Permintaan notifikasi, kontak yang dicatat petugas, dan acknowledgement tidak disamakan menjadi satu status delivered.

## Audit, outbound dan gate

SQL runtime tidak dapat mengubah/menghapus hasil final, publication, histori dan receipt immutable. Outbox Diagnostics/EMR berisi metadata ID/jenis/versi/hash minimum; nama/MRN, nilai/laporan, interpretasi, evidence dan regimen tidak masuk event umum. Metadata/source binding menyiapkan mapping outbound, tetapi consumer Connect/SATUSEHAT/alat eksternal belum aktif dan tidak ditandai delivered. Akses hasil/label/viewer memakai route autentikasi tanpa PHI pada query URL dan respons no-store.

Gate engineering diuji dengan PostgreSQL/race, HTTP proxy nyata, barcode decoder, salah/stale pasien, concurrent accept, mismatch/recollect, jadwal bentrok, PACS unavailable, final/amendment immutable, replay dengan privilege dicabut, rollback lintas owner serta satu charge. SOP/provenance akhir: `docs/uat/t09.md`; penyiapan pilot: `docs/import-templates/README-DIAGNOSTICS.md`. Gate operasional mencakup matriks profesi, QC/rentang/unit, barcode/custody, hasil kritis/koreksi, batas waktu, vendor downtime/reconciliation, kapasitas dan recovery yang diterima RS.
