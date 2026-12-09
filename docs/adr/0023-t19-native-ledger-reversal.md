# ADR-0023: Fondasi pembalikan entri buku besar native

Status: fondasi development dan pengujian sintetis; posting maupun pembalikan operasional belum diaktifkan.

## Konteks

Entri buku besar dan ikatan pemilik bersifat append-only. Koreksi setelah pembukuan tidak boleh menghapus entri asal atau menggunakan alur penarikan persetujuan jurnal pra-posting. Pembalikan harus dapat ditelusuri dan tetap berimbang.

## Keputusan

Simpan pembalikan penuh sebagai catatan terpisah yang mereferensikan satu entri asli dan fasilitasnya. Baris akun serta dimensinya dipertahankan, dengan debit dan kredit ditukar persis; nilai memakai presisi desimal. Tanggal dan periode pembalikan dipilih eksplisit; pada tahap ini tanggal pembalikan tidak boleh lebih awal daripada tanggal entri asal. Alasan, bukti, petugas dan waktu dicatat. Satu entri asli hanya dapat memiliki satu pembalikan penuh; entri, jurnal, sumber dan ikatan asal tidak dihapus atau diubah.

Perintah internal memeriksa sesi dan petugas, pemilik native, periode terbuka dan akun dalam transaksi yang sama. Untuk tahap fondasi, pembalikan ditolak bila akun terkait tidak aktif; perlakuan akun nonaktif harus ditetapkan Finance sebelum aktivasi. Pembalikan, kunci idempotensi dan audit disimpan atomik; database memastikan petugas pada permintaan cocok dengan petugas pada catatan pembalikan. Pengulangan permintaan sama menghasilkan catatan yang sama; permintaan yang bertentangan ditolak. Periode yang telah digunakan pembalikan tidak dapat dibatalkan tanpa prosedur yang disiapkan kemudian.

Rincian ledger menyediakan pembacaan pembalikan terkait. Pembacaan bukan perhitungan saldo atau laporan keuangan resmi. Ikatan pemilik tetap berlaku setelah pembalikan; sumber tidak otomatis dibuka untuk posting ulang.

## Batas sebelum aktivasi

Tidak ada endpoint tindakan atau grant runtime untuk membuat pembalikan, dan migrasi tidak membuat data. Sebelum mengaktifkan posting dan reversal, rumah sakit perlu menetapkan kewenangan dan independensi review, kebijakan tanggal/akun nonaktif, serta prosedur koreksi, rekonsiliasi, saldo awal dan tutup buku. Integrasi writer tepercaya harus mempertahankan idempotensi, guard, audit, pembatasan akses dan validasi sesi pada setiap permintaan.
