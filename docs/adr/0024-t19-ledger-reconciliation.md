# ADR-0024: Rekonsiliasi teknis per entri ledger native

Status: fondasi development, baca saja. Posting dan pembalikan operasional belum diaktifkan.

## Konteks

Entri native dan pembalikannya perlu dapat ditelusuri kembali ke jurnal, sumber, periode dan keputusan pemilik. Pemeriksaan harus membedakan tidak adanya pembalikan dari ketidaksesuaian, serta memperlakukan periode pembalikan sebagai periode tersendiri.

## Keputusan

Sediakan pemeriksaan per entri yang membaca data satu fasilitas dalam satu snapshot database dan mencatat audit secara atomik. Hasil menyatakan waktu pemeriksaan serta setiap kategori yang lulus, gagal, atau tidak berlaku; kesalahan akses atau audit menggagalkan respons. Periksa fakta historis yang tersedia pada entri, jurnal, sumber, ikatan pemilik, periode serta pembalikan dan baris nilainya. Nilai desimal tidak diubah menjadi floating point.

Tidak adanya pembalikan bukan kesalahan. Penonaktifan akun setelah entri terbentuk tidak otomatis membuat data historis tidak sesuai. Waktu dan periode pembalikan dinilai terhadap periode pembalikan sendiri, yang dapat berbeda dari periode asal. `native_pending` pada intent bukan bukti tidak adanya entri atau bukti posting.

## Batas

Hasil hanya mencakup entri yang diperiksa pada waktu tersebut. Ia bukan bukti kelengkapan seluruh transaksi, saldo awal atau saldo GL, rekonsiliasi bank/kas/ERP, validasi kebijakan akuntansi, izin posting, atau bukti pengiriman eksternal. Pemeriksaan tidak mengubah jurnal, sumber, entri, ikatan atau pembalikan. Hasil perlu ditinjau ulang setelah perubahan dan tidak menggantikan rekonsiliasi menyeluruh serta penerimaan Finance.
