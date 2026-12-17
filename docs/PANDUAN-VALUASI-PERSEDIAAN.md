# Valuasi persediaan dan HPP farmasi

Buka **Akuntansi → Valuasi persediaan**. Di sini Finance memasangkan mutasi fisik dengan nilai perolehan dan akun, meninjau harga pokok penjualan (HPP), lalu mencocokkan nilai yang disetujui dengan pembukuan. Gunakan data sintetis untuk uji penerimaan.

## Persiapan

- Gunakan database uji dengan migrasi sampai 108. Siapkan [akun staf Finance](PANDUAN-ROLE-FINANCE.md) yang berbeda, aktifkan MFA, lalu periksa COA, pemilik buku besar Aluraya native dan periode akuntansi.
- Sebelum dipakai untuk data operasional, minta Finance RS memvalidasi metode rata-rata bergerak per batch, pemilihan akun, komponen biaya perolehan dan batas awal pencatatan. Nilai satu batch mencakup seluruh lokasi dalam satu fasilitas. Pemindahan internal tidak mengubah nilai fasilitas.
- Mutasi lama masuk antrean tanpa harga. Cocokkan bukti saldo awal, penerimaan dan pengeluaran dengan kartu stok serta jurnal yang sudah dicatat di sistem lain. Bila periode sudah ditutup, bukti kurang atau pencatatan berpotensi ganda, tahan pembukuan dan minta keputusan Finance.
- Kerjakan mutasi menurut urutan pencatatan di Supply. Mengubah tanggal dokumen tidak menyisipkan transaksi ke tengah perhitungan. Tanggal kejadian pada mutasi tetap menjadi waktu sumber jurnal.

## Koreksi dari gudang

Dari [latihan distribusi dan opname](PANDUAN-GUDANG-ANTARUNIT.md), pilih **Valuasi & jurnal** pada dokumen yang menimbulkan mutasi. Untuk memeriksa pekerjaan baru, gunakan [Opname & pemusnahan belum disetujui](http://localhost:3100/revenue/accounting?tab=inventory-valuations&status=corrections). Filter ini menunjukkan valuasi yang belum disetujui Finance. Cocokkan jumlah acuan dan hasil hitung atau cari nomor berita acara. **Lihat bukti gudang** tersedia jika akun memiliki akses persediaan.

Transfer internal, recall tanpa pengurangan fisik dan hitungan tanpa selisih tidak menambah sumber jurnal. Untuk melihat koreksi yang sudah dinilai dan masih perlu dibukukan, pilih **Disetujui · belum dibukukan**.

## Langkah petugas

Untuk [retur pembelian](PANDUAN-ANGGARAN-DAN-RETUR.md), cari nomor retur atau ikuti tautan dari Jejak pengadaan. Cocokkan jumlah keluar dan biaya dengan bukti pemasok. Akun penampung mengikuti faktur asal. Ajukan nota kredit terpisah setelah valuasi retur disetujui.

1. **Pembuat** mencari kode barang atau batch. Cocokkan fasilitas, lokasi, jenis, jumlah dan satuan dengan bukti. Pilih mutasi pertama yang dapat diproses lalu **Ajukan valuasi**. Jika status **Tertahan**, baca alasannya. Periksa mutasi terdahulu, kecukupan jumlah dan tautan retur ke pengeluaran asal.
2. Untuk [penerimaan PO](PANDUAN-PENGADAAN.md) periksa jumlah diterima dikalikan harga satuan. Nilai ini terkunci. Untuk saldo awal, penerimaan tanpa PO atau penyesuaian positif, isi **Nilai perolehan total (Rp)** untuk seluruh jumlah mutasi. Nominal yang dimasukkan harus lebih besar dari nol. Contoh input `120000` atau `120000.1250`. Gunakan titik desimal tanpa pemisah ribuan, maksimal empat angka desimal. Hindari tarif jual atau nilai tagihan pasien. Sistem menghitung nilai pengeluaran, retur, pemusnahan dan penyesuaian negatif.
3. Pilih akun persediaan yang khusus untuk stok dan akun lawan sesuai tabel. **Persetujuan pertama mengunci akun persediaan untuk batch tersebut**, termasuk setelah stok habis dan terisi lagi. Retur mengikuti kedua akun pengeluaran asal. Periksa pratinjau debit dan kredit, masukkan **Referensi bukti**, centang konfirmasi dan ajukan.
4. **Pemeriksa lain** memilih **Menunggu pemeriksaan**, meninjau bukti, perhitungan dan akun, lalu memilih **Setujui** atau **Kembalikan**. Lengkapi referensi pemeriksaan atau alasan pengembalian dan konfirmasikan. Gunakan referensi internal 10–200 karakter tanpa data pasien. Pengembalian usulan memungkinkan pembuat memperbaiki dan mengajukan ulang. Lihat **Riwayat** untuk jejak tiap versi.
5. Untuk nilai disetujui di atas nol, pilih **Disetujui · belum dibukukan → Buka sumber jurnal**. Dari **Akuntansi → Antrean posting**, siapkan jurnal dan mintakan pemeriksaan terpisah. **Petugas pembukuan** membuka **Rekonsiliasi jurnal → Menunggu pembukuan → Bukukan jurnal**. Nilai otomatis yang membulat ke nol tetap memiliki riwayat valuasi tanpa jurnal.
6. Periksa **Mutasi akun** dan **Neraca saldo**, lalu kembali ke **Valuasi persediaan**. Untuk menyatakan seluruh antrean selesai, pastikan **Mutasi belum dinilai**, **Sumber belum dibukukan** dan **Selisih valuasi dan pembukuan** semuanya nol. Dua sumber yang tertunda dapat saling meniadakan secara nominal.

## Arah jurnal yang disiapkan

| Mutasi | Debit | Kredit |
| --- | --- | --- |
| Saldo awal | Persediaan (aset) | Saldo awal persediaan (ekuitas) |
| Penerimaan | Persediaan | Penampung pembelian (liabilitas) |
| Penyerahan obat farmasi | HPP (beban) | Persediaan |
| Pemakaian obat stok unit | Beban unit | Persediaan |
| Retur atas pengeluaran | Persediaan | HPP atau beban unit asal |
| Penyesuaian positif | Persediaan | Selisih stok (beban) |
| Retur pembelian | Penampung pembelian asal | Persediaan |
| Penyesuaian negatif hasil opname | Selisih stok (beban) | Persediaan |
| Pemusnahan | Kerugian persediaan (beban) | Persediaan |

Setelah nilai penerimaan disetujui, lanjutkan ke [Utang pemasok](PANDUAN-UTANG-PEMASOK.md) untuk mencocokkan faktur dan pembayaran. Persetujuan faktur memindahkan nilai dari akun penampung pembelian ke utang melalui sumber jurnal. Klasifikasi **Obat stok unit** tetap terpisah dari pengakuan beban. Persetujuan valuasi tidak memicu tagihan pasien atau mengubah stok fisik.

## Contoh uji satu batch

Gunakan satu batch baru di fasilitas uji. Buat mutasi fisik di modul asal dan selesaikan persetujuan valuasi untuk setiap baris. Angka tabel memakai format rupiah Indonesia.

| Langkah | Perubahan nilai | Stok akhir | Nilai tersisa | HPP neto |
| --- | ---: | ---: | ---: | ---: |
| Saldo awal 10 unit | +100.000 | 10 | 100.000 | 0 |
| Terima 10 unit | +120.000 | 20 | 220.000 | 0 |
| Serahkan 4 unit | −44.000 | 16 | 176.000 | 44.000 |
| Terima lagi 4 unit | +24.000 | 20 | 200.000 | 44.000 |
| Retur 1 unit dari penyerahan tadi | +11.000 | 21 | 211.000 | 33.000 |

Saat penyerahan, biaya empat unit adalah Rp220.000 × 4 ÷ 20 = Rp44.000. Retur mengembalikan Rp11.000 dari penyerahan itu walaupun rata-rata sudah berubah. Jika fasilitas uji berisi transaksi lain, bandingkan perubahan terhadap saldo sebelum uji.

## Membaca selisih dan menindaklanjuti kesalahan

Ringkasan mencakup seluruh periode fasilitas. Pencarian dan filter hanya memengaruhi daftar. HPP dan beban unit mengikuti nilai disetujui setelah retur. Selisih dihitung dari nilai persediaan yang disetujui termasuk koreksi harga dikurangi debit neto akun persediaan pada jurnal persediaan dan koreksi yang sudah dibukukan. Entri dari sumber lain di akun yang sama perlu dicocokkan terpisah.

Jika nilai atau akun salah setelah disetujui, hentikan proses batch itu dan catat ID mutasi, bukti serta riwayat untuk ditinjau Finance. Untuk penerimaan tanpa PO yang belum terikat faktur dan belum diikuti valuasi lain yang diajukan atau disetujui, gunakan **Utang pemasok → Koreksi harga**. Nilai awal dan riwayat tetap tersimpan. Periksa pula sumber koreksi yang menunggu pembukuan di menu tersebut. Sistem memblokir pembalikan langsung jurnal persediaan. Catat retur atau penyesuaian di Supply hanya untuk kejadian fisik yang benar-benar terjadi.

Lihat [hasil audit](AUDIT-INTEGRASI-AKUNTANSI-ALURAYA.md), [arsitektur](ARSITEKTUR-ALUR-PELAYANAN-ALURAYA.md) dan [kontrak API](../contracts/openapi/t19-inventory-valuations.yaml).
