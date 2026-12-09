# T07 — Penyiapan pilot RME, consent dan order

Dokumen ini adalah checklist penyiapan dan penelaahan, bukan bulk importer atau dataset rekam medis. T07 tidak menyediakan unggah CSV dokumen klinis, resep, consent, allergy review atau hasil kritis. Masukkan catatan melalui layar/API klinis terotorisasi agar konteks pasien, encounter, penulis, versi, MPI reference-use, audit dan outbox tercatat dalam satu transaksi.

Seluruh nama/kode contoh `SYN_*` di bawah merupakan simulasi. Tidak ada dosis terapi atau obat nyata yang direkomendasikan. Penetapan formularium, tindakan, terminologi, unit, role profesi, template dan SOP harus ditelaah pemilik proses RS sebelum operasional.

## Urutan penyiapan

1. **Master dan People:** siapkan fasilitas/unit, kode tindakan sesi, staf dokter tertaut akun, penugasan, credential dan privilege yang aktif. Persetujuan tetap oleh reviewer berbeda. Privilege sesi tidak otomatis memberi hak mengorder tindakan lain; order tindakan memeriksa privilege untuk kode yang benar.
2. **Katalog klinis:** siapkan diagnosis, tindakan dan pemeriksaan dengan code system/version serta tanggal efektif. Gunakan template master T03 untuk persiapan. Nama bebas tidak menggantikan kode dalam diagnosis/order terstruktur. Jangan menandai kode contoh sebagai ICD atau terminologi resmi.
3. **Formularium Pharmacy:** item harus aktif, berkode, memiliki sediaan, kekuatan, satuan dasar/dispensing dan faktor konversi. Konversi sumber enam angka pecahan dipertahankan sebagai metadata; order tidak otomatis menghitung dosis, mengonversi pemberian, mengurangi stok atau membentuk charge.
4. **Template consent:** siapkan template klinis Governance terbit yang masih berlaku. Keputusan consent menyimpan ID/versi/snapshot template, tindakan, pihak pemberi keputusan, sumber kewenangan bila wakil dan referensi bukti lokal. Hubungan keluarga MPI tidak otomatis menjadi consent atau izin portal.
5. **MPI dan Frontdesk:** pilih identitas asli/kanonis yang telah diperiksa dan buat encounter administratif rawat jalan T06. Dokter penanggung jawab harus sesuai snapshot kunjungan dan masih berwenang saat membuka/menulis RME. Role admin saja tidak membuka seluruh RME.
6. **Telaah alergi/masalah:** rekonsiliasi riwayat yang diizinkan dengan sumber/waktu/penulis. Bedakan `unknown`, `reviewed_none` dan `present`; kosong tidak berarti tidak ada alergi. Review baru tidak menghapus versi lama. Problem memakai kode diagnosis aktif dengan status aktif/resolved.
7. **Dokumen:** susun draft server-side, periksa konteks pasien/kunjungan dan versi, lalu finalisasi. Dokumen final dikunci dengan hash dan attestation akun terautentikasi; ini belum TTE tersertifikasi. Koreksi memakai addendum baru dengan alasan, tanpa menimpa dokumen asal.
8. **Order/e-resep:** pilih kode dari referensi aktif dalam workspace terotorisasi; masukkan prioritas, instruksi, quantity dan waktu. Resep memerlukan semua arahan dosis/rute/frekuensi/durasi dari dokter serta telaah alergi eksplisit yang versinya masih sesuai. Consent tindakan harus cocok dan masih granted saat submit.

## Contoh format transport sintetis

Nominal dosis dan quantity adalah **string desimal**, tanpa pemisah ribuan/exponent dan maksimal empat angka pecahan. Contoh nilai format `"0.1250"` atau `"2.5000"` hanya menguji presisi parser; angka tersebut tidak mempunyai makna regimen klinis. Gunakan kode `SYN_DRUG` dengan sediaan/kekuatan `SYNTHETIC/SIMULATION` dalam fixture terisolasi, bukan item obat nyata.

| Field | Sumber dan pemeriksaan |
| --- | --- |
| `encounter_id` | Encounter administratif T06 yang benar; jangan menyalin dari pasien lain |
| `patient_id`, `patient_version` | Identitas asli/current canonical serta versi terbaru dari context bar |
| `encounter_version` | Versi encounter terbaru; perubahan konteks memerlukan muat ulang/konfirmasi |
| `identity_confirmed` | Konfirmasi eksplisit petugas sesudah membandingkan pengenal |
| `idempotency_key` | Key stabil per aksi/payload sampai hasil diketahui; jangan diganti setiap retry |
| `code` | Kode Master/Pharmacy aktif, atau UUID unit tujuan untuk consultation |
| `quantity` | Jumlah yang diputuskan dokter; string desimal positif, bukan hasil tebakan sistem |
| `prescription.dose_unit/route/frequency/duration` | Arahan eksplisit dokter, tanpa default dosis atau rekomendasi terapi |
| `prescription.quantity_unit` | Harus sama dengan `dispense_unit` sumber formularium |
| `allergy_review_version/confirmed/reason` | Review kunjungan yang masih sesuai; status unknown/present, kecocokan kode atau riwayat positif memerlukan alasan telaah |
| `consent_id` | Keputusan granted untuk encounter/tindakan yang sama dan belum dicabut |

## Batas task dan hasil kritis

Submit order membentuk satu task `pending` dan event outbox berisi ID/versi/status minimum. Ordered tidak sama dengan performed, dispensed atau administered. Tidak ada endpoint HTTP T07 untuk berpura-pura menyelesaikan layanan penunjang/farmasi; modul sumber mendatang memakai `emr/api.TaskRecorder` dengan transaksi dan bukti sumbernya sendiri.

Hasil kritis hanya masuk lewat kontrak internal Diagnostics yang tervalidasi, pada task penunjang yang sudah diterima/dimulai/selesai. `occurred_at`, `received_at` dan acknowledgement dokter dipisahkan. Eskalasi merupakan catatan permintaan/tindak lanjut eksplisit; bukan bukti pesan terkirim. T07 tidak mengklaim konektor penunjang atau pengiriman notifikasi sudah aktif.

## Bukti yang disiapkan pemilik proses

- Daftar kode/unit/formularium aktif beserta sumber/versi dan PIC penelaah.
- Matriks dokter/unit/tindakan dan masa berlaku credential/privilege.
- Template dan SOP consent, sumber kewenangan wakil, cara mencatat refusal/revocation serta bukti lokal.
- SOP rekonsiliasi alergi, penggunaan riwayat, addendum dan ekspor dokumen yang diizinkan.
- SOP source key/idempotency serta status penerimaan task untuk implementasi Diagnostics/Pharmacy berikutnya.
- UAT pasien salah, dokter lain, privilege dicabut, versi berubah, retry, final immutable, addendum, consent ditolak/dicabut dan hasil kritis.

Kontrak T07: `contracts/openapi/t07-core.yaml` dan `t07-orders.yaml`. Keputusan serta hasil pengujian akhir mengikuti ADR/SOP/status implementasi proyek; checklist ini sendiri tidak menyatakan penerimaan operasional RS.
