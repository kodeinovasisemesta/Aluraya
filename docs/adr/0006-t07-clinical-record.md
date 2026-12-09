# ADR-0006 — Konteks klinis, dokumen RME, consent dan order

Tanggal: 24 November 2026. Scope: T07 development dengan data sintetis. Status: implementasi engineering untuk ditelaah tim klinis/rekam medis RS; belum penerimaan operasional atau validasi tata laksana pasien nyata.

## Pemilik data dan kontrak

EMR memiliki dokumen klinis, review alergi/masalah, consent klinis, order/e-resep, task permintaan serta penerimaan/acknowledgement hasil kritis. Frontdesk memiliki encounter administratif; MPI memiliki identitas; People memiliki staf/penugasan/credential/privilege; Master dan Pharmacy memiliki referensi klinis; Governance memiliki template terbit. Konsumen memakai API pemilik, bukan menulis tabel domain lain.

Stack tetap Next.js + Chakra UI, Go + GORM dan PostgreSQL dalam modular monolith. Migration18 memuat inti RME dan migration19 memuat order/task/critical. Root composition memasang resolver dan middleware. Next proxy mempunyai allowlist EMR serta metode PUT untuk review keselamatan; endpoint backend tetap memeriksa sesi, izin, trusted Origin, CSRF dan konteks klinis.

```mermaid
flowchart LR
  UI[Workspace RME + bar identitas] --> Guard[Sesi + permission + konteks pasien]
  FD[Frontdesk: encounter / dokter snapshot] --> Guard
  People[People: binding akun / privilege saat ini] --> Guard
  MPI[MPI: identitas / alias / reference-use] --> Guard
  Guard --> Record[Draft → final / addendum]
  Guard --> Safety[Review alergi dan masalah]
  Guard --> Consent[Consent + template / bukti lokal]
  Guard --> Order[Typed order / e-resep]
  Ref[Master / Pharmacy / Governance owner API] --> Record
  Ref --> Consent
  Ref --> Order
  Order --> Pending[Task pending domain tujuan]
  Record --> Outbox[Outbox metadata atomik]
  Order --> Outbox
  Consumer[Diagnostics / Pharmacy / Care berikutnya] -. kontrak internal .-> Pending
```

## Otorisasi klinis dan konteks pasien

Permission `emr.read`, `emr.write`, `emr.finalize`, `emr.consent`, `emr.export`, `emr.order` dan `emr.critical.ack` tersedia pada role clinician/admin sebagai kandidat izin. Setiap pembacaan, ekspor, mutasi dan replay tetap memerlukan hubungan dokter penanggung jawab encounter serta qualification People yang masih berlaku. Role admin sendiri tidak membuka seluruh RME. Viewer tidak mendapat izin EMR. Break-glass platform T02 tetap probe sintetis dan tidak membuka catatan klinis nyata.

Frontdesk API mengembalikan UUID encounter, pasien asli/kanonis, unit, staf dokter, akun dokter dan kode tindakan sesi dari snapshot registrasi. People memeriksa akun aktif, binding akun ke staf dokter saat ini, unit/penugasan aktif dan credential/privilege yang disetujui pada waktu server. Perubahan binding, penonaktifan atau revoke menolak request berikutnya. Order tindakan juga memerlukan privilege untuk kode tindakan sebenarnya; privilege konsultasi sesi tidak memberikan seluruh tindakan.

Worklist mula-mula dibatasi akun dokter pada snapshot Frontdesk, kemudian setiap baris diotorisasi ulang sebelum ditampilkan. Dokter yang belum memenuhi hubungan/qualification tidak memperoleh daftar identitas klinis bebas. History pasien dibaca melalui encounter terotorisasi, dalam fasilitas yang sama serta kelompok alias MPI yang diketahui pemilik identitas.

Semua mutasi membawa encounter ID, patient ID, versi pasien kanonis, versi encounter dan konfirmasi identitas eksplisit. ID pasien harus sesuai pasien asli atau kanonis kunjungan. Salah konteks/versi ditolak. Bar identitas selalu menampilkan nama, MRN, DOB bila diketahui, identitas asal/kanonis serta kunjungan. UI memberi peringatan perubahan belum tersimpan saat berganti halaman/tab; pembaruan konteks mereset formulir terkait agar data pasien lama tidak dipakai diam-diam.

Pencatatan reference-use MPI, resolusi, snapshot, data EMR, histori, audit dan outbox berada dalam transaksi yang sama. Semua error membatalkan transaksi. Mutasi EMR terserialisasi melalui lock fasilitas pada baseline; belum benchmark kapasitas produksi. Key idempotensi stabil di-scope fasilitas/actor/operasi, memeriksa hash payload dan menyimpan hasil sukses immutable. Replay tetap memeriksa otorisasi saat ini sebelum mengembalikan hasil historis.

Encounter administratif completed tidak otomatis menutup hak pencatatan klinis/addendum; status administratif, dokumentasi klinis dan finansial berbeda. Encounter cancelled hanya menyediakan pembacaan riwayat sesuai otorisasi, tanpa catatan baru. Order baru/submission memerlukan encounter registered. Kebijakan time-window dokumentasi, co-sign dan pembagian profesi diperluas setelah keputusan RS; T07 awal berfokus pada dokter penanggung jawab, belum workspace keperawatan penuh.

## Draft, finalisasi dan addendum

Jenis dokumen awal: assessment, SOAP, discharge summary, instructions dan medical letter. Asesmen/SOAP serta ringkasan/surat ditulis petugas, bukan diagnosis atau tata laksana yang dihasilkan otomatis. Diagnosis terstruktur memakai kode Master aktif, sumber dan versinya. Vital sign mempunyai kode, nilai string desimal finite maksimal empat pecahan, satuan eksplisit, waktu kejadian dan atribusi penulis.

Validasi satuan dan struktur tidak merupakan interpretasi medis. Tidak ada ambang abnormal, dosis atau saran terapi otomatis. Waktu kejadian dipisahkan dari waktu pencatatan; waktu lebih dari lima menit di masa depan ditolak. Acuan terminologi/kode nyata harus ditinjau dan disahkan pemilik master RS. Kode sintetis tidak dianggap ICD/terminologi resmi.

Draft disimpan di server dengan optimistic version dan histori. Penulis draft saja dapat menyunting/finalisasi; dua edit versi sama menghasilkan satu pemenang. Isi wajib bergantung jenis dokumen dan diperiksa saat finalisasi. Versi final dikunci oleh guard database, menyimpan snapshot konteks/pasien/penulis, waktu, actor dan SHA-256 evidence.

Evidence memakai canonical JSON dengan key terurut dan angka dipertahankan, sehingga hash dapat dihitung ulang setelah JSONB roundtrip. Metode `authenticated_local_attestation` mencatat tindakan akun terautentikasi. Ini bukan adapter TTE tersertifikasi, tanda tangan pasien kriptografis atau bukti kepatuhan operasional yang sudah diterima. Pemilihan provider/PSrE serta validasi sertifikat mengikuti jalur I06.

Koreksi dokumen final membuat addendum berupa dokumen baru dengan referensi dan alasan. Dokumen lama, hash serta evidence tidak ditimpa. Ekspor final tersedia sebagai JSON/Markdown attachment terotorisasi setiap request dengan private/no-store dan audit; ekspor staf belum menjadi release ke portal/pasien. Penyerahan salinan kepada penerima memerlukan workflow publikasi/release pada tahap terkait.

## Alergi, masalah dan consent

Review alergi membedakan unknown, reviewed_none dan present. Kosong tidak berarti tidak ada alergi. Masalah memakai diagnosis aktif/resolved, sumber, waktu dan penulis. Review berversi per kunjungan menyimpan histori; riwayat pasien yang diizinkan terlihat untuk direkonsiliasi, tanpa carry-forward otomatis yang mengklaim pemeriksaan sudah dilakukan.

E-resep memerlukan versi review alergi terkini dan konfirmasi dokter. Unknown, temuan alergi sekarang, riwayat positif atau kecocokan kode obat memerlukan alasan telaah eksplisit. Pemeriksaan kode tepat dan riwayat ini belum merupakan mesin interaksi, pemetaan kandungan, clinical decision support atau verifikasi farmasi. Telaah farmasi lengkap menyusul T10.

Consent menyimpan tindakan, keputusan granted/refused, penandatangan pasien/wakil, hubungan serta sumber kewenangan wakil, referensi bukti lokal, waktu keputusan dan snapshot template Governance terbit yang masih berlaku. Snapshot template diverifikasi hash oleh pemiliknya. Hubungan keluarga MPI tidak otomatis memberi consent klinis, akun portal atau izin release informasi.

Consent dapat dicabut dengan alasan dan versi; bukti semula tetap tersimpan. Submission order tindakan memerlukan consent granted yang sesuai pasien/encounter/tindakan, belum dicabut. Formulir/bukti lokal yang direkam petugas tidak mengklaim verifikasi keaslian berkas eksternal atau tanda tangan elektronik pasien. Kebijakan kapasitas pemberi keputusan, tindakan yang memerlukan consent dan SOP pengecualian medis tetap perlu penerimaan RS.

## Typed order, e-resep dan domain pelaksana

Jenis order awal: procedure, consultation, lab, radiology dan prescription. Kode memakai katalog aktif; konsultasi mengacu unit aktif. Lookup klinis tidak memakai revisi retired hanya karena revisi itu masih sah untuk harga historis. Snapshot source memuat kode/sistem/versi dan metadata relevan. E-resep mempertahankan kode obat, sediaan/kekuatan, satuan dasar/dispensing serta konversi sumber enam pecahan.

Dosis, satuan dosis, rute, frekuensi, durasi, quantity dan instruksi diisi dokter secara eksplisit. Sistem tidak menghitung dosis atau mengubah dispensing menjadi pemberian obat. Nilai transaksi memakai string desimal, bukan binary float. Metadata konversi adalah provenance, bukan kalkulator terapi.

Draft order dapat disunting penulis dengan versi. Submission mengulang pemeriksaan sumber aktif, qualification, consent dan review alergi, kemudian mengunci isi dan membuat tepat satu task pending serta satu event outbox. Order belum berarti performed, obat diserahkan atau obat diberikan; tidak ada stok, charge atau receipt yang dibuat pada T07.

Pembatalan sebelum domain tujuan menerima task membutuhkan alasan dan mempertahankan histori. Order yang sudah diterima/dikerjakan tidak dihapus atau dibatalkan diam-diam; koreksi dicatat sebagai permintaan pending dengan alasan. Source domain/key/revision pada recorder internal bersifat idempotent dan key tetap terikat pada satu task/order lintas revisi.

`emr/api.TaskRecorder` disiapkan untuk Diagnostics, Pharmacy dan Care berikutnya dengan transaksi pemilik sumber. Caller harus membuktikan dan mengotorisasi kejadian domainnya; label source dari klien bukan bukti pelaksanaan. Tidak ada endpoint HTTP publik untuk mengisi hasil, menandai obat diserahkan atau menyelesaikan task.

## Hasil kritis dan outbox

`emr/api.CriticalRecorder` menerima referensi sumber/revisi, waktu kejadian dan ringkasan dari modul penunjang terverifikasi di transaksi yang sama. Penerimaan sistem, permintaan eskalasi dan acknowledgement dokter adalah kejadian terpisah dengan actor/waktu/histori. Acknowledgement memerlukan hubungan dan privilege dokter yang masih sah; pencatatan eskalasi belum merupakan bukti pesan eksternal sampai/dibaca penerima.

Tidak ada hasil kritis nyata atau simulasi ingestion melalui endpoint publik T07. Kontrak internal diuji memakai fixture sintetis. Adapter notifikasi, pengiriman ulang, penerima eskalasi dan bukti delivery mengikuti integrasi/domain penunjang berikutnya.

Finalisasi/order/task/critical memakai outbox transaksi dengan whitelist metadata ID objek/encounter, versi, status/kind dan hash. Narasi, nama/MRN, patient UUID, regimen resep dan ringkasan hasil kritis tidak disalin ke payload event. Metadata tetap diproteksi sebagai data aplikasi; bukan feed publik. Consumer EMR belum didaftarkan untuk pengiriman eksternal, sehingga event tetap pending dan worker tidak berpura-pura menandainya delivered.

## Bukti dan gate berikutnya

SOP dan provenance tes ada di `docs/uat/t07.md`; checklist penyiapan klinis di `docs/import-templates/README-EMR.md`. Hasil engineering mencakup PostgreSQL/race, edit paralel, salah pasien/versi, hak dokter/revoke, imutabilitas final/addendum, source replay, rollback seluruh transaksi, ekspor terotorisasi serta UI sintetis setelah review.

T08 menambahkan ledger stok; T09/T10 menghubungkan pelaksanaan penunjang/farmasi ke order yang sudah ada. Clinical pathway, eMAR dan rekonsiliasi layanan lengkap mengikuti T14. Tidak ada task pending yang dianggap sebagai bukti seluruh alur klinis pilot telah diterima RS.
