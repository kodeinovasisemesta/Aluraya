# ADR-0010 — T11 invoice, kasir, settlement dan batas klaim

Tanggal: 1 Desember 2026, Asia/Jakarta. Status: keputusan implementasi development; penerimaan kebijakan Finance, SOP dan penjamin RS mengikuti pilot.

## Masalah dan keputusan

T09/T10 sudah menghasilkan charge dari pemeriksaan yang dirilis dan obat yang diserahkan. T11 menyusun tagihan, mencatat uang serta koreksinya tanpa membuat bukti pelaksanaan baru atau menulis ulang harga historis. Invoice, penerimaan uang, pengelompokan paket, kredit, refund dan hasil klaim dipisahkan karena mempunyai sumber serta kondisi selesai yang berbeda.

Implementasi tetap modular monolith: frontend Next.js/Chakra UI, backend Go/GORM dan PostgreSQL. Revenue memiliki invoice/subledger dan workflow klaim; Finance memiliki mapping serta intent akuntansi; MPI memiliki identitas; Frontdesk/RME/Diagnostics/Pharmacy tetap memiliki fakta pelayanan. Root composition memasang kontrak owner dan adapter; consumer tidak menulis tabel klinis atau Finance secara langsung.

```mermaid
flowchart LR
    DX[Diagnostics: hasil dirilis] --> CH[Charge Revenue T05]
    PH[Pharmacy: obat diserahkan] --> CH
    CH --> BL[Billing: binding sumber dan invoice]
    PK[Paket approved dan pemenuhan aktual] --> BL
    BL --> RC[Penerimaan dan receipt]
    DP[Deposit pasien] --> AL[Alokasi ke invoice]
    AL --> BL
    BL --> CR[Kredit dan refund berotorisasi]
    RC --> FI[Intent Finance native_pending]
    CR --> FI
    BL --> CL[Casemix: coding dan paket klaim]
    CL --> HF[Handoff manual dan review respons]
    RC --> ST[Settlement penjamin dari receipt neto]
    ST --> CL
```

## Owner sumber dan identitas

Invoice hanya menerima charge aktif, bukan synthetic/test/manual capture. Adapter Diagnostics membuktikan kasus/hasil rilis dan charge terkait; adapter Pharmacy membuktikan line issue, preparation committed, waktu handover dan charge yang sama. Kode, kuantitas, waktu, pasien dan encounter harus sesuai sumber. Order pending, receipt yang diketik bebas, atau status administratif pulang tidak menjadi sumber biaya baru.

Worklist menampilkan sumber yang belum terikat beserta masalah rekonsiliasinya. Binding aktif unik per charge mencegah sumber ditagihkan pada dua draft/invoice/paket. Issuance memeriksa ulang sumber aktif. Jalur reversal charge lama ditolak selama binding billing masih aktif; koreksi harus melalui workflow yang menjaga invoice dan uangnya konsisten.

Mutasi staf memakai sesi/MFA/permission, fasilitas, identitas kanonis dan versi pasien yang dikonfirmasi. MPI alias diterima melalui resolver owner, dengan snapshot minimum dan reference-use pada transaksi yang sama. Data nasional, kontak, keluarga dan narasi RME penuh tidak disalin ke audit/event finansial. Pemilihan pasien atau izin billing tidak memberi akses RME umum.

## Invoice, paket dan harga historis

Invoice mempunyai status `draft`, `issued` atau `void`; status saldo dihitung terpisah. Baris invoice menyimpan bagian pasien, bagian penjamin, jumlah dan snapshot sumber. Penerbitan tidak menghitung ulang charge lama atau membuat charge AR kedua. Price/contract/currency policy T05 yang membentuk sumber tetap dipertahankan.

Kelompok paket diajukan dan disetujui pihak berbeda sebelum dipakai. Setiap komponen included harus dipenuhi oleh charge aktual dengan jenis/kode dan kuantitas tepat pada pasien/encounter yang sama. Komponen excluded tetap ditagihkan terpisah. Tidak ada pemenuhan paket sintetis untuk mengisi kekurangan layanan.

Tanggal WIB paket wajib sama dengan tanggal `effective_at` komponen aktual terakhir yang dipenuhi. UI mengisi waktu awal dari sumber tersebut dan meminta referensi tarif dengan parameter `at` yang sama; server memeriksa kembali tanggalnya. Waktu tidak dapat dimundurkan bebas untuk memilih tarif historis yang lebih rendah. Mengganti sumber/waktu menghapus pilihan paket lama sebelum pemilihan ulang.

Baris invoice paket menggantikan penampilan biaya komponen yang diikat, tanpa menambah full-price charge paket di atas charge asal. Nilai paket dihitung owner dari versi tarif yang berlaku pada waktu kejadian eksplisit, kemudian menyimpan selisih bertanda per pihak:

`patient_delta = bagian pasien paket − jumlah bagian pasien charge asal`

`payer_delta = bagian penjamin paket − jumlah bagian penjamin charge asal`

Saat issue, Finance mencatat `package_adjustment` sekali dari selisih tersebut. Delta positif/negatif dipetakan ke baris debit/kredit positif yang berimbang; perubahan alokasi kedua pihak dapat mempunyai tanda berbeda. Jumlah delta nol tidak berarti tidak ada perpindahan alokasi. Snapshot paket dan charge asal tetap dapat ditelaah sebelum reviewer menyetujui.

Void hanya membatalkan dokumen tagihan yang memenuhi syarat tanpa alokasi uang/kredit dan tanpa hasil digital yang belum pasti. Void issued membalik selisih paket yang sudah dicatat, lalu melepas binding untuk penagihan ulang yang sah. Void tidak membalik fakta layanan atau menghapus charge/AR sumber. Pembatalan setelah penerimaan uang memakai credit note/refund, bukan menghilangkan invoice lama.

## Subledger uang dan deposit

Nominal transport berupa string IDR utuh pada skala empat; semua penjumlahan/perbandingan menggunakan desimal tepat, bukan floating point. Kuantitas layanan tetap menggunakan satuan/desimal owner. Deposit, alokasi, credit note dan refund tidak digabung menjadi satu kolom paid yang dapat diedit petugas.

Penerimaan tunai memerlukan shift terbuka milik petugas, waktu uang benar-benar diterima dan bukti. Satu transaksi mencakup payment confirmed, receipt immutable, alokasi ke invoice bila relevan, intent Finance, versi invoice, MPI, histori, audit dan outbox. Kegagalan owner membatalkan semuanya. Nominal dibatasi sisa kewajiban per pihak setelah reservasi intent digital lain.

Deposit mempunyai receipt asal dan kewajiban deposit tersendiri. Aplikasi ke invoice hanya untuk bagian pasien dalam grup identitas MPI yang sama, dibatasi saldo deposit bebas serta kewajiban pasien; aplikasi tidak membuat receipt penerimaan kedua. Deposit yang sudah diaplikasikan tetap dikenali sebagai sumber alokasi invoice untuk keperluan credit/refund.

Budget refund dihitung pada saat pengajuan, review dan eksekusi. Batas mencakup sisa receipt asal setelah semua refund/reservasi, kelebihan pembayaran yang telah dikreditkan, serta jumlah sumber yang benar-benar dialokasikan ke invoice tersebut. Refund deposit langsung hanya menggunakan saldo yang belum diaplikasikan. Satu receipt deposit tidak boleh direfund dua kali lewat jalur saldo bebas dan jalur invoice yang telah dikreditkan.

## Kredit dan retur Pharmacy

Diskon/credit note/void diajukan dengan alasan dan bukti, lalu diputuskan reviewer berbeda. Pending/unknown digital harus direkonsiliasi sebelum kewajiban invoice diubah. Akumulasi kredit per pihak tidak boleh melebihi alokasi sumber.

Credit note terkait retur merujuk owner Pharmacy, charge asal dan kuantitas issue/retur. Untuk line langsung, valuasi memakai proporsi kumulatif sumber dengan half-up rupiah utuh; kredit retur berikutnya merupakan selisih terhadap kredit kumulatif yang sudah disetujui. Retur bahan paket membutuhkan `manual_package`, nominal eksplisit dalam sisa batas pihak pada kelompok paket, serta persetujuan dua pihak. Sistem tidak menganggap harga bahan otomatis sama dengan nilai manfaat paket.

Keputusan finansial retur dicatat sebagai receipt owner Pharmacy tersendiri pada transaksi persetujuan kredit yang sama. Row retur klinis/stock asli tidak ditulis ulang. Satu retur tidak dapat menunjuk dua keputusan finansial berbeda. Sumber bernilai nol boleh ditelaah tanpa menciptakan intent uang, refund atau biaya fiktif.

## Refund dan shift kas

Alur refund adalah proposal `pending` → review `approved/rejected` → eksekusi aktual. Approval belum mengurangi kas. Pengeluaran tunai setelah approval memerlukan shift terbuka milik executor, waktu uang diserahkan, referensi penerima dan bukti. Refund digital memakai adapter provider yang sesuai receipt asal; pending/unknown tetap dicadangkan sampai bukti definitif.

Pengeluaran, intent Finance, pembaruan saldo dan histori dicatat atomik. Receipt penerimaan lama tetap immutable; refund adalah row terpisah yang terkait sumber tersebut. Persaingan pengajuan/approval/eksekusi tidak dapat melampaui budget yang sama.

Satu petugas tidak dapat mempunyai dua shift open/closing pada fasilitas yang sama. Pengajuan penutupan menyimpan expected cash, counted cash dan selisih; status closing membekukan pergerakan tunai baru. Reviewer berbeda memeriksa ulang expected cash sebelum menutup. Selisih tetap tercatat dan tidak menjadi write-off otomatis.

## Provider digital dan hasil unknown

Adapter default disabled. Implementasi opsional `signed_gateway_v1` adalah protokol integrasi eksplisit, bukan klaim koneksi vendor/payment gateway nasional tertentu. Permintaan Create/Refund memakai stable source request key dari ID payment/refund. Binding, amount, currency, operation, external ID serta respons terautentikasi diperiksa server. Checkout hanya memakai origin yang dikonfigurasi; redirect tidak menjadi bukti pembayaran.

Dispatch claim disimpan sebelum jaringan dipanggil, di luar transaksi SQL. Hasil kemudian dicatat dalam transaksi berikutnya. Timeout, panic, respons unsigned/invalid, body tak sesuai, atau crash setelah dispatch tidak diubah menjadi gagal/lunas; intent tetap dispatching/unknown dan jumlahnya dicadangkan. Reconcile melakukan lookup sumber yang sama. Replay dispatch tidak memanggil Create kedua kali.

Callback publik hanya melewati verifier provider, bukan sesi browser. Protokol menggunakan HMAC-SHA256 atas purpose, timestamp, binding dan raw body, timestamp terbatas, batas ukuran, serta inbox event ID persisten. Payload sama mengembalikan hasil lama; event ID yang sama dengan isi berbeda ditolak. Callback silang objek/provider/fasilitas/amount/currency/external ID atau hasil terminal yang bertentangan ditolak.

Callback yang telah diverifikasi merupakan actor provider, bukan impersonasi pembuat intent. Bukti pembayaran yang benar tidak boleh hilang hanya karena akun penginisiasi kemudian dinonaktifkan. Jalur provider tepercaya menyimpan provider/event ID pada intent dan audit dengan actor pengguna kosong; sumber serta aturan finansial tetap divalidasi. Jalur staf biasa dan replay tindakan staf tetap memerlukan akun aktif dan kewenangan terkini.

## Finance dan mapping historis

Mapping kas/bank/deposit/diskon melalui draft, submit, approval dan revisi. Reviewer berbeda dari pembuat, editor dan submitter. Kode akun harus sah dan dimensi yang digunakan tidak boleh berbenturan. Kebijakan ini adalah baseline engineering untuk diterima pemilik Finance RS, bukan penetapan COA atau aturan pengakuan pendapatan RS secara otomatis.

Invoice membekukan mapping AR dari intent charge asal. Transaksi pada invoice lama merujuk mapping aktif atau retired tersebut, bukan diam-diam berpindah ke mapping AR terbaru. Charge dengan mapping historis yang tidak kompatibel tidak digabung sebagai satu invoice.

Aplikasi deposit dan refund langsung atas saldo deposit bebas merujuk akun kewajiban pada receipt deposit asal meskipun mapping kas telah direvisi. Refund invoice atas deposit yang sudah diaplikasikan merujuk mapping AR invoice karena kewajiban deposit sebelumnya telah dipindahkan melalui alokasi. Akun pergerakan kas/bank saat ini dan mapping AR invoice tetap diperiksa terhadap akun deposit historis; benturan menghasilkan kebutuhan rekonsiliasi, bukan perpindahan saldo otomatis.

Finance membentuk baris debit/kredit tepat dan berimbang dengan snapshot cash/AR/deposit mapping. Semua intent berstatus `native_pending`; tidak ada endpoint T11 untuk memalsukan posted GL, closing akuntansi atau delivered ERP. Buku besar lengkap mengikuti T19. Bukti kas, rekonsiliasi bank/mitra dan penerimaan operasional tetap terpisah dari keseimbangan intent.

Selisih cost share berlawanan tanda memindahkan AR pasien–penjamin terlebih dahulu; hanya sisa perubahan harga neto menyentuh akun diskon/pendapatan. Void paket merujuk intent selisih asal dan menukar persis debit/kredit dengan mapping historis yang sama. Migration29 menambahkan relasi reversal unik dan validasi SQL, sehingga satu intent asal hanya dapat dibalik sekali meskipun memakai key lain. Baris asal tidak ditulis ulang.

## Klaim dan batas integrasi

Casemix memiliki profil skema/grouper berversi, coding dokumenter, deficiency, bukti, paket immutable, review independen, handoff manual dan review respons. VClaim reference, E-Klaim handoff dan hasil grouper manual dipisahkan; tidak ada versi nasional universal yang dikunci atau pengiriman API/grouper sukses yang disimulasikan.

Content hash invoice untuk paket klaim mencakup konten finansial yang relevan, tanpa saldo pembayaran yang berubah setiap receipt. Claim paid diturunkan dari receipt penjamin confirmed neto refund, bukan receipt pasien atau sekadar hasil accepted. Sisa AR dan selisih accepted tidak dihapus otomatis. Perubahan uang atau konten yang membuat bukti paid lama tidak berlaku ditampilkan sebagai kebutuhan rekonsiliasi/koreksi. Detail workflow terdapat di `docs/uat/t11-claims.md` dan `docs/import-templates/README-CLAIMS.md`.

## Konsistensi, histori dan kapasitas

Urutan advisory lock bersama adalah EMR → Pharmacy dispensing → Supply → Diagnostics → Billing → Claims, sebelum lock MPI dan financial owner. Mutasi memakai versi optimistis, key idempotensi persisten dan pemeriksaan ulang authority/context sebelum replay. Owner contract memakai transaksi GORM pemanggil; tidak membuka transaksi independen untuk efek finansial yang harus atomik.

Invoice line, receipt, allocation, intent, histori, keputusan sumber dan binding mempunyai proteksi SQL sesuai lifecycle. Runtime tidak menghapus ledger atau membuka ulang row terminal. Audit/outbox hanya metadata minimum, bukan nama pasien, isi klinis, secret provider atau narasi bukti. Event internal tidak menyatakan pengiriman eksternal selesai.

List berhalaman dan batas detail/source merupakan baseline development. Rekonsiliasi per halaman tidak disamakan dengan seluruh fasilitas; semua halaman harus ditelusuri untuk kesimpulan menyeluruh. Throughput, downtime, backup/recovery produksi, pemetaan profesi/tugas, data resmi serta SOP kas/penjamin memerlukan pilot tersendiri.

## Verifikasi

Tes package, HTTP terkomposisi, frontend dan browser menggunakan pengguna, layanan, pasien serta uang sintetis pada database `_test` terpisah. Jumlah pemeriksaan dan provenance final dicatat setelah run aktual di `docs/uat/t11.md` serta `docs/IMPLEMENTATION-STATUS.md`; ADR ini tidak menganggap desain atau source code sebagai bukti lolos pengujian/operasional. Tidak ada seed akun/pasien/stok/transaksi finansial otomatis pada database utama.
