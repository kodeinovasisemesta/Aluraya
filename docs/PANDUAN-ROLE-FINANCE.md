# Panduan peran Finance

Administrator dapat membuat akun staf Finance melalui **Pengguna & akses** dengan memilih salah satu peran berikut. Gunakan akun yang berbeda untuk petugas dan reviewer agar review independen dapat diterapkan.

| Peran | Kewenangan tahap ini |
| --- | --- |
| Peninjau Finance (`finance_viewer`) | Membaca data dan laporan Finance yang tersedia pada fasilitasnya. |
| Petugas Finance (`finance_maker`) | Membaca Finance, menyiapkan, mengubah dan mengajukan draft sesuai alur yang tersedia. |
| Reviewer Finance (`finance_reviewer`) | Membaca Finance dan meninjau/memutuskan tindakan review yang diizinkan, termasuk penonaktifan akun COA sesuai alur beralasan. |
| Petugas pembukuan (`finance_poster`) | Membaca Finance, membukukan jurnal yang disetujui dan melaksanakan usulan pembalikan yang disetujui pada fasilitas dengan pemilik buku besar Aluraya native. Tidak dapat membuat atau menyetujui jurnal. |

Keempat peran wajib menggunakan autentikasi dua langkah (MFA). Saat pertama masuk, buka **Keamanan akun** untuk menautkan aplikasi autentikator dan simpan kode pemulihan dengan aman. Peran kustom dengan izin Finance juga perlu MFA, termasuk saat kewajiban MFA administrator dinonaktifkan untuk pengembangan lokal. Perubahan ini tidak membuat akun atau memindahkan petugas ke peran baru secara otomatis.

Dalam [valuasi persediaan](PANDUAN-VALUASI-PERSEDIAAN.md), pembuat mengajukan biaya dan akun. Pemeriksa lain menyetujui atau mengembalikan usulan. Jurnal yang terbentuk tetap memerlukan persetujuan dan petugas pembukuan terpisah. Peninjau dapat memeriksa riwayat dan sumber jurnal tanpa mengubah data.

## Menggunakan akses Finance

1. Buka **Akuntansi** atau **Kas & bank** sesuai kebutuhan. Peran Manajemen dengan izin `finance.read` dapat meninjau data tanpa mengubah maupun menyetujui transaksi. Pembatasan per akun tetap berlaku.
2. Dari **Akuntansi → Mapping akun**, periksa akun piutang pasien, piutang penjamin dan pendapatan. Pilih **Mapping kas** untuk mengatur kas, bank, kewajiban deposit dan diskon. Petugas Finance dapat melakukan ini tanpa hak kasir.
3. Petugas mengajukan draft. Reviewer berbeda dari pembuat, editor terakhir dan pengaju dapat menyetujui atau memilih **Kembalikan** agar petugas memperbaikinya.
4. Pisahkan persetujuan jurnal dari pembukuan. Hanya peran `finance_poster` yang menyediakan izin `finance.post` dan `finance.reverse`. Administrator dapat mempersempit izin akun petugas pembukuan, misalnya hanya membaca dan membukukan jurnal. Hak tersebut tidak disertakan dalam peran administrator atau peran kustom.

Peran Finance bawaan berlaku untuk fasilitas akun dan tidak memberikan akses klinis, Billing atau pengelolaan pengguna.

## Menelaah obat stok unit

1. Buka **Akuntansi → Obat stok unit**. Daftar awal menampilkan pengeluaran obat dari stok unit yang belum disetujui, termasuk pemakaian darurat yang baru direkonsiliasi. Pengeluaran dari penyerahan resep Farmasi diproses terpisah.
2. Petugas dengan `finance.read` dan `finance.write` mencocokkan waktu, lokasi, referensi pergerakan, kode obat, batch dan jumlah neto dengan bukti pemakaian. Pilih **Ajukan klasifikasi**, lalu pilih **Perlu pemeriksaan tagihan**, **Termasuk paket** atau **Beban unit**. Masukkan kode dokumen internal tanpa data pasien.
3. Penelaah lain dengan `finance.read` dan `finance.review` memeriksa usulan. Catat kode bukti telaah lalu setujui, atau kembalikan jika bukti atau klasifikasi perlu diperbaiki. Pengaju tidak dapat menyetujui usulannya sendiri.
4. Gunakan filter **Disetujui · periksa tagihan** untuk tindak lanjut bersama petugas Billing. Periksa paket, penjamin dan tagihan terdahulu agar obat yang sama tidak ditagih dua kali. Daftar ini menyimpan keputusan klasifikasi saja. Status pembayaran dan jurnal diperiksa terpisah.
5. Retur sebagian mengubah status menjadi **Jumlah berubah**. Ajukan ulang berdasarkan jumlah neto terbaru. Retur penuh mengeluarkan baris dari daftar. Riwayat keputusan dan audit terdahulu tetap tersimpan.

## Hak akses transfer penjamin

Semua peran dengan `finance.read` dapat memeriksa alokasi dan riwayat pada fasilitasnya. Petugas dengan `finance.write` dapat mengajukan transfer. Pemeriksa lain dengan `finance.review` menyetujui atau menolak seluruh alokasi. Nomor kuitansi dan sumber jurnal tersedia setelah persetujuan. Untuk membuka invoice dan kuitansi lengkap, pengguna juga memerlukan `billing.read`. Lihat [prosedur Kas & Bank](PANDUAN-CASH-BANK.md).
