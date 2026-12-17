# Aset tetap dan penyusutan

Gunakan [Akuntansi → Persediaan & aset → Aset tetap](http://localhost:3100/revenue/accounting?tab=fixed-assets) untuk memasukkan saldo awal aset yang belum dicatat di buku besar Aluraya. Gunakan data sintetis saat latihan. Satu kartu mewakili satu aset dan satu kode unik di fasilitas.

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

## Latihan satu aset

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

## Batas fitur

Skenario ini memasukkan nilai buku saat pertama kali aset dibawa ke Aluraya. Jangan mendaftarkan lagi aset yang sudah dicatat di Aluraya atau mencatat pembelian tunai sebagai saldo awal. Pembelian, pelepasan, revaluasi, koreksi aset yang sudah disetujui dan migrasi akumulasi penyusutan historis terpisah belum tersedia. Jurnal aset tidak dapat dibalik secara terpisah dari dokumen asal.

Latihan memakai penyusutan garis lurus tanpa prorata hari. Bulan pertama memakai tanggal saldo awal dan bulan berikutnya memakai tanggal satu sesuai WIB. Sistem menghitung selisih dua target kumulatif pada presisi empat angka desimal agar sisa pembulatan terhitung hingga bulan terakhir. Konfirmasikan kesesuaian metode ini dengan kebijakan fasilitas sebelum penggunaan operasional.

Lihat juga [kontrak API aset tetap](../contracts/openapi/t19-fixed-assets.yaml) dan [panduan buku besar](PANDUAN-BUKU-BESAR-NATIVE.md).
