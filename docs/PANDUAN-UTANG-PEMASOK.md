# Utang pemasok dan koreksi harga perolehan

Buka **Akuntansi → Utang pemasok**. Gunakan menu ini untuk memeriksa nilai penerimaan barang, mencatat faktur dan mencatat bukti pembayaran yang sudah terjadi. Aluraya tidak mengirim instruksi transfer bank. Untuk uji penerimaan, gunakan fasilitas uji dan dokumen sintetis.

## Sebelum memulai

- Terapkan migrasi sampai versi 108 pada database uji. Gunakan [peran Finance](PANDUAN-ROLE-FINANCE.md) dengan MFA untuk pembuat, pemeriksa lain dan petugas pembukuan. Siapkan pemilik buku besar Aluraya native dan periode terbuka yang sesuai.
- Pastikan akun persediaan, penampung pembelian dan utang pemasok sudah sesuai COA rumah sakit. Gunakan dua akun liabilitas normal kredit yang berbeda untuk penampung dan utang. Siapkan kas atau rekening aktif dengan [batas saldo awal yang disetujui](PANDUAN-CASH-BANK.md).
- Periksa bukti dari gudang dan pemasok. Selesaikan [valuasi penerimaan](PANDUAN-VALUASI-PERSEDIAAN.md) terlebih dahulu. Saldo awal dan penyesuaian stok tidak muncul sebagai penerimaan untuk faktur. Penerimaan lama yang sudah dinilai dapat muncul. Cocokkan dengan pencatatan lama untuk menghindari duplikasi utang.
- Untuk [penerimaan PO](PANDUAN-PENGADAAN.md), pilih valuasi stok atau kartu aset pembelian yang disetujui. Kode dan nama pemasok terisi dari PO dan terkunci. Nominal setiap penerimaan mengikuti harga pesanan. Hentikan penagihan jika bukti berbeda. Koreksi harga di langkah 1 hanya untuk penerimaan tanpa PO.
- Buat faktur terpisah untuk penerimaan tanpa PO. Masukkan kode dan nama dari bukti dan periksa kesamaan pemasok secara manual.

## 1. Perbaiki harga sebelum membuat faktur bila diperlukan

1. Pilih **Koreksi harga**. Cari kode barang atau batch, lalu pilih satu penerimaan. Koreksi tersedia selama penerimaan belum dipakai pada faktur atau usulan aktif dan belum ada valuasi berikutnya yang diajukan atau disetujui pada batch yang sama.
2. Masukkan nomor nota dan **Total perolehan baru (Rp)** untuk seluruh penerimaan. Contoh penggantian total Rp95.000 menjadi Rp65.000 menggunakan input `65000`. Sistem menghitung penurunan Rp30.000. Jumlah stok tetap.
3. Periksa arah jurnal sebelum mengajukan. Selama koreksi menunggu pemeriksaan, penerimaan ditahan dan valuasi berikutnya pada batch tersebut menunggu keputusan.
4. Pemeriksa lain membuka **Menunggu pemeriksaan**, mencocokkan bukti, lalu memilih **Setujui** atau **Kembalikan**. Setelah disetujui, periksa nilai efektif dan nilai awal di **Valuasi persediaan**. Jurnal lama tetap utuh. Valuasi berikutnya memakai saldo terkoreksi.

Jika harga salah setelah transaksi lanjutan atau faktur disetujui, hentikan pemrosesan dan minta Finance memeriksa bukti beserta mutasi yang terdampak. Penilaian ulang HPP historis dan perubahan akun belum tersedia. Hindari membuat mutasi fisik fiktif untuk mengubah harga.

## 2. Ajukan dan periksa faktur

1. Pilih **Ajukan faktur**. Pilih 1–50 penerimaan penuh dari satu pemasok dengan akun penampung yang sama. Cocokkan nomor mutasi, barang, batch dan nominal terhadap bukti penerimaan dan faktur.
2. Periksa kode dan nama pemasok. Isi nomor dan tanggal faktur, jatuh tempo, total faktur serta akun utang pemasok. Tanggal faktur paling lambat hari ini dalam WIB. Jatuh tempo paling awal sama dengan tanggal faktur. Nomor faktur unik per kode pemasok dan fasilitas untuk usulan aktif atau disetujui.
3. Total faktur harus sama persis dengan jumlah nilai efektif penerimaan. Gunakan rupiah tanpa pemisah ribuan, dengan titik untuk pecahan hingga empat desimal. Jika berbeda, periksa penerimaan, pajak, ongkos dan potongan sebelum melanjutkan. Penambahan selisih dengan baris bebas belum tersedia.
4. Masukkan referensi bukti internal 10–200 karakter tanpa informasi pasien atau nomor rekening lengkap. Cocokkan pratinjau, centang konfirmasi lalu ajukan. Setiap penerimaan yang diajukan dipesan untuk satu dokumen.
5. Pemeriksa berbeda meninjau **Rincian** dan bukti, lalu menyetujui atau mengembalikan dengan alasan. Dokumen yang dikembalikan tetap dapat dicari. Buat pengajuan baru setelah diperbaiki. Pengembalian melepaskan penerimaan terkait.

### Jika barang dikembalikan ke pemasok

Ikuti [prosedur retur pembelian](PANDUAN-ANGGARAN-DAN-RETUR.md). Setelah persetujuan gudang dan valuasi retur, pilih **Ajukan nota kredit**. Gunakan nomor, waktu dan nominal pada bukti pemasok. Pemeriksa lain mengonfirmasi bahwa nilai tepat sama dengan retur. Pengajuan retur langsung menahan bagian yang dapat dibayar. Persetujuan nota mengurangi sisa utang tanpa mengeluarkan dana. Usulan nota yang dikembalikan dapat diajukan ulang untuk retur yang sama.

## 3. Catat pembayaran sebagian atau penuh

Dari **Faktur belum lunas** atau **Lewat jatuh tempo**, pilih faktur yang disetujui, periksa **Sisa utang** dan **Dapat dibayar**, lalu pilih **Catat pembayaran**. Setiap pengajuan pembayaran berlaku untuk satu faktur.

| Sumber | Tindakan |
| --- | --- |
| Kas | Pilih kas aktif, isi nomor bukti kas keluar yang unik pada kas itu, waktu dan nominal sesuai bukti. |
| Bank | Di Kas & Bank, siapkan mutasi keluar yang disetujui tanpa kaitan lain. Pilih mutasi itu pada form pembayaran. Nilai dan referensi mengikuti seluruh mutasi. Tanggal WIB pembayaran harus cocok. |

Waktu pembayaran harus pada atau setelah tanggal faktur dan batas saldo awal, serta tidak melebihi waktu sekarang. Jika satu mutasi bank melunasi beberapa faktur, tahan pengajuan untuk ditinjau Finance. Alokasi satu mutasi keluar ke banyak faktur belum didukung.

Pembayaran yang diajukan mengurangi **Dapat dibayar**. Persetujuan pemeriksa mengurangi **Sisa utang**. Pengembalian melepaskan dana yang dipesan di aplikasi dan mutasi bank terkait. **Cari pembayaran** membatasi daftar ke ID faktur yang dipilih agar transaksi dari pemasok dengan nomor faktur serupa tetap terpisah.

## 4. Bukukan dan rekonsiliasi

Untuk tiap dokumen disetujui pilih **Buka sumber jurnal**. Cocokkan akun, nominal, waktu dan referensi. Siapkan jurnal di **Antrean posting**, mintakan persetujuan dan serahkan kepada petugas pembukuan independen di **Rekonsiliasi jurnal → Menunggu pembukuan**.

| Peristiwa | Debit | Kredit |
| --- | --- | --- |
| Penerimaan disetujui di valuasi | Persediaan | Penampung pembelian |
| Kartu aset pembelian disetujui | Aset tetap | Penampung pembelian |
| Valuasi retur pembelian | Penampung pembelian | Persediaan |
| Nota kredit pemasok | Utang pemasok | Penampung pembelian |
| Kenaikan harga | Persediaan | Penampung pembelian |
| Penurunan harga | Penampung pembelian | Persediaan |
| Faktur disetujui | Penampung pembelian | Utang pemasok |
| Pembayaran disetujui | Utang pemasok | Kas atau bank yang dipilih |

- **Sisa utang** menjumlahkan faktur disetujui dikurangi pembayaran dan nota kredit yang disetujui. **Lewat jatuh tempo** mencakup sisa positif dengan jatuh tempo sebelum hari ini dalam WIB.
- **Utang di buku besar** menggunakan kredit neto pada baris utang dari jurnal pemasok yang dibukukan. **Selisih pembukuan** adalah sisa utang dikurangi nilai tersebut. Ringkasan mencakup semua periode fasilitas, terlepas dari pencarian atau halaman.
- Periksa **Menunggu pemeriksaan** dan **Disetujui · belum dibukukan** walaupun selisih nol. Periksa juga **Valuasi persediaan**, **Mutasi akun**, **Neraca saldo** serta **Kas & Bank**. Saldo tertaut kas atau bank berkurang sekali setelah jurnal pembayaran dibukukan. Cocokkan dengan kas fisik atau rekening koran.
- Pembalikan langsung jurnal pemasok diblokir. Bila bukti pembayaran atau faktur yang sudah disetujui salah, catat ID dokumen dan sumber jurnal lalu eskalasi ke penanggung jawab Finance. Pembatalan faktur atau pembayaran setelah persetujuan belum tersedia.

## Contoh uji manual

Gunakan dua penerimaan dengan nilai efektif Rp65.000 dan Rp30.000. Ajukan faktur Rp95.000 dan bukukan jurnalnya. Ajukan pembayaran tunai Rp35.000. Selama menunggu pemeriksaan, sisa utang Rp95.000 dan jumlah yang dapat dibayar Rp60.000. Setelah disetujui, sisa utang Rp60.000. Setelah jurnal dibukukan, saldo tertaut kas berkurang Rp35.000. Catat mutasi keluar bank Rp60.000, setujui dan bukukan. Sisa utang dan selisih pembukuan kembali nol pada fasilitas tanpa transaksi lain. Periksa bahwa akun penampung untuk kedua penerimaan juga telah terselesaikan.

Lihat [audit integrasi](AUDIT-INTEGRASI-AKUNTANSI-ALURAYA.md), [arsitektur](ARSITEKTUR-ALUR-PELAYANAN-ALURAYA.md) dan [kontrak API](../contracts/openapi/t19-supplier-documents.yaml).
