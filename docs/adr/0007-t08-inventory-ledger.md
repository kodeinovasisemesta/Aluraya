# ADR-0007 — T08 item, batch dan ledger persediaan

Tanggal: 24 November 2026. Status: keputusan engineering development; penerimaan operasional RS masih mengikuti T00/pilot. Stack tetap Next.js/Chakra UI, Go/GORM dan PostgreSQL dalam modular monolith.

## Kepemilikan

Supply menjadi satu pemilik item persediaan, lokasi stok, batch/serial, saldo, reservasi dan movement ledger. Item obat menaut ke kode/revisi formularium Pharmacy yang sudah ditinjau; Supply tidak membangun master obat klinis kedua. Sediaan, kekuatan, satuan dan faktor konversi sumber disimpan sebagai snapshot. Barang consumable mempunyai identitas/satuan Supply sendiri. Lokasi merupakan rak/bin Supply yang merujuk gudang aktif milik Master, tanpa menulis tabel Master.

Composition root memasukkan resolver/list owner melalui `Ports`. Resolver memerlukan transaksi caller yang nyata dan shared lock untuk sumber aktif; nama/kode yang diketik bebas tidak menggantikan ID owner. Warehouse dari fasilitas lain, non-warehouse atau gudang/fasilitas induk nonaktif ditolak. Riwayat snapshot tidak ditulis ulang ketika sumber berubah; penonaktifan sumber/lokasi menghalangi penggunaan baru yang memerlukan lokasi aktif.

## Satuan dan presisi

Transport kuantitas memakai string desimal finite, maksimum empat pecahan dalam satuan dasar item, disimpan sebagai `numeric(20,4)`. Tidak ada float JavaScript/Go dalam perhitungan saldo. Faktor konversi positif disimpan dengan enam pecahan sebagai metadata sumber; T08 tidak menebak satuan dan tidak membulatkan konversi quantity. Caller mengirim base quantity yang sudah diverifikasi. Satuan/kind/source dan pengaturan tracking tidak diubah setelah item dibuat, sehingga ledger lama tidak berubah makna.

Serial berarti satu unit fisik teridentifikasi. Serial unik per item/fasilitas, mutasi fisik satu unit utuh dan total on-hand lintas lokasi untuk serial tersebut tidak boleh melebihi satu. Supply tidak menyamakan serial dengan daftar unit dalam batch kuantitas bebas.

## Saldo, kelayakan dan reservasi

Setiap perubahan fisik mempunyai movement bertanda positif/negatif, sumber, bukti, actor, timestamp serta kelompok transaksi. Ledger append-only adalah bukti mutasi; saldo materialized per batch/lokasi diperbarui pada transaksi yang sama. Reservasi adalah komitmen stok, tidak memindahkan kuantitas fisik. Available untuk stok layak adalah on-hand dikurangi reservasi aktif. Item/lokasi/gudang aktif, batch released dan tanggal kedaluwarsa yang belum lewat menurut tanggal Jakarta merupakan syarat kelayakan.

Batch quarantine/recalled atau expired tidak tersedia untuk reservasi/issue/transfer keluar. On-hand dan reserved tetap terlihat; blocked tidak disulap menjadi stok hilang. Reservasi lama pada batch yang kemudian diblokir dapat dilepas, tetapi tidak dapat dikonsumsi. Sistem tidak membatalkan pesanan klinis diam-diam. Recalled tidak dirilis kembali pada increment ini; petugas merekonsiliasi komitmen terdampak.

**Pembaruan Sprint 7, 17 Desember 2026.** Migrasi 112 menggantikan transfer langsung dengan permintaan, pengiriman dan penerimaan atau pengembalian. Transfer lama tetap tersimpan. Pengiriman dan penutupan memakai dua transaksi dengan satu identitas kelompok. Stok serial tetap dimiliki saat transit dan tidak tersedia di lokasi mana pun sampai serah terima. Lihat [arsitektur SOP-12](../ARSITEKTUR-ALUR-PELAYANAN-ALURAYA.md) dan [kontrak transfer](../../contracts/openapi/t18-transfers.yaml).

## Saldo awal dan adjustment

Saldo awal memerlukan cutoff, waktu kejadian, sumber dan bukti yang ditelaah. Opening hanya sekali untuk batch/lokasi sebelum ada movement; receipt setelahnya tidak boleh dibukukan pada atau sebelum cutoff tersebut. Penerimaan biasa mempunyai sumber stabil dan tidak berarti PO/vendor invoice sudah tersedia. T18 tetap pemilik siklus pengadaan lengkap. T08 menyediakan input penerimaan terotorisasi, bukan bulk import file otomatis.

Sejak migrasi 113, opname menyimpan saldo acuan dan versi batch sebelum petugas mencatat hasil hitung, waktu, alasan dan bukti. Pengajuan count belum mengubah saldo. Approval oleh akun lain memeriksa ulang versi saldo dan reservasi; movement yang terjadi setelah snapshot membuat count stale dan harus dihitung ulang. Approval membuat selisih yang dapat direkonsiliasi atau bukti tanpa perubahan bila selisih nol; tidak menimpa histori. Approval count tidak merilis batch quarantine.

## Kontrak konsumen dan retur

`supply/api.Recorder` menyediakan Reserve, Release, Issue dan Return untuk domain kode tepercaya `pharmacy.dispensing` serta `care.consumption`. Caller harus mengotorisasi proses sumbernya dan memakai transaksi SQL nyata yang sama dengan pencatatan layanan, EMR task, MPI/audit/outbox dan charge bila diperlukan tahap berikutnya. Error mana pun membatalkan transaksi bersama. Tidak ada endpoint HTTP publik untuk meniru dispensing/issue/retur tanpa sumber layanan.

Source domain/key/revision mempunyai receipt durable dan terikat objek yang sama lintas revisi. Retry identik mengembalikan hasil sebelumnya, payload berbeda ditolak. Issue mengonsumsi reservasi aktif dalam jumlah tepat; tidak diam-diam mengurangi atau memindahkan kuantitas dari batch lain. Return merujuk movement issue asli; total retur tidak boleh melebihi jumlah issue yang belum diretur.

Retur masuk quarantine secara konservatif untuk seluruh batch yang terkait. Dampak pemblokiran batch ditampilkan dan diaudit. Pelepasan perlu bukti inspeksi eksplisit, permission review dan actor berbeda dari actor quarantine terakhir; approval bukan hasil verifikasi laboratorium atau jaminan mutu otomatis. Penelusuran penerima pasien kelak mengikuti referensi domain dispensing/Care, tanpa memasukkan identitas pasien ke Supply.

## Transaksi, keamanan dan batas

Mutasi mengambil advisory lock fasilitas Supply sebelum row/domain lock. Ini baseline konsistensi development dengan write per fasilitas terserialisasi, belum benchmark produksi. Permintaan HTTP memakai fasilitas dari sesi, RBAC `supply.read/write/review`, MFA admin, CSRF/Origin dan optimistic version. Admin merupakan role awal development; matriks gudang/farmasi/unit dan batas nominal/profesi RS belum dinyatakan diterima.

Request idempotency di-scope actor/operasi/fasilitas; source receipt bukan sekadar cache respons. Ledger, history, source receipts dan hasil request immutable oleh runtime. Perubahan saldo, reservasi, history, audit dan outbox commit bersama. Reconciliation membandingkan materialized on-hand dengan jumlah signed movement serta reserved dengan reservasi aktif; hasil dipaginasi dan tidak dianggap laporan seluruh fasilitas bila hanya satu halaman.

Event outbox hanya ID/jenis/versi/status minimum, tanpa identitas pasien, narasi klinis atau bukti operasional bebas. Consumer eksternal belum aktif. T08 tidak menyatakan dispensing, administration, charge, pembayaran, jurnal GL, notifikasi ataupun pengiriman BPJS/SATUSEHAT telah dilakukan. Kontrak fulfillment T07 tetap pending sampai konsumen T09/T10 yang sah terhubung.

Gate engineering: concurrent last stock tidak negatif, saldo-ledger/reservasi konsisten, retry satu efek, cutoff/expiry/recall/serial/retur terjaga, adjustment maker/reviewer, rollback atomik dan runtime immutability terbukti pada PostgreSQL nyata. Bukti akhir dan SOP tersedia pada `docs/uat/t08.md`. Gate RS: master, hasil hitung awal, SOP inspeksi/retur/recall/obat khusus, kewenangan, rekonsiliasi, downtime dan kapasitas diterima sebelum pemakaian operasional.
