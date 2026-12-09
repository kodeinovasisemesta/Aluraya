# ADR-0021: Fondasi penyimpanan buku besar native

Status: fondasi development; posting operasional dan laporan buku besar resmi belum diaktifkan.

## Konteks

Jurnal Finance saat ini baru disiapkan dan ditelaah. Untuk mengembangkan pembukuan native, Aluraya membutuhkan penyimpanan yang mengikat setiap entri pada jurnal, sumber, periode, dan keputusan pemilik buku besar, serta mencegah perubahan jejak tersebut.

## Keputusan

Sediakan catatan ledger append-only per fasilitas, dengan satu sumber dan jurnal per entri, nilai debit/kredit berimbang dan snapshot baris akun yang sesuai jurnal. Pembuatan catatan memeriksa pemilik native yang disetujui, ikatan sumber, periode, jurnal serta akun dengan lock terurut. Entri yang sudah ada mencegah alur penarikan persetujuan pra-posting pada jurnal terkait. Database dan layanan memeriksa ulang guard; perubahan terkait harus menggunakan isolasi dan lock yang sesuai.

Layar baca-saja dapat memperlihatkan catatan dan menelusuri jurnal maupun sumber sesuai akses. Migrasi tidak menghasilkan data. Runtime tidak diberi hak membuat entri atau ikatan dan tidak ada endpoint posting pada tahap ini; data uji hanya berada di database sintetis.

## Batas dan tindak lanjut

Fondasi ini belum memberi saldo awal, pembukuan operasional, bukti pengiriman ERP, reversal, rekonsiliasi, tutup buku atau laporan keuangan resmi. Sebelum writer tepercaya diaktifkan, transaksi harus memvalidasi ulang sumber dan kebijakan Finance di bawah lock serta menulis entri, ikatan dan audit secara atomik, menangani idempotensi/retry, koreksi/reversal dan rekonsiliasi. Penerimaan Finance rumah sakit tetap diperlukan sebelum penggunaan operasional.
