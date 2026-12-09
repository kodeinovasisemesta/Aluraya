# Panduan Cash & Bank: master dan saldo awal

Halaman **Finance → Cash & Bank** menyiapkan daftar kas dan rekening beserta catatan saldo awal. Pencatatan ini belum menambah saldo buku besar, menghubungkan rekening bank atau membuktikan dana tersedia. Gunakan data simulasi untuk pengujian dan tetapkan data resmi melalui Finance rumah sakit.

1. Siapkan akun COA aktif berkategori aset dengan saldo normal debit. Petugas Finance berwenang membuka **Cash & Bank**, lalu memilih **Tambah kas / rekening**.
2. Isi kode unik per fasilitas, nama, jenis kas atau bank, akun COA, tanggal saldo awal, nominal nonnegatif dan referensi bukti. Untuk bank, isi nama bank dan hanya empat digit terakhir nomor rekening. Jangan menaruh nomor rekening lengkap, kredensial atau token dalam referensi bukti.
3. Simpan draft, periksa data dan ajukan review. Draft yang belum diajukan dapat diperbaiki. Kode dan jenis tidak dapat diubah setelah draft dibuat.
4. Reviewer yang berbeda dari pembuat, editor terakhir dan pengaju memeriksa sumber bukti dan akun COA. Reviewer dapat menyetujui atau mengembalikan dengan alasan. Keadaan COA diperiksa kembali saat pengajuan dan persetujuan; jika akun berubah, tindak lanjuti terlebih dahulu.
5. Lihat status dan riwayat untuk menelusuri keputusan. Periksa kemungkinan duplikasi rekening secara manual: empat digit terakhir tidak cukup untuk membuktikan identitas rekening.

Persetujuan menyimpan master dan catatan saldo awal sebagai fondasi. Ia belum melakukan posting jurnal, menghasilkan saldo berjalan, menerima mutasi bank, membayar dana, atau merekonsiliasi rekening koran. Penyesuaian data yang sudah disetujui, mutasi, transfer, dan rekonsiliasi memerlukan pengembangan serta kebijakan Finance selanjutnya. Pengguna harus memiliki akses Finance dan autentikasi yang diwajibkan.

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

Konfirmasi provider bukan bukti dana telah masuk rekening koran. Cutoff rekening bank dapat ditetapkan dan ditinjau secara terpisah dari kas; saldo berjalan, settlement bank, posting dan rekonsiliasi belum tersedia. Provider produksi perlu dikonfigurasi dan diverifikasi terpisah. Lihat [ADR-0035](adr/0035-t19-bank-digital-links.md).

## Cutoff saldo awal rekening bank

Pada rincian rekening aktif, petugas Finance menetapkan waktu dalam WIB pada tanggal saldo awal dan referensi bukti, kemudian mengajukan kepada reviewer berbeda. Reviewer dapat menyetujui atau mengembalikan usulan. Cutoff yang disetujui belum dapat diubah atau dicabut; periksa waktu dan bukti sebelum persetujuan.

Aktivitas tertaut dan pemeriksaan sumber membandingkan cutoff dengan waktu kejadian yang dicatat sumber provider: lebih awal ditandai **sebelum**, sedangkan waktu yang sama atau lebih lambat ditandai **pada/setelah**. Waktu provider bukan waktu mutasi rekening koran, dan label ini tidak membuktikan dana sudah masuk atau keluar dari rekening bank. Tidak ada perhitungan saldo atau posting otomatis. Rincian: [ADR-0036](adr/0036-t19-bank-opening-cutoff.md).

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

Tinjau bersama sumber dan bukti lalu ajukan kepada reviewer berbeda. Data grup dan biaya tidak dapat diubah setelah dibuat; batalkan atau cabut grup sesuai kewenangan dan buat ulang jika keliru. Fitur ini belum mendukung biaya untuk grup refund, pajak, atau selisih lainnya, dan belum memposting biaya ke buku besar. Rincian: [ADR-0040](adr/0040-t19-bank-provider-fee.md).
