# ADR-0009 — T10 telaah resep, dispensing dan jejak bahan

Tanggal: 30 November 2026. Status: keputusan implementasi development; penerimaan klinis/operasional RS mengikuti pilot.

## Batas modul dan kewenangan

Pharmacy mempertahankan formularium T03 sebagai satu sumber kode, sediaan, kekuatan, satuan dan faktor konversi. Klasifikasi `regular`, `narcotic`, `psychotropic` atau `high_alert` mengikuti revisi dan persetujuan master yang sama. Tidak ada master obat kedua. RME memiliki resep submitted, task dan bukti alergi; Supply memiliki batch, saldo, reservasi dan movement; Revenue memiliki tarif/charge; Finance memiliki intent; Quality memiliki insiden.

```mermaid
flowchart LR
    RME[Resep dan bukti keselamatan RME] --> PH[Telaah dan kasus Pharmacy]
    PH --> DOC[Klarifikasi dokter penanggung jawab]
    DOC --> PH
    PH --> PREP[Persiapan dan verifier kedua]
    PREP --> TX[Commit penyerahan satu transaksi]
    TX --> ST[Issue bahan pada Supply]
    TX --> RV[Charge Revenue dan intent Finance]
    TX --> TASK[Task RME dan referensi MPI]
    TX --> AUD[Histori audit dan outbox]
    PH --> ADR[Dugaan efek samping]
    ADR --> Q[Insiden Quality]
```

Workspace `/dispensing` memakai izin `pharmacy.dispensing.read/write/review` dengan administrator ber-MFA sebagai baseline teknis development. Telaah, persiapan, verifikasi, penyerahan, retur, recall, pemusnahan dan laporan farmasi juga memeriksa akun yang tertaut apoteker aktif, assignment unit, credential dan privilege tindakan yang ditentukan kebijakan. Kebijakan merujuk unit/tindakan aktif dan template klinis published, melalui maker/reviewer berbeda. Izin administrator tidak menggantikan kewenangan profesi.

Dokter penanggung jawab dapat membaca kasus resep dan memutuskan klarifikasi melalui izin `emr.order` serta pemeriksaan relasi encounter dan kewenangan People terkini. Administrator teknis atau dokter lain tidak dapat menyetujui perubahan terapi. Resep RME asli tidak ditimpa; rencana efektif Pharmacy menyimpan proposal, sumber dan keputusan tersendiri.

## Telaah keselamatan

Telaah alergi/interaksi dilakukan manual dengan temuan dan sumber yang dinyatakan eksplisit. Versi serta fingerprint bukti keselamatan RME disimpan dan diperiksa kembali sebelum persiapan, verifikasi dan penyerahan. Owner menyediakan `retained_safety`: indikator temuan positif, jumlah histori dan digest seluruh review/histori immutable pada kelompok identitas MPI. Riwayat positif yang telah diganti pada episode yang sama atau lebih lama dari sepuluh review tampilan tetap diperhitungkan. Bukti yang hilang/rusak menghentikan tindakan. Status unknown/risiko tidak dapat dibersihkan hanya dengan pilihan klien; diperlukan klarifikasi dokter yang berlaku untuk rencana dan bukti keselamatan terkini. Perubahan rencana atau bukti RME memerlukan telaah baru.

Implementasi ini belum menjadi mesin interaksi obat, pemetaan kandungan, rekomendasi dosis, penilaian kausalitas efek samping atau basis pengetahuan klinis berlisensi. Pengesahan sumber telaah, BUD dan SOP obat khusus oleh pemilik proses RS tetap diperlukan.

## Kuantitas, racikan dan persiapan

Jumlah resep menggunakan satuan dispensing dengan desimal tepat empat angka. Faktor konversi sumber dipertahankan enam angka. Konversi menggunakan bilangan rasional; hasil yang tidak dapat direpresentasikan tepat pada empat angka atau melampaui batas ditolak, tanpa pembulatan stok.

Racikan memerlukan komponen, total kuantitas setiap bahan, satuan, instruksi dan yield pada rencana yang disetujui dokter. Untuk penyiapan parsial, kebutuhan bahan = total bahan disetujui × output persiapan / total output disetujui. Alokasi batch dan reservasi harus memenuhi setiap bahan secara tepat. Case menghitung jumlah output; line/ledger/charge menghitung bahan yang benar-benar diserahkan. Satu charge dibuat per line bahan, tanpa charge output racikan tambahan.

Unit dose dapat memakai satu bahan yang diresepkan dengan bukti pengemasan, instruksi dan batas penggunaan. Bahan aktif tambahan memerlukan rencana berkomponen yang disetujui. Pencampuran fisik, kondisi ruang, alat, QC dan pencatatan pekerjaan aktual tetap mengikuti SOP RS; belum ada ledger manufaktur WIP lengkap.

Supply menyediakan kandidat FEFO dengan status, expiry, saldo dan versi. Pilihan di luar FEFO membutuhkan alasan. Reserve dan Issue memvalidasi ulang kelayakan sumber, sediaan, kekuatan, satuan/faktor, batch, lokasi dan ketersediaan. Persiapan memesan stok; pembatalan melepaskan reservasi. Label HTML terlindungi memuat data minimum dan token persiapan; printer/scanner fisik belum diterima melalui pilot.

Daftar kandidat publik berhalaman dengan `has_more/total_count`. Validasi internal menelusuri halaman sumber agar batch layak/reservasi yang berada setelah seratus baris historis tetap diperiksa. Batas baseline adalah 10.000 kandidat per kasus; kelebihan menghasilkan kegagalan eksplisit untuk rekonsiliasi kapasitas, bukan daftar kosong atau keberhasilan parsial.

## Commit lintas owner

Verifikasi harus dilakukan apoteker berbeda dari penyiap. Penyerahan dilakukan apoteker verifier yang sama, dengan penerima, waktu aktual dan bukti. Obat kontrol khusus juga membutuhkan referensi saksi. Persiapan `verified` belum berarti obat sudah diserahkan atau biaya tercatat.

Commit menggunakan satu transaksi PostgreSQL yang mencakup Issue Supply per bahan, charge Revenue dengan tarif historis, intent Finance `native_pending`, pembaruan jumlah output, task RME, referensi MPI, histori, audit dan outbox. Kegagalan salah satu owner membatalkan semua efek. Urutan lock global adalah EMR → Pharmacy dispensing → Supply sebelum lock identitas MPI. Mutasi memakai versi optimistis dan idempotency key persisten; replay tindakan klinis tetap memeriksa kewenangan terkini.

Task menjadi accepted saat kasus diterima, started pada persiapan pertama, dan completed setelah jumlah output yang diserahkan memenuhi otorisasi. Penyerahan parsial tetap started. Tidak ada task completed hanya karena resep dibuat.

## Retur, recall dan pemusnahan

Retur merujuk line issue yang telah committed; akumulasi tidak boleh melebihi jumlah line tersebut. Supply mengembalikan kuantitas tepat dan mengarantina seluruh batch secara konservatif. Retur tidak membuka ulang jatah resep. Koreksi finansial berstatus `pending_review`; tidak ada refund, credit note atau reversal otomatis dalam T10. Penyelesaian finansial mengikuti T11.

Trace menghubungkan batch yang diserahkan dengan kasus/pasien minimum. Recall memakai owner Supply dan memblokir pemakaian berikutnya. Pemusnahan memerlukan maker/reviewer apoteker berbeda, bukti saksi, versi saldo dan stok terblokir yang tidak terikat reservasi; owner mencatat movement negatif immutable. Belum ada jurnal GL atau pelaporan narkotika/regulator otomatis.

## Rekonsiliasi dan Quality

Rekonsiliasi admission/transfer/discharge merupakan catatan dokumenter obat. Catatan ini tidak menjalankan ADT, mengubah bed, atau mencatat administrasi eMAR. Laporan dugaan efek samping menyimpan bukti farmasi dan membuat insiden Quality dalam transaksi yang sama; tingkat keparahan asli dipertahankan walau prioritas worklist Quality dipetakan menjadi low/normal/high.

Audit/outbox berisi metadata minimum, bukan narasi klinis, nama pasien atau isi bukti bebas. Consumer eksternal, BPJS/SATUSEHAT, pemberian obat eMAR, invoice/pembayaran dan pengiriman notifikasi belum dinyatakan berjalan oleh tahap ini.

## Verifikasi dan penerimaan

Tes PostgreSQL dan HTTP memakai fasilitas, pengguna, pasien, obat serta stok sintetis pada database `_test` tersendiri. Suite HTTP menggunakan Next proxy → Go → owner PostgreSQL aktual. Bukti hasil pemeriksaan dicatat pada `docs/uat/t10.md` dan `docs/IMPLEMENTATION-STATUS.md`. Database utama tidak diberi seed klinis atau akun otomatis. Penggunaan operasional menunggu pilot RS, matriks profesi/akses, master dan SOP yang disahkan.
