# SOP alur pelayanan Aluraya

Panduan pengembangan dan uji penerimaan bersama petugas RS · 1 Desember 2026 · Acuan implementasi T14.

Keempat gambar memperlihatkan perjalanan pasien dari kedatangan hingga penyelesaian biaya. **Tersedia** mengacu pada fungsi yang sudah diimplementasikan sampai T14. **Target** menandai pekerjaan pengembangan atau aktivasi mitra. Unit RS menetapkan penanggung jawab, hak tindakan, protokol klinis dan keputusan penggunaan operasional.

## 1. Alur layanan rumah sakit

![Pendaftaran bercabang ke rawat jalan, IGD, dan rawat inap. Layanan menggunakan RME, penunjang dan farmasi, lalu meneruskan bukti layanan ke billing, kasir atau klaim, dan keuangan.](referensi-flowchart/01-alur-rumah-sakit.png)

**Mulai** ketika petugas menerima pasien atau menemukan booking yang sesuai. Pilih jalur menurut kejadian aktual.

| Jalur | Tindakan petugas dan bukti serah terima |
| --- | --- |
| Rawat jalan | Petugas loket mencocokkan identitas, booking, sesi poli dan dokter. Setelah check-in, petugas poli menerima tiket dan kunjungan yang sama. |
| IGD | Petugas mencatat waktu kedatangan dan unit. Jika identitas belum jelas, gunakan identitas sementara MPI dan teruskan ke petugas triase berwenang. Serahkan kelengkapan administrasi kepada loket untuk ditindaklanjuti. |
| Rawat inap | Admisi mencatat asal permintaan, unit dan DPJP tujuan. Petugas ruangan mengonfirmasi penempatan aktual pada bed. Untuk perpindahan dari IGD, tautkan episode rawat inap ke episode IGD dan pertahankan kedua nomor kunjungan. |

**Tersedia.** MPI, Frontdesk, episode IGD/rawat inap, bed dan ADT, RME, Care, penunjang, farmasi serta billing/klaim. Reservasi bed menyimpan rencana. Konfirmasi penempatan mencatat okupansi. Saat transfer, penerima mencatat waktu dan lokasi aktual.

**Target.** Tampilkan identitas, nomor kunjungan, unit, tindakan berikutnya, dan petugas tujuan pada **Ringkasan kunjungan**. Loket melihat status administratif, sedangkan akses rincian klinis mengikuti penugasan. Jika unit tujuan atau versi identitas berubah, muat ulang konteks sebelum meneruskan tindakan.

**Uji penerimaan.** Daftarkan pasien IGD dengan identitas sementara tanpa booking poli. Lanjutkan satu kasus ke rawat inap dan pastikan sensus baru menghitung bed terisi saat penempatan terkonfirmasi. Acuan BRS SOP-01 dan SOP-02.

### Cara bayar IGD dan rawat inap · 15 Desember 2026

1. Pada **Registrasi episode**, pilih **Umum** atau pilih penjamin dan kontrak yang berlaku pada tanggal registrasi. Isi kelas awal bila sudah diketahui. Jika dokumen belum tersedia, pilih **Lengkapi setelah registrasi**. Jika hanya penjamin yang diketahui, pilih penjamin dan biarkan kontrak kosong. Layanan dan pencatatan tindakan tetap berjalan.
2. Untuk melengkapi episode yang tertunda, buka ringkasan episode → **Penjamin dan kelas pelayanan** → **Lengkapi cara bayar**. Cocokkan identitas dan bukti, lalu isi alasan dan referensi bukti. Penetapan hanya sekali. Bila penjamin sudah tercatat, kontrak harus miliknya. Hindari memilih umum sebagai jalan pintas. Konfirmasi internal ini terpisah dari pemeriksaan kepesertaan dan SEP.
3. Saat **Ajukan rawat inap** dari IGD, pilihan **Ikuti IGD** memeriksa ulang kontrak pada waktu admisi. Periksa hasil pada kedua episode. Jika keduanya masih tertunda, lengkapi masing-masing. Kelas rawat inap mengikuti penempatan aktual.
4. Di RME, periksa waktu tindakan dan kelas yang tampil. Simpan tanpa tarif bila cara bayar belum lengkap. Setelah konfirmasi, Billing dapat memilih tarif pada daftar tindakan tertunda. Di **Penempatan & biaya kamar**, setiap segmen memakai kelas dan waktu awal okupansinya sendiri. Perbedaan penjamin, kontrak atau kelas harus ditelaah sebelum mencatat biaya.

**Contoh uji** — Pasien pindah dari kelas A ke B pukul 10.00 WIB. Catat tindakan pukul 09.59 tanpa tarif lalu pilih tarif setelah pasien pindah. Daftar tetap memakai kelas A. Tindakan tepat pukul 10.00 memakai kelas B. Konfirmasi ulang dengan permintaan baru harus ditolak dan biaya lama tetap utuh.

## 2. Pendaftaran dan antrean

![Pasien datang melalui loket, web atau Mobile JKN. Petugas mencocokkan identitas, memilih penjamin, melakukan pemeriksaan BPJS bila relevan, lalu mencatat antrean poli dan status sinkronisasi JKN.](referensi-flowchart/02-pendaftaran.png)

**Loket rawat jalan yang tersedia.** Buka **Loket hari ini**. Untuk pasien datang langsung, pilih **Daftarkan pasien**, cari atau buat identitas MPI, pilih sesi poli hari ini dan penjamin, lalu periksa dan simpan booking. Untuk booking lama, tekan **Check-in** pada baris pasien atau gunakan **Check-in booking** untuk mencarinya. Cocokkan dua pengenal sesuai MPI terbaru dan tekan **Konfirmasi check-in**. Nomor yang tampil adalah tiket loket. Setelah tahap loket selesai, sistem menerbitkan tiket poli. Bila halaman tertutup setelah check-in, buka **Lihat nomor antrean** pada booking yang sama.

**Latihan lokal.** Di fasilitas simulasi, administrator demo dapat memilih **Siapkan Demo Hari Ini**. Periksa sepuluh indikator, catat nomor RM serta sesi, lalu lanjutkan pendaftaran, check-in atau kunjungan aktif. Cocokkan identitas setiap kali berpindah tahap. Ikuti [panduan demo harian](PANDUAN-DEMO-RAWAT-JALAN.md) untuk urutan akun dan bukti yang perlu diperiksa.

**Perjalanan pasien.** Buka **Ringkasan kunjungan** melalui tiket atau tautan **Perjalanan pasien** di loket. Pilih **Muat ulang rincian** setelah unit lain memperbarui data. Hanya tahap dalam wewenang pengguna yang terlihat. Bila tahap tidak tampil, periksa akun dan penugasan sebelum menyimpulkan bahwa pekerjaan belum dilakukan. Konfirmasi akhir antrean, penyelesaian klinis, pelunasan dan pembukuan masing-masing melalui modul pemiliknya.

### Dari tiket loket sampai antrean dokter

1. Pada tiket loket, pilih **Ringkasan kunjungan**. Cocokkan nama, nomor RM, tanggal lahir, poli dan dokter dengan pasien. Jika identitas berbeda, periksa MPI dan bukti pendaftaran sebelum memanggil pasien.
2. Di **Perjalanan antrean**, pilih tiket yang sedang menunggu. Panggil pasien, mulai pelayanan, lalu selesaikan tahap setelah pelayanan di meja itu selesai. Periksa konfirmasi untuk setiap tindakan. Penyelesaian loket menerbitkan nomor poli. Penyelesaian poli menerbitkan nomor dokter. Jika respons terputus, muat ulang rincian dan periksa nomor serta status pada kunjungan yang sama.
3. Perawat dengan shift dan kewenangan aktif membuka **Buka asuhan keperawatan**. DPJP yang berwenang membuka **Buka RME dokter**. Gunakan identitas terkini di ruang kerja profesi ketika mencatat. Petugas loket dapat meninjau antrean dan bukti administratif sesuai akses. Setelah kebutuhan administratif terpenuhi, gunakan konfirmasi penyelesaian administratif tersendiri.
4. Petugas penunjang membuka menu **Laboratorium** atau **Radiologi**. Dari kasus pemeriksaan, pilih tautan kembali untuk melanjutkan daftar layanan asal. Jika penjamin meminta bukti eksternal, periksa status konektor dan bukti manual yang sudah tercatat.

### Perpindahan dari episode dan invoice

| Titik kerja | Langkah petugas | Hasil yang diperiksa |
| --- | --- | --- |
| IGD ke rawat inap | Pada episode IGD yang masih memenuhi syarat, pilih **Ajukan rawat inap**, periksa pasien lalu pilih unit dan dokter tujuan. Buka episode rawat inap yang terbentuk dan pilih **Buka admisi episode ini**. | Daftar tunggu ADT menampilkan permintaan untuk episode anak. Penempatan bed membutuhkan tindakan tersendiri. Tautan asal kembali ke IGD pasien yang sama. |
| Invoice ke kasir | Dari ringkasan rawat jalan, pilih **Buka invoice** apabila tagihan sudah terbentuk. Pada invoice terbit dengan saldo yang bisa dibayar, pilih **Terima pembayaran**, periksa pihak pembayar dan nominal, lalu konfirmasi. | Periksa saldo dan bukti penerimaan pada invoice tersebut. Pembayaran yang menunggu konfirmasi penyedia ditindaklanjuti melalui status transaksi. |
| Invoice ke klaim | Untuk kewajiban penjamin, pilih **Siapkan klaim**, periksa profil yang sesuai dan konfirmasi pembuatan. Jika kasus sudah ada, pilih **Buka kasus**. | Cocokkan pasien, invoice dan penjamin. Dari kasus klaim, gunakan tautan kembali ke invoice asal. Pengajuan ke pihak luar mengikuti proses klaim tersendiri. |

**Lingkup gambar.** Alur antrean poli berlaku untuk rawat jalan. Petugas loket bertanggung jawab atas identitas dan check-in. Petugas penjamin menindaklanjuti bukti administratif. Operator integrasi merekonsiliasi hasil dari mitra.

1. Cari pasien dengan nomor RM atau NIK. Gunakan nama dan tanggal lahir untuk memperjelas kandidat. Cocokkan dua pengenal sebelum memilih pasien. Jika pasien baru, buat identitas melalui MPI. Kirim kandidat ganda ke telaah identitas. Untuk latihan I01, petugas dapat memeriksa nomor IHS melalui panel SATUSEHAT setelah memilih pasien. Hasil pencocokan IHS dan verifikasi penjamin memiliki catatan masing-masing.
2. Pilih booking yang cocok, atau buat booking pada sesi poli/dokter yang tersedia. Rekam asal kedatangan berdasarkan bukti. Sebagai **target**, hubungkan web pasien dan Mobile JKN ke booking yang sama saat kanal siap.
3. Pilih penjamin. Untuk umum, tinjau tarif dan porsi pasien. Untuk asuransi, catat penjamin, kontrak dan bukti jaminan. Untuk BPJS, periksa kelengkapan kepesertaan, rujukan atau surat kontrol sesuai skenario. Saat ini petugas mencatat pemeriksaan lokal beserta sumber, waktu dan referensi SEP manual. **Target** pengembangannya adalah pemeriksaan eligibilitas, validasi rujukan dan penerbitan SEP melalui VClaim sesuai akses RS. Pada jalur tersebut, simpan hasil dan nomor dari mitra.
4. Cocokkan pasien, sesi, penjamin dan status administrasi. Untuk kunjungan hari ini yang memenuhi syarat, lakukan check-in lalu tampilkan nomor antrean lokal. Petugas loket, poli, dan dokter mencatat waktu tahap masing-masing. Setelah **integrasi Antrean JKN** aktif, kirim pembaruan sesuai kejadian aktual dan simpan status serta referensi respons.

### Memantau tugas dan serah terima antarunit

1. Buka **Ringkasan → Tugas aktif** atau lonceng **Notifikasi antarunit**. Periksa waktu pembaruan. Daftar dihitung ulang setiap menit saat halaman aktif. Gunakan **Perbarui** setelah serah terima. Bila daftar gagal dimuat, periksa modul asal dan akses akun sebelum menyimpulkan pekerjaan sudah selesai.
2. Angka menunjukkan banyaknya pekerjaan per jenis. Bila ada beberapa catatan, buka daftar dan pilih catatan yang sesuai. Untuk satu catatan yang memiliki tautan langsung, buka rinciannya. Cocokkan identitas dan nomor kunjungan, order atau bukti sebelum bertindak. Notifikasi tidak menampilkan nama, nomor RM atau nilai pembayaran.
3. Loket memantau check-in dan antrean hari berjalan. Perawat memeriksa asesmen sesuai shift. DPJP memeriksa kunjungan terbuka dan hasil yang dirilis. Lab, radiologi dan farmasi menerima order yang diajukan dan menindaklanjuti kasus yang sedang diproses sesuai kewenangan.
4. Billing memeriksa tindakan tanpa tarif, biaya yang belum ditagih dan draf invoice. Kasir memeriksa porsi pasien yang masih terutang. Keuangan memeriksa sumber tanpa jurnal, jurnal yang diajukan untuk persetujuan dan jurnal yang siap dibukukan melalui akun terpisah. Tinjau juga draf yang belum diajukan di modul asal.
5. Selesaikan pekerjaan di modul asal. Membuka lonceng tidak menyatakan pekerjaan selesai. Notifikasi hasil DPJP mencakup kunjungan yang masih terbuka secara klinis. Tetap dokumentasikan komunikasi hasil kritis, penerima dan tindak lanjut, termasuk hasil terlambat atau koreksi setelah penutupan sesuai prosedur unit.

Latihan per akun tersedia di [demo empat layanan](PANDUAN-DEMO-EMPAT-LAYANAN.md).

### Memeriksa IHS pasien uji di loket

1. Di **Loket hari ini → Daftarkan pasien**, pilih identitas pasien uji. Panel **IHS pasien · SATUSEHAT** juga tersedia saat membuka check-in booking dan detail identitas kanonis di MPI.
2. Periksa mode konektor. Saat **Sandbox nonaktif**, lanjutkan pendaftaran lokal. Pada fasilitas uji yang sudah dikonfigurasi, cocokkan identitas lalu pilih **Cari IHS di sandbox**. Tombol tersedia bagi petugas MPI berwenang dengan satu NIK uji yang didukung. Membuka halaman hanya membaca status lokal. [Daftar pasien uji Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/fhir/resources/patient/)
3. Jika IHS ditemukan, periksa nomor dan waktu pencocokan pada pasien tersebut. Hasil ambigu, tersamarkan atau bentrok dengan ikatan lama perlu ditelaah petugas MPI. Untuk identitas yang berubah, buka kembali identitas terkini dan ulangi pencocokan. Untuk identitas yang digabung, buka pasien kanonis.
4. Jika respons terlambat, pilih **Muat ulang status IHS**. Ulangi pencarian saat tombol tersedia. Sambil menunggu, petugas dapat melanjutkan booking, check-in, dan mencetak tiket antrean lokal. Nomor IHS pada panel berasal dari lingkungan uji. Pengiriman kunjungan dan verifikasi penjamin mempunyai proses tersendiri.

### Mengirim registrasi rawat jalan ke sandbox

1. Setelah check-in dan nomor antrean terbit, buka **Ringkasan kunjungan** dari tiket. Di **Registrasi rawat jalan · SATUSEHAT**, periksa mode dan kendala yang ditampilkan. Bila IHS belum cocok, periksa pasien melalui MPI. Bila pemetaan belum tersedia, minta pengelola integrasi mencocokkan organisasi, poli dan dokter uji.
2. Petugas yang memiliki akses loket dan izin mengelola integrasi meninjau pasien, poli, dokter dan waktu kedatangan, lalu mengonfirmasi pengiriman. Hasil *diterima* beserta ID Encounter mengacu pada registrasi `arrived` di sandbox.
3. Jika hasil pengiriman belum pasti, pilih **Periksa registrasi di SATUSEHAT**. Sistem mencari bukti permintaan sebelumnya. Jika proses sebelumnya terhenti, muat ulang status setelah dua menit untuk membuka pemeriksaan. Bila bukti kosong, ambigu atau belum lengkap, teruskan penelusuran kepada pengelola integrasi. Selama penelusuran, petugas dapat melanjutkan pelayanan dan antrean lokal.
4. Jika MPI atau pemetaan berubah sesudah pengiriman, tinjau peringatan sumber berubah dan referensi transaksi asal. Bukti penerimaan registrasi tetap menjadi bagian riwayat.

### Mencatat mulai pemeriksaan dokter di sandbox

1. Saat dokter mulai melayani pasien, petugas memilih **Mulai layani** pada tiket tahap **Dokter**. Pengiriman memakai waktu pertama layanan dokter dimulai. Jika pasien dipanggil ulang setelah sempat dilewati, riwayat menyimpan waktu mulai pertama.
2. Operator integrasi membuka **Ringkasan kunjungan → Pemeriksaan dokter · SATUSEHAT**. Cocokkan pasien, poli, dokter, waktu mulai dan ID Encounter sandbox dengan kunjungan yang sedang ditangani. Jika bukti kedatangan masih tertunda, periksa registrasi dari panel kedatangan terlebih dahulu.
3. Pilih **Tinjau pembaruan**, periksa rincian, lalu pilih **Kirim pembaruan ke sandbox**. Pesan *Waktu mulai pemeriksaan dokter terkonfirmasi* berarti ada bukti waktu mulai pada Encounter yang sama. Nomor versi dan waktu konfirmasi membantu petugas menelusuri bukti itu.
4. Bila respons terputus, pilih **Muat ulang status pemeriksaan**, lalu **Periksa status Encounter di sandbox** saat tersedia. Jika waktu, identitas atau riwayat mitra berbeda, serahkan referensi kunjungan kepada pengelola integrasi untuk ditelaah. Petugas poli tetap melanjutkan pemeriksaan dan mengisi RME lokal. DPJP menangani diagnosis di RME sesuai bagian 3. Penutupan Encounter sandbox ditangani DPJP pada bagian 3. [Panduan rawat jalan Kemenkes](https://satusehat.kemkes.go.id/platform/docs/id/interoperability/rme-rawat-jalan/)

**Jika mitra lambat atau terputus.** Simpan waktu, referensi upaya, status *menunggu konfirmasi*, alasan dan petugas tindak lanjut. Periksa status permintaan yang sudah dikirim sebelum mencoba lagi. Petugas mengikuti SOP downtime RS untuk kelanjutan administrasi. Saat kanal belum aktif, gunakan label *Manual* atau *Belum terhubung*.

**Uji penerimaan.** Pengulangan permintaan check-in yang sama menghasilkan satu kunjungan dan rangkaian tiket yang sama. Dalam uji konektor, simulasi SEP yang sudah terbit di mitra tetapi responsnya terlambat. Petugas harus dapat menemukan nomor tersebut lewat rekonsiliasi. Acuan BRS SOP-01, SOP-14 dan SOP-19.

## 3. Pelayanan klinis

![Asesmen perawat diteruskan ke pemeriksaan dokter. Dokter dapat memesan lab, radiologi atau farmasi. Penyelesaian klinis, penagihan dan pengiriman ke SATUSEHAT mempunyai tindak lanjut masing-masing.](referensi-flowchart/03-pelayanan-klinis.png)

| Pelaku | Langkah dan hasil yang diserahkan |
| --- | --- |
| Perawat atau bidan yang ditugaskan | Buka pasien pada unit dan shift aktif, cocokkan identitas, catat keluhan dan hasil asesmen dengan waktu kejadian serta penulis. Di Care pilih **Buat asesmen awal**, catat keluhan, tanda vital yang diukur beserta satuan dan waktu, serta riwayat alergi dan sumbernya. Simpan draft, periksa kembali lalu finalkan. Dokter membaca asesmen final dan addendum di RME. |
| DPJP | Baca asesmen, rekonsiliasi alergi, dokumentasikan pemeriksaan, SOAP, diagnosis, tindakan dan tindak lanjut. Kirim order lab, radiologi atau resep sesuai kebutuhan kunjungan. Simpan nomor order untuk melacak setiap pekerjaan. Kunjungan tanpa order bisa diteruskan ke langkah penyelesaian. |
| Petugas lab, radiologi, farmasi dan perawat | Unit menerima order pasien yang sesuai. Lab memeriksa identitas spesimen dan merilis hasil. Radiologi menautkan pemeriksaan dengan ekspertise yang dirilis. Farmasi menelaah resep dan mencatat penyerahan aktual. Jika obat diberikan di unit, perawat mencatat pemberian aktual di eMAR. Untuk hasil kritis, dokumentasikan komunikasi, penerima, waktu dan tindak lanjut sesuai kewenangan. |
| DPJP, petugas administrasi dan operator integrasi | Pada RME rawat jalan, DPJP membuka **Tinjau akhir kunjungan**, memeriksa dokumen final, order, pekerjaan dan hasil kritis. Pilih dokumen final, catat rencana tindak lanjut untuk pekerjaan yang belum selesai, dan konfirmasi sebagai penanggung jawab. Waktu selesai klinis disimpan tersendiri dari penyelesaian administratif dan pembayaran. Setelah **integrasi I01** aktif, operator memantau pengiriman SATUSEHAT sejak registrasi kunjungan dan pembaruan sesuai data klinis yang tersedia. |

**Pemeriksaan tarif rawat jalan.** Periksa layanan, waktu, penjamin, jumlah dan nilai meskipun tarif sudah terpilih. Pada tindakan poli, sistem menawarkan tarif tunggal yang sesuai dengan konteks pembayaran saat pelaksanaan. Untuk pasien umum yang memenuhi syarat, periksa pula pilihan otomatis saat rilis pertama hasil lab atau radiologi dan pada tiap baris serah obat terverifikasi. Pilihan baru berlaku setelah petugas mengonfirmasi tindakan terkait. Bila pilihan tidak tunggal atau konteks tidak lengkap, verifikasi tarif secara manual. Jika pilihan sudah berubah, muat ulang dan tinjau kembali sebelum menyimpan. Koreksi hasil tidak menambah biaya rilis baru.

**Pencatatan tindakan poli.** DPJP membuka rincian order tindakan yang telah dikirim, lalu memilih **Catat tindakan terlaksana**. Cocokkan pasien dan tindakan, isi waktu pelaksanaan serta bukti, lalu simpan. Bila tarif yang sesuai tersedia, DPJP dapat memilihnya. Bila tarif belum dipilih, petugas membuka **Billing & kasir → Tindakan tertunda**, mencocokkan identitas dan memilih tarif yang berlaku untuk waktu pelaksanaan. Petugas Billing memeriksa sumber biaya pada kunjungan sebelum memasukkannya ke invoice.

### Pemeriksaan laboratorium dari rawat jalan

1. **DPJP** membuat order laboratorium pada RME dengan pemeriksaan, prioritas dan instruksi, lalu mengajukannya. Pastikan status menunjukkan order sudah diajukan; draft belum masuk worklist laboratorium.
2. **Petugas laboratorium** membuka **Laboratorium → Order menunggu**, mencocokkan dua pengenal pasien dan order, memilih profil yang sesuai, lalu menerima order. Kasus dan accession yang terbentuk tetap merujuk kunjungan dan order asal.
3. Pada kasus, petugas mencatat pengambilan, memeriksa barcode dan penerimaan spesimen, lalu mencatat mulai dan selesainya pemeriksaan. Spesimen yang tidak cocok atau ditolak mengikuti alur penanganan mismatch atau pengambilan ulang, bukan dilewati.
4. Penulis menyimpan hasil manual dengan metode, nilai, satuan, sumber dan waktu. Petugas lain memvalidasi secara teknis; validator klinis yang mempunyai penugasan dan kewenangan yang berlaku meninjau lalu merilisnya. Pada rilis pertama, hasil diterbitkan ke RME, task diselesaikan dan satu charge dibuat menggunakan tarif serta mapping yang berlaku.
5. **DPJP** membaca hasil di tab **Hasil penunjang** kunjungan. Pengguna yang juga memiliki izin penunjang dapat membuka kasus yang sudah diterima dari task order; halaman kasus tetap memeriksa otorisasi. Draft dan hasil yang belum dirilis tidak dianggap hasil final.
6. **Billing** meninjau charge dari kunjungan yang sama dan memasukkannya ke invoice sesuai bukti. Amendemen hasil mempertahankan riwayat dan tidak menciptakan charge kedua. Jika hasil dirilis setelah selesai klinis, ikuti rencana tindak lanjut DPJP dan periksa hasil terbaru pada kunjungan asal.

Proses manual ini tidak membuktikan koneksi alat laboratorium, LIS eksternal, atau pengiriman SATUSEHAT. Ketentuan rinci spesimen, hasil kritis, validasi dan downtime mengikuti [SOP Diagnostics T09](uat/t09.md).

### Pemeriksaan dan ekspertise radiologi rawat jalan

1. **DPJP** membuat order radiologi dengan pemeriksaan, prioritas dan instruksi, lalu mengajukannya. **Petugas radiologi** membuka worklist radiologi, mencocokkan dua pengenal dan menerima order dengan profil yang sesuai. Penerimaan membentuk kasus dan accession; belum merupakan bukti pemeriksaan.
2. Petugas menjadwalkan modality serta waktu pemeriksaan, lalu mencocokkan pasien dan accession. Catat referensi studi yang benar-benar tersedia atau status alat/PACS tidak tersedia beserta alasannya; referensi manual tidak membuktikan citra tersedia. Pindai accession dan catat mulai serta selesainya pemeriksaan sesuai bukti.
3. Penulis mencatat draft temuan, kesan atau laporan dengan metode dan sumber. Petugas lain memvalidasi secara teknis; validator klinis berwenang menelaah dan merilis ekspertise. Draft atau hasil yang hanya tervalidasi teknis belum menjadi hasil final di RME.
4. **DPJP** meninjau hasil rilis pada **Hasil penunjang** di kunjungan asal, termasuk hasil yang diterima setelah selesai klinis sesuai rencana tindak lanjut. Koreksi memakai amendemen dan mempertahankan versi sebelumnya.
5. **Billing** meninjau charge dari rilis pertama dan menagihnya sesuai sumber pemeriksaan yang benar. Amendemen tidak membuat charge kedua. Pembayaran dan status klinis tetap terpisah.

PACS, alat, modality worklist, dan viewer eksternal hanya dinyatakan terhubung setelah konfigurasi serta bukti mitra terverifikasi. Rincian hasil kritis, penolakan dan downtime mengikuti [SOP Diagnostics T09](uat/t09.md).

### Resep dan penyerahan farmasi rawat jalan

1. **DPJP** meninjau alergi dan sumbernya pada RME, lalu membuat e-resep dari formularium aktif. Isi instruksi dosis, rute, frekuensi, durasi dan jumlah berdasarkan keputusan klinis; simpan draft dan ajukan. Draft belum masuk antrean farmasi.
2. **Petugas farmasi** membuka worklist resep, mencocokkan pasien dan kunjungan, serta menerima resep dengan kebijakan farmasi yang aktif. Apoteker berwenang menelaah keselamatan menggunakan sumber yang ditetapkan. Jika ada ketidakpastian atau risiko, ajukan klarifikasi dan tunggu keputusan dokter; kondisi belum diketahui tidak dianggap aman secara otomatis.
3. **Apoteker yang menyiapkan** memilih batch yang layak dengan mempertimbangkan FEFO, mengisi jumlah dan bukti persiapan. Penyimpanan persiapan mencadangkan stok; obat belum dianggap diserahkan. Stok kedaluwarsa, dikarantina atau ditarik tidak boleh dipilih.
4. **Apoteker berbeda yang berwenang** memverifikasi pasien, resep, persiapan, batch dan jumlah. Ketika obat benar-benar diserahkan, catat penerima, waktu, bukti dan tarif. Penyerahan yang sukses mencatat pengeluaran stok, task resep serta biaya dalam transaksi yang sama. Pengulangan permintaan yang sama tidak boleh menggandakan pengeluaran atau biaya.
5. **Billing dan kasir** memeriksa charge dari penyerahan aktual pada kunjungan yang sama, menerbitkan invoice dan mencatat penerimaan sesuai kewajiban. Penyerahan obat bukan bukti obat sudah diberikan atau dikonsumsi; pemberian di unit dicatat terpisah dalam eMAR.

Jika obat dikembalikan, petugas farmasi mencatat retur terhadap penyerahan dan menyimpan stok dalam karantina. Dari rincian retur, petugas dengan akses Billing dapat mencari dan membuka kandidat invoice; petugas lain meneruskan ID retur lengkap kepada Billing. Petugas Billing juga dapat melihat antrean **Retur farmasi** untuk retur yang belum memiliki keputusan finansial. Role peninjau Billing yang telah mengaktifkan MFA dapat membaca antrean, invoice dan valuasi tanpa kewenangan membuat atau menyetujui transaksi. Role pengaju kredit retur dan reviewer kredit retur memakai akun berbeda untuk mengajukan dan memutuskan credit note bersumber retur farmasi; persetujuan dapat mengubah kewajiban invoice dan refund memerlukan proses terpisah. Retur tanpa invoice tetap terlihat; jika kredit sudah menunggu review, lanjutkan melalui **Review koreksi**. Billing mencocokkan pasien dan invoice, memeriksa valuasi terbaru, lalu dapat mengajukan credit note untuk review independen. Tidak ada kredit atau refund otomatis; retur paket memerlukan valuasi manual sesuai kebijakan.

Ketentuan klarifikasi, persiapan parsial, retur, obat berkontrol dan bukti rinci mengikuti [SOP farmasi T10](uat/t10.md). Peran, sumber interaksi, formularium dan prosedur aktual memerlukan penerimaan rumah sakit.

**Jika hasil masih tertunda atau dikoreksi.** Catat order asal, penanggung jawab dan cara menindaklanjuti sesuai protokol unit. Hasil yang dirilis sesudah pasien pulang tetap terkait dengan kunjungan asal. Pertahankan versi hasil sebelumnya dan simpan koreksi dokumen final sebagai addendum.

**Uji penerimaan.** Jalankan satu kunjungan tanpa order dan satu dengan lab serta resep. Periksa bahwa dokter mendapat hasil yang dirilis, bahwa penyerahan obat dan pemberian di unit memiliki bukti sendiri, serta bahwa amendemen hasil mempertahankan riwayat dan hanya ada satu biaya untuk pelaksanaan semula. Acuan BRS SOP-03 sampai SOP-08 dan SOP-19.

### Mengirim diagnosis akhir rawat jalan ke sandbox

1. **Pengelola katalog** menyiapkan kode, nama dan versi ICD-10 beserta padanan SNOMED CT untuk diagnosis. Reviewer RS memeriksa padanan terhadap terminologi yang berlaku, lalu menyetujui revisinya. RME menyimpan pasangan tersebut bersama diagnosis saat dokter memfinalisasi dokumen. [Panduan diagnosis rawat jalan Kemenkes, bagian 13](https://satusehat.kemkes.go.id/platform/docs/id/interoperability/rme-rawat-jalan/)
2. **DPJP** mencocokkan pasien, memfinalisasi dokumen dan memilihnya pada **RME → Timeline → Tinjau akhir kunjungan**. Setelah keputusan selesai klinis tersimpan, buka **Diagnosis akhir · SATUSEHAT**. Periksa bahwa registrasi sandbox telah diterima untuk kunjungan yang sama.
3. Untuk setiap diagnosis yang siap, pilih **Tinjau diagnosis**. Cocokkan identitas pasien, dokumen sumber, peran utama atau sekunder, kode dan uraian ICD-10 serta SNOMED CT. Periksa ID Encounter sebelum memilih **Kirim diagnosis ke sandbox**. Baca status dan ID Condition pada baris diagnosis tersebut.
4. Jika respons terputus atau penerimaan belum pasti, periksa status lokal lalu pilih **Periksa penerimaan diagnosis**. Jika belum ditemukan, periksa lagi saat mitra tersedia. Hasil ganda atau berbeda diteruskan ke pengelola integrasi dengan referensi kunjungan dan dokumen. Bila suatu diagnosis sudah terkonfirmasi, bukti penerimaannya tetap tersedia.
5. Jika pemetaan pada dokumen final belum lengkap, mintakan telaah kode kepada penanggung jawab katalog. Persetujuan revisi katalog baru berlaku untuk dokumen yang difinalisasi sesudahnya. Saat menutup kunjungan, DPJP juga dapat memilih satu addendum final langsung pada dokumen asli yang ditandatanganinya. Alur ini memakai diagnosis yang tertulis pada addendum terpilih. Jika ada versi lanjutan atau addendum lain pada dokumen asal, atau koreksi sesudah kunjungan ditutup, periksa riwayat dan teruskan perbedaan kepada penanggung jawab koreksi. Koreksi Condition yang telah diterima memerlukan alur tersendiri.

### Menutup Encounter rawat jalan di sandbox

1. Setelah pasien meninggalkan rumah sakit, DPJP mencatat waktu kepulangan yang sebenarnya pada **RME → Timeline → Tinjau akhir kunjungan → Penutupan kunjungan · SATUSEHAT**. Sumber waktu kepulangan dan waktu selesai klinis mempunyai catatan masing-masing.
2. Pastikan registrasi dan mulai pelayanan sudah terkonfirmasi serta seluruh diagnosis final mempunyai ID Condition sandbox. Pilih **Tinjau penutupan** dan cocokkan pasien, waktu kepulangan, diagnosis serta ID Encounter sebelum mengirim.
3. Bila penerimaan belum pasti, pilih **Periksa penutupan di sandbox**. Jika hasil berbeda atau tidak ditemukan, teruskan penelusuran kepada pengelola integrasi dengan referensi kunjungan. Informasi kondisi kepulangan dan tindak lanjut mengikuti pengembangan integrasi berikutnya.
4. Jika waktu yang sudah dicatat keliru, pilih **Koreksi waktu kepulangan**, masukkan waktu yang sebenarnya dan alasan, lalu konfirmasikan. Riwayat menampilkan waktu asal dan setiap koreksi beserta pencatat. Koreksi dapat dilakukan saat konektor nonaktif.
5. Jika penutupan sudah diterima sandbox dan waktu lokal berbeda, buka panel pengiriman koreksi. Cocokkan pasien, ID Encounter, waktu pada bukti mitra dan waktu baru, lalu konfirmasikan pengiriman. Bila hasil belum pasti, periksa penerimaan pada panel yang sama. Jika hasil mitra berbeda, format durasi belum dapat dihitung, atau terjadi konflik versi, teruskan referensi Encounter dan riwayat kepada pengelola integrasi.

## 4. Billing, klaim, dan keuangan

![Billing rawat jalan membagi kewajiban pasien dan BPJS. Kasir menerima pembayaran pasien, casemix mengelola klaim, lalu keuangan merekonsiliasi penerimaan, jurnal, buku besar dan laporan.](referensi-flowchart/04-keuangan.png)

1. **Petugas billing** meninjau komponen biaya dan bukti layanan pada kunjungan. Sumber mencakup tindakan poli yang telah dicatat DPJP, rilis hasil pertama lab/radiologi, penyerahan obat, dan perhitungan segmen kamar yang selesai ditempati sesuai kebijakan. Terbitkan invoice dengan porsi pasien dan penjamin. Satu kunjungan dapat memiliki kedua porsi. Role petugas invoice dapat mencari nomor RM lengkap melalui Billing, memilih charge langsung yang belum terikat, memuat identitas pasien terkini dari konteks sumber, membuat draft dan menerbitkan invoice; charge harus sesuai pasien dan kunjungan yang sama. Kasir juga dapat menggunakan nomor RM untuk menemukan invoice. Pencarian RM lama diselesaikan ke identitas kanonis dan petugas tetap mencocokkan pasien sebelum tindakan. Role ini tidak menerbitkan invoice paket atau menangani pembayaran. Jika draft sendiri keliru, petugas mengajukan pembatalan beralasan kepada reviewer pembatalan draft yang berbeda dari pembuat maupun pengaju. Penerbitan tertahan selama menunggu; hanya persetujuan melepaskan binding charge. Role reviewer terbatas pada draft charge langsung yang belum pernah diterbitkan.
2. **Kasir** membuka invoice, memeriksa pembayar, saldo, deposit, nominal, serta metode yang aktif. Catat shift untuk tunai atau referensi sesuai kanal. Keluarkan kuitansi setelah penerimaan terkonfirmasi. Untuk hasil digital yang belum pasti, periksa transaksi asal dan lanjutkan ke rekonsiliasi. Untuk alur tunai pasien, role kasir terbatas membuka dan mengajukan penutupan shift sendiri serta menerima uang pada invoice terbit; reviewer shift berbeda memeriksa hitungan dan menyetujui penutupan atau mengembalikannya untuk hitung ulang. Kasir mengajukan kembali hitungan dan bukti; pergerakan tunai tetap dibekukan selama proses tersebut. Role ini tidak mencakup penerimaan penjamin, deposit, digital atau refund.
3. **Casemix dan reviewer** memilih invoice terbit dengan porsi penjamin positif. Pada invoice, pilih **Siapkan klaim** atau **Buka kasus** untuk meninjau kasus yang sudah terhubung. Lengkapi coding, dokumen final, hasil grouping berversi, nilai, dan pemeriksaan paket. Saat ini petugas mencatat hasil grouper manual, penyerahan paket dan respons dengan bukti. **Target I03** mencakup pengajuan melalui konektor E-Klaim/grouper yang diotorisasi. Untuk permintaan perbaikan atau sengketa, tetapkan PIC, tenggat dan tindak lanjut sesuai prosedur unit. **Target form sengketa** menghimpun alasan, PIC, tenggat dan bukti dalam satu kasus. Simpan versi paket dan bukti respons.
4. **Petugas rekonsiliasi** mencocokkan nilai yang disetujui dengan bukti penerimaan dana penjamin, refund yang relevan dan sisa piutang. Pembayaran parsial tetap memperlihatkan saldo. Petugas dapat menelusuri bukti uang dari klaim atau invoice.
5. **Keuangan** mencocokkan sumber biaya dan penerimaan dari kunjungan yang sama. Tautkan penerimaan langsung ke kas atau bank berdasarkan bukti. Jika pemilik buku besar adalah Aluraya, pembuat memeriksa pemetaan akun dan periode, menyiapkan draf per sumber, lalu mengajukan peninjauan. Pemeriksa independen meninjau dan menyetujui. Petugas pembukuan dengan sesi terverifikasi memeriksa ulang dan membukukan. Periksa ID entri, keseimbangan debit dan kredit serta setiap pembalikan di [buku besar](PANDUAN-BUKU-BESAR-NATIVE.md). Label sumber `native_pending` dapat tetap tersimpan setelah pembukuan. Bila pemiliknya ERP, ikuti proses dan periksa bukti dari ERP.

### Klaim penjamin dan pemisahan penerimaan

1. Pastikan invoice terbit dengan porsi penjamin positif serta dokumen klinis final. Pilih profil klaim yang sesuai dengan jenis penjamin pada snapshot invoice. Lengkapi coding dan bukti dari sumber yang dapat ditelusuri; status siap hanya menyatakan kelengkapan lokal.
2. Bentuk dan ajukan paket, lalu reviewer berbeda memeriksa sumber dan menyetujui. Ekspor internal bukan bukti pengiriman atau penerimaan oleh mitra. Handoff dan respons hanya dicatat berdasarkan kejadian serta bukti yang benar-benar ada; untuk latihan, tandai seluruh bukti sebagai simulasi.
3. Catat pembayaran pasien dan penjamin pada pihak yang benar. Respons klaim yang diterima bukan bukti uang; rekonsiliasi settlement memerlukan penerimaan penjamin yang confirmed dan sesuai nilai accepted. Penerimaan pasien tidak dapat menggantikan bukti penjamin.
4. Bila klaim diterima atau dibayar sebagian, tampilkan sisa kewajiban pasien dan penjamin secara terpisah. Status settlement klaim `paid` berarti nilai accepted telah direkonsiliasi; status tersebut tidak otomatis menyatakan seluruh invoice lunas. Jika ada refund atau perubahan invoice, tinjau kembali settlement.

Proses manual ini belum melakukan validasi peserta atau SEP melalui VClaim, menjalankan grouper nasional, mengirim klaim ke BPJS, atau membukukan jurnal. Prosedur lengkap, koreksi dan kondisi respons tidak pasti mengikuti [SOP klaim T11](uat/t11-claims.md).

### Menyiapkan master Cash & Bank dan saldo awal

Petugas Finance menyiapkan draft kas atau rekening dengan akun COA aset aktif, tanggal, nilai dan bukti saldo awal. Reviewer yang berbeda menelaah dan menyetujui atau mengembalikan untuk diperbaiki. Periksa kemungkinan rekening ganda secara manual dan gunakan hanya empat digit terakhir nomor rekening. Persetujuan mencatat master dan bukti saldo awal; belum membuat jurnal, saldo berjalan maupun rekonsiliasi bank. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Mengaitkan penerimaan tunai ke kas

Pada rincian master kas yang disetujui, Finance menelusuri kandidat penerimaan invoice tunai dan memeriksa bukti kas tujuan. Petugas mencatat kaitan secara eksplisit; reviewer berbeda membatalkan kaitan yang keliru dengan alasan. Nominal merupakan penerimaan bruto dan refund ditindaklanjuti terpisah. Kaitan bukan mutasi, saldo, posting atau rekonsiliasi; saldo awal belum memiliki cutoff yang ditetapkan. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Mengaitkan refund tunai ke kas pengeluaran

Petugas Finance meninjau refund tunai yang telah dikonfirmasi dan bukti kas pengeluaran, lalu mengaitkannya secara eksplisit ke master kas aktif. Reviewer berbeda dapat membatalkan kaitan keliru dengan alasan. Daftar aktivitas menggabungkan kaitan aktif penerimaan dan refund, bersifat parsial, tanpa perhitungan saldo. Refund dari deposit juga dapat ditautkan sesuai ketentuan sumber dan alokasi. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Menetapkan cutoff saldo awal kas

Petugas Finance menyiapkan waktu cutoff dalam WIB pada tanggal saldo awal kas dengan referensi bukti; reviewer berbeda menelaah dan menyetujui atau mengembalikan. Cutoff yang sudah disetujui belum dapat diubah pada tahap ini. Gunakan klasifikasi sebelum dan pada/setelah cutoff untuk menelusuri aktivitas, tanpa menyimpulkan kelengkapan atau saldo. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Memeriksa cakupan sumber kas

Pada kas aktif, Finance memeriksa daftar sumber settlement tunai yang snapshot COA-nya cocok, menelusuri yang belum tertaut, yang tertaut ke kas lain, serta sumber tidak didukung atau tidak konsisten. Cocokkan bukti sebelum menautkan; COA yang sama tidak menentukan kas fisik. Filter waktu memakai cutoff yang disetujui. Pemeriksaan ini bukan bukti seluruh transaksi atau saldo; ikuti [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Mengaitkan deposit tunai dan refund deposit

Finance dapat menautkan penerimaan deposit tunai atau refund tunai yang telah dikonfirmasi ke master kas pilihan berdasarkan bukti; periksa alokasi jika refund terkait invoice. Penggunaan deposit ke invoice tidak menjadi penerimaan tunai kedua. Reviewer berbeda dapat membatalkan kaitan yang keliru dengan alasan. Kaitan dan daftar aktivitas belum merupakan saldo, posting atau rekonsiliasi bank. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Mengaitkan transaksi digital ke rekening bank

Finance memeriksa penerimaan dan refund digital yang dikonfirmasi Billing oleh provider, lalu memilih rekening bank aktif berdasarkan bukti dan mencatat kaitan. Reviewer berbeda dapat membatalkan kaitan yang keliru dengan alasan. Konfirmasi provider dan kaitan bukan bukti dana masuk rekening koran, saldo atau posting; rekonsiliasi bank belum tersedia. Cutoff rekening bank ditetapkan secara terpisah dan membandingkan waktu provider, bukan waktu mutasi rekening koran. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Menetapkan cutoff saldo awal rekening bank

Petugas Finance mencatat waktu cutoff dalam WIB pada tanggal saldo awal rekening serta bukti, lalu mengajukan kepada reviewer berbeda. Cutoff yang disetujui belum dapat diubah atau dicabut pada tahap ini. Klasifikasi aktivitas memakai waktu kejadian provider dan tidak membuktikan mutasi rekening koran atau saldo. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Meninjau bukti mutasi rekening koran

Petugas Finance mencatat baris berdasarkan bukti rekening koran: tanggal buku, arah, nominal, referensi dan bukti. Jika cocok satu-ke-satu, pilih kaitan digital aktif pada rekening yang sama dengan arah dan nominal identik; tanggal bank dapat berbeda dari waktu provider. Reviewer berbeda menyetujui atau mengembalikan draft. Reviewer independen dapat mencabut bukti yang sudah disetujui dengan alasan. Baris manual merupakan pernyataan dan review internal, bukan verifikasi langsung ke bank atau rekonsiliasi penuh. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Meninjau antrean rekonsiliasi bank

Finance meninjau bukti rekening koran dan kaitan digital yang belum mempunyai bukti aktif. Bedakan bukti tanpa kaitan, bukti yang menunggu review, dan pencocokan yang telah ditinjau secara internal; sumber yang tidak sesuai perlu tindak lanjut. Antrean ini tidak membuktikan seluruh mutasi rekening, dana di bank, saldo atau posting. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Mencocokkan mutasi bank gabungan

Finance memilih minimal dua kaitan digital searah pada rekening yang sama untuk bukti mutasi tanpa kaitan yang sudah disetujui. Jumlah harus tepat sama dan direview petugas berbeda. Untuk grup penerimaan dengan biaya provider, catat biaya, akun beban dan bukti secara eksplisit; bruto dikurangi biaya harus sama dengan mutasi. Jangan memaksakan kecocokan pada selisih lain atau sumber yang belum lengkap. Grup yang hidup mengunci sumber dan bukti terkait sampai dibatalkan atau dicabut secara beralasan. Ini review internal, bukan verifikasi bank atau posting. Rincian: [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Meninjau biaya provider pada grup penerimaan

Finance mencatat nominal biaya provider yang didukung bukti, memilih COA beban aktif dan mengajukan grup untuk review independen. Jumlah bruto dikurangi biaya harus tepat sama dengan mutasi bank. Persetujuan grup menyiapkan satu sumber jurnal biaya. Lanjutkan ke **Antrean posting** dan periksa debit beban serta kredit bank. Selesaikan pembatalan, penarikan atau pembalikan jurnal sebelum pencabutan grup. Selisih lain dan biaya refund memerlukan tindak lanjut tersendiri. Lihat [panduan Cash & Bank](PANDUAN-CASH-BANK.md).

### Menerima transfer penjamin langsung

1. Pilih mutasi masuk yang sudah disetujui dan belum terpakai. Pastikan belum ada penerimaan digital untuk dana yang sama.
2. Periksa alokasi ke 2–50 invoice terbit milik penjamin yang sama. Tindak lanjuti selisih, reservasi dan perubahan klaim sebelum mengajukan.
3. Ajukan dengan waktu penerimaan aktual dan referensi bukti. Pemeriksa lain menolak dengan alasan atau mengonfirmasi seluruh alokasi. Penolakan membebaskan mutasi untuk diajukan kembali.
4. Cocokkan kuitansi per invoice dengan mutasi dan sisa piutang. Proses jurnal dan rekonsiliasi klaim secara terpisah. Ikuti [prosedur penanganan kesalahan setelah konfirmasi](PANDUAN-CASH-BANK.md#mengajukan-dan-memeriksa-transfer).

### Akses dan pemisahan tugas Finance

Administrator menetapkan peran pembaca, pembuat, pemeriksa dan petugas pembukuan. Pisahkan pembuat, pemeriksa dan pelaksana pembukuan. Aktifkan MFA dan gunakan izin sesuai [panduan peran Finance](PANDUAN-ROLE-FINANCE.md).

### Merencanakan pembelian dengan anggaran

1. Pemeriksa pengadaan mencatat pagu tahunan yang disahkan RS di **Stok & gudang → Anggaran & permintaan**. Cocokkan kode pusat biaya, tahun WIB dan bukti.
2. Petugas mengajukan satu jenis barang per permintaan. Sistem menahan nilai estimasi dari pagu tersedia. Catat penawaran 2–10 pemasok berbeda beserta bukti.
3. Pemeriksa yang tidak ikut mengajukan atau memasukkan penawaran membandingkan total dan alasan pemilihan. Pilih penawaran dalam estimasi atau tolak permintaan. Pilihan mengembalikan selisih estimasi ke pagu tersedia.
4. Petugas memilih **Ajukan PO** dari permintaan yang sudah diputuskan. Sistem mengunci pemasok, barang, jumlah dan harga serta mengalihkan cadangan menjadi komitmen PO. Ikuti [panduan uji](PANDUAN-ANGGARAN-DAN-RETUR.md).

### Mengajukan PO dan menerima barang

1. Untuk pesanan dengan anggaran, buka PO dari permintaan. Untuk PO langsung di luar pagu, petugas pengadaan memilih pemasok di **Stok & gudang → Pengadaan**, lalu memasukkan nomor PO, tujuan persediaan atau aset tetap, barang, kuantitas dasar, harga satuan dan referensi bukti. Pemeriksa lain mencocokkan dokumen sebelum menyetujui.
2. Petugas memeriksa kondisi fisik, lokasi, batch, serial, kedaluwarsa dan jumlah yang diterima. Catat satu penerimaan per baris dan batch dengan nomor dokumen dan waktu WIB. Tahan barang yang tidak sesuai. Pemeriksa dapat membatalkan sisa PO dengan alasan. Penerimaan yang sudah terjadi tetap utuh.
3. Finance membuka **Akuntansi → Jejak pengadaan**. Penerimaan persediaan menghasilkan satu mutasi stok per penerimaan. Periksa nilai tetap dari kuantitas diterima dikalikan harga PO. Untuk setiap aset berserial buat [kartu aset pembelian](PANDUAN-ASET-TETAP.md) dengan akun penampung pembelian. Hindari pencatatan ulang melalui saldo awal.
4. Pemeriksa Finance lain meninjau usulan. Setelah disetujui, ikuti alur faktur dan pembayaran di bawah. Catat selisih di luar pengajuan yang salah dan tahan pemrosesan sampai bukti sesuai. Lihat [panduan pengadaan](PANDUAN-PENGADAAN.md).

### Mengembalikan persediaan PO dan mencatat nota kredit

1. Periksa sisa utang faktur disetujui, biaya keluar, stok bebas, lokasi dan batch pada penerimaan asal. Petugas mengajukan retur di **Pengadaan**. Nilainya ditahan dari bagian yang dapat dibayar.
2. Pemeriksa lain mencocokkan bukti penyerahan ke pemasok sebelum menyetujui pengurangan stok. Jika ditolak, stok tetap dan nilai yang ditahan dilepas.
3. Finance menilai retur di **Jejak pengadaan**. Setelah pemeriksaan independen, catat nota kredit pemasok tepat senilai retur dan minta persetujuan kedua di **Utang pemasok**. Perbaiki usulan yang dikembalikan tanpa mengulangi pengeluaran barang.
4. Cocokkan utang bersih sebelum pembayaran. Periksa jurnal valuasi retur, nota kredit dan pembayaran secara terpisah. Pastikan penampung kembali nol untuk transaksi yang lengkap. Retur yang belum selesai harus ditindaklanjuti sebelum tutup buku. Lihat [contoh dan pengecualian](PANDUAN-ANGGARAN-DAN-RETUR.md).

### Menilai persediaan dan mencocokkan HPP farmasi

1. Petugas Finance membuka **Akuntansi → Valuasi persediaan** dan memeriksa mutasi pertama yang belum dinilai per batch. Cocokkan stok, lokasi, jumlah dan bukti perolehan. Tahan pengajuan bila ada risiko pengakuan ganda atas transaksi lama.
2. Masukkan nilai total saldo awal, penerimaan tanpa PO atau penyesuaian positif. Penerimaan PO memakai harga pesanan yang terkunci. Periksa harga pokok otomatis untuk pengeluaran dan biaya asal untuk retur. Pilih akun khusus persediaan dan akun lawan. Persetujuan pertama mengunci akun persediaan per batch.
3. Pemeriksa lain mencocokkan bukti dan pratinjau jurnal lalu menyetujui atau mengembalikan usulan. Untuk nilai positif, lanjutkan ke antrean jurnal. Serahkan jurnal yang sudah disetujui kepada petugas pembukuan. Pencatatan beban unit terpisah dari pemeriksaan tagihan pasien.
4. Cocokkan hasil dengan kartu stok, mutasi akun dan neraca saldo. Periksa ketiga indikator hingga nol, yaitu jumlah mutasi belum dinilai, sumber belum dibukukan dan selisih valuasi. Jika bukti atau nilai yang disetujui keliru, hentikan pemrosesan batch dan eskalasi ke Finance sesuai [panduan valuasi](PANDUAN-VALUASI-PERSEDIAAN.md).

### Mencatat faktur dan pembayaran pemasok

1. Di **Akuntansi → Utang pemasok**, periksa penerimaan yang telah dinilai dan cocokkan dokumen gudang dengan bukti pemasok. Jika nilai perolehan penerimaan tanpa PO salah, ajukan koreksi sebelum ada valuasi berikutnya atau faktur yang memakai penerimaan tersebut. Pemeriksa lain meninjau bukti dan arah selisih.
2. Pilih **Ajukan faktur**. Pisahkan penerimaan PO dan penerimaan tanpa PO. Cocokkan total dokumen secara persis. Pastikan semua penerimaan berasal dari pemasok yang sama, memakai akun penampung yang sama dan jumlahnya sesuai faktur. Periksa kode pemasok, nomor faktur, jatuh tempo serta akun utang. Pemeriksa berbeda menyetujui atau mengembalikan dokumen dengan alasan.
3. Dari faktur disetujui, pilih **Catat pembayaran** setelah memeriksa bukti kas keluar atau mutasi bank keluar. Gunakan waktu pada bukti, maksimal sebesar nilai yang dapat dibayar. Minta pemeriksa berbeda meninjau kecocokan rekening, waktu, nominal dan referensi.
4. Untuk tiap sumber, siapkan dan periksa jurnal sebelum pembukuan independen. Cocokkan selisih utang, jumlah dokumen tertunda, akun penampung, buku besar dan saldo Kas & Bank sesuai [panduan utang pemasok](PANDUAN-UTANG-PEMASOK.md). Bila dokumen disetujui keliru, catat identitas dokumen dan serahkan kepada penanggung jawab Finance.

### Meninjau antrean pencatatan keuangan

1. Petugas Finance berizin membuka **Mapping & akuntansi → Antrean posting**. Periksa daftar biaya dan pembalikan serta daftar penerimaan dan koreksi sebagai dua sumber yang berbeda; masing-masing mempunyai halaman tersendiri.
2. Buka **Rekonsiliasi jurnal** untuk melihat jumlah sumber menurut status jurnal serta memilih jenis dan status pada daftar. Jumlah mencakup seluruh sumber `native_pending` pada fasilitas, bukan hanya halaman atau filter yang ditampilkan. Perbarui data dan telusuri halaman berikutnya; status dan posisi halaman dapat berubah. Buka sumber atau jurnal yang perlu ditindaklanjuti. Buka rincian intent untuk mencocokkan sumber, waktu, akun dan jumlah debit/kredit dengan charge atau invoice yang dapat diakses. Gunakan tautan sumber sesuai izin, dan telusuri setiap halaman sebelum menarik kesimpulan mengenai seluruh antrean.
3. Status `native_pending` hanya menunjukkan permintaan pencatatan tersimpan. Gunakan **Rekonsiliasi jurnal** untuk melihat status pembukuan dan pembalikan setiap sumber.
4. Penetapan pemilik buku besar, COA resmi, periode, persetujuan dan prosedur posting mengikuti implementasi T19 serta keputusan Finance rumah sakit. Jangan menandai intent sebagai terposting tanpa bukti owner tersebut.

### Mengajukan pembalikan ledger

Petugas Finance menyiapkan usulan beralasan dari entri ledger dan memilih periode serta tanggal pembalikan. Reviewer berbeda memeriksa dan dapat menyetujui atau mengembalikan usulan. Jika usulan yang disetujui perlu diperbaiki dan reversal belum terjadi, petugas membuka kembali dengan alasan untuk review ulang. Tinjau kondisi periode saat ini karena keadaan dapat berubah setelah persetujuan. Persetujuan ini belum otomatis melaksanakan reversal. Periksa status catatan pelaksanaan dan pembalikan terkait pada rincian usulan; jika tidak cocok atau tidak dapat dimuat, tindak lanjuti sebelum bertindak. Petugas pembukuan independen yang telah memeriksa bukti dapat memilih **Laksanakan pembalikan**. Periksa hasilnya pada entri asal dan periode pembalikan. Bila Billing sudah menerbitkan koreksi, gunakan jurnal koreksi sumber. Rincian: [panduan usulan pembalikan](PANDUAN-USULAN-PEMBALIKAN.md).

### Meninjau mutasi akun per periode

Petugas Finance berizin membuka **Mapping & akuntansi → Mutasi akun**, memilih periode, dan meninjau mutasi debit/kredit entri serta pembalikan. Pembalikan dibaca pada periode pembalikannya; nama/status akun adalah kondisi terkini. Buka rincian akun dan entri asal untuk penelusuran. Jika laporan menolak data yang tidak sesuai, tindak lanjuti rekonsiliasi sebelum menggunakan angka tersebut. Mutasi belum merupakan saldo atau laporan keuangan resmi dan belum merekonsiliasi kas/bank/ERP.

### Meninjau rekonsiliasi struktural fasilitas

Petugas Finance berizin membuka **Mapping & akuntansi → Rekonsiliasi fasilitas**, meninjau progres sumber serta temuan hubungan data, lalu memfilter dan menelusuri halaman sesuai kebutuhan. Satu objek dapat memiliki beberapa temuan. Antrean persiapan jurnal tidak otomatis merupakan kesalahan; `native_pending` tidak menentukan apakah entri telah ada. Buka entri untuk pemeriksaan rinci, dan tindak lanjuti temuan sesuai kewenangan. Pemeriksaan ini bukan bukti saldo, kelengkapan seluruh fasilitas, atau rekonsiliasi kas/bank/ERP.

### Menetapkan pemilik buku besar

Petugas Finance menyiapkan keputusan per fasilitas untuk memilih Aluraya native atau ERP, beserta alasan dan referensi bukti tanpa kredensial. Ajukan draft untuk reviewer yang berbeda dari pembuat, editor terakhir dan pengaju. Reviewer dapat menyetujui atau mengembalikan keputusan dengan alasan. Jika keputusan yang disetujui keliru, reviewer yang berbeda dari reviewer sebelumnya dapat mencabut penetapan dengan alasan; perbaikan harus diajukan dan direview kembali. Histori tetap tersimpan.

Periksa status ikatan sebelum membuka kembali keputusan. Bila ada ikatan, sistem menolak perubahan dan Finance harus menunggu prosedur perpindahan serta rekonsiliasi. Ikatan tidak membuktikan transaksi telah diposting atau dikirim; sumber dan bukti tindakan harus diperiksa tersendiri.

Persetujuan pilihan Aluraya native diperlukan untuk membukukan jurnal. Pilihan ERP menutup jalur pembukuan native. Pengiriman ke ERP belum tersedia.

### Menelusuri catatan buku besar native

Petugas berizin membuka **Mapping & akuntansi → Buku besar native**, mencari entri dan menjalankan **Periksa rekonsiliasi**. Jika sudah ada entri, penarikan persetujuan ditolak. Gunakan [panduan buku besar](PANDUAN-BUKU-BESAR-NATIVE.md) untuk memeriksa entri, pembalikan dan neraca saldo.

### Menyiapkan master akun / COA

1. **Petugas Finance** membuat draft akun dengan kode, nama, kategori dan saldo normal debit atau kredit sesuai rancangan COA yang ditelaah. Kode unik per fasilitas dan tetap setelah akun dibuat; tidak ada akun resmi yang dipasang otomatis.
2. Periksa draft dan ajukan untuk review. **Reviewer berbeda** dari pembuat, editor terakhir dan pengaju memeriksa klasifikasi serta saldo normal. Reviewer dapat menyetujui, atau mengembalikan draft dengan alasan untuk diperbaiki dan diajukan ulang.
3. Penonaktifan akun aktif dicatat beralasan oleh petugas berizin. Kode serta riwayat setiap perubahan tetap tersedia dan tidak digunakan ulang; keputusan dari tampilan versi lama ditolak.
4. Periksa kode, kategori dan saldo normal akun. Aktivasi mapping memerlukan akun aktif yang sesuai. Sebelum menonaktifkan akun, tinjau pemakaian dan kewajiban yang masih mengikatnya. Lihat [panduan COA](PANDUAN-COA-ALURAYA.md).

### Memeriksa mapping terhadap katalog COA

Petugas Finance membuka rincian mapping piutang atau mapping kas dan memilih **Periksa COA**. Sistem menampilkan kode yang cocok dengan akun aktif, masih draft, menunggu review, dinonaktifkan atau belum ditemukan pada fasilitas yang sama. Petugas menelaah nama, kategori dan saldo normal berdasarkan kebijakan Finance, lalu memperbarui pemeriksaan jika sumber berubah. Pemeriksaan bersifat baca saja: akun yang cocok belum otomatis membuktikan kesesuaian kebijakan atau jurnal terposting, dan hasil saat ini tidak mengubah atau memvalidasi ulang snapshot intent historis.

### Menetapkan kalender periode Finance

Petugas Finance membuat draft periode dengan kode, nama serta tanggal awal dan akhir inklusif pada kalender Asia/Jakarta. Draft diajukan untuk reviewer berbeda dari pembuat, editor terakhir dan pengaju. Reviewer dapat menyetujui atau mengembalikan draft dengan alasan untuk diperbaiki. Persetujuan ditolak jika rentang bertumpang tindih dengan periode terbuka atau tertutup pada fasilitas yang sama, atau akan mengubah saldo awal periode yang sudah ditutup. Riwayat keputusan tetap disimpan.

Periode yang dirujuk jurnal aktif atau pembalikan tidak dapat dibatalkan. Untuk kesalahan penetapan yang belum digunakan, reviewer independen dapat membatalkan dengan alasan. Pembatalan tidak menutup buku.

### SOP-16 · Dari roster hingga pembukuan gaji

Gunakan [panduan SDM dan payroll](PANDUAN-SDM-PAYROLL.md) untuk pembagian tugas dan latihan UAT-18A. Terapkan SOP-15 untuk jurnal dan penutupan.

1. SDM mengajukan shift sesuai unit dan masa penugasan. Pemeriksa lain mengesahkannya. Catat hadir, izin atau tidak hadir beserta bukti. Periksa lembur dan simpan koreksi dengan alasan serta riwayat.
2. Sesudah bulan berakhir, cocokkan rekap dengan daftar staf. Tuntaskan presensi tertunda. Petugas payroll memasukkan komponen, rekap jasa medis per staf dan potongan lalu mengunci draf.
3. Pemeriksa independen mengembalikan draf untuk koreksi atau mengesahkan slip. Perubahan sebelum pengesahan memakai versi baru. Setelah pengesahan, hanya rekap per fasilitas yang tersedia bagi Keuangan.
4. Keuangan menyiapkan beban pada akhir bulan, memeriksa, lalu membukukan jurnal. Setelah itu cocokkan satu mutasi bank keluar senilai neto. Periksa dan bukukan jurnal pembayaran. Konfirmasikan bukti bank, arus kas, utang gaji dan sisa utang potongan sebelum tutup buku.
5. Jika bukti berbeda, sudah dipakai atau ada kesalahan setelah final, hentikan proses dan eskalasikan ke SDM serta Keuangan. Jangan membuat bukti bank fiktif, mengubah riwayat atau membayar ulang. Simpan referensi keputusan dan bukti tanpa rincian gaji per staf di ruang kerja Keuangan.

### SOP-12 · Distribusi, ketersediaan dan koreksi persediaan

Gunakan [Stok & gudang](http://localhost:3100/supply) serta [panduan uji gudang](PANDUAN-GUDANG-ANTARUNIT.md). Petugas dan pemeriksa menggunakan akun pribadi berbeda. Cocokkan barang, batch atau serial, satuan dasar dan lokasi dengan bukti serah terima. Setiap keputusan harus dapat ditelusuri ke pelakunya.

| Tahap | Tindakan | Bukti dan pemeriksaan |
| --- | --- | --- |
| Kebutuhan unit | Pemeriksa menetapkan minimum dan target. Petugas memeriksa stok siap pakai, kiriman dan permintaan terbuka sebelum mengajukan pembelian. | Periksa pesanan manual secara terpisah. Simpan rujukan batas, pusat biaya, perkiraan harga dan nomor permintaan. Periksa lokasi pada PO dan penerimaan. |
| Permintaan | Petugas memilih saldo asal dan meminta jumlah penuh ke satu lokasi tujuan. | Nomor unik, alasan dan bukti permintaan. Stok belum berpindah. |
| Pengiriman | Pemeriksa selain peminta mengecek ulang jumlah, kelayakan dan reservasi lalu mengirim atau menolak. | Bukti pengiriman mengurangi saldo asal dan menandai barang dalam perjalanan. |
| Penerimaan | Petugas selain pengirim mencocokkan fisik, lalu menerima seluruh kiriman atau mengonfirmasi pengembalian ke asal. | Catat bukti penerimaan atau pengembalian. Tahan kiriman yang tidak cocok. Batch yang diblokir tetap tidak dapat digunakan. |
| Opname | Petugas menyimpan saldo acuan, menghitung fisik dan mengajukan hasil. Pemeriksa berbeda mengonfirmasi selisih. | Hentikan persetujuan jika saldo, reservasi atau versi batch berubah. Batalkan atau tolak dokumen, lalu hitung ulang. Hitungan sama tetap memiliki bukti. |
| Recall | Pemeriksa mencatat penarikan dan memeriksa jumlah di seluruh lokasi, reservasi, transit dan pengeluaran. | Tindak lanjuti kiriman serta komitmen yang terdampak. Rujuk penelusuran pasien dan pemusnahan obat ke Farmasi. |
| Pemusnahan | Petugas mengajukan jumlah non-obat terblokir di luar reservasi. Pemeriksa lain mencocokkan berita acara dan saksi. | Nomor berita acara unik, bukti dan referensi saksi. Pengurangan terjadi saat disetujui. Pengelolaan aset tetap terpisah. |
| Pembukuan | Finance menilai mutasi sesuai urutan, mengajukan akun dan bukti, meminta pemeriksaan lalu membukukan jurnal yang disetujui. | Telusuri dari dokumen gudang ke [valuasi](PANDUAN-VALUASI-PERSEDIAAN.md). Cocokkan fisik, transit, mutasi, nilai dan buku besar. Periksa seluruh transaksi tertunda meskipun selisih rupiah nol. |

### SOP-12 · Kelayakan alat dan dampak pada layanan

1. Teknisi membuka [Aset & IPSRS](PANDUAN-ASET-IPSRS.md), mencocokkan seri dengan kartu aset yang disetujui, mengisi lokasi, penanggung jawab, kedua tenggat dan bukti awal. Pemeriksa independen menilai sebelum alat digunakan.
2. Petugas jadwal memilih alat pada sesi poli yang membutuhkannya. Di radiologi, siapkan peralihan seluruh modalitas sebelum mendaftarkan alat pertama. Pastikan studi manual yang belum dimulai dapat dijadwalkan ulang dan periksa referensi PACS yang terkunci.
3. Teknisi menindaklanjuti pengingat 30 hari, membuat perintah kerja dan mencatat hasil pengujian. Kerusakan dicatat segera dengan nomor tiket dan bukti. Beri tahu unit terdampak. Petugas poli meninjau dan menangguhkan sesi bila diperlukan, kemudian menindaklanjuti booking. Radiologi dapat mengganti alat sebelum pemeriksaan dimulai. Jangan menghapus riwayat layanan.
4. Pemeriksa mencocokkan bukti, identitas alat dan hasil. Alat tetap diblokir bila pengujian gagal, keputusan ditolak atau syarat lain belum dipenuhi. Periksa ketersediaan kembali sebelum publikasi atau pemindaian. Teknisi, pengaju dan perencana pekerjaan tersebut tidak boleh memutuskan kelayakannya sendiri.
5. Keuangan mencocokkan kartu dan penyusutan melalui tautan register. Gunakan alur transaksi Finance yang sesuai untuk pengeluaran riil. Menutup perintah kerja tidak mencatat pembayaran.

### Saldo awal aset dan penyusutan

1. Pembuat memeriksa dokumen asal dan memastikan saldo aset belum dicatat di Aluraya. Buka **Akuntansi → Aset tetap**. Masukkan kode unik, tanggal, saldo awal, nilai sisa, sisa masa manfaat, empat akun dan referensi bukti sesuai [panduan aset tetap](PANDUAN-ASET-TETAP.md).
2. Pemeriksa independen meninjau dan menyetujui atau mengembalikan. Dokumen yang disetujui menjadi satu sumber jurnal. Pembuat, pemeriksa dan petugas pembukuan mengikuti siklus jurnal dengan tanggal yang sama seperti dokumen aset. Periksa ID entri sebelum melihat nilai buku.
3. Tindak lanjuti notifikasi **Penyusutan aset jatuh tempo**. Periksa periode, nominal dan nilai sisa pada kartu. Ajukan satu angsuran, tinjau dan bukukan dengan pemisahan tugas yang sama. Periksa nilai buku. Sebelum melanjutkan ke bulan berikutnya, pastikan entri penyusutan sudah terbentuk.
4. Untuk dokumen yang telah disetujui dan perlu koreksi, hentikan pengulangan dan eskalasikan kepada penanggung jawab Finance. Alur koreksi aset belum tersedia. Jangan membuat saldo awal kedua atau membalik jurnal secara terpisah dari kartu aset.

### Memeriksa laporan dan menutup periode

1. Gunakan **Arus kas** untuk mencocokkan saldo awal, pemasukan, pengeluaran dan saldo akhir buku besar. Periksa mutasi dengan sumber yang belum diklasifikasikan dan bandingkan dengan Kas & Bank. Gunakan **Umur utang** untuk memeriksa faktur, pembayaran sebagian, nominal yang sedang diajukan dan keterlambatan berdasarkan tanggal jatuh tempo. Lihat [panduan laporan](PANDUAN-ARUS-KAS-DAN-UTANG.md).
2. Di **Tutup buku**, pilih periode terbuka paling lama yang telah berakhir. Pembuat menyelesaikan daftar pemeriksaan, mencocokkan neraca saldo dengan bukti dan mengajukan penutupan. Pemeriksa lain membaca ulang kondisi, mencatat alasan lalu menyetujui atau mengembalikan. Pengajuan, pemeriksaan dan pembukuan sensitif memerlukan verifikasi dua langkah.
3. Periksa status tertutup, akses baca laporan dan riwayat keputusan. Pembukaan kembali dimulai dari periode tertutup terbaru, melalui pengajuan beralasan dan pemeriksaan independen. Koreksi dilakukan melalui transaksi yang diizinkan. Periksa kembali semua saldo terdampak dan tutup kembali dari periode tertua. Ikuti [panduan periode](PANDUAN-PERIODE-AKUNTANSI.md).

### Menyiapkan jurnal draft dari intent

1. Petugas Finance meninjau intent sumber dan memeriksa ringkasan jurnal aktif. Jika sudah ada, buka jurnal tersebut; jika belum ada, petugas berizin dapat menyiapkan draft. Permintaan penarikan yang masih menunggu keputusan tetap mengikat sumber, sedangkan jurnal yang dibatalkan atau ditarik tidak. Sistem memeriksa ulang saat tindakan dipilih; bila terjadi perubahan bersamaan, ikuti informasi terbaru. Pastikan akun COA pada baris bernilai aktif dan periode yang sesuai telah disetujui. Pilih tanggal akuntansi secara eksplisit berdasarkan kebijakan, catat alasan dan referensi bukti; waktu intent tercatat tidak selalu sama dengan waktu pelayanan.
2. Buat draft dari satu sumber. Sistem menyimpan snapshot sumber, periode dan akun serta baris debit/kredit yang bernilai; total harus positif dan seimbang. Satu sumber hanya memiliki satu jurnal aktif; jurnal yang dibatalkan atau ditarik tidak lagi mengikat sumber.
3. Ajukan draft kepada reviewer berbeda. Reviewer meninjau sumber, akun, tanggal dan bukti lalu menyetujui atau mengembalikan dengan alasan. Jika pemilihan sumber atau periode salah, batalkan draft beralasan dan siapkan ulang. Riwayat tetap tersedia, dan periode yang masih dirujuk jurnal tidak dapat dibatalkan.
4. Jika persetujuan pra-posting perlu dikoreksi, petugas mengajukan penarikan dengan alasan. Reviewer berbeda dari pemohon menyetujui atau menolak dengan alasan. Selama menunggu, sumber dan periode tetap terikat; setelah disetujui sumber dapat disiapkan dalam jurnal baru, sedangkan penolakan mengembalikan status disetujui. Simpan histori dan audit setiap keputusan.
5. Sebelum membukukan jurnal, petugas menjalankan pemeriksaan teknis dari rincian jurnal untuk meninjau status, sumber, periode, akun dan keseimbangan. Tindak lanjuti setiap pemeriksaan yang gagal; hasil hanya berlaku pada saat diperiksa dan tidak mengesahkan kebijakan akuntansi.
6. Setelah persetujuan, petugas pembukuan dengan MFA memeriksa bukti dan memilih **Bukukan jurnal**. Pastikan ID entri tersedia. Jika respons terputus, periksa kembali jurnal sebelum mencoba ulang.
7. Periksa **Neraca saldo** untuk periode yang sesuai dan **Umur piutang** untuk saldo invoice saat ini. Untuk transaksi kas dan rekening, cocokkan saldo tertaut dengan bukti fisik. Gunakan **Transfer penjamin** hanya untuk mutasi masuk langsung yang sudah diperiksa. Pengaju dan pemeriksa harus berbeda. Pastikan setiap alokasi memiliki kuitansi setelah persetujuan dan lakukan rekonsiliasi klaim secara terpisah. Untuk penerimaan digital gabungan, cocokkan bruto dikurangi biaya dengan mutasi bersih. Bukukan sumber biaya satu kali dan periksa saldo tertaut. Ikuti [prosedur Kas & Bank](PANDUAN-CASH-BANK.md). Lihat [panduan pengujian audit](AUDIT-INTEGRASI-AKUNTANSI-ALURAYA.md).

**Uji penerimaan.** Gunakan satu invoice dengan porsi pasien dan penjamin. Lakukan pembayaran pasien dan simulasikan klaim yang baru disetujui sebagian. Cocokkan kuitansi, nilai yang disetujui dan saldo piutang. Untuk T19, ulangi satu permintaan posting dan telusuri satu jurnal sumber sampai buku besar. Acuan BRS SOP-13 sampai SOP-15 dan SOP-19.

Pengembang dapat memetakan langkah di atas ke modul dan transaksi melalui [arsitektur alur pelayanan](ARSITEKTUR-ALUR-PELAYANAN-ALURAYA.md). Rincian halaman, panel dan modal tersedia dalam [rekomendasi menu dan form](REKOMENDASI-MENU-DAN-FORM-ALURAYA.md).


## Pemeriksaan integrasi eksternal sebelum uji mitra

Jalankan [uji lokal konektor](PANDUAN-UJI-INTEGRASI-EKSTERNAL.md) dengan data sintetis. Catat hasil tiap jalur dan status konfigurasi. Pisahkan bukti uji internal dari bukti pengiriman atau konfirmasi mitra. Untuk BPJS, gunakan pencatatan manual beserta bukti serah terima sesuai alur klaim sampai konektor terkait tersedia. Untuk SATUSEHAT dan layanan pembayaran gunakan akses lingkungan uji yang disediakan mitra bila tersedia. Hasil uji lokal tidak memberi izin pengiriman data pasien atau transaksi uang nyata.
