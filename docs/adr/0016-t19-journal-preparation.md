# ADR-0016: Penyiapan jurnal Finance dari intent

Status: fondasi development, 3 Desember 2026. Pemilik GL dan aturan pengakuan resmi tetap memerlukan keputusan Finance rumah sakit.

## Konteks

Finance menyimpan intent berimbang dari charge, pembalikan, penerimaan dan koreksi. Katalog COA dan penetapan periode tersedia, tetapi keduanya belum membentuk jurnal atau posting GL. Petugas membutuhkan langkah terstruktur untuk meninjau sumber sebelum pembukuan.

## Keputusan

Sediakan jurnal **draft untuk review**, bersumber dari satu intent Finance yang sudah tersimpan. Petugas memilih sumber, periode terbuka dan tanggal akuntansi yang berada dalam periode tersebut, serta mencatat alasan dan referensi bukti. Sistem menyimpan waktu sumber dan snapshot sumber, periode, akun serta baris debit/kredit. Baris bernilai nol tidak dimasukkan; sumber harus bernilai positif dan seimbang. Akun pada baris bernilai harus tersedia dan aktif dalam COA fasilitas yang sama.

Satu sumber hanya boleh memiliki satu jurnal aktif pada fasilitas dan jenis sumber yang sama; penarikan persetujuan pra-posting diatur lebih lanjut dalam [ADR-0017](0017-t19-journal-withdrawal.md). Draft dapat diajukan dan direview oleh pengguna berbeda dari pembuat, editor terakhir dan pengaju. Reviewer dapat mengembalikan draft dengan alasan. Draft yang keliru dapat dibatalkan dengan alasan; histori tetap ada dan sumber dapat disiapkan kembali. Periode yang masih digunakan jurnal tidak dibatalkan. Transaksi dan kunci database menjaga sumber, perubahan status, histori, audit dan pengulangan aksi.

Status `approved` menyatakan review persiapan selesai. Status itu tidak memposting jurnal, mengubah intent sumber, menghasilkan saldo buku besar atau mengirim data ke ERP. Jurnal yang telah disetujui tidak diubah melalui editor draft; penarikan persetujuan pra-posting mengikuti [ADR-0017](0017-t19-journal-withdrawal.md). Mekanisme posting dan pembalikan setelah pembukuan memerlukan tahap tersendiri.

## Konsekuensi

- Tidak ada akun COA, periode atau jurnal yang dibuat otomatis pada database utama. Mapping dan intent historis tetap menyimpan fakta sebelumnya.
- Sebelum jurnal dibentuk, Finance harus menyiapkan dan menelaah akun COA serta periode yang tepat. Pencocokan kode tidak mengesahkan kebijakan klasifikasi atau pengakuan.
- Sebelum mengaktifkan posting, pemilik proses harus menetapkan owner GL/ERP, review periode dan akun terkini, aturan posting idempoten, reversal, rekonsiliasi dan prosedur tutup buku. Snapshot draft atau approval saja bukan bukti kontrol tersebut terpenuhi.
