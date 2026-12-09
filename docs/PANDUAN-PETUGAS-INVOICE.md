# Panduan petugas invoice dari charge langsung

Role `billing_invoice_officer` digunakan untuk menyiapkan dan menerbitkan invoice dari charge layanan aktual yang telah tercatat. Role ini tidak memperoleh izin membuat atau meninjau paket, merekam pembayaran, refund, diskon, membatalkan invoice terbit, atau mengakses MPI secara umum. Pembatalan draft sendiri diajukan untuk review independen. Akun ini tetap dapat membaca data Billing sesuai fasilitas; informasi pasien minimal digunakan untuk mencocokkan sumber invoice.

## Menyiapkan akun

Administrator membuat akun petugas invoice melalui **Pengguna & akses**, menetapkan fasilitas dan unit, lalu memilih role petugas invoice. Staf mengaktifkan autentikasi dua langkah pada **Keamanan akun**. MFA mengikuti kebijakan administrator pada konfigurasi standar. Perubahan role atau penonaktifan akun mencabut sesi. Tidak ada akun baru yang dibuat otomatis.

## Menyiapkan dan menerbitkan invoice

1. Buka **Billing & kasir** dan daftar sumber biaya yang belum terikat. Cari pasien dengan nomor RM lengkap untuk membatasi daftar; nomor RM lama yang telah digabung dapat mengarah ke identitas kanonis terkini. Pilih sumber layanan untuk memuat konteks pasien terbaru, lalu cocokkan setidaknya nama, nomor RM dan tanggal lahir sesuai prosedur rumah sakit.
2. Tinjau sumber untuk pasien tersebut, pilih charge langsung yang berasal dari kunjungan yang sama, kemudian isi tanggal jatuh tempo, alasan dan bukti untuk membuat draft. Sistem memeriksa ulang identitas, sumber, nilai, kunjungan dan binding saat menyimpan.
3. Buka rincian draft, periksa kembali sumber dan bagian pasien/penjamin, lalu terbitkan dengan alasan dan bukti. Setelah terbit, kasir berwenang dapat menerima pembayaran sesuai kewajibannya.
4. Jika sumber tidak sesuai atau draft keliru, jangan menerbitkan. Ajukan void untuk reviewer melalui alur [pembatalan draft invoice](PANDUAN-PEMBATALAN-DRAFT-INVOICE.md); sumber tetap terikat sampai reviewer berbeda menyetujui.

Increment ini hanya mendukung charge langsung; pemrosesan invoice dari paket yang telah disetujui tetap menggunakan kewenangan lain. Penerbitan invoice tidak berarti uang diterima, klaim dibayarkan, atau jurnal terposting ke buku besar.
