# Panduan pemisahan tugas kredit retur farmasi

Alur ini menggunakan dua akun berbeda: **Petugas pengajuan retur** (`billing_return_maker`) dan **Reviewer kredit retur** (`billing_return_reviewer`). Masing-masing memiliki akses baca Billing dan kewenangan khusus sesuai tugasnya. Keduanya tidak memperoleh akses pembayaran, eksekusi refund, pengaturan Finance, administrasi pengguna, atau kasus klinis farmasi melalui role ini.

## Menyiapkan akun

Administrator membuat akun melalui **Pengguna & akses**, memilih role yang sesuai serta fasilitas dan unit. Setiap staf masuk dengan akun pribadinya dan mengaktifkan autentikasi dua langkah di **Keamanan akun**. Konfigurasi standar mewajibkan MFA sebelum akses Billing; kode pemulihan harus disimpan secara aman. Tidak ada akun yang dibuat otomatis. Perubahan role atau penonaktifan mencabut sesi pengguna.

## Menangani retur

1. Pengaju membuka **Billing & kasir → Retur farmasi**, mencocokkan nomor RM dan membuka invoice terkait. Retur tanpa invoice memerlukan tindak lanjut sumber biaya terlebih dahulu.
2. Pada invoice, pengaju mencocokkan identitas dan memilih **Tinjau kredit retur**. Jalankan **Periksa valuasi retur**, lengkapi alasan dan bukti, lalu ajukan. Retur paket memerlukan valuasi manual sesuai batas yang ditampilkan. Pengajuan tidak mengeluarkan uang.
3. Reviewer berbeda membuka **Review koreksi**, mencocokkan pengajuan, pasien, invoice dan bukti, lalu menyetujui atau menolak dengan alasan. Sistem memeriksa ulang sumber dan valuasi ketika keputusan diproses. Pengaju tidak dapat memutuskan pengajuannya sendiri.
4. Jika ditolak, retur kembali tersedia untuk tindak lanjut dan dapat diajukan lagi setelah diperbaiki. Jika disetujui, kredit dicatat sesuai aturan Billing dan retur keluar dari antrean yang menunggu keputusan. Kredit dapat mengubah kewajiban invoice; refund atau pengeluaran uang memerlukan proses dan kewenangan terpisah.

Role khusus ini dibatasi pada credit note yang terhubung ke retur farmasi; pengaturan lain seperti diskon, void dan koreksi umum tidak termasuk. Penugasan personel dan prosedur rumah sakit tetap memerlukan penerimaan dari pemilik proses Finance.
