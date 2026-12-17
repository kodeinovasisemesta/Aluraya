# Arus kas dan umur utang pemasok

Buka **Mapping & akuntansi → Laporan** dengan akun yang memiliki izin `finance.read`. Kedua laporan mengikuti fasilitas akun yang sedang masuk. Anda dapat memakai akun Finance Viewer untuk memeriksa angka tanpa hak mencatat transaksi.

| Pertanyaan | Laporan | Tanggal yang digunakan |
| --- | --- | --- |
| Berapa kas yang sudah masuk dan keluar di buku besar? | [Arus kas](http://localhost:3100/revenue/accounting?tab=cash-flow) | Tanggal pembukuan entri atau pembalikan |
| Faktur pemasok mana yang belum lunas pada hari tertentu? | [Umur utang](http://localhost:3100/revenue/accounting?tab=supplier-aging) | Persetujuan faktur dan pembayaran sampai tanggal laporan dalam WIB. Lama keterlambatan dihitung dari tanggal jatuh tempo. |

## Memeriksa arus kas

1. Pilih **Arus kas** dan periode terbuka atau periode yang telah ditutup. Gunakan **Periode lebih lama** bila diperlukan. Periksa kode periode dan waktu pembaruan.
2. Cocokkan **Saldo awal buku besar + Perubahan kas bersih = Saldo akhir buku besar**. Perubahan bersih sama dengan arus masuk dikurangi arus keluar. Total mencakup seluruh periode, termasuk dokumen yang berada di halaman lain.
3. Baca tabel sumber untuk membedakan penerimaan tunai, digital dan penjamin, deposit, pengembalian, biaya penyedia, pembayaran pemasok dan gaji. Pilih **Lihat jurnal** di rincian dan periksa sumber serta entri terkait. Pada baris pembalikan, tautan membuka jurnal asal. Cocokkan ID pembalikan dan tanggalnya.
4. Jika ada peringatan jurnal belum dibukukan, periksa **Pencatatan → Rekonsiliasi jurnal**. Untuk transaksi tanpa jurnal, periksa juga **Antrean posting**. Pilih **Perbarui laporan** setelah pembukuan.
5. Bila ada ketidaksesuaian sumber atau entri, periksa **Penutupan → Rekonsiliasi fasilitas**. Laporan menahan angka sampai pemeriksaan struktur buku besar berhasil.

### Cara membaca angka

- Sistem memakai baris berdimensi `cash` dan `bank` pada entri yang telah dibukukan di buku besar Aluraya. Saldo awal berasal dari akumulasi pembukuan sebelumnya. Penetapan saldo administratif, penautan bukti kas dan pencocokan rekening koran tidak menambah arus kas. Untuk memeriksa saldo per rekening, gunakan [Kas & Bank](PANDUAN-CASH-BANK.md).
- Arus masuk dan keluar dihitung setelah menjumlahkan sisi kas dan bank pada setiap dokumen. Transfer internal bernilai bersih nol disisihkan dari kedua sisi. Pembalikan dicatat sesuai tanggal pembalikannya. Pembalikan pada periode berikutnya mempertahankan angka laporan periode asal.
- Pembayaran dari deposit yang sebelumnya sudah diterima, penilaian persediaan, pendaftaran saldo awal aset dan penyusutan tanpa mutasi kas tidak menimbulkan arus kas tambahan.
- [Pembayaran gaji](PANDUAN-SDM-PAYROLL.md) masuk **Operasi** saat jurnal pembayaran dibukukan. Angka yang mengurangi bank sebesar gaji neto. Pengakuan beban dan utang gaji pada akhir bulan tidak mengubah arus kas.
- [Pembayaran PO](PANDUAN-PENGADAAN.md) khusus aset masuk **Investasi**. Pembayaran khusus persediaan masuk **Operasi**. Faktur campuran tetap dihitung satu kali sebagai arus keluar dan diberi status **Belum diklasifikasikan** karena pembayarannya belum dibagi menurut jenis pembelian.
- Klasifikasi **Operasi** juga mencakup sumber lain pada langkah 3. Sumber kas lain tetap masuk ke perubahan bersih dengan label **Belum diklasifikasikan**. Tinjau bersama penanggung jawab Finance. Klasifikasi pendanaan belum tersedia.
- Peringatan jurnal tertunda hanya mencakup jurnal kas dan bank yang sudah dibuat, belum dibatalkan atau ditarik dan belum dibukukan hingga akhir periode. Transaksi tanpa jurnal perlu diperiksa di antrean sumber.

## Memeriksa umur utang

1. Buka **Umur utang**. Kosongkan tanggal untuk posisi saat ini, atau pilih tanggal lampau. Masukkan kode pemasok lengkap bila ingin melihat satu pemasok. Tekan **Tampilkan**. Tombol **Hari ini · semua** menghapus kedua filter.
2. Periksa tanggal dan kode di atas laporan. Data hari ini mengikuti waktu laporan dibuat. Untuk tanggal lampau, sistem memakai persetujuan yang tercatat sampai akhir hari WIB. Faktur yang disetujui kemudian tidak ditambahkan ke posisi terdahulu meskipun tanggal faktur lebih awal.
3. Cocokkan sisa utang dengan nilai faktur dikurangi pembayaran dan [nota kredit](PANDUAN-ANGGARAN-DAN-RETUR.md) yang disetujui sampai tanggal laporan. Kolom **Ditahan** mencakup pengajuan pembayaran dan retur yang belum dikreditkan. Menolak usulan retur melepas tahanan. Mengembalikan usulan nota kredit untuk diperbaiki tetap menahan saldo retur. Nota kredit tidak menimbulkan arus kas. Faktur lunas keluar dari daftar.
4. Periksa rentang keterlambatan. Faktur yang jatuh tempo tepat pada tanggal laporan masih masuk **Belum lewat jatuh tempo**. Hari berikutnya masuk **1–30 hari**, kemudian **31–60 hari**, **61–90 hari** dan **Lebih dari 90 hari**.
5. Buka nomor faktur untuk mencari dokumen terkini di **Utang pemasok**. Cocokkan juga kode pemasok, nominal dan tanggal. Jika dokumen kini sudah lunas, bandingkan waktu persetujuan pembayaran dengan tanggal laporan yang dipilih. Ikuti [panduan utang pemasok](PANDUAN-UTANG-PEMASOK.md) untuk pengajuan atau pemeriksaan lebih lanjut.

## Uji pembanding dengan data sintetis

- Setelah [latihan empat layanan](PANDUAN-DEMO-EMPAT-LAYANAN.md), pastikan penerimaan pasien menambah kas Rp350.000 sekali. Keempat biaya layanan tidak menambah kas sebelum pembayaran. Bandingkan perubahan bila periode sudah berisi transaksi lain.
- Misalkan faktur Rp95.000 telah disetujui dan pembayaran Rp35.000 masih ditinjau. Sisa utang tetap Rp95.000. Setelah pembayaran disetujui, sisa menjadi Rp60.000. Arus kas keluar bertambah Rp35.000 saat jurnal pembayarannya dibukukan.
- Jika sisa Rp60.000 dibayar melalui rekening bank, periksa faktur hilang dari umur utang setelah persetujuan. Sesudah kedua jurnal pembayaran dibukukan dalam periode yang sama, arus keluar pemasok berjumlah Rp95.000. Saldo awal administratif rekening tidak ikut ditambahkan.

Kontrak kedua laporan tersedia di [OpenAPI Finance](../contracts/openapi/t19-cash-flow-and-supplier-aging.yaml).
