# Panduan petugas invoice dari charge langsung

Role `billing_invoice_officer` digunakan untuk menyiapkan dan menerbitkan invoice dari charge layanan aktual yang telah tercatat. Role ini tidak memperoleh izin membuat atau meninjau paket, merekam pembayaran, refund, diskon, membatalkan invoice terbit, atau mengakses MPI secara umum. Pembatalan draft sendiri diajukan untuk review independen. Akun ini tetap dapat membaca data Billing sesuai fasilitas; informasi pasien minimal digunakan untuk mencocokkan sumber invoice.

## Menyiapkan akun

Administrator membuat akun petugas invoice melalui **Pengguna & akses**, menetapkan fasilitas dan unit, lalu memilih role petugas invoice. Staf mengaktifkan autentikasi dua langkah pada **Keamanan akun**. MFA mengikuti kebijakan administrator pada konfigurasi standar. Perubahan role atau penonaktifan akun mencabut sesi. Tidak ada akun baru yang dibuat otomatis.

## Melengkapi biaya tindakan

Pada **Catat tindakan terlaksana** di RME rawat jalan, sistem memilih tarif bila hanya satu kandidat berlaku dan Revenue dapat menghitung biayanya. DPJP memeriksa nilai bersih, porsi pasien dan porsi penjamin sebelum mengonfirmasi. Bila DPJP memilih **Biaya ditindaklanjuti Billing**, tarif tidak tersedia atau cara bayar belum lengkap, pelaksanaan dapat disimpan tanpa biaya. Bila ada beberapa tarif, DPJP dapat memilih secara manual atau menunda. Jika tarif berubah sebelum penyimpanan, pilih **Periksa ulang tarif**, lalu konfirmasi kembali.

Periksa **Sumber & paket** untuk tindakan dengan biaya yang sudah tersimpan. Hanya pelaksanaan tanpa biaya yang perlu dilengkapi melalui langkah berikut.

1. Buka **Billing & kasir → Tindakan tertunda**. Petugas invoice memiliki izin khusus `billing.procedure.charge`. Untuk peran kustom, sertakan `billing.read` dan izin melengkapi tarif tersebut. Hak pembayaran kasir tidak diperlukan.
2. Pilih **Lengkapi biaya**. Cocokkan nama, nomor RM, tanggal lahir, tindakan, jumlah, waktu layanan, penjamin dan kelas saat tindakan. Jika penjamin belum ditetapkan, minta petugas berwenang melengkapi data episode lebih dahulu.
3. Pilih tarif, konfirmasikan data dan tekan **Catat biaya**. Buka **Sumber & paket** untuk melanjutkan ke invoice. Jika akun hanya diberi hak melengkapi biaya, serahkan pembuatan invoice kepada petugas yang berwenang.

## Menyiapkan dan menerbitkan invoice

1. Buka **Billing & kasir** dan daftar sumber biaya yang belum terikat. Cari pasien dengan nomor RM lengkap untuk membatasi daftar; nomor RM lama yang telah digabung dapat mengarah ke identitas kanonis terkini. Pilih sumber layanan untuk memuat konteks pasien terbaru, lalu cocokkan setidaknya nama, nomor RM dan tanggal lahir sesuai prosedur rumah sakit.
2. Tinjau sumber untuk pasien tersebut, pilih charge langsung yang berasal dari kunjungan yang sama, kemudian isi tanggal jatuh tempo, alasan dan bukti untuk membuat draft. Sistem memeriksa ulang identitas, sumber, nilai, kunjungan dan binding saat menyimpan.
3. Buka rincian draft, periksa kembali sumber dan bagian pasien/penjamin, lalu terbitkan dengan alasan dan bukti. Setelah terbit, kasir berwenang dapat menerima pembayaran sesuai kewajibannya.
4. Jika sumber tidak sesuai atau draft keliru, jangan menerbitkan. Ajukan void untuk reviewer melalui alur [pembatalan draft invoice](PANDUAN-PEMBATALAN-DRAFT-INVOICE.md); sumber tetap terikat sampai reviewer berbeda menyetujui.

Increment ini hanya mendukung charge langsung; pemrosesan invoice dari paket yang telah disetujui tetap menggunakan kewenangan lain. Penerbitan invoice tidak berarti uang diterima, klaim dibayarkan, atau jurnal terposting ke buku besar.

## Kunjungan selesai, siap ditagih

Di **Billing & kasir → Sumber & paket**, panel **Kunjungan selesai, siap ditagih** menampilkan kunjungan yang sudah selesai secara administratif dalam 30 hari terakhir dan belum punya invoice. Kunjungan yang ditampilkan bisa berupa rawat jalan, IGD, atau rawat inap. Panel memuat paling banyak 50 kunjungan, yang terbaru di atas.

1. Klik **Buat draft** pada kunjungan yang ingin ditagih.
2. Sistem memuat semua charge yang layak dari kunjungan itu dan memilih semuanya.
3. Cocokkan nama, nomor RM, pembeda pasien, dan kunjungan. Langkah ini tetap wajib.
4. Bila perlu, hapus charge yang tidak ikut ditagih.
5. Tanggal jatuh tempo terisi hari ini. Ubah bila perlu.
6. Isi alasan dan bukti, lalu simpan. Hasilnya draft invoice yang diperiksa sebelum diterbitkan.

Draft tidak dibuat tanpa klik petugas. Ini sengaja, karena identitas pasien harus dicocokkan oleh orang.

Bila muncul pesan "Belum ada charge layak", kemungkinan penyebabnya:
- semua charge kunjungan itu sudah ditagih di invoice lain, misalnya pasien IGD yang lanjut rawat inap;
- layanan kunjungan itu belum bertarif.

Kunjungan tersebut tetap tampil sampai punya invoice.

