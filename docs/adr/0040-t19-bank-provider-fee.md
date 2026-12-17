# ADR-0040: Biaya provider pada pencocokan bank gabungan

Keputusan awal ini diperluas pada migrasi 95. Persetujuan grup kini menyiapkan sumber biaya. Pembukuan, pembalikan dan pengaruhnya pada saldo tertaut dijelaskan dalam [panduan Cash & Bank](../PANDUAN-CASH-BANK.md). Verifikasi langsung dengan bank belum tersedia.

## Keputusan awal

Untuk grup penerimaan digital pada bukti mutasi bank masuk, Finance dapat mencatat biaya provider secara eksplisit dengan nominal, akun COA beban bersaldo normal debit, dan referensi bukti. Total sumber bruto dikurangi biaya harus sama persis dengan nominal bukti mutasi. Biaya tidak disimpulkan otomatis dari selisih; grup refund belum mendukung biaya. Grup tanpa biaya tetap mengikuti aturan sebelumnya.

COA biaya harus aktif dan berada pada fasilitas yang sama; kode disimpan sebagai snapshot dan diperiksa ulang saat pembuatan, pengajuan dan persetujuan. Jumlah dan bukti biaya tidak dapat diubah pada grup yang dibuat. Koreksi dilakukan melalui pembatalan atau pencabutan beralasan dan grup baru sesuai lifecycle. Sumber tetap memiliki klaim unik lintas pencocokan satu-ke-satu dan gabungan.

Persetujuan merupakan review internal atas bukti yang dicatat; belum merupakan verifikasi provider atau bank, biaya yang terposting di buku besar, saldo, atau rekonsiliasi penuh. Aturan biaya refund, selisih lain, pajak, settlement bank dan posting memerlukan kebijakan dan implementasi tersendiri.
