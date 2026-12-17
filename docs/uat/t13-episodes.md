# T13 — SOP episode IGD dan permintaan rawat inap

Tanggal: 1 Desember 2026. Lingkup: engineering episode administratif yang terhubung RME, MPI serta ADT bed. Penerimaan protokol triase, kewenangan petugas, prosedur layanan dan aktivasi unit tetap menjadi gate RS. T13 sendiri belum menyediakan keperawatan/eMAR T14 atau dukungan Operations T17.

## Registrasi IGD dan identitas sementara

1. Cari pasien melalui MPI dan cocokkan pengenal yang tersedia. Jika identitas belum diketahui, buat identitas sementara sesuai workflow MPI; NIK, tanggal lahir, penjamin dan pembayaran bukan syarat untuk mencatat episode IGD.
2. Pilih unit, dokter penanggung jawab tertaut akun dan tindakan pelayanan yang masih mempunyai assignment/credential/privilege aktif. Catat waktu registrasi aktual, alasan dan referensi sumber.
3. Episode IGD membuat encounter kanonis dengan ID yang sama. Tidak ada booking, kuota atau jadwal fiktif. Snapshot awal pasien/unit/dokter dipertahankan; versi konteks saat ini dipakai sebelum mutasi berikutnya.
4. Akses RME tetap memerlukan dokter yang ditugaskan saat ini. Akun administrasi tanpa hubungan dokter tidak dapat menulis triase atau outcome klinis.

Uji pula [cara bayar, konfirmasi tertunda dan kelas saat transfer](../SOP-ALUR-PELAYANAN-ALURAYA.md#cara-bayar-igd-dan-rawat-inap--15-desember-2026). Episode lama tanpa pilihan penjamin dapat dilengkapi dengan bukti. Biaya tindakan dan kamar menunggu konfirmasi itu.

## Triase dari sumber RME final

1. Dokter berwenang memakai template/protokol triase published yang disahkan RS. Catat assessment serta kategori sesuai protokol tersebut pada RME; sistem tidak menghitung atau menentukan prioritas klinis secara otomatis.
2. Finalisasi assessment dengan bukti protokol/hash/kategori, kemudian tautkan `final_document_id` pada episode. Dokumen draft, pasien/encounter berbeda, protokol atau kewenangan yang tidak sesuai ditolak oleh owner RME.
3. Frontdesk hanya menyimpan referensi dokumen/hash dan metadata minimum. Isi assessment tetap milik RME; audit/outbox umum tidak menyalin narasi klinis atau bukti bebas.

## Permintaan admission dan hubungan sumber

1. Buat episode inpatient untuk permintaan rawat inap. Bila berasal dari rawat jalan/IGD, tautkan encounter sumber dengan pasien atau kelompok alias MPI yang sama.
2. Permintaan mulai berstatus waiting. Gunakan workflow ADT untuk pilihan bed, reservasi/expiry dan penempatan; status waiting tidak berarti pasien sudah menempati bed.
3. Dua permintaan inap aktif bagi pasien/alias yang sama ditolak. Salah pasien, versi MPI lama, referensi sumber berbeda dan retry dengan isi berubah juga ditolak.
4. Penempatan dan transfer memperbarui unit/kelas/dokter konteks saat ini secara atomik bersama ADT. Snapshot registrasi dan catatan klinis lama tidak ditulis ulang. Dokter lama kehilangan kewenangan saat ini setelah transfer; dokter tujuan tetap harus memenuhi kewenangan aktif.

## Disposition, keluar fisik dan administrasi

1. Dokter penanggung jawab menyusun dokumen final RME dengan outcome terstruktur, waktu kejadian dan tujuan bila relevan. Frontdesk memeriksa source proof melalui owner RME sebelum mencatat discharged, referred, deceased atau admitted.
2. Referred membutuhkan tujuan yang tepat sama dengan bukti final. Admitted hanya untuk IGD: tujuan adalah ID episode inpatient aktif yang berasal dari IGD tersebut, pasien/alias sama dan mempunyai bukti penempatan ADT. Permintaan menunggu belum menjadi admitted. Keputusan medis dapat mendahului penempatan fisik, tetapi sumber dan urutan registrasi tetap harus dapat ditelusuri.
3. Outcome klinis tidak otomatis menyatakan pasien sudah keluar fisik, administrasi selesai atau biaya telah dibayar. Kewajiban keuangan bukan syarat untuk mencatat outcome atau keluar fisik.
4. Untuk IGD/permintaan tanpa penempatan, gunakan keluar fisik setelah keputusan klinis. Sistem memeriksa tidak ada reservasi/penempatan bed yang tertinggal. Untuk pasien yang menempati bed, keluar fisik melalui ADT agar interval okupansi dan status cleaning diperbarui bersama.
5. Setelah keluar fisik, petugas menyelesaikan administrasi dengan alasan/bukti. Tagihan, piutang, refund dan klaim ditangani owner Revenue/Finance tersendiri.

## Konsistensi dan batas

Setiap mutasi memakai versi, konfirmasi identitas serta key idempotensi stabil. Replay tetap memeriksa akun dan relasi dokter/identitas saat ini. Prefix lock bersama diperoleh sebelum MPI. Error owner, audit/history/outbox atau caller membatalkan seluruh efek pada transaksi yang sama.

Permintaan dan histori bersifat append-only; identitas/sumber awal serta outcome final tidak diubah lewat SQL runtime. Rute administratif rawat jalan lama menolak episode IGD/inap agar tidak melewati workflow ini. Daftar berhalaman; detail dibatasi500 histori/receipt dan kelebihan dihentikan secara eksplisit.

## Bukti engineering

Pemeriksaan PostgreSQL/race memakai database `_test` terpisah, MPI dan IAM aktual, dengan callback People/clinical owner terkontrol yang memeriksa caller transaction. Source klinis pada package test adalah row RME final sintetis; penerapan protokol/hash/kewenangan owner RME secara penuh dibuktikan oleh pengujian HTTP komposisi root.

Run akhir pada schema34 lulus7 kelompok dalam2.071detik (`work/t13-episodes-pg.log`): registrasi sementara tanpa booking, source/retry/scope, admission alias/concurrency, triage source/current authority/rollback, transfer/current doctor/worklist dan histori asal, outcome/keluar/admin terpisah, handoff admitted ke episode inap aktif serta SQL immutability/caller rollback/inactive replay. Handoff memeriksa child menunggu atau tanpa bukti placement ditolak, tujuan RME harus cocok, keputusan medis sebelum penempatan fisik tetap tersimpan, dan keluar IGD tidak menutup episode inap. MPI/IAM aktual; proof klinis/qualification/placement pada package test terkontrol. `go vet` Frontdesk/app lulus (`work/t13-episodes-vet.log`). Migration31 tidak diubah setelah applied; disposition admitted memakai tambahan34.

Kontrak `contracts/openapi/t13-episodes.yaml` tervalidasi8path,9operasi,87localrefs dan16schema. Kontrak bed/ADT terpisah; dokumen ini tidak menyatakan pasien, protokol atau layanan nyata RS telah diterima.
