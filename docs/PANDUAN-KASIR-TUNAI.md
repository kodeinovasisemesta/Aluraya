# Panduan kasir tunai dan review shift

Role **Kasir tunai** (`billing_cashier`) digunakan untuk menerima uang tunai bagian pasien pada invoice yang sudah terbit. Role **Reviewer penutupan shift** (`billing_shift_reviewer`) memeriksa penutupan shift oleh petugas yang berbeda. Keduanya dapat membaca Billing dan tidak mendapat kewenangan menerbitkan invoice, menangani pembayaran digital atau penjamin, menerima deposit, membuat koreksi, atau mengeluarkan refund dari role ini.

## Menyiapkan akun dan data

Administrator membuat dua akun staf berbeda melalui **Pengguna & akses**, memilih role sesuai tugas serta fasilitas dan unit. Setiap staf mengaktifkan autentikasi dua langkah di **Keamanan akun**. MFA mengikuti kebijakan administrator pada konfigurasi standar, dan perubahan role atau penonaktifan mencabut sesi akun. Akun tidak dibuat otomatis.

Untuk latihan, gunakan data sintetis dengan invoice pasien yang telah terbit dan memiliki sisa kewajiban pasien. Konfirmasi kebijakan kas awal, tarif, mapping akun, identitas serta bukti yang digunakan bersama penanggung jawab Finance. Penerbitan invoice dilakukan petugas berwenang tersendiri.

## Penerimaan dan penutupan

1. Kasir membuka **Billing & kasir → Shift kas**, lalu mencatat kas awal, alasan dan bukti sesuai uang yang dihitung. Shift yang digunakan untuk tunai harus milik kasir sendiri dan masih terbuka.
2. Di daftar invoice, cari pasien dengan nomor RM lengkap bila diperlukan, lalu buka invoice. Nomor RM lama yang telah digabung diarahkan ke identitas kanonis terkini. Cocokkan identitas dan sisa tagihan bagian pasien, pilih penerimaan tunai, isi jumlah dan waktu uang diterima, pilih shift sendiri, serta catat bukti. Periksa seluruh rincian sebelum mengonfirmasi.
3. Setelah penerimaan terkonfirmasi, buka kuitansi dari pembayaran. Receipt, alokasi invoice dan intent Finance tercatat bersama. Intent `native_pending` belum berarti jurnal diposting ke buku besar; hasil cetak belum membuktikan transaksi uang di luar sistem.
4. Pada akhir shift, kasir menghitung uang fisik dan mengajukan penutupan dengan jumlah hitung dan bukti. Pengajuan membuat shift berhenti menerima pergerakan tunai baru.
5. Reviewer yang berbeda membuka shift berstatus closing, membandingkan kas diharapkan, uang yang dihitung dan selisih. Reviewer dapat menyetujui penutupan atau mengembalikan hitungan dengan alasan dan bukti untuk diperiksa ulang.
6. Jika dikembalikan, kasir pemilik menghitung ulang kas fisik dan mengajukan hitungan serta bukti baru. Selama menunggu hitung ulang, shift tetap terkunci untuk pergerakan tunai dan tidak dapat diganti dengan shift baru. Reviewer berbeda meninjau pengajuan kembali; histori memperlihatkan hitungan dan keputusan sebelumnya. Selisih tetap tercatat dan tidak otomatis dihapus.

Refund, deposit, pembayaran penjamin atau digital memerlukan kewenangan dan prosedur lain. Penetapan kebijakan, pemisahan tugas dan penerimaan operasional oleh rumah sakit tetap diperlukan sebelum penggunaan nyata.

## Pembayaran non-tunai dan gabungan

Kasir juga dapat mencatat pembayaran non-tunai bagian pasien pada invoice yang sudah terbit.

Cara bayar diambil dari master. Daftar bawaannya adalah Tunai, Transfer bank, Kartu debit, Kartu kredit dan QRIS. Pengguna dengan izin `master.write` dapat menambah, mengaktifkan atau menonaktifkan cara bayar non-tunai di **Billing & kasir → Pengaturan keuangan → Cara bayar kasir**. Tunai tidak dapat dinonaktifkan.

**Satu cara bayar non-tunai:**

1. Di formulir penerimaan, pilih cara bayar, misalnya "Kartu debit (catat manual)".
2. Isi nomor referensi, misalnya nomor struk EDC, nomor bukti transfer atau ID transaksi QRIS. Nomor ini wajib bila cara bayar itu diatur "referensi wajib".
3. Pilih shift kas milik sendiri. Bagi role kasir tunai, shift wajib dipilih. Bagi pengguna lain, shift opsional dan hanya dipakai untuk rekap.
4. Simpan. Penerimaan langsung terkonfirmasi dan kuitansinya terbit.

**Beberapa cara bayar sekaligus:**

1. Klik **Bayar gabungan beberapa cara**.
2. Isi satu baris per cara bayar, paling banyak 5 baris. Setiap cara bayar hanya boleh dipakai sekali. Contoh: Tunai Rp 100.000 dan QRIS Rp 150.000.
3. Total semua baris tidak boleh melebihi sisa tagihan pasien.
4. Simpan. Semua bagian dicatat bersama. Bila satu bagian ditolak, tidak ada bagian lain yang tercatat.
5. Setiap bagian mendapat kuitansi sendiri.

**Dampak ke kas dan keuangan:**

- Bagian tunai masuk ke kas diharapkan di shift.
- Bagian non-tunai tidak masuk ke laci kas. Rincian shift menampilkannya sebagai "Penerimaan non-tunai di shift ini".
- Di Keuangan, penerimaan non-tunai dijurnal ke akun bank, lalu dicocokkan dengan mutasi rekening saat rekonsiliasi bank.
- Kuitansi mencetak nama cara bayar dan nomor referensinya.

**Keterbatasan:** sistem belum terhubung ke bank atau mesin EDC. Kasir wajib memeriksa bukti fisik atau struk sebelum menyimpan.

## Kasir per layanan

**Tab layanan:** daftar **Invoice & piutang** punya tab **Semua layanan**, **Rawat jalan**, **IGD** dan **Rawat inap**.
- Setiap invoice mencatat layanan asalnya dari jenis kunjungan saat invoice dibuat.
- Nomor invoice di daftar diberi label layanannya.

**Rekap per layanan saat tutup kasir:** di **Shift kas → Periksa rekonsiliasi shift**, tabel **Rekap per layanan** menjumlah penerimaan yang terkonfirmasi di shift itu.
- Penerimaan dikelompokkan menurut layanan: Rawat jalan, IGD dan Rawat inap.
- Deposit pasien yang tidak terkait invoice tampil di baris terpisah, **Deposit pasien**.
- Setiap baris dipisah menjadi kolom tunai dan non-tunai.
- Kas diharapkan tetap dihitung dari tunai saja.

