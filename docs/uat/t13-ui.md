# T13 — Panduan layar IGD, admisi dan pengelolaan bed

Tanggal: 1 Desember 2026, Asia/Jakarta. Lingkup: frontend development dengan sumber API aktual. Dokumen ini merupakan panduan penggunaan dan UAT engineering. Persetujuan protokol triase, kompetensi petugas, tata kerja admisi dan housekeeping tetap melalui pemilik proses RS.

## Ruang kerja dan akses

| Layar | Isi | Akses |
| --- | --- | --- |
| `/acute` | Worklist episode, registrasi IGD dan permintaan rawat inap | `episodes.read`; registrasi `episodes.write` |
| `/acute/episodes/{id}` | Identitas aktif, sumber klinis final, riwayat, tahap klinis/fisik/administratif | `episodes.read`; klinis `episodes.clinical` dengan hubungan dokter penanggung jawab aktif; administrasi `episodes.review` |
| `/beds` | Bed board, admisi, reservasi, penempatan, transfer, keluar fisik, kebijakan dan charge kamar | `adt.read`; operasi `adt.write`; pemeriksaan kesiapan/penerimaan/persetujuan `adt.review` |
| `/emr/encounters/{id}` | Dokumen RME milik dokter yang berwenang, sunting draft dan finalisasi | Izin RME dan hubungan pelayanan yang diperiksa server |

Akun administrasi memakai MFA. Dokter hanya menilai episode yang menjadi tanggung jawabnya saat ini. Referensi minimum pada episode tidak membuka narasi RME kepada petugas administrasi. Perubahan unit/dokter melalui penerimaan transfer memengaruhi hubungan pelayanan terkini; sumber historis tetap tersimpan.

Daftar memakai pagination dan sumber API. Pemilih referensi memuat paling banyak 100 sumber aktif; pencarian episode juga menerima UUID yang diperiksa server. Tidak ada pasien, bed terisi, statistik, protokol medis atau transaksi rekaan yang dipasang ke database utama.

## Persiapan

1. Siapkan MPI serta kandidat pasien; unit/ruang/bed dan kelas layanan aktif pada Master; dokter aktif dengan penugasan, credential dan privilege yang berlaku pada unit/tindakan tujuan.
2. Publikasikan protokol triase RS melalui Governance sebagai `clinical_template` yang berlaku. Body JSON harus berisi `purpose: "emergency_triage"` dan daftar `levels` dengan `code` serta `label`. Daftar tingkat berasal dari dokumen tersebut, tanpa tingkat atau algoritme bawaan aplikasi. Ambang penanda tanda bahaya bersifat opsional pada objek `danger_thresholds` di protokol yang sama; lihat [panduan ambang triase](../PANDUAN-AMBANG-TRIASE.md).
3. Untuk biaya kamar, siapkan tarif kamar yang cocok dengan kode ruang, kelas dan waktu pelayanan serta kebijakan satuan yang disetujui pemeriksa independen. Penjamin dan kontrak opsional harus dipilih sebagai pasangan yang sah.
4. Cocokkan zona waktu seluruh kejadian. Form menampilkan WIB dan mengirim waktu UTC. Waktu awal adalah bantuan isian; petugas tetap mencocokkannya dengan kejadian sebenarnya.

## Registrasi IGD dan permintaan rawat inap

1. Buka `/acute` → **Registrasi episode**. Cari pasien pada MPI, telaah identitas serta kandidat, lalu pilih pasien yang benar.
2. Bila pasien belum dikenal, pilih **Pasien belum dikenal: identitas sementara**. Isikan label sementara, jenis kelamin yang diketahui, serta sumber/pembeda identitas. NIK dan tanggal lahir tidak wajib. Centang hasil pemeriksaan dan simpan. Sistem membuat identitas MPI `temporary/unknown`; koreksi dan merge berikutnya mengikuti MPI.
3. Pilih jenis episode: IGD atau rawat inap. Isi unit, dokter penanggung jawab, kewenangan/tindakan, waktu registrasi, alasan serta referensi bukti. UUID kunjungan asal opsional harus merujuk kunjungan pasien yang sama; gunakan untuk hubungan rawat jalan/IGD ke rawat inap.
4. Cocokkan kembali pasien/MRN dan konfirmasi. IGD menjadi aktif; rawat inap menjadi menunggu. Membuat episode rawat inap belum mereservasi bed dan belum mencatat pemakaian kamar.

Registrasi memeriksa kewenangan dokter aktual. Ketidaklengkapan penjamin atau NIK tidak menjadi alasan teknis untuk menolak identitas sementara. Aplikasi tidak membuat booking/jadwal fiktif untuk memenuhi registrasi IGD.

## Triase dan hasil klinis

1. Dokter penanggung jawab membuka episode → **Catat / tautkan triase**. Isi judul, waktu penilaian, protokol efektif, tingkat dari protokol tersebut dan narasi hasil asesmen. Petugas menentukan tingkat secara manual menurut SOP RS.
2. Simpan draft RME, telaah isi serta hash protokol, kemudian finalisasi dengan catatan penelaahan. Finalisasi mengunci dokumen. Penautan triase merupakan langkah terpisah yang menyimpan pengenal serta hash sumber final.
3. Sumber final yang sudah ada dapat digunakan melalui **Gunakan sumber final yang ada**. Masukkan UUID dokumen, periksa isi dan identitas encounter, lalu tautkan. Draft harus difinalisasi oleh penulis yang berwenang terlebih dahulu.
4. Untuk hasil akhir, pilih **Catat hasil klinis**. Pilihan pulang klinis memerlukan ringkasan dan instruksi; dirujuk/meninggal/dilanjutkan rawat inap memerlukan isi surat. Waktu hasil, alasan dan bukti harus sesuai sumber final. Rujukan memerlukan referensi tujuan.
5. Hasil **Dilanjutkan rawat inap** tersedia untuk IGD. UUID tujuan harus merupakan episode rawat inap anak dari IGD ini, pasien yang sama, dengan penempatan fisik aktif. Hubungan tersebut diperiksa server sebelum hasil ditautkan.

Sunting draft melalui RME umum mempertahankan protokol/tingkat triase serta kode/waktu/tujuan hasil klinis terstruktur. Metadata ditampilkan untuk ditelaah dan tidak diubah melalui isian narasi umum. RME final lokal belum merupakan tanda tangan elektronik tersertifikasi. Bila formulir ditutup setelah draft/final disimpan, sumbernya tetap berada di RME; lanjutkan dari sumber yang sama.

## Bed board dan kesiapan

1. Pada `/beds` → **Bed board & kesiapan**, filter unit dan telaah angka kapasitas yang dihitung server dari bed operasional lokal.
2. Pilih **Daftarkan bed dari master**, lalu sumber Master bed aktif dan kelas layanan, alasan serta bukti. Bed baru dimulai **diblokir**.
3. Buka rincian bed. Catat **perlu pembersihan** atau **blokir** sesuai kejadian dengan waktu efektif dan bukti. Tindakan status memerlukan `adt.review`.
4. Setelah proses dan inspeksi benar-benar selesai, petugas berbeda dari pencatat status terakhir memilih **Inspeksi dan nyatakan siap**. Bed dengan klaim aktif tidak boleh ditimpa menjadi siap.
5. Setelah pasien keluar/transfer diterima, bed asal kembali perlu pembersihan. Inspeksi berikutnya tetap diperlukan sebelum dipakai lagi.

Status housekeeping, reservasi, pemakaian fisik dan publikasi kapasitas dibedakan. Angka lokal belum berarti kapasitas terkirim atau diterima BPJS/SATUSEHAT; penanda publikasi eksternal tetap belum terverifikasi.

## Daftar tunggu, reservasi dan penempatan

1. Pada **Admisi & daftar tunggu**, pilih **Buat permintaan admisi**. Pilih episode rawat inap menunggu atau periksa UUID; telaah identitas/versi, lalu **Gunakan konteks yang ditelaah**.
2. Pilih unit tujuan, kelas layanan, alasan dan bukti. Permintaan menjadi daftar tunggu.
3. Buka permintaan → **Reservasi bed**. Pilih bed siap yang cocok unit/kelas, batas berlaku, alasan dan bukti. Batas reservasi paling lama 24 jam, diperiksa server. Reservasi belum memulai durasi pemakaian kamar.
4. Saat pasien benar-benar menempati bed, pilih **Catat penempatan fisik**. Pilih bed yang tersedia atau reservasi milik episode ini, waktu penempatan dan bukti. Penempatan mengaktifkan episode serta lokasi pelayanan dalam satu transaksi.
5. Reservasi kedaluwarsa dapat ditutup melalui **Penempatan & biaya kamar** → sumber → **Tutup reservasi yang kedaluwarsa**. Pembacaan status efektif tidak diam-diam mengubah histori. Permintaan menunggu/reservasi dapat dibatalkan sesuai batas server; interval historis tetap dipertahankan.

UI menampilkan identitas terkini dan versi sebelum tindakan. Versi basi, identitas berubah/merge, bentrok interval, backdate sebelum inspeksi, bed yang tidak siap atau kewenangan dokter yang sudah tidak berlaku dihentikan untuk penelaahan. Muat ulang konteks dan cocokkan sumber sebelum mencoba kembali.

## Transfer

1. Buka **Transfer bed** → **Rencanakan transfer bed**. Pilih episode yang sedang dirawat, konfirmasi konteks, lalu sumber penempatan fisik, bed tujuan siap, dokter dan kewenangan/tindakan tujuan, batas hold, alasan dan bukti.
2. Rencana membuat hold tujuan. Pemakaian fisik sumber tetap berjalan.
3. Bila batal, buka rencana → **Batalkan rencana transfer**. Hanya hold tujuan yang dilepas; pasien tidak dinyatakan berpindah.
4. Penerima dengan `adt.review`, berbeda dari pengirim, membuka rencana → **Terima perpindahan fisik**. Telaah pasien/sumber/tujuan/dokter, isi waktu perpindahan sebenarnya dan bukti.
5. Penerimaan menutup interval sumber, memulai pemakaian tujuan, mengubah unit/dokter penanggung jawab terkini dan membuat bed asal perlu pembersihan secara atomik. Hold kedaluwarsa/dibatalkan tidak dapat diterima.

## Keluar fisik, administrasi dan uang

1. Dokter mencatat serta menautkan hasil klinis final terlebih dahulu.
2. Untuk rawat inap yang sedang menempati bed, buka **Penempatan & biaya kamar** → sumber occupied → **Catat pasien keluar fisik**. Isi waktu sebenarnya dan bukti. Interval fisik serta episode ditutup atomik; bed menjadi perlu pembersihan.
3. Untuk IGD atau rawat inap yang masih menunggu dan tanpa klaim/penempatan aktif, gunakan **Catat keluar fisik** pada episode. Sumber bed aktif harus diselesaikan melalui ADT.
4. Setelah keluar fisik, petugas `episodes.review` dapat **Selesaikan administrasi** dengan alasan dan bukti.
5. Telaah tagihan dan pembayaran melalui Billing. Keluar fisik maupun selesai administratif tidak menyatakan lunas; tagihan belum lunas tidak menjadi penghalang teknis keluar fisik pada T13.

## Kebijakan dan charge kamar

1. Pada **Kebijakan kamar**, buat kode/nama serta metode satuan: pembulatan ke atas per jam terpakai atau per 24 jam terpakai. Isi alasan/bukti, simpan draft dan ajukan.
2. Pemeriksa berbeda dari pembuat/pengaju menelaah kebijakan RS lalu menyetujui. Kebijakan aktif tidak disunting; perubahan metode memakai kebijakan baru.
3. Pada **Penempatan & biaya kamar**, buka interval **closed** yang memiliki waktu masuk dan keluar fisik serta belum memiliki charge. Pilih **Hitung dan catat biaya kamar**.
4. Pilih kebijakan aktif dan tarif sumber. Bila tarif historis belum muncul pada referensi aktif, UUID tarif historis dapat dimasukkan untuk diperiksa server sesuai waktu masuk. Penjamin/kontrak opsional harus diisi berpasangan.
5. Isi alasan/bukti, konfirmasi. Server menghitung satuan dari interval fisik sebenarnya, tanpa durasi reservasi/hold; jumlah manual tidak tersedia. Sumber interval yang sama hanya boleh menghasilkan satu charge. Buka tautan charge untuk menelaah sumber, quantity dan harga pada Revenue.

Charge dan referensi Finance disimpan atomik; referensi Finance belum merupakan posting buku besar. T13 belum menyediakan tarif otomatis berdasarkan kebiasaan pengguna, eMAR, seluruh proses asuhan rawat inap T14 atau klaim eksternal T17.

## Isian dan kontrol bersama

| Isian | Penggunaan |
| --- | --- |
| Pasien/MRN dan konfirmasi identitas | Selalu berasal dari MPI terkini; permintaan pasien membawa versi identitas dan episode |
| Alasan | 10–1.000 karakter, menjelaskan tindakan yang sebenarnya |
| Referensi bukti | 8–500 karakter, rujukan dokumen/proses RS yang dapat ditelusuri |
| Waktu efektif | Kejadian fisik/klinis dalam WIB; tidak mengganti waktu audit server |
| UUID sumber | Episode, dokumen final, bed operasional, tarif atau sumber interval yang diperiksa server |
| Konfirmasi | Telaah sumber dan identitas sebelum submit; bukan pengganti hak akses server |

Form mencegah submit ganda selama request, mempertahankan kunci idempotensi untuk retry payload yang sama, menampilkan error API dan menjaga form belum tersimpan saat berpindah tab/tautan. Select dari API dikendalikan state dan menunggu referensi sah. Daftar kosong tetap kosong; tidak ada fallback klinis buatan.

## Bukti pengujian

Runner: `tests/t13-ui.mjs`, menggunakan fixture sintetis terisolasi `work/t13-ui-fixture.json`, login MFA maker/reviewer/dokter, API aktual dan browser Chromium. Fixture serta credential tidak disalin ke dokumentasi/hasil gambar. Runner dapat dilanjutkan setelah kegagalan lewat checkpoint privat yang terikat database fixture; perubahan sumber tetap melewati UI.

Hasil aktual: **PASS 10 kelompok UI**, Chromium desktop 1440 dan mobile 390, login MFA maker/reviewer/dokter, tanpa runtime error atau request API gagal pada run sukses. Bukti fungsional berasal dari database uji terisolasi `aluraya_t13_1796063089294_1e5ca8a0_test`; log final tetap di `work/t13-ui-functional.log`.

| Kelompok | Bukti aktual |
| --- | --- |
| MFA dan ukuran layar | Bed board sumber aktual dapat dibaca pada 1440/390 |
| MPI dan IGD cepat | Identitas sementara tanpa NIK/DOB, lalu registrasi dokter berwenang melalui UI |
| Master ke bed operasional | Bed baru dimulai diblokir |
| Kesiapan independen | Pembersihan terpisah dari pemeriksaan siap oleh petugas berbeda |
| Admisi | Reservasi terpisah dari penempatan fisik yang mengaktifkan episode |
| Pembatalan transfer | Hold tujuan dilepas, sumber masih occupied |
| Penerimaan transfer | Penerima berbeda; sumber ditutup, tujuan occupied, dokter/unit diperbarui dan bed asal perlu pembersihan |
| Biaya kamar | Charge tunggal dari interval fisik tertutup serta kebijakan disetujui |
| Triase dan RME | Draft memakai protokol, sunting RME umum mempertahankan ID/hash/tingkat, finalisasi lalu penautan sumber final |
| Seluruh tab | Lima tab ADT serta tiga tab episode tidak menimbulkan overflow dokumen pada 390 |

Pemeriksaan browser menemukan payload transfer belum menyertakan versi penempatan asal; frontend diperbaiki agar membawa versi sumber aktual, terpisah dari versi episode. Runner juga diperbaiki untuk mencentang konfirmasi RME dan menunggu GET dokumen sebelum membuka finalisasi. Dua wrapper identitas diubah menjadi elemen inline yang valid agar tidak menimbulkan peringatan nested markup.

Screenshot pertama bed board tertangkap saat loading dan ditolak dalam pemeriksaan visual. Gambar final diambil ulang melalui **pembacaan saja, tanpa mutasi ADT**, pada fixture baru `aluraya_t13_1796063702392_3fd0c101_test`, setelah menunggu baris aktual, kapasitas dan network idle. Layar IGD diperbarui dari bukti triase/hasil klinis final yang sudah dibuat oleh skenario HTTP pada fixture tersebut; pembaca administrasi hanya melihat referensi minimum. Kedua gambar diperiksa secara visual sebelum marker pelepasan fixture ditulis. Run capture mencatat nol runtime error, nol request API gagal dan nol console error.

- Runner capture: `tests/t13-capture.mjs`; tidak melepaskan fixture otomatis.
- Log capture: `work/t13-capture-ui.log`; provenance/pemeriksaan visual: `work/t13-capture-proof.json`.
- Gambar final: `/Users/rly/Documents/Codex/2026-11-23/bua/outputs/ALURAYA-ADT-T13.png` dan `/Users/rly/Documents/Codex/2026-11-23/bua/outputs/ALURAYA-IGD-T13.png`.
- Pemeriksaan akhir: `web:lint`, `web:typecheck`, production `web:build` semuanya lulus; log `work/t13-web-lint.log`, `work/t13-web-typecheck.log`, `work/t13-web-build.log`.

Pengujian engineering tidak menggantikan UAT klinis, gate T14/T17 atau penerimaan operasional RS.
