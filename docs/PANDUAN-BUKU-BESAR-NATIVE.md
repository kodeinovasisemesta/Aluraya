# Panduan buku besar native

Buku besar native menampilkan jurnal yang telah dibukukan pada fasilitas terkait. Persetujuan, pembukuan dan pembalikan merupakan tindakan terpisah. Lihat [urutan uji integrasi](AUDIT-INTEGRASI-AKUNTANSI-ALURAYA.md).

1. Masuk dengan akun Finance berizin, lalu buka **Penjamin & tarif → Mapping & akuntansi → Buku besar native**.
2. Pilih **Lihat catatan** untuk memeriksa tanggal akuntansi, sumber, jurnal, baris akun, debit dan kredit. Gunakan **Buka sumber** atau **Buka jurnal** untuk menelusuri asalnya.
3. Gunakan halaman berikutnya atau muat ulang bila diperlukan. Jika belum ada catatan, layar menampilkan keadaan kosong; migrasi tidak membuat entri otomatis.
4. Jika jurnal sudah dibukukan, penarikan persetujuan ditolak. Pilih **Usulan pembalikan** untuk mengajukan koreksi dengan bukti dan review independen. Periksa dahulu apakah Billing sudah menerbitkan koreksi sumber.

## Mutasi akun per periode

Buka **Mapping & akuntansi → Mutasi akun**, lalu pilih periode yang ingin ditinjau. Ringkasan menampilkan jumlah entri dan pembalikan serta debit/kredit untuk seluruh periode, bukan hanya halaman akun yang terlihat. Pembalikan diperhitungkan pada periodenya sendiri; entri asal tetap berada pada periode asalnya.

Pilih **Lihat mutasi** pada akun untuk memeriksa baris entri dan pembalikan, lalu gunakan **Buka entri asal** untuk menelusuri sumber atau menjalankan rekonsiliasi per entri. Nama, kode dan status akun adalah kondisi katalog saat ini; akun yang sudah nonaktif tetap tercakup dalam riwayat. Waktu pemeriksaan pada ringkasan dan rincian dapat berbeda karena masing-masing dibaca terpisah.

Bila data periode tidak sesuai, laporan ditolak dan perlu ditindaklanjuti melalui rekonsiliasi; sistem tidak menyajikan total parsial. Mutasi bukan saldo awal/akhir, laporan keuangan resmi, bukti kelengkapan transaksi, atau rekonsiliasi kas/bank/ERP. Lihat [ADR-0026](adr/0026-t19-account-movements.md).

## Rekonsiliasi struktural fasilitas

Buka **Mapping & akuntansi → Rekonsiliasi fasilitas** untuk melihat progres sumber Finance `native_pending` dan temuan struktural pada fasilitas. Sumber dengan jurnal yang masih dipersiapkan merupakan antrean biasa; pembalikan dihitung sebagai bagian dari sumber yang memiliki entri, bukan ditambahkan lagi sebagai transaksi baru. Status `native_pending` sendiri tidak menentukan apakah entri sudah ada.

Gunakan filter jenis temuan dan halaman berikutnya untuk meninjau daftar. Jumlah ringkasan dan total temuan mencakup seluruh fasilitas meskipun daftar difilter. Satu objek dapat menghasilkan beberapa temuan. Buka sumber, jurnal atau entri yang tersedia; untuk pemeriksaan nominal dan snapshot secara lebih mendalam, jalankan pemeriksaan pada rincian entri. Muat ulang jika diperlukan karena data dapat berubah dan halaman dapat bergeser.

Daftar ini hanya memeriksa hubungan struktural yang tercakup; jumlah nol bukan bukti kelengkapan transaksi, saldo resmi atau rekonsiliasi kas/bank/ERP. Lihat [ADR-0025](adr/0025-t19-facility-ledger-reconciliation.md).

## Periksa rekonsiliasi satu entri

Pada rincian catatan, pilih **Periksa rekonsiliasi**. Tinjau waktu pemeriksaan dan hasil hubungan jurnal, sumber, pemilik, periode, nilai dan pembalikan. Jika ada hasil gagal, telusuri jurnal atau sumber dan tindak lanjuti sesuai kewenangan Finance. Tidak adanya pembalikan berarti kategori pembalikan tidak berlaku, bukan kesalahan. Bila pembalikan memakai periode berbeda, sistem memeriksa tanggal terhadap periode pembalikan tersebut.

Pemeriksaan hanya mencakup entri yang dipilih pada waktu tersebut; bukan saldo atau laporan resmi, bukti kelengkapan seluruh fasilitas, rekonsiliasi kas/bank/ERP maupun izin posting. Lihat [ADR-0024](adr/0024-t19-ledger-reconciliation.md).

Perintah pembukuan menyimpan entri, ikatan pemilik, bukti permintaan dan audit dalam satu transaksi. Peran aplikasi tidak memiliki hak menulis langsung ke tabel buku besar. [Kontrak buku besar](../contracts/openapi/t19-native-ledger.yaml) menjelaskan bentuk permintaan dan hasilnya.

## Membukukan jurnal

1. Tetapkan pemilik **Aluraya native** dan siapkan periode terbuka. Setelah jurnal disetujui, masuk sebagai petugas pembukuan dengan MFA. Pelaksana harus berbeda dari pembuat, editor terakhir, pengaju dan pemeriksa dokumen.
2. Buka **Rekonsiliasi jurnal**, pilih **Menunggu pembukuan** lalu buka jurnal. Periksa kondisi, tanggal WIB, sumber, bukti dan keseimbangan akun. Tanggal mendatang ditolak.
3. Centang konfirmasi setelah mencocokkan dokumen. Pilih **Bukukan jurnal**. Jika respons terputus, periksa entri terkait sebelum mencoba kembali. Pengiriman ulang dari formulir yang sama menggunakan kunci yang sama.
4. Pilih **Buka entri buku besar** untuk menelusuri entri dan koreksi. Untuk kasus yang sudah dikoreksi oleh Billing, gunakan jurnal koreksi sumber agar transaksi tidak dikurangi dua kali.

## Menelusuri dua jurnal penggajian

Dari [Penggajian](http://localhost:3100/revenue/accounting?tab=payroll), buka sumber jurnal beban akhir bulan. Cocokkan debit beban gaji bruto dengan kredit utang gaji bersih serta utang potongan bila ada. Setelah jurnal ini dibukukan dan bukti bank diverifikasi, buka sumber pembayaran. Periksa debit utang gaji dan kredit bank pada tanggal buku mutasi. Sesudah kedua jurnal dibukukan, utang gaji untuk rekap itu kembali nol. [Panduan SDM dan payroll](PANDUAN-SDM-PAYROLL.md) menjelaskan sisa utang potongan dan kontrol persetujuan.

## Neraca saldo

Untuk laba rugi, posisi keuangan, buku besar per akun dan laporan jurnal, ikuti [panduan laporan keuangan](PANDUAN-LAPORAN-KEUANGAN.md).

Pilih periode terbuka. Saldo awal merupakan nilai neto entri dan pembalikan periode terdahulu per akun. Mutasi mengikuti tanggal akuntansi dalam periode pilihan. Total mencakup semua halaman. Saldo awal administratif pada Kas & Bank tidak membuat entri buku besar.

Cocokkan kedua sisi neraca, periksa jurnal yang belum dibukukan dan telusuri sumber yang belum memiliki jurnal melalui **Rekonsiliasi fasilitas**. Periode tertutup tetap dapat dibaca. Hasil kumulatif belum dipindahkan ke ekuitas oleh [penutupan periode](PANDUAN-PERIODE-AKUNTANSI.md). Bandingkan dengan **Umur piutang** pada tanggal yang sesuai karena laporan tersebut memakai saldo Billing terkini.
