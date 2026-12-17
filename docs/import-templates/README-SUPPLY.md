# T08 — Penyiapan pilot stok Supply

Checklist ini adalah bahan penyiapan/review, belum bulk importer. Data awal dimasukkan melalui layar/API Supply terotorisasi agar source receipt, ledger, saldo, audit dan outbox commit bersama. Jangan menyalin saldo langsung ke tabel database atau membuat stok melalui impor pasien/rekam medis.

## Urutan penyiapan

1. Tetapkan PIC gudang, maker/reviewer independen, unit pilot, cutoff saldo awal dan SOP rekonsiliasi. Matrix role/gudang serta limit approval nyata perlu disahkan pemilik proses RS.
2. Siapkan gudang Master aktif. Buat lokasi Supply di bawah gudang yang benar; kode lokasi bukan master gudang kedua.
3. Siapkan formularium Pharmacy aktif untuk obat; gunakan identifier yang sama dengan resep T07. Untuk consumable, tetapkan kode, satuan dasar, satuan dispensing dan konversi eksplisit. Jangan menduplikasi obat sebagai item consumable untuk menghindari validasi sumber.
4. Tetapkan pelacakan batch/serial dan expiry sebelum penerimaan. Serial mewakili satu unit utuh dan tidak boleh mempunyai stok di dua lokasi sekaligus.
5. Cocokkan fisik, batch, expiry, evidence dan status released/quarantine. Catat saldo awal satu kali per batch/lokasi, lengkap dengan waktu kejadian dan cutoff sebelum penerimaan reguler.
6. Uji reservasi/release, transfer dua sisi, stock count dan reviewer berbeda, recall/karantina, serta rekonsiliasi ledger-saldo. Retur konsumen tidak boleh langsung menjadi stok layak pakai.

## Format persiapan manual

| Data | Field minimum yang ditelaah |
| --- | --- |
| Item obat | Kode Supply, kode/ID formularium Pharmacy, nama, unit sumber, konversi sumber6dp, serial/expiry policy |
| Consumable | Kode/nama, base_unit, dispense_unit, conversion_factor string positif maksimal6 pecahan, serial/expiry policy |
| Lokasi | warehouse_id aktif, kode, nama dan PIC fisik |
| Batch/serial | item_id, kode batch, serial_number bila wajib, expires_on, status, reason dan evidence_ref |
| Opening | batch_id, location_id, base_quantity string, source_key unik/stabil, evidence_ref, occurred_at, cutoff_at dan alasan |
| Count | batch_id, location_id, balance_version, counted_quantity string, counted_at, alasan, bukti dan reviewer terpisah |

Seluruh quantity sudah dalam satuan dasar item dan dikirim sebagai **string desimal maksimal empat pecahan**, misalnya `"2.5000"` untuk menguji format. Faktor konversi metadata enam pecahan tidak memerintahkan sistem mengubah dosis atau membulatkan stok secara otomatis. Nilai contoh `SYN_*` hanya untuk fixture sintetis terisolasi; kode obat atau terminologi nyata tidak disediakan checklist ini.

## Bukti penerimaan pilot

- Daftar gudang/lokasi dan referensi formularium yang telah ditelaah pemiliknya.
- Lembar hitung fisik, cutoff dan rekonsiliasi opening dengan ledger.
- Uji dua permintaan atas unit terakhir, pengulangan identik dan konflik isi perintah.
- Ikuti [uji transfer antarunit](../PANDUAN-GUDANG-ANTARUNIT.md). Cocokkan saldo saat pengiriman, transit dan penerimaan atau pengembalian. Periksa usulan pengisian dan nilai persediaan setelah koreksi.
- Uji expiry/recall/quarantine serta reservasi lama yang terblokir.
- Uji count stale, maker/reviewer berbeda dan adjustment tidak menurunkan stok di bawah reservasi.
- Uji retur terhubung issue, batas kumulatif retur dan inspeksi independen sebelum release.
- SOP downtime, koreksi beralasan, backup/restore dan rekonsiliasi data legacy.

T08 menyediakan fondasi inventory, bukan fulfillment e-resep, eMAR, PO/vendor invoice, charge/refund, GL atau pelaporan narkotika operasional lengkap. Kontrak internal Reserve/Release/Issue/Return disiapkan untuk konsumen Pharmacy/Care berikutnya dengan transaksi dan otorisasi sumbernya sendiri. Lihat `contracts/openapi/t08.yaml`, `docs/uat/t08.md` dan status implementasi untuk bukti aktual.
