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
