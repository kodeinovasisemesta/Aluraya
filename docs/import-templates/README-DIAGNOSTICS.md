# T09 — Penyiapan pilot laboratorium dan radiologi

Dokumen ini adalah checklist penyiapan dan review, bukan bulk importer atau penerimaan klinis RS. Data klinis, label, spesimen, studi dan hasil dimasukkan melalui workflow Diagnostics terotorisasi agar identitas, versi, sumber, audit serta outbox tetap tercatat dalam transaksi yang sama.

## Urutan penyiapan

1. Tetapkan unit pilot, PIC laboratorium/radiologi, petugas pemroses, verifikator, validator klinis dan reviewer independen. Matriks profesi, privilege, batas kewenangan, SOP spesimen/hasil kritis serta prosedur downtime perlu diterima RS sebelum operasional.
2. Siapkan katalog examination dan procedure validasi aktif milik Master, unit pelayanan, staf tertaut akun, assignment, credential dan privilege People. Role admin saja tidak menggantikan kewenangan klinis untuk merilis hasil.
3. Siapkan profile pemeriksaan dengan jenis lab/radiology, kode pemeriksaan, unit, tindakan validasi dan metadata metode/spesimen/satuan/rentang rujukan. Profile harus ditinjau oleh akun berbeda. Metadata contoh bukan rentang normal, interpretasi otomatis atau rekomendasi terapi.
4. Siapkan tarif pemeriksaan, penjamin/kontrak bila relevan serta mapping Finance T05 yang telah ditinjau. Tinjau hubungan sumber pelaksanaan dengan satu charge; pengajuan order atau spesimen belum berarti pemeriksaan selesai.
5. Siapkan MPI dan encounter T06 yang benar, lalu order lab/radiologi submitted dari dokter yang berwenang pada RME T07. Diagnostics mengambil order melalui owner API dan mempertahankan identitas asal/kanonis beserta versinya.
6. Uji label accession/barcode dengan printer dan scanner pilot. Cocokkan pasien, order, jenis spesimen atau studi sebelum penerimaan/pemrosesan. Label yang ditolak atau mismatch tetap mempunyai jejak; jangan mengganti pasien pada case lama untuk menghilangkan mismatch.
7. Siapkan pelaksanaan manual terotorisasi sebelum mengaktifkan adapter alat/PACS. Status adapter unconfigured/unavailable tidak membuktikan alat berhasil mengirim hasil atau citra telah tervalidasi. Referensi studi bukan berkas citra atau viewer PACS tersertifikasi.

## Format data persiapan yang ditelaah

| Data | Field dan bukti minimum |
| --- | --- |
| Profile | Jenis layanan, examination code, service unit, validation action, method/specimen/unit/reference metadata, source/version dan maker/reviewer |
| Spesimen | Case/accession, label/token, jenis, pengambil/penerima, waktu kejadian, lokasi, alasan penolakan atau mismatch dan kebutuhan recollect |
| Radiologi | Case/accession, modality, jadwal, petugas, bukti mulai/selesai, StudyInstanceUID/reference dan kondisi PACS/downtime |
| Hasil manual | Metode/sumber, nilai atau narasi, satuan, rentang rujukan yang telah ditetapkan, waktu kejadian, penulis, technical validation dan clinical validator |
| Amendemen | Hasil final asal, alasan koreksi, versi baru, penerima/pemberitahuan ulang bila kritis, bukti historis tanpa menimpa laporan lama |
| Hasil kritis | Summary yang ditelaah, waktu kejadian/penerimaan, penerima komunikasi, read-back dan tindak lanjut; acknowledgement dokter dicatat terpisah dari pengiriman |
| Billing | Tarif/coverage yang ditinjau, sumber pemeriksaan terlaksana, charge/Finance intent, kunci deduplikasi dan rekonsiliasi tanpa double charge saat amendemen |

Gunakan data `SYN_*` pada database test terpisah untuk demonstrasi. Tidak ada nama pasien, kode terminologi resmi, hasil pemeriksaan nyata atau rentang klinis yang disediakan checklist ini. Nilai desimal dikirim sebagai string sesuai kontrak, tanpa float atau penafsiran otomatis.

## Bukti penerimaan pilot

- Order diterima sekali meskipun permintaan diulang atau berjalan paralel; pasien/encounter salah atau versi stale ditolak.
- Barcode dapat dipindai pada perangkat pilot dan mengarah ke case/spesimen yang benar.
- Mismatch tertahan sampai rekonsiliasi independen; label/scan/keputusan awal tetap dapat ditelusuri.
- Penolakan dan recollect tidak menyamarkan spesimen asal atau mengizinkan hasil dari spesimen yang tidak diterima.
- Draft/hasil belum dirilis tidak tampil sebagai hasil final RME; technical validation dan clinical release mempunyai actor/waktu terpisah.
- Kewenangan validator yang dicabut menolak release dan replay; final immutable dan amendemen mempertahankan versi sebelumnya.
- Release pertama menghubungkan hasil RME, task, charge, MPI, critical bila ada, audit serta outbox secara atomik; kegagalan satu komponen membatalkan seluruh efek.
- Amendemen tidak membuat charge kedua dan mempunyai jejak pemberitahuan ulang, termasuk koreksi hasil kritis menjadi nonkritis. Acknowledgement hasil lama tidak diubah menjadi pengakuan otomatis versi baru.
- Kegagalan alat/PACS tidak membuat status hasil/citra sukses palsu; prosedur downtime dan pemulihan diterima unit.

Scope T09 merupakan LIS/RIS manual dasar beserta kontrak integrasi, bukan seluruh protokol alat, DICOM/PACS server, portal pasien, TTE tersertifikasi, bank darah atau patologi anatomi. Kontrak dan bukti engineering akhir mengikuti `contracts/openapi/t09.yaml` serta `docs/uat/t09.md`.
