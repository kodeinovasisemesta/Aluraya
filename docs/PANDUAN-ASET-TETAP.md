# Aset tetap dan penyusutan

Gunakan [Akuntansi → Persediaan & aset → Aset tetap](http://localhost:3100/revenue/accounting?tab=fixed-assets) untuk mencatat aset dari pesanan pembelian (PO) atau saldo awal aset lama saat beralih ke Aluraya. Gunakan data sintetis saat latihan. Satu kartu mewakili satu aset dan satu kode unik di fasilitas.

## Sebelum memulai

- Pastikan Aluraya menjadi pemilik buku besar yang disetujui dan [periode akuntansi](PANDUAN-PERIODE-AKUNTANSI.md) terbuka untuk tanggal pencatatan.
- Siapkan empat akun COA aktif. Gunakan kelompok dan saldo normal di bawah ini. Di fasilitas demo, persiapan akun melalui `make demo-finance` menyediakan kode contoh.
- Gunakan [masuk dengan verifikasi](http://localhost:3100/login?verify=1) untuk pembuat, pemeriksa dan petugas pembukuan. Sesi lokal yang hanya memakai kata sandi tidak dapat mengajukan, menyetujui atau membukukan dokumen aset.

| Fungsi | Kode contoh | Kategori | Saldo normal |
| --- | --- | --- | --- |
| Aset tetap | `DEMO_FA` | Aset | Debit |
| Ekuitas saldo awal | `DEMO_FA_EQUITY` | Ekuitas | Kredit |
| Beban penyusutan | `DEMO_FA_EXPENSE` | Beban | Debit |
| Akumulasi penyusutan | `DEMO_FA_ACCUM` | Aset | Kredit |

## Mencatat aset dari penerimaan PO

1. Di **Pengadaan**, buat pesanan untuk barang non-obat berseri dengan **Tujuan → Aset tetap**. Minta pemeriksa lain menyetujui PO, lalu terima satu unit per nomor seri. Simpan nomor PO dan bukti penerimaan. Setiap nomor seri menjadi satu kartu aset. Barang tersebut tidak menambah stok yang dapat dikeluarkan dari gudang.
2. Di **Aset tetap → Penerimaan PO**, cari nomor PO, pemasok, barang atau nomor seri. Cocokkan nomor penerimaan, pemasok, barang, seri, lokasi dan nilai perolehan. Pilih **Buat kartu aset**. Tanggal mengikuti penerimaan dalam WIB dan nilai mengikuti harga PO. Jika bukti berbeda, hentikan pengajuan dan periksa bersama petugas pengadaan.
3. Masukkan kode aset unik, nama, masa manfaat, nilai sisa dan referensi bukti. Untuk pembelian gunakan **Penampung pembelian** dengan kategori liabilitas dan saldo normal kredit sebagai akun lawan aset. Siapkan akun ini di COA, terpisah dari akun utang pemasok. Tiga akun lain mengikuti tabel di atas. Periksa penyusutan pertama, centang konfirmasi dan pilih **Ajukan aset dari PO**.
4. Pemeriksa lain membuka **Menunggu pemeriksaan → Detail dan bukti**. Cocokkan identitas aset, seri, harga, akun dan tanggal dengan dokumen asli. Pilih **Tinjau dan setujui** atau **Kembalikan** disertai alasan. Pengembalian membuat penerimaan tersedia kembali. Pengajuan aktif atau disetujui menghalangi pembuatan kartu kedua untuk penerimaan tersebut.
5. Pilih **Buka sumber jurnal**, lalu ikuti [alur jurnal](PANDUAN-JURNAL-DRAFT.md) sampai petugas pembukuan membukukan debit aset tetap dan kredit penampung pembelian. Tanggal jurnal sama dengan tanggal perolehan. Setelah pembukuan, proses penyusutan melalui filter **Penyusutan jatuh tempo**.
6. Pilih **Telusuri pengadaan** untuk menelusuri penerimaan sampai [faktur dan pembayaran pemasok](PANDUAN-UTANG-PEMASOK.md). Pada faktur, debit penampung pembelian menutup kredit dari perolehan aset. Cocokkan pembayaran dengan bukti dan mutasi keluar bank, lalu periksa jurnal pembayarannya.

Contoh pengujian untuk pembelian satu aset senilai Rp1.200.000 dan pelunasan penuh melalui bank

| Peristiwa | Debit | Kredit | Nominal |
| --- | --- | --- | --- |
| Perolehan | Aset tetap | Penampung pembelian | Rp1.200.000 |
| Faktur | Penampung pembelian | Utang pemasok | Rp1.200.000 |
| Pembayaran | Utang pemasok | Bank | Rp1.200.000 |

Setelah semua jurnal dibukukan, pastikan penampung pembelian dan utang untuk transaksi ini kembali nol. Saldo bank turun sekali sebesar Rp1.200.000. Periksa penyusutan secara terpisah. Untuk periode yang akan ditutup, selesaikan persetujuan semua kartu aset dan valuasi persediaan dari penerimaan PO hingga akhir periode. Sistem menolak penerimaan yang memengaruhi buku tertutup.

## Latihan saldo awal aset lama

1. **Pembuat** (`finance.maker.test@aluraya.local`) memilih **Tambah aset awal**. Isikan kode unik seperti `DEMO_ALAT_01`, nama **Alat simulasi**, tanggal pada periode terbuka (gunakan tanggal pertama bulan latihan untuk menguji tutup buku), saldo awal `1200000`, nilai sisa `120000` dan sisa masa manfaat `12` bulan. Pilih keempat akun sesuai tabel. Pastikan pratinjau penyusutan pertama Rp90.000. Isi referensi bukti sintetis, periksa kembali dan ajukan saldo awal.
2. **Pemeriksa** (`finance.reviewer.test@aluraya.local`) memilih **Menunggu pemeriksaan → Detail dan bukti**. Cocokkan data aset, akun, tanggal serta dasar penyusutan dengan dokumen asal. Pilih **Tinjau dan setujui**, isi referensi pemeriksaan lalu konfirmasi. Jika ada masalah, pilih **Kembalikan** dengan alasan. Pembuat mengajukan dokumen baru yang telah diperbaiki. Riwayat pengembalian tetap tersedia.
3. **Pembuat** mencari kode aset, memilih **Buka sumber jurnal**, kemudian membuat draf dengan tanggal yang sama persis dengan tanggal saldo awal. Cocokkan debit aset tetap dan kredit ekuitas masing-masing Rp1.200.000. Ikuti [alur jurnal](PANDUAN-JURNAL-DRAFT.md) untuk mengajukan, meninjau dan menyetujui melalui petugas berbeda. **Petugas pembukuan** (`finance.poster.test@aluraya.local`) memeriksa lalu membukukan jurnal. Nilai baru masuk ke kartu aset setelah muncul entri buku besar.
4. **Pembuat** membuka kembali **Aset tetap** dan memilih filter **Penyusutan jatuh tempo**. Pilih **Ajukan penyusutan** pada kartu yang sama. Periksa tanggal, nilai buku saat ini dan nominal Rp90.000. Isi referensi bukti dan konfirmasi. Nilai dan tanggal mengikuti jadwal dari buku besar.
5. **Pemeriksa** meninjau dokumen penyusutan. Setelah disetujui, ulangi proses jurnal terpisah pada langkah 3. Pastikan jurnal penyusutan mendebit beban dan mengkredit akumulasi penyusutan sebesar Rp90.000. Gunakan tanggal dokumen penyusutan. Setelah petugas pembukuan membukukan jurnal, pilih **Daftar aset** dan cari kode yang sama.

## Hasil yang diperiksa

- Kartu menunjukkan **1 dari 12 bulan dibukukan** dan nilai buku **Rp1.110.000**. Pada akhir bulan ke-12 nilai buku menjadi Rp120.000. Saldo awal dan penyusutan tidak mengubah kas atau bank.
- Ringkasan di bagian atas mengikuti seluruh aset yang sudah dibukukan di fasilitas. Gunakan kartu aset untuk memeriksa satu kode saat ada simulasi lain.
- Bila tombol pengajuan belum muncul, periksa **Menunggu pemeriksaan**, **Disetujui · belum dibukukan**, **Riwayat penyusutan** dan tanggal angsuran berikutnya. Pengajuan bulan berikutnya baru tersedia setelah jurnal sebelumnya dibukukan dan tanggalnya tiba.
- Sebelum menutup periode, selesaikan pemeriksaan dokumen, pembukuan dan penyusutan yang jatuh tempo. Jika respons terputus, periksa kembali daftar serta nomor sumber jurnal sebelum mengulangi tindakan.

## Kartu dan register IPSRS

Setelah kartu saldo awal atau pembelian disetujui, pengguna yang berwenang dapat memilih **Daftarkan ke IPSRS**. Tautan **Buka alat IPSRS** membawa pengguna ke status dan riwayat pekerjaan. Di [register IPSRS](PANDUAN-ASET-IPSRS.md), **Kartu aset & penyusutan** membuka kartu yang sama beserta akses ke riwayat penyusutan bagi pemegang akses Finance. Lokasi penerimaan PO dipertahankan meskipun lokasi operasional berubah. Kelayakan dan tenggat teknis tidak mengubah nilai perolehan atau jadwal penyusutan.

## Batas fitur

Skenario ini memasukkan nilai buku saat pertama kali aset dibawa ke Aluraya. Jangan mendaftarkan lagi aset yang sudah dicatat di Aluraya atau mencatat pembelian tunai sebagai saldo awal. Alur pembelian berlaku untuk penerimaan PO berseri di Aluraya. Pelepasan, revaluasi, koreksi aset yang sudah disetujui dan migrasi akumulasi penyusutan historis terpisah belum tersedia. Jurnal aset tidak dapat dibalik secara terpisah dari dokumen asal.

Latihan memakai penyusutan garis lurus tanpa prorata hari. Bulan pertama memakai tanggal perolehan atau saldo awal dan bulan berikutnya memakai tanggal satu sesuai WIB. Sistem menghitung selisih dua target kumulatif pada presisi empat angka desimal agar sisa pembulatan terhitung hingga bulan terakhir. Konfirmasikan kesesuaian metode ini dengan kebijakan fasilitas sebelum penggunaan operasional.

Lihat juga [kontrak API aset tetap](../contracts/openapi/t19-fixed-assets.yaml) dan [panduan buku besar](PANDUAN-BUKU-BESAR-NATIVE.md).
