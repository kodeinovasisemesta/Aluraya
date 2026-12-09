# T11 — SOP dan bukti engineering casemix/klaim awal

Tanggal: 1 Desember 2026, Asia/Jakarta. Scope: coding manual bersumber, kelengkapan, profil versi skema/grouper, paket immutable, review, ekspor internal, handoff manual, respons pending/unknown/koreksi/resubmit dan rekonsiliasi penerimaan penjamin. Engineering development ini tidak menyatakan koneksi BPJS/VClaim/E-Klaim, eksekusi grouper resmi atau penerimaan klaim mitra telah berjalan.

## Penyiapan pemilik proses

1. Tetapkan PIC casemix, coder, reviewer, kasir dan Finance beserta pemisahan fungsi RS. Baseline teknis memakai admin ber-MFA dengan `claims.read/write/review`; akses fasilitas dan akun/role terkini tetap diperiksa pada setiap mutasi serta replay.
2. Siapkan invoice issued dari charge layanan aktual, penjamin dan alokasi pasien/penjamin yang sah. Kewajiban penjamin sebelum pembayaran harus positif. Pembayaran tidak membentuk ulang harga atau menambah nominal klaim. Invoice draft/void dan charge sintetis bukan bukti pengajuan layanan nyata.

   Jenis penjamin profil harus sama dengan payer_kind dari snapshot historis line invoice dengan alokasi penjamin positif. Klasifikasi penjamin terkini yang dapat diedit tidak menggantikan fakta historis. Owner proof hilang atau pilihan jenis profil berbeda menghentikan pembentukan kasus.
3. Siapkan kode diagnosis/procedure Master dengan sistem kode, versi serta sumber yang disahkan unit. T11 menyimpan pilihan coder beserta snapshot referensi, tanpa menimpa fakta diagnosis/tindakan di RME. Pemilihan kode bukan rekomendasi diagnosis atau mesin coding otomatis.
4. Buat profil penjamin dengan kode/nama, jenis, versi skema, versi grouper, checklist dan petunjuk manual yang eksplisit. `clinical_summary` serta `service_detail` selalu wajib. Tambahkan payer_authorization/grouper_output/supporting_evidence sesuai kebutuhan penjamin/pilot yang disahkan RS.
5. Submit dan approval dilakukan pihak berbeda; reviewer juga berbeda dari editor terakhir dan submitter. Untuk mengubah versi aktif, revise menjadi draft, edit versi/checklist lalu ulangi review. Kasus terdahulu tetap merujuk profil approved yang disnapshot saat kasus dibuat; perubahan versi baru tidak menulis ulang berkas lama.
6. VClaim dan E-Klaim/grouper memiliki tujuan serta konfigurasi terpisah. `vclaim_adapter=disabled|manual_reference` bukan status kepesertaan/SEP terverifikasi. `eklaim_adapter=disabled|manual_handoff` bukan bukti koneksi atau penerimaan Kemenkes. Kredensial, format resmi, uji mitra dan penerimaan RS mengikuti jalur integrasi/pilot.

## SOP membuka dan melengkapi kasus

1. Pilih invoice penjamin dan profil aktif, cocokkan pasien/MRN, kunjungan, identitas kanonis serta versi owner MPI/RME. Satu invoice memiliki satu kasus klaim; pengulangan request/key yang sama mengembalikan hasil tersimpan, bukan kasus baru.
2. Periksa final clinical facts dari owner RME: identitas asal, final document ID/jenis/versi/hash serta fakta diagnosis/procedure yang tersedia. Draft klinis bukan dokumen final untuk paket.
3. Catat diagnosis utama, diagnosis tambahan dan procedure manual berkode. `source_ref` harus menunjuk ID dokumen final dalam konteks kasus. Tepat satu diagnosis utama aktif diperlukan. Koreksi memakai `replaces_id`; penarikan tetap menyimpan coding lama dan alasannya, bukan DELETE.
4. Catat bukti `clinical_summary` dengan ID/hash dokumen final owner. Catat `service_detail` dengan ID/content_hash invoice owner. Kedua jenis ini dicek terhadap sumber aktual. Referensi lain adalah **pernyataan petugas tentang bukti yang ditelaah**, dengan referensi/hash/catatan yang tersimpan; belum otomatis memverifikasi isi berkas privat atau respons mitra.
5. Bila checklist mensyaratkan grouper, catat hasil manual dengan kode grup, nominal, versi skema/grouper serta referensi/hash sumber. Versi harus cocok dengan profil. Sistem belum menjalankan grouper nasional. Paket memakai kewajiban penjamin invoice sebagai claimed_amount; selisih nominal hasil grouper manual tetap terlihat dan membutuhkan konfirmasi reviewer. Rekonsiliasi tarif paket/penjamin yang dibutuhkan dilakukan melalui Billing sebelum berkas disahkan.
6. Periksa deficiencies. Diagnosis utama, dokumen final, checklist, ID/hash bukti serta versi grouper harus lengkap. Status ready menyatakan kelengkapan dokumenter lokal, bukan kelayakan klinis/regulasi, verifikasi SEP atau persetujuan mitra.

## SOP paket, review dan ekspor

1. Bentuk paket setelah deficiencies kosong. Simpan snapshot sumber invoice/identitas/klinis/profil/coding/bukti/grouper, jumlah, revision, parent packet dan hash. Konten tidak diedit setelah dibentuk; perubahan sumber memerlukan koreksi beralasan dan paket baru.
2. Ajukan paket. Reviewer harus berbeda dari pembuat paket, setiap coder aktif, pencatat bukti dan hasil grouper dalam paket. Reviewer memeriksa isi sumber, jumlah penjamin dan selisih grouper bila ada. Persetujuan tidak diperbolehkan bila sumber/hash atau kelengkapan telah berubah.
3. Ekspor reviewed packet melalui endpoint terotorisasi. Format `ALURAYA_MANUAL_CLAIM_PACKET_V1` adalah envelope JSON internal beserta hash; **belum format nasional yang telah diterima aplikasi mitra**. Penggunaan format resmi membutuhkan adapter/mapping dan uji mitra sesuai profil yang disahkan.
4. Ekspor tidak mengubah status menjadi external submitted/accepted/paid. Tidak ada panggilan jaringan mitra, tanda tangan tersertifikasi atau remote acknowledgement yang disimulasikan.

## SOP handoff, unknown dan koreksi

1. Setelah petugas benar-benar melakukan handoff melalui proses manual yang disahkan, catat referensi eksternal, kanal, waktu aktual dan bukti. Satu paket memiliki satu attempt. Sistem mencatat `pending` dan `manual_handoff_recorded` dengan `external_delivery_verified=false`.
2. Referensi eksternal terikat ke kasus/invoice yang sama, sehingga tidak dapat dipakai untuk kasus pasien lain. Koreksi paket boleh mempertahankan referensi kasus eksternal yang sama dan membuat attempt baru; versi serta payload sebelumnya tetap ada.
3. Catat respons `pending`, `unknown`, `rejected` atau `accepted` dengan referensi/hash/waktu sumber. Untuk unknown akibat timeout, bukti dapat berupa jejak operasional timeout; jangan mengarang respons atau remote acknowledgement. Nominal accepted positif tidak boleh melampaui paket.
4. Respons mula-mula proposed. Reviewer berbeda dari pencatat respons dan pengirim manual menyetujui receipt sebelum status kasus berubah. Persetujuan respons tidak membuat kuitansi, tidak mengubah piutang dan tidak berarti uang telah diterima.
5. Kasus pending/unknown tidak di-reset untuk mencoba kirim ulang tanpa mengetahui hasil. Rekonsiliasi bukti dan catat respons terbaru; rejected yang telah direview dapat memasuki koreksi beralasan, dengan parent packet dan attempt sebelumnya tetap tersimpan.
6. Koreksi memulai draft dan membuat paket revisi baru, lalu coding/bukti/review/handoff yang relevan diulang. Hasil mitra yang benar-benar diterima tetap merupakan fakta tentang paket yang dikirim, walaupun invoice kemudian dikreditkan; penyelesaian finansial diperiksa terpisah.

## SOP settlement penjamin

1. Kasir mencatat penerimaan penjamin melalui Billing sesuai bukti uang dan kontrol kas/provider. Receipt pasien tidak dapat dipakai sebagai settlement penjamin.
2. Reconcile klaim hanya sesudah accepted. Owner Billing harus membuktikan receipt penjamin confirmed, nominal bersih setelah refund sama dengan accepted_amount, dan konten invoice masih sesuai paket. Tindakan ini tidak menciptakan uang atau jurnal posted.
3. Accepted parsial dapat menyisakan piutang invoice. `accepted_variance` dan `payer_ar_remaining` memperlihatkan selisih; tidak ada penghapusan piutang otomatis.
4. `stored_status=paid` menyimpan rekonsiliasi historis. Setiap pembacaan menghitung status efektif dari owner penerimaan terkini. Refund atau perubahan konten invoice dapat menampilkan `status=accepted` dan `settlement_status=reconciliation_required`; owner tak tersedia memberi unknown/attention. Snapshot lama tidak diperlakukan sebagai bukti uang terkini.
5. Replay reconcile memeriksa kembali receipt aktual. Kasus historis paid hanya dapat dibuka untuk koreksi bila bukti invoice/settlement memang berubah; reset tanpa perubahan ditolak. Alasan, paket dan review baru diperlukan, dengan histori settlement lama dipertahankan.

## Transaksi dan batas

Lock global EMR → Pharmacy dispensing → Supply → Diagnostics → Billing → Claims mendahului MPI dan source ledger. Idempotency key, versi optimistis, role/fasilitas, bukti identitas dan referensi owner diperiksa dalam transaksi yang sama. Error histori/audit/outbox/receipt request membatalkan perubahan bisnis serta referensi MPI bersama. Audit/outbox umum berisi metadata ID/jenis/versi; narasi dokumen, nama pasien dan bukti bebas disimpan pada boundary privat.

Setiap kasus dibatasi100 coding/bukti aktif; detail histori merupakan tampilan terbatas500 baris per koleksi pada baseline. Ledger serta paket lama tetap disimpan. Lookup/master/volume, definisi checklist resmi, pemisahan profesi, format mitra, masa berlaku dokumen, real grouper, retensi, beban dan recovery tetap merupakan gate penerimaan RS/T12 dan integrasi berikutnya.

## Reproduksi dan bukti engineering

Gunakan `make test-db` lalu Go PostgreSQL/race pada database `_test` terpisah. Jangan menggunakan data nyata, seed akun default atau reset database existing. Test package memakai Identity dan MPI aktual; owner invoice/clinical/settlement adalah callback terkontrol yang mewajibkan caller transaction. Suite HTTP root menguji komposisi owner sebenarnya.

Run `TestClaimsMoneyAndCanonicalHash|TestClaimsIntegration` pada schema28 lulus9,761 detik, dengan6 kelompok workflow: concurrent acceptance/scope/jenis penjamin/deficiencies/review/immutable packet; unknown/correction/resubmit/settlement/refund attention; payment version stabil versus content credit berubah; rollback audit/outbox/request; identitas asal invoice alias dan klinis kanonis memakai resolver MPI sebenarnya tanpa menimpa ID historis; serta draft edit/revisi skema dan pemisahan editor/reviewer dengan snapshot kasus lama tetap. Log: `work/t11-claims-pg.log`.

OpenAPI `contracts/openapi/t11-claims.yaml`:22path,24operasi,258 local refs terurai dan operation ID unik. Struktur JSON sah sebagai YAML; validasi referensi bukan sertifikasi kesesuaian nasional atau bukti setiap respons runtime telah diuji terhadap JSON Schema.
