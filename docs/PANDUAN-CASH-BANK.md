# Panduan Cash & Bank

Halaman **Finance → Cash & Bank** menyiapkan daftar kas dan rekening beserta catatan saldo awal. Pencatatan ini belum menambah saldo buku besar, menghubungkan rekening bank atau membuktikan dana tersedia. Gunakan data simulasi untuk pengujian dan tetapkan data resmi melalui Finance rumah sakit.

1. Siapkan akun COA aktif berkategori aset dengan saldo normal debit. Petugas Finance berwenang membuka **Cash & Bank**, lalu memilih **Tambah kas / rekening**.
2. Isi kode unik per fasilitas, nama, jenis kas atau bank, akun COA, tanggal saldo awal, nominal nonnegatif dan referensi bukti. Untuk bank, isi nama bank dan hanya empat digit terakhir nomor rekening. Jangan menaruh nomor rekening lengkap, kredensial atau token dalam referensi bukti.
3. Simpan draft, periksa data dan ajukan review. Draft yang belum diajukan dapat diperbaiki. Kode dan jenis tidak dapat diubah setelah draft dibuat.
4. Reviewer yang berbeda dari pembuat, editor terakhir dan pengaju memeriksa sumber bukti dan akun COA. Reviewer dapat menyetujui atau mengembalikan dengan alasan. Keadaan COA diperiksa kembali saat pengajuan dan persetujuan; jika akun berubah, tindak lanjuti terlebih dahulu.
5. Lihat status dan riwayat untuk menelusuri keputusan. Periksa kemungkinan duplikasi rekening secara manual: empat digit terakhir tidak cukup untuk membuktikan identitas rekening.

Persetujuan master menyimpan saldo awal administratif. Untuk melihat saldo tertaut, tetapkan cutoff dan periksa penerimaan, pengembalian serta pembukuan pada bagian berikut. Saldo awal ini tidak membuat jurnal. Gunakan akun Finance dengan autentikasi dua langkah.

## Menautkan penerimaan invoice tunai

1. Pada **Cash & Bank**, buka rincian master **kas** yang sudah disetujui. Di bagian **Penerimaan tunai untuk ditelaah**, pilih penerimaan yang kode COA pada sumber Finance sesuai.
2. Cocokkan sumber pembayaran dan bukti kas tujuan. Jika sesuai, catat kaitan dengan referensi bukti. Kode COA yang sama saja tidak membuktikan kas tujuan, karena lebih dari satu master kas dapat memakai akun yang sama.
3. Jika kaitan keliru, reviewer Finance yang berbeda dari pembuat membatalkannya dengan alasan; histori tetap tersimpan. Kaitkan ulang ke kas yang benar setelah bukti diperiksa.
4. Ikuti tautan sumber Finance dan jurnal bila tersedia. Nominal yang ditampilkan adalah penerimaan bruto; periksa tanda refund dan selesaikan tindak lanjut secara terpisah.

Daftar dan kaitan ini bukan mutasi, saldo berjalan, setoran bank, rekonsiliasi atau posting. Cutoff saldo awal harus ditetapkan dan ditinjau sebagaimana dijelaskan di bagian cutoff. Penerimaan digital dan rekening bank berada di luar cakupan kaitan tunai; lihat bagian deposit dan refund untuk jenis yang didukung. Rincian: [ADR-0030](adr/0030-t19-cash-bank-receipt-link.md).

## Menautkan refund tunai dan meninjau aktivitas

Pada rincian kas aktif, periksa **refund tunai untuk ditelaah**, cocokkan bukti uang keluar dengan kas pengeluaran, lalu tautkan refund. Kas pengeluaran boleh berbeda dari kas penerimaan. Refund tunai dapat berasal dari pembayaran invoice langsung atau deposit; refund invoice dari deposit memerlukan alokasi yang sesuai. Pembayaran asal dapat tunai atau digital.

Reviewer berbeda dapat membatalkan kaitan keliru dengan alasan; histori tetap tersedia. Daftar aktivitas menunjukkan penerimaan dan refund yang saat ini terhubung, dengan tautan ke sumber Finance dan jurnal jika tersedia. Daftar ini parsial, tidak menghitung saldo atau nilai bersih, dan belum menunjukkan seluruh transaksi kas. Kaitan yang dibatalkan tidak tampil sebagai aktivitas aktif. Rincian: [ADR-0031](adr/0031-t19-cash-refund-link.md).

## Menetapkan cutoff saldo awal kas

Pada rincian kas aktif, petugas Finance mencatat waktu cutoff secara eksplisit dalam WIB pada tanggal saldo awal, serta referensi bukti. Ajukan draft untuk reviewer berbeda; reviewer dapat menyetujui atau mengembalikan dengan alasan. Draft yang belum diajukan dapat dibatalkan. Periksa waktu dan bukti dengan teliti: pada tahap ini cutoff yang sudah disetujui belum dapat diubah atau dicabut.

Aktivitas tertaut ditandai **sebelum cutoff** jika waktu kejadiannya lebih awal, dan **pada/setelah cutoff** jika sama atau lebih lambat. Tanpa cutoff disetujui tidak ada klasifikasi waktu. Label hanya membandingkan waktu, belum membuktikan transaksi sudah tercakup dalam saldo awal atau bahwa seluruh transaksi sesudahnya sudah tercatat. Belum ada saldo berjalan atau posting otomatis. Lihat [ADR-0032](adr/0032-t19-cash-opening-cutoff.md).

## Memeriksa cakupan sumber tunai

Pada rincian kas aktif, buka **Pemeriksaan sumber kas**. Tinjau waktu pemeriksaan, cutoff yang disetujui dan ringkasan jumlah sumber; gunakan filter status atau waktu untuk menelusuri daftar. Sumber belum ditautkan perlu dicocokkan dengan bukti kas tujuan sebelum ditautkan. Sumber tertaut ke kas lain harus diperiksa bersama petugas terkait; jangan menganggap kode COA sama sebagai bukti uang berada pada kas yang dipilih. Sumber tidak didukung atau tidak konsisten memerlukan tindak lanjut.

Laporan pada master kas mencakup settlement tunai dengan snapshot akun kas yang cocok; pada master bank mencakup settlement digital dengan snapshot akun bank yang cocok, masing-masing dalam fasilitas yang sama. Data sebelum cutoff tidak otomatis terbukti tercakup saldo awal; sebelum cutoff disetujui hubungan waktunya tidak diketahui. Pindah halaman membuat pemeriksaan baru sehingga keadaan dapat berubah. Laporan belum membuktikan seluruh transaksi atau saldo, dan bukan posting maupun rekonsiliasi bank. Lihat [ADR-0033](adr/0033-t19-cash-source-coverage.md).

## Menautkan deposit tunai

Penerimaan deposit tunai yang telah dikonfirmasi dapat dipilih pada daftar penerimaan untuk ditautkan ke kas berdasarkan bukti. Refund deposit tunai yang sudah dikonfirmasi dapat ditautkan pada daftar refund ke kas pengeluaran yang dipilih; kas tersebut boleh berbeda dari kas penerimaan. Bila refund berasal dari deposit yang telah dialokasikan ke invoice, sistem memeriksa sumber alokasi yang terkait.

Penggunaan deposit untuk membayar invoice bukan penerimaan uang kedua. Kaitan, pembatalan oleh reviewer berbeda, riwayat dan klasifikasi cutoff mengikuti aturan sumber tunai lainnya. Kaitan tetap bukan saldo berjalan, posting, atau rekonsiliasi bank. Rincian: [ADR-0034](adr/0034-t19-cash-deposit-links.md).

## Menautkan penerimaan dan refund digital

Pada rincian rekening bank aktif, Finance meninjau kandidat digital yang telah dikonfirmasi Billing, lalu memeriksa bukti dan memilih rekening tujuan atau pengeluaran secara eksplisit. Kode COA yang sama tidak membuktikan rekening bank yang digunakan. Penerimaan dan refund deposit juga ditampilkan jika sumbernya valid; penggunaan deposit pada invoice tidak menjadi penerimaan kedua. Reviewer berbeda dapat membatalkan kaitan keliru dengan alasan dan histori tersimpan.

Konfirmasi provider bukan bukti dana telah masuk rekening koran. Tetapkan cutoff rekening bank secara terpisah dari kas. Penautan dan pembukuan merupakan dua langkah terpisah. Provider produksi perlu dikonfigurasi dan diverifikasi terpisah. Lihat [ADR-0035](adr/0035-t19-bank-digital-links.md).

## Cutoff saldo awal rekening bank

Pada rincian rekening aktif, petugas Finance menetapkan waktu dalam WIB pada tanggal saldo awal dan referensi bukti, kemudian mengajukan kepada reviewer berbeda. Reviewer dapat menyetujui atau mengembalikan usulan. Cutoff yang disetujui belum dapat diubah atau dicabut; periksa waktu dan bukti sebelum persetujuan.

Aktivitas tertaut dan pemeriksaan sumber membandingkan cutoff dengan waktu kejadian yang dicatat sumber provider: lebih awal ditandai **sebelum**, sedangkan waktu yang sama atau lebih lambat ditandai **pada/setelah**. Waktu provider bukan waktu mutasi rekening koran, dan label ini tidak membuktikan dana sudah masuk atau keluar dari rekening bank. Untuk transfer penjamin, waktu penerimaan berasal dari bukti mutasi yang diperiksa. Perhitungan saldo tertaut memerlukan pembukuan. Rincian: [ADR-0036](adr/0036-t19-bank-opening-cutoff.md).

## Transfer penjamin untuk beberapa invoice

Gunakan **Cash & Bank → rekening bank aktif → Transfer penjamin** untuk memeriksa rincian satu transfer masuk dari penjamin. Akses memerlukan `finance.read`. Hasil mencerminkan data saat diperiksa. Sistem hanya mencatat audit pembacaan. Saldo, kuitansi, pembayaran, jurnal dan status klaim tetap sama.

1. Pilih **Cocokkan invoice**, lalu pilih satu mutasi masuk yang sudah disetujui tanpa kaitan langsung. Gunakan halaman mutasi berikutnya bila perlu. Mutasi yang sudah dipakai dalam grup draf, diajukan atau disetujui akan ditolak saat pemeriksaan.
2. Pilih penjamin, lalu centang 2–50 invoice dari daftar piutangnya. Alokasi terisi dari sisa yang tersedia dan dapat diubah menjadi rupiah bulat positif tanpa pemisah ribuan. Cocokkan nomor invoice dengan rincian pembayaran.
3. Pilih **Periksa alokasi**. Total harus sama persis dengan mutasi, kecuali kelebihannya dicatat sebagai [titipan lebih bayar](PANDUAN-LAPORAN-KEUANGAN.md#bila-penjamin-membayar-lebih). Selisih positif berarti masih ada dana yang belum dibagi. Selisih negatif berarti pembagian melebihi mutasi. Setiap baris dibandingkan dengan sisa bagian penjamin setelah kredit, pembayaran, pengembalian terkonfirmasi dan dana yang dicadangkan untuk pembayaran tertunda.
4. Jika ada klaim, periksa sisa nominal yang disetujui. Klaim yang masih menunggu, pernah direkonsiliasi, atau berbeda dari isi invoice terkini perlu ditelaah melalui menu Klaim. Hasil cocok juga memungkinkan alokasi sebagian dan tidak berarti semua invoice lunas.

Contoh uji menggunakan mutasi Rp100.000 dan dua invoice dengan sisa yang tersedia Rp70.000 dan Rp40.000. Alokasi Rp60.000 dan Rp40.000 cocok. Alokasi Rp71.000 dan Rp29.000 melampaui sisa invoice pertama meskipun totalnya sama. Ulangi pemeriksaan setelah perubahan data. Pratinjau tidak mencadangkan mutasi atau menggantikan bukti penerimaan.

### Mengajukan dan memeriksa transfer

1. Pastikan rekening yang dipilih memakai COA bank pada **Mapping kas** aktif. Cocokkan bukti, waktu aktual penerimaan dalam WIB, tanggal buku dan nomor invoice. Jangan gunakan penerimaan digital yang sudah pernah dicatat.
2. Setelah semua baris sesuai, petugas dengan izin `finance.write` mengisi waktu dan referensi bukti sepanjang 10–200 karakter. Centang konfirmasi dan pilih **Ajukan transfer**. Gunakan referensi dokumen internal tanpa data medis atau nomor rekening lengkap.
3. Pengajuan mengunci mutasi untuk satu transfer. Porsi piutang belum berubah. Jika terjadi gangguan, periksa **Riwayat transfer** sebelum mencoba lagi. Permintaan yang sama dapat diulang tanpa membuat penerimaan kedua.
4. Petugas berbeda dengan izin `finance.review` membuka **Riwayat transfer → Lihat rincian**. Periksa penjamin, masing-masing invoice, waktu dan jumlah terhadap bukti. Pilih **Setujui transfer**, masukkan referensi pemeriksaan, centang konfirmasi dan pilih **Konfirmasi penerimaan**.
5. Bila ada selisih atau perubahan tagihan, pilih **Tolak transfer**, isi alasan dan pilih **Konfirmasi penolakan**. Bukti dapat dipakai kembali untuk pengajuan baru. Alasan penolakan tetap tercatat.
6. Setelah dikonfirmasi, cocokkan nomor kuitansi dan sumber jurnal per invoice. Akses invoice dan kuitansi lengkap memerlukan `billing.read`. Periksa sisa piutang penjamin. Porsi pasien tetap. Untuk klaim, lakukan rekonsiliasi tersendiri di **Klaim**.
7. Buka **Akuntansi → Antrean posting** dan proses setiap sumber penerimaan sesuai [panduan buku besar](PANDUAN-BUKU-BESAR-NATIVE.md). Untuk transfer Rp1.000.000 yang dialokasikan Rp600.000 dan Rp400.000, periksa dua kuitansi serta total debit bank dan kredit piutang penjamin masing-masing Rp1.000.000. Jangan menambahkan mutasi Rp1.000.000 sebagai penerimaan ketiga.

**Batas koreksi.** Pengajuan mewajibkan seluruh nilai mutasi terbagi ke invoice atau titipan lebih bayar. Sisa tagihan per invoice boleh tetap ada. Transfer yang sudah dikonfirmasi tidak dapat dibatalkan melalui kasir, pengembalian digital atau pencabutan mutasi. Jika ada kekeliruan, hentikan pencatatan ulang dan serahkan bukti ke penanggung jawab Finance untuk rekonsiliasi. Pembalikan jurnal saja tidak mengembalikan piutang Billing. Fitur ini hanya mencatat dana yang sudah diterima.

## Mencatat bukti mutasi rekening koran

1. Pada rekening bank aktif, buka **Bukti mutasi rekening koran** dan tambah baris manual berdasarkan bukti. Isi referensi unik pada rekening, tanggal buku bank, arah masuk/keluar, nominal dan referensi bukti. Jangan masukkan nomor rekening lengkap atau kredensial.
2. Bila bukti cocok satu-ke-satu dengan kaitan digital aktif pada rekening yang sama, pilih sumber dengan arah dan nominal yang sama. Tanggal buku bank dapat berbeda dari waktu provider. Jika jumlah berbeda karena biaya atau gabungan, simpan tanpa kaitan dan tindak lanjuti; jangan memaksakan kecocokan.
3. Simpan draft lalu ajukan kepada reviewer berbeda. Reviewer dapat menyetujui atau mengembalikan untuk diperbaiki. Draft dapat dibatalkan dengan alasan. Bila baris disetujui keliru, reviewer independen dapat mencabutnya dengan alasan; riwayat tetap tersedia dan referensi dapat digunakan untuk baris pengganti.
4. Selama baris yang memakai kaitan masih aktif, batalkan atau cabut baris terlebih dahulu sebelum membatalkan kaitan digital.

Persetujuan adalah review internal atas bukti yang dicatat petugas, bukan verifikasi langsung dari bank, saldo berjalan, posting, atau bukti bahwa seluruh rekening koran sudah direkonsiliasi. Rincian: [ADR-0037](adr/0037-t19-bank-statement-evidence.md).

## Meninjau antrean rekonsiliasi rekening

Pada rekening bank aktif, buka **Antrean pemeriksaan rekening** untuk melihat ringkasan dan daftar bukti rekening koran serta kaitan digital yang belum mempunyai bukti aktif. Filter status membantu menemukan bukti tanpa kecocokan, kecocokan yang masih draft atau menunggu review, bukti yang sudah ditinjau secara internal, dan kaitan tanpa bukti. Bukti yang disetujui tetapi belum mempunyai kaitan tetap perlu dicocokkan. Gunakan tautan yang tersedia untuk menindaklanjuti pada panel terkait.

Periksa ketidaksesuaian sumber sebelum mengambil tindakan. Ringkasan menghitung objek dalam cakupan pada waktu pemeriksaan, bukan saldo atau jumlah uang; halaman berikutnya dapat berubah. Transaksi digital yang belum dikaitkan ke rekening dan mutasi yang belum dicatat masih di luar antrean ini. Gunakan pemeriksaan sumber, bukti asli dan prosedur Finance rumah sakit untuk menindaklanjutinya. Lihat [ADR-0038](adr/0038-t19-bank-reconciliation-worklist.md).

## Mencocokkan mutasi bank gabungan

Jika satu bukti mutasi rekening koran yang sudah disetujui mewakili beberapa transaksi digital, pilih bukti yang belum mempunyai kaitan satu-ke-satu dan buat grup dari minimal dua sumber aktif pada rekening yang sama. Sumber harus searah dan jumlahnya tepat sama dengan nominal bukti. Simpan dan ajukan kepada reviewer berbeda; jika anggota salah, batalkan draft dan buat ulang sesuai bukti.

Transaksi tidak dapat digunakan sekaligus pada pencocokan satu-ke-satu dan grup aktif. Selesaikan pembatalan atau pencabutan grup sebelum membatalkan kaitan sumber atau mencabut bukti terkait. Bila ada biaya provider, selisih atau detail transaksi belum lengkap, tindak lanjuti tanpa memaksakan kecocokan. Pencocokan merupakan review internal, belum verifikasi langsung bank atau posting. Rincian: [ADR-0039](adr/0039-t19-bank-batch-match.md).

## Biaya provider untuk penerimaan gabungan

Pada grup penerimaan masuk, jika bukti menunjukkan ada biaya provider, pilih opsi biaya, masukkan jumlah dan referensi bukti, lalu pilih akun COA beban aktif bersaldo normal debit. Jumlah sumber bruto dikurangi biaya harus tepat sama dengan nominal bukti rekening koran. Sistem tidak menetapkan biaya otomatis dari selisih.

1. Cocokkan nilai bruto seluruh penerimaan, biaya dan mutasi bersih. Misalnya penerimaan bruto Rp1.000.000 dengan biaya Rp10.000 harus cocok dengan mutasi masuk Rp990.000. Penjamin yang mentransfer dana langsung mengikuti alur **Transfer penjamin**.
2. Ajukan grup untuk pemeriksaan petugas lain. Persetujuan menghasilkan satu sumber biaya per grup. Buka sumber jurnal dari rincian grup dan periksa debit beban penyedia serta kredit bank. Sumber penerimaan bruto tetap utuh.
3. Siapkan, tinjau dan bukukan jurnal sesuai kewenangan. Sesudah semua penerimaan dan biaya dibukukan, cocokkan saldo tertaut dengan bukti. Jika transaksi berada setelah cutoff, kenaikan bersih untuk contoh di atas sebesar Rp990.000.
4. Jika salah, selesaikan pembatalan draf atau penarikan jurnal yang masih aktif. Jika biaya sudah dibukukan, selesaikan persetujuan dan pelaksanaan pembalikan terlebih dahulu. Setelah itu cabut grup dengan alasan. Riwayat jurnal yang dibalik tetap tersimpan.

Biaya untuk grup refund, pajak dan selisih lain berada di luar alur ini. Lihat [keputusan desain biaya penyedia](adr/0040-t19-bank-provider-fee.md).

## Menelusuri pembayaran pemasok

Catat pembayaran dari **Akuntansi → Utang pemasok → Catat pembayaran** pada faktur yang disetujui. Untuk bank, siapkan mutasi keluar tanpa kaitan yang sudah disetujui. Pengajuan pembayaran menahan mutasi selama pemeriksaan. Pengembalian melepas mutasi, sedangkan persetujuan menetapkan kaitan ke sumber jurnal. Buka daftar rekonsiliasi bank atau rincian mutasi untuk menelusuri dokumen pemasok. Untuk kas, gunakan bukti kas keluar dan waktu pembayaran. Ikuti [panduan utang pemasok](PANDUAN-UTANG-PEMASOK.md).

## Menelusuri pembayaran gaji

Buka **Pembayaran gaji** untuk melihat rekap yang telah disahkan. Setelah jurnal beban dibukukan, pilih satu mutasi keluar setelah cutoff yang sudah diperiksa, belum terpakai dan nilainya tepat sebesar gaji bersih. Tanggal buku mutasi tidak boleh lebih awal dari akhir bulan gaji. Pengajuan menahan mutasi selama pemeriksaan sehingga tidak tersedia untuk membayar pemasok. Pengembalian melepas mutasi tersebut.

Setelah disetujui, periksa kaitan di antrean rekonsiliasi dan aktivitas rekening. Angka **Gaji dibukukan** baru mengurangi saldo tertaut ketika jurnal pelunasan sudah dibukukan. Aplikasi mencatat bukti yang telah ada dan tidak mengirim instruksi transfer. Ikuti [latihan dua staf](PANDUAN-SDM-PAYROLL.md).

## Memeriksa saldo tertaut

Buka **Pemeriksaan sumber kas** atau **Pemeriksaan sumber bank**. Saldo muncul bila COA aktif, sumber yang diperiksa sesuai dan cutoff yang disetujui telah berlaku. Perhitungan menggunakan seluruh halaman meski daftar difilter.

Mulai dari saldo awal administratif, tambahkan penerimaan yang sudah dibukukan lalu kurangi refund yang sudah dibukukan, **Biaya diperhitungkan**, **Pembayaran pemasok dibukukan** dan, untuk rekening bank, **Gaji dibukukan**. Angka pembayaran pemasok disetujui mencakup dokumen yang masih menunggu pembukuan. Hanya kaitan aktif ke kas atau rekening tersebut dengan waktu sumber tepat pada atau sesudah cutoff yang dihitung. Entri yang dibalik, transaksi yang belum dibukukan dan penerapan deposit ke invoice tidak ditambahkan. Perubahan kaitan aktif dapat mengubah hasil.

Tinjau jumlah sumber yang belum tertaut dan cocokkan bukti rekening koran. Biaya penyedia untuk semua grup disetujui pada rekening itu ditampilkan terpisah tanpa filter tanggal. Biaya baru mengurangi saldo sekali jika jurnal biayanya serta seluruh penerimaan grup sudah dibukukan, belum dibalik, dan waktu sumbernya termasuk sejak cutoff. Waktu sumber biaya mengikuti persetujuan grup. Saldo tertaut tidak mencakup pengeluaran di luar alur ini dan tidak menggantikan saldo buku besar, kas fisik atau saldo bank.
