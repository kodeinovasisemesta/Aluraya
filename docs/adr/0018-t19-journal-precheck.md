# ADR-0018: Pemeriksaan teknis jurnal pra-posting

Status: fondasi development, 3 Desember 2026. Pemilik GL/ERP, kebijakan akuntansi dan prosedur posting resmi tetap memerlukan keputusan serta penerimaan Finance rumah sakit.

## Konteks

Jurnal telah melalui review independen, tetapi akun COA dapat berubah sesudah persetujuan. Finance memerlukan cara memeriksa kembali kondisi sumber, periode dan baris akun tanpa mengubah jurnal atau menyatakan pembukuan terjadi.

## Keputusan

Sediakan pemeriksaan baca saja yang dimulai petugas dari rincian jurnal. Sistem membaca versi jurnal serta kondisi terkait pada satu snapshot database, mencatat akses dalam audit, dan mengembalikan waktu pemeriksaan serta hasil per kategori. Pemeriksaan meliputi status jurnal, sumber dan kesesuaian snapshot, periode, akun dan keseimbangan debit-kredit. Pemeriksaan dapat dijalankan ulang; hasilnya hanya menggambarkan kondisi saat diperiksa dan dapat kedaluwarsa setelah data berubah.

Hasil yang lulus bukan persetujuan Finance, otorisasi posting, pengakuan pendapatan, saldo GL atau bukti pengiriman ke ERP. Ia tidak memvalidasi kebijakan akun, nilai ekonomis transaksi, kelengkapan seluruh sumber atau akurasi laporan. Kegagalan menunjukkan kondisi yang perlu ditinjau; perubahan jurnal tetap melalui alur berotorisasi yang tersedia.

## Batas

Tidak ada perubahan pada jurnal, sumber intent, transaksi uang atau stok. Implementasi posting di masa depan wajib memeriksa kembali kondisi di dalam transaksi posting dan menetapkan kunci sumber unik, guard periode, kewenangan, reversal, rekonsiliasi dan satu pemilik GL/ERP resmi; hasil pemeriksaan terdahulu bukan token otorisasi untuk posting.
