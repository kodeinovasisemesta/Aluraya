# Penyiapan pilot billing dan kasir T11

Tanggal: 1 Desember 2026, Asia/Jakarta. Dokumen ini menyiapkan konfigurasi dan rekonsiliasi sebelum pilot. Bukan bulk importer atau instruksi mengisi data produksi dengan fixture test. Penyiapan klaim terpisah pada `README-CLAIMS.md`; SOP harian terdapat pada `docs/uat/t11.md` dan panduan layar `docs/uat/t11-ui.md`.

## 1. Pemilik proses dan ruang pilot

Tetapkan fasilitas/unit, jenis pelayanan, penjamin, kasir, petugas billing, reviewer koreksi/refund, reviewer shift, Finance serta casemix. Sahkan siapa boleh menerima/menyerahkan uang, batas kewenangan, bukti yang diterima dan penanganan perbedaan kas. Baseline permission admin ber-MFA bukan keputusan profesi/approval limit RS secara otomatis.

Mulai dari alur layanan yang sumbernya benar-benar terhubung. Diagnostics released dan Pharmacy committed mengirim charge T09/T10; order pending, layanan lain yang belum mempunyai consumer fulfillment, serta source synthetic/test tidak dianggap tagihan aktual. Lengkapi increment pelayanan terkait sebelum memperluas pilot.

## 2. Master harga dan penjamin

1. Inventarisasi kode layanan/obat, sediaan/satuan, kelas, penjamin dan kontrak owner. Pertahankan identifier T03/T05/T07/T09/T10 yang sama; jangan membuat master obat kedua untuk kasir.
2. Telaah versi/tanggal efektif tarif, kontrak, coverage dan paket. T05 memakai IDR, pembulatan half-up dan batas per quote yang eksplisit; penerimaan kebijakan manfaat/cap oleh RS tetap diperlukan.
3. Definisikan komponen included/excluded dan kuantitas paket dari sumber yang disahkan. Paket hanya boleh dibentuk dari layanan aktual yang tepat, tanpa pengisian layanan fiktif. Tanggal WIB paket harus sama dengan `effective_at` komponen aktual terakhir; referensi tarif memakai `at` historis yang sama dan server menolak pemunduran tanggal yang tidak sesuai sumber.
4. Siapkan rekonsiliasi invoice lama/charge, piutang, deposit dan saldo kas awal pada rencana migrasi terpisah. Layar T11 bukan bulk import saldo historis dan tidak menebak distribusi pasien/penjamin dari angka agregat.

Contoh format master harga/penjamin tersedia pada template Revenue T05. Template merupakan alat penelaahan; penulisan data tetap melalui jalur owner berotorisasi atau importer yang telah diterima tersendiri.

## 3. Mapping Finance

Siapkan dan telaah dua kelompok mapping:

| Kelompok | Isi minimum | Pengendalian |
| --- | --- | --- |
| AR T05 | Piutang pasien, piutang penjamin, unbilled revenue | Draft/submit/reviewer berbeda, versi dan waktu efektif |
| Kas T11 | Kas, bank, kewajiban deposit, diskon/kredit | Draft/edit/submit/reviewer berbeda dari pembuat, editor dan submitter; versi dan waktu efektif |

Kode akun harus sah dan tidak berbenturan pada dimensi yang dipakai. Pembentuk intent menggunakan snapshot, bukan mengasumsikan nama akun universal. Finance RS perlu menerima klasifikasi dan kebijakan ini sebelum uang nyata diproses.

Mapping AR invoice dibekukan dari intent charge asal. Revisi master tidak memindahkan piutang historis. Aplikasi deposit dan refund langsung saldo deposit bebas memakai akun kewajiban pada receipt deposit semula. Refund invoice atas deposit yang telah diaplikasikan memakai AR invoice; jangan mengurangi kewajiban deposit untuk kedua kalinya. Siapkan prosedur rekonsiliasi bila akun historis bertabrakan dengan mapping saat ini. Jangan mengubah receipt atau intent lama untuk memindahkan saldo.

`native_pending` adalah status intent. T11 belum menjalankan buku besar/period closing atau mengirim ERP; pemilik Finance harus menetapkan proses lanjut dan rekonsiliasinya pada T19/integrasi yang relevan.

## 4. Kas, receipt dan deposit

Tetapkan bukti penerimaan/pengeluaran yang wajib, identitas penerima refund, nomor receipt, waktu kejadian dan cutoff operasional. Petugas membuka shift sendiri dengan kas awal aktual, memakai shift terbuka untuk tunai, lalu menghitung kas dan menyerahkan penutupan kepada reviewer berbeda.

Rekonsiliasi deposit per receipt sumber: nominal awal, alokasi ke invoice, refund/reservasi dan saldo bebas. Refund invoice yang berasal dari aplikasi deposit tetap dibatasi alokasi deposit pada invoice tersebut. Tidak ada penarikan saldo dua kali melalui refund deposit bebas dan refund invoice.

Penerimaan parsial tidak otomatis melunasi seluruh pasien/penjamin. Deposit application tidak membuat receipt kedua. Void hanya membatalkan invoice yang memenuhi syarat; fakta layanan dan charge/AR asal tetap perlu ditindaklanjuti melalui penagihan/reversal yang sah.

## 5. Retur dan koreksi

Sahkan matriks diskon, credit note, void, refund serta pemisahan pengusul/reviewer/executor. Tentukan perlakuan retur direct line versus komponen paket, bukti inspeksi Pharmacy dan keputusan finansial yang harus ditautkan.

Preview valuasi direct line memakai jumlah issue/retur dan proporsi kumulatif harga sumber. Retur komponen paket memakai valuasi manual dalam sisa alokasi paket, bukan harga bahan yang diperlakukan sebagai nilai paket secara otomatis. Sumber nol dapat direview tanpa uang fiktif. Keputusan finansial Pharmacy dicatat atomik bersama approval kredit; ledger stok dan histori retur tidak dihapus.

Approval refund belum menyatakan uang keluar. Eksekusi tunai dilakukan setelah approval dengan shift dan bukti penerima; digital membutuhkan bukti provider yang sah. Siapkan penanganan timeout, pembatalan yang memenuhi syarat dan unknown outcome tanpa memaksa status berhasil/gagal.

## 6. Adapter pembayaran opsional

Default `PAYMENT_GATEWAY_DRIVER` adalah disabled/tidak diisi. Jangan memasang secret atau tautan checkout melalui form pengguna, issue, log atau dokumen ini.

Driver `signed_gateway_v1` memerlukan protokol provider/bridge yang benar-benar cocok, bukan sekadar URL vendor. Konfigurasi server mencakup:

| Variabel | Makna |
| --- | --- |
| `PAYMENT_GATEWAY_DRIVER` | Driver eksplisit atau disabled |
| `PAYMENT_GATEWAY_PROVIDER` | Identifier provider yang ditetapkan server |
| `PAYMENT_GATEWAY_URL` | Origin server provider/bridge; HTTPS di luar localhost development/test |
| `PAYMENT_GATEWAY_SECRET` | Secret base64 berukuran32–64 byte yang dikelola sebagai rahasia |
| `PAYMENT_CHECKOUT_ORIGIN` | Origin checkout yang diterima, bila berbeda dari origin gateway |
| `PAYMENT_GATEWAY_TIMEOUT` | Timeout terbatas; timeout bukan hasil terminal |

Protokol memakai endpoint `/v1/payments`, `/v1/refunds`, `/v1/lookup`, request key sumber stabil, header versi, timestamp dan HMAC-SHA256. Respons harus cocok dengan operation, ID payment/refund, amount, currency dan request key. Callback menuju API `/api/v1/revenue/billing/provider-events/{provider}` melewati verifier, pembatasan body/timestamp serta inbox event persisten.

Sebelum aktivasi, buktikan sandbox/bridge yang sah untuk signature invalid/expired, amount/ID salah, event ganda, respons terminal bertentangan, timeout, restart setelah dispatch, lookup sumber sama dan refund. Callback sah tetap harus dicatat sebagai actor provider ketika penginisiasi sudah tidak aktif; hal tersebut tidak membuka akses staf yang telah dicabut. Pengujian lokal memakai provider sintetis tidak membuktikan koneksi atau settlement vendor nyata.

## 7. Profil klaim dan berkas penjamin

Gunakan panduan `README-CLAIMS.md`. VClaim authorization/reference, E-Klaim handoff dan grouper adalah kontrak berbeda. Tetapkan versi skema dan grouper dari sumber yang diterima RS; jangan mengunci semua penjamin ke satu versi bawaan atau menandai API mitra aktif karena profil manual tersedia.

Paket memakai invoice dan bukti klinis final; coding tidak mengubah RME. Respons accepted belum menjadi uang. Penerimaan penjamin neto refund menjadi sumber settlement klaim, sedangkan receipt pasien dan selisih accepted tetap terpisah. Rencanakan rekonsiliasi ketika kredit/refund/konten invoice berubah setelah paid.

## 8. Skenario penerimaan pilot

Jalankan dengan data sintetis pada database test terpisah terlebih dahulu:

- Charge nyata → draft/issue invoice → pembayaran parsial → receipt/alokasi → rekonsiliasi sisa pasien/penjamin.
- Dua permintaan memakai sumber charge, receipt, deposit atau refund budget yang sama; hasil tidak menggandakan biaya/uang.
- Paket included terpenuhi/tidak lengkap, jenis/kode/kuantitas salah, komponen excluded, delta bertanda dan pembatalan invoice paket.
- Revisi tarif/mapping sesudah charge/deposit; invoice dan kewajiban deposit historis tetap memakai sumber semula.
- Penerimaan deposit → aplikasi invoice → kredit invoice → refund terotorisasi, lalu uji upaya menghabiskan saldo yang sama pada jalur lain.
- Retur direct/parsial berulang, retur paket, sumber nol, stale source dan kegagalan Finance/Pharmacy/audit/outbox di tengah approval.
- Refund pending → approved → cash execution atau provider proof, dua executor bersamaan, shift closing/closed dan reviewer sendiri ditolak.
- Kas hitung berbeda dari expected; closing tetap menyimpan selisih dan tidak memalsukan write-off.
- Digital unsigned/timeout/unknown/restart, callback ganda/bertentangan dan event sah setelah initiator dinonaktifkan.
- Klaim melalui SOP terpisah, termasuk pending/unknown, correction, accepted parsial, perubahan receipt/refund dan sisa AR.

Catat hasil nyata, penerimaannya, batas yang belum dipenuhi, data resmi yang dipakai serta rencana downtime/recovery. Keberhasilan engineering tidak otomatis menyatakan UAT operasional, izin provider, BPJS/E-Klaim atau kesiapan produksi RS telah diterima.
