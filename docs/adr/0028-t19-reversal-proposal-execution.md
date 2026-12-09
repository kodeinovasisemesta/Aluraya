# ADR-0028: Pelaksanaan internal usulan pembalikan

Status: fondasi development. Belum ada endpoint tindakan, hak tulis runtime, atau aktivasi operasional untuk posting maupun pembalikan.

## Konteks

Usulan pembalikan yang disetujui belum merupakan pembalikan. Jika pelaksanaan dan pencatatan hubungan usulan dilakukan dalam transaksi terpisah, kegagalan dapat meninggalkan reversal tanpa jejak keputusan yang terkait.

## Keputusan

Coordinator internal memeriksa sesi, petugas, usulan yang telah disetujui beserta versinya, pemilik native, entri asal, periode dan akun pada transaksi READ COMMITTED. Data pembalikan diambil dari usulan yang disetujui, bukan diserahkan kembali secara bebas oleh pemanggil. Writer reversal menggunakan transaksi yang sama untuk menyimpan reversal, kunci idempotensi, relasi append-only satu-ke-satu dari usulan ke reversal, dan audit. Bila satu langkah gagal, seluruhnya dibatalkan.

Usulan asli tetap berstatus disetujui sebagai rekaman review; adanya relasi menunjukkan bahwa catatan pelaksanaan terkait telah disimpan. Relasi tidak menghapus entri atau ikatan asal. Pengulangan dengan kunci dan isi yang sama menghasilkan reversal yang sama setelah pemeriksaan akses; konflik ditolak. Kondisi periode dan akun divalidasi kembali saat pelaksanaan, bukan mengandalkan status pada saat usulan disetujui.

Layar hanya dapat membaca status catatan pelaksanaan. Pembacaan adalah snapshot dan dapat berubah; keputusan tindakan harus diperiksa kembali di server. Tidak ada tombol untuk menjalankan reversal pada tahap ini.

## Batas sebelum aktivasi

Finance harus menetapkan kebijakan kewenangan dan independensi pelaksanaan, privilege writer khusus, verifikasi sesi/revokasi, penanganan hasil tidak pasti, koreksi dan rekonsiliasi serta uji operasional. Integrasi masa depan harus memakai coordinator dan memastikan reversal tidak dapat dibuat melalui jalur lain tanpa keputusan yang sesuai. Tidak ada data sintetis dibuat dalam fasilitas utama.
