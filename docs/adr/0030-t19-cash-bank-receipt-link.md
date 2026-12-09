# ADR-0030: Kaitkan penerimaan tunai ke master kas

Status: fondasi development. Kaitan administratif tidak membuat mutasi kas, posting, saldo berjalan atau rekonsiliasi bank.

## Keputusan

Finance dapat menelusuri kandidat penerimaan invoice tunai yang memiliki receipt Billing terkonfirmasi dan settlement Finance dengan kode COA kas yang sesuai. Kesesuaian COA tidak menunjukkan kas fisik tujuan: petugas memilih master kas aktif dan mencatat referensi bukti. Sistem memeriksa ulang fasilitas, metode, jenis, status, identitas pembayaran/invoice, nominal dan waktu serta baris dan snapshot akun sumber. Satu settlement hanya dapat memiliki satu kaitan aktif, termasuk ketika permintaan bersamaan. Pembuatan idempotent dan audit disimpan atomik.

Reviewer Finance yang berbeda dari pembuat kaitan dapat membatalkannya dengan alasan; histori tetap tersedia. Kaitan yang dibatalkan dapat diganti melalui proses baru. Daftar menunjukkan sumber Finance dan jurnal yang relevan jika tersedia. Nominal merupakan penerimaan bruto; adanya refund ditandai untuk ditindaklanjuti dan tidak dihitung otomatis menjadi saldo bersih. Pada tahap ini deposit, pembayaran digital, refund, transfer dan rekening bank tidak dialokasikan. Kaitan refund tunai berikutnya dijelaskan dalam [ADR-0031](0031-t19-cash-refund-link.md).

Tanggal saldo awal belum memiliki kebijakan cutoff harian yang disahkan. Oleh karena itu kaitan tidak menyimpulkan mutasi setelah saldo awal dan tidak menghitung saldo. Billing tetap dapat menerima pembayaran tanpa master kas yang telah dikonfigurasi. Tidak ada integrasi bank atau otomatisasi posting GL/ERP.

## Tahap berikutnya

Finance harus menetapkan cutover saldo awal, sumber dan otorisasi bukti kas fisik, lifecycle refund dan koreksi, penanganan deposit/digital/transfer, rekonsiliasi, serta keputusan pemilik buku besar sebelum angka ini dapat menjadi mutasi atau saldo resmi. Validasi UAT dengan data dan SOP rumah sakit diperlukan.
