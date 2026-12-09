# Penyiapan pilot casemix/klaim awal T11

Tanggal:1 Desember2026. Dokumen ini menyiapkan data dan penerimaan proses manual lokal; belum bulk importer, mapping format nasional atau koneksi BPJS/E-Klaim/grouper aktif.

Siapkan tim casemix, coder dan reviewer dengan matriks akses serta pemisahan tugas RS. Baseline memakai admin ber-MFA; reviewer berbeda dari pembuat/editor/submitter konfigurasi dan dari seluruh pencatat isi paket. Konfirmasikan jalur eskalasi untuk dokumen tak lengkap, unknown, perubahan klinis/invoice, hasil ditolak dan selisih pembayaran.

| Data/proses | Sumber yang harus diterima pemilik RS |
| --- | --- |
| Pasien dan kunjungan | MPI kanonis, hubungan identitas asal, versi serta bukti konfirmasi; satu invoice/kunjungan yang relevan |
| Invoice/penjamin | Charge layanan aktual, paket dan alokasi pasien/penjamin; issued, liability penjamin positif serta mapping Finance sah. Jenis profil cocok snapshot payer_kind historis invoice, bukan master terkini yang telah diedit |
| Coding | Katalog diagnosis/procedure, sistem dan versi kode; petugas menafsirkan dokumen klinis final, bukan engine diagnosis otomatis |
| Profil | Kode/nama/jenis penjamin, versi skema/grouper, checklist serta petunjuk; dua pihak menyetujui dan revisi lama dipertahankan |
| Bukti klinis | Final document ID/jenis/versi/hash dari RME; draft tidak diterima untuk clinical_summary |
| Bukti layanan | ID/content_hash invoice owner yang membekukan lines dan approved credits/void, tanpa menstale paket hanya karena pembayaran |
| Referensi tambahan | Payer authorization/grouper/supporting evidence sesuai kontrak; hash/reference operator-attested, bukan verifikasi berkas/mitra otomatis |
| Grouper | Hasil manual bersumber dengan versi tepat; aturan tarif/paket dan selisih terhadap invoice ditelaah reviewer |
| Handoff | Proses manual resmi, kanal/ref/waktu aktual, identitas pengirim; ekspor envelope Aluraya belum membuktikan format/acknowledgement mitra |
| Respons | Referensi/hash/waktu/nominal sumber, reviewer independen; unknown tidak boleh ditutup dengan asumsi sukses/gagal |
| Settlement | Receipt penjamin Billing yang confirmed netrefund, jumlah accepted dan selisih AR; tidak memakai receipt pasien atau menambah uang dari status respons |

Urutan dry-run: buat profil draft → submit/approve → buka invoice penjamin → buat kasus → catat coding serta dokumen → catat hasil grouper bila diwajibkan → periksa deficiencies → bentuk paket → submit/review → ekspor internal → catat handoff aktual → proposal dan review respons → koreksi/resubmit jika ditolak → penerimaan penjamin di Billing → reconcile klaim.

Jalankan kasus negatif: salah pasien/fasilitas/versi; invoice draft/void; primary diagnosis ganda; source_ref/hash final salah; checklist/grouper versi kurang; self-review; perubahan source sesudah paket; klik ulang/replay berubah; external reference lintas kasus; unknown lalu retry; correction tanpa hasil; accepted tanpa receipt; receipt pasien; accepted parsial/AR sisa; refund sesudah paid; perubahan invoice serta rollback audit/outbox/request.

VClaim serta E-Klaim/grouper harus dipisahkan dalam rencana integrasi. Konfigurasi manual_reference/manual_handoff belum memberikan izin API atau kredensial mitra. Pilih versi/skema dari sumber resmi dan kontrak RS yang berlaku, uji sandbox/perangkat yang disepakati, serta terima mapping dan respons bersama PIC mitra sebelum pengiriman otomatis. Jangan mengaktifkan data contoh sebagai master/klaim resmi.

Tidak ada penetapan kausalitas klinis, rekomendasi kode/dosis, TTE, auto writeoff, posted GL atau pengiriman eksternal yang diterima hanya karena engineering ini selesai. Penerimaan Finance/casemix, format, kapasitas, retensi serta SOP operasional tetap dicatat pada matriks pilot T12. Acuan: `docs/uat/t11-claims.md`, kontrak OpenAPI T11 dan status implementasi.
