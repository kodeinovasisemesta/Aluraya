# Rencana induk Aluraya sampai go-live

20 Desember 2026

## Tujuan dan asumsi

Rencana ini membawa Aluraya dari kondisi 20 Desember 2026 sampai dipakai penuh di RS Cantia, lalu siap dipasang di RS tipe C berikutnya. Urutannya disusun mengikuti ketergantungan data, sehingga pekerjaan yang sudah selesai tidak perlu dibongkar lagi.

Kondisi awal (hasil audit 20 Des 2026): fitur internal sudah kuat dan 250 tes web lulus. Yang belum ada adalah sambungan ke BPJS, SATUSEHAT untuk IGD/rawat inap, laporan wajib Kemenkes, layanan khusus RS tipe C, dan validasi oleh RS.

### Asumsi rencana

- RS pertama adalah RS Cantia Tompasobaru (tipe C, mitra BPJS). RS berikutnya: RS Gunung Maria Tomohon dan RS tipe C lain.
- Pekerjaan dilakukan oleh Falerio bersama Claude Code di `D:\claude\Aluraya`, branch `staging`.
- Teknologi tetap Next.js + Go + PostgreSQL, tanpa ganti stack.
- Kredensial BPJS, SATUSEHAT production, dan E-Klaim hanya bisa diurus oleh RS. Sampai kredensial ada, integrasi dibangun memakai simulasi dan dalam keadaan nonaktif.
- Sampai go-live, semua pengujian memakai data sintetis.
- Perkiraan durasi mengasumsikan satu developer dengan Claude Code. Angkanya kasar dan sangat bergantung pada kecepatan RS memberi keputusan.

### Cara memakai

1. Kerjakan fase sesuai urutan. Fase 0 dan Fase 1 boleh berjalan bersamaan, begitu juga jalur production (Fase 7).
2. Setiap paket kerja bernomor (misalnya 2.4) dikerjakan dalam satu putaran lengkap menurut definisi selesai di bagian berikut, lalu dicentang.
3. Fase berikutnya baru dimulai setelah gate fase sebelumnya lulus.
4. Kode lama dari `RENCANA-LANJUTAN-ALURAYA.md` (A3, B5, F1, G8, H1, dan seterusnya) dicantumkan dalam kurung agar mudah dicocokkan.

## Aturan supaya tidak kerja ulang

Kerja ulang di SIMRS hampir selalu datang dari tiga sumber: keputusan RS yang belum dikunci, data yang tidak dicatat saat pelayanan padahal dibutuhkan klaim atau laporan, dan integrasi yang ditempel belakangan. Tujuh aturan berikut menutup ketiganya.

1. **Kunci keputusan dulu, baru bangun.** Keputusan RS untuk suatu modul ditulis, disetujui PIC RS, dan disimpan di `docs/keputusan/` sebelum modul dikerjakan.
2. **Catat data untuk semua pemakainya sejak awal.** Setiap form diperiksa terhadap empat pemakai data: E-Klaim, SATUSEHAT, laporan RL/indikator, dan akuntansi. Kolomnya dibuat sekarang, walaupun laporannya baru dibuat di fase belakang. Acuannya adalah matriks data wajib (paket 1.6).
3. **Integrasi dibangun bersama alurnya.** Adapter BPJS/SATUSEHAT dibuat ketika alurnya dibuat, mengikuti dokumen resmi, diuji dengan simulasi, dan dinonaktifkan sampai kredensial tersedia.
4. **Definisi selesai** untuk setiap paket kerja:
   - migrasi database, API dengan hak akses, dan catatan audit
   - layar yang rapi di desktop dan di HP (390 px)
   - tes Go, tes web, dan satu skenario browser dari awal sampai akhir
   - panduan pengguna di `docs/` dan pembaruan `IMPLEMENTATION-STATUS.md`
   - commit dan push ke GitHub
   - demo ke PIC RS, dan UAT lulus untuk paket yang dipakai pengguna
5. **Perubahan setelah dikunci masuk sebagai change request.** Perubahannya dicatat, dampaknya dinilai (fitur dan biaya), lalu diputuskan bersama RS. Tidak ada perubahan langsung di kode tanpa catatan itu.
6. **Bug bukan kerja ulang.** Bug di fase yang sudah selesai diperbaiki segera sebagai perawatan, tanpa membuka ulang desain.
7. **Rapikan kode hanya pada file yang sedang disentuh.** Tidak ada refactor besar tanpa alasan bisnis.

Rencana ini memperkecil kerja ulang, tetapi tidak bisa menghapusnya sama sekali. Perubahan aturan BPJS atau Kemenkes, dan keputusan RS yang berubah setelah disetujui, tetap memerlukan perubahan. Karena itulah aturan 1 dan 5 paling penting.

## Peta fase dan urutan

Aluraya naik ke production lewat tiga go-live bertahap: rawat jalan, lalu IGD dan rawat inap, lalu seluruh RS. Dengan cara ini, masukan dari pengguna nyata sudah masuk sebelum modul yang lebih besar dibangun. Perkiraan total sampai seluruh RS memakai Aluraya adalah 8–12 bulan, belum termasuk waktu menunggu keputusan RS dan kredensial dari BPJS atau Kemenkes.

| Fase | Isi | Perkiraan | Syarat mulai |
|---|---|---|---|
| 0 | Beres-beres teknis | 3–5 hari | — (sejajar Fase 1) |
| 1 | Kunci keputusan, data dan kredensial RS | 2–4 minggu | — |
| 2 | Rawat jalan lengkap sampai pilot | 5–7 minggu | Gate 1 |
| 3 | IGD dan rawat inap lengkap | 7–9 minggu | Pilot rawat jalan stabil |
| 4 | Klaim BPJS dan keuangan | 5–6 minggu | Gate 3 (sebagian boleh lebih awal) |
| 5 | Penunjang dan layanan khusus RS tipe C | 10–14 minggu | Gate 4 |
| 6 | Laporan wajib, mutu dan dashboard | 4–6 minggu | Gate 5 |
| 7 | Kesiapan production (7A, 7B, 7C) | sejajar | 7A sebelum Gate 2, 7B sebelum Gate 3, 7C sebelum seluruh RS |
| 8 | Setelah stabil dan RS berikutnya | — | Gate 6 dan 7C |

Urutannya mengikuti aliran data. Klaim (Fase 4) dan laporan (Fase 6) memakai data yang dicatat sejak Fase 2 dan 3, dan setiap go-live baru boleh dilakukan setelah bagian Fase 7 yang menjadi syaratnya selesai.

## Fase 0 · Beres-beres teknis

Tujuannya mengamankan kode dan lingkungan kerja sebelum fitur baru ditambah. Perkiraan: 3–5 hari kerja, berjalan bersamaan dengan Fase 1.

- [ ] 0.1 Push 33 commit ke origin/staging. Lindungi branch main dan production, dan pastikan CI GitHub Actions hijau di setiap push.  Status 20 Des 2026: push dan CI hijau sudah; proteksi branch belum.
- [x] 0.2 Jalankan `make check` lengkap di komputer sendiri (Go race, PostgreSQL, ClamAV), lalu catat hasilnya.  Hasil: [docs/uat/fase0-make-check.md](uat/fase0-make-check.md).
- [x] 0.3 Simpan font Inter di project dan pakai `next/font/local`, supaya build tidak butuh internet.
- [x] 0.4 Perbaiki pembatas login: backend memakai IP asli klien dari header yang hanya dipercaya kalau datang dari proxy, dan batas per akun tetap dipertahankan. Tambahkan tes "40 staf login bersamaan tidak terkunci".
- [x] 0.5 Pasang Prettier untuk web, dan tulis aturan format di AGENTS.md. Format diterapkan hanya pada file yang sedang disentuh.
- [x] 0.6 Rapikan folder: hapus worktree lama dengan `git worktree remove`, dan pindahkan `Aluraya-repo.zip` serta file `.log` ke luar project.
- [x] 0.7 Perbarui `IMPLEMENTATION-STATUS.md` agar sesuai kenyataan. Simpan salinan rencana ini sebagai `docs/RENCANA-INDUK.md` untuk acuan Claude Code.
- [x] 0.8 Buat folder `docs/keputusan/` beserta template keputusan dan change request.

**Gate 0:** CI hijau di GitHub, `make check` lulus, build berhasil tanpa internet, dan tidak ada commit lokal yang belum di-push.

## Fase 1 · Kunci keputusan, data dan kredensial RS

Fase inilah yang paling menentukan apakah pekerjaan nanti harus diulang. Isinya kerja bersama RS, bukan coding. Perkiraan: 2–4 minggu untuk rawat jalan. Keputusan untuk IGD, rawat inap dan layanan khusus boleh menyusul, asalkan sudah dikunci sebelum fase masing-masing dimulai.

- [ ] 1.1 **Tim PIC RS.** Tunjuk wakil dari pelayanan medis, rekam medis, keperawatan, farmasi, keuangan/kasir, casemix/BPJS dan IT RS. Adakan rapat mingguan satu jam dengan notulen.
- [ ] 1.2 **Profil layanan RS.** Catat poli, dokter dan jadwalnya, ruang rawat beserta kelas dan jumlah tempat tidur, IGD, OK, ICU/HCU, VK/perinatologi, lab, radiologi, farmasi, gizi, CSSD, laundry, bank darah dan ambulans. Hasilnya: daftar modul yang dipakai dan tidak dipakai, sekaligus penentu isi Fase 5.
- [ ] 1.3 **Validasi alur per unit.** Demokan alur rawat jalan, IGD dan rawat inap di Aluraya kepada PIC, memakai flowchart dan tabel peran yang sudah dibuat. Catat setiap perbedaan dengan alur nyata, lalu sahkan `docs/SOP-ALUR-PELAYANAN-ALURAYA.md`.
- [ ] 1.4 **Keputusan tertunda.** Putuskan 19 keputusan lama ditambah keputusan baru (lihat bagian Daftar keputusan).
- [ ] 1.5 **Master data nyata.** Kumpulkan tarif per kelas (dikelompokkan ke kategori tarif E-Klaim), formularium dan harga, daftar tindakan dan BHP, COA dan pusat biaya, data staf beserta STR/SIP dan kewenangan klinis, daftar keluhan, instrumen skrining, serta kop dan logo. Impor memakai template di `docs/import-templates`.
- [ ] 1.6 **Matriks data wajib.** Draf teknis tersedia sejak 24 Des 2026 ([matriks](MATRIKS-DATA-WAJIB.md)); sisa: dicocokkan dengan dokumen resmi dan disahkan RS. Untuk setiap jenis kunjungan, daftarkan kolom yang dibutuhkan E-Klaim, SATUSEHAT, laporan RL, Antrean BPJS dan akuntansi, lalu tandai mana yang sudah ada di Aluraya. Ini pencegah kerja ulang yang paling besar.
- [ ] 1.7 **Kredensial eksternal** (diurus RS dan dimulai di minggu pertama karena prosesnya lama):
  - BPJS: VClaim, Antrean RS dan Aplicares
  - SATUSEHAT: organization ID, client ID dan secret untuk sandbox dan production
  - E-Klaim: akses web service di server RS
  - akun SIRS Online/RS Online dan SISRUTE
- [ ] 1.8 **Infrastruktur.** Putuskan server di RS atau cloud, lalu catat jaringan, internet cadangan, UPS, printer label dan thermal, pemindai barcode, layar antrean, dan komputer per unit.
- [ ] 1.9 **Data lama.** Periksa apakah ada aplikasi atau catatan lama (pasien dan No. RM, saldo stok, piutang). Catat format dan jumlahnya sebagai bahan migrasi.
- [ ] 1.10 **Akses dan privasi.** Sahkan matriks hak akses per peran, aturan akses darurat (break-glass), dan masa simpan data sesuai UU PDP.

**Gate 1:** keputusan rawat jalan disetujui RS, master data rawat jalan lengkap, matriks data wajib selesai, dan permohonan kredensial BPJS serta SATUSEHAT sudah diajukan (kredensialnya belum harus keluar).

## Fase 2 · Rawat jalan lengkap sampai pilot

Di akhir fase ini, rawat jalan RS Cantia bisa berjalan di Aluraya dari daftar sampai bayar: pasien umum, BPJS dan asuransi, tanpa input ganda di aplikasi BPJS. Perkiraan: 5–7 minggu setelah Gate 1.

- [ ] 2.1 **Penyesuaian hasil validasi.** Kerjakan daftar perbedaan alur dari paket 1.3 lebih dulu, supaya fitur baru dibangun di atas alur yang sudah benar.
- [x] 2.2 **Papan dan antrean kerja** (A3, A4, D1, D2): papan perawat per dokter, keluhan utama saat mendaftar, status bayar di antrean farmasi, dan tab per tahap kerja di farmasi, lab dan radiologi.  Selesai 21 Des 2026 (Sprint 4). Daftar keluhan nyata dan aturan serah obat sebelum bayar masih menunggu keputusan RS no. 6 dan 7.
- [x] 2.3 **Waktu setiap tahap.** Selesai 24 Des 2026 (Sprint 8, [panduan](PANDUAN-WAKTU-LAYANAN.md)). Catat jam di setiap perpindahan: loket, asesmen perawat, poli, mulai dan selesai di farmasi, sampai kasir. Data ini dipakai Antrean BPJS dan indikator waktu tunggu, jadi kolomnya harus ada sejak sekarang.
- [ ] 2.4 **BPJS VClaim rawat jalan.** Cek peserta, rujukan dari FKTP dan antar-RS, SEP (buat, ubah, hapus), rencana kontrol, dan riwayat pelayanan. Sediakan juga jalur darurat kalau koneksi BPJS putus (SEP susulan) dan verifikasi biometrik bila diwajibkan cabang BPJS. Adapter dibangun dengan simulator, lalu diaktifkan setelah kredensial keluar.
- [ ] 2.5 **Antrean RS (Mobile JKN).** Jadwal dokter disinkronkan dengan BPJS, antrean dari Mobile JKN masuk sebagai booking Aluraya, lalu check-in, pengiriman waktu per tahap, dan pembatalan. Di beberapa cabang, BPJS meminta RS menuntaskan bridging antrean online lalu mengajukan UAT kepada mereka.
- [ ] 2.6 **SATUSEHAT rawat jalan ke production.** Lengkapi data yang belum terkirim: tanda vital, tindakan, resep dan penyerahan obat, order serta hasil lab/radiologi, alergi, dan resume. Kirim otomatis lewat outbox, sediakan layar "gagal kirim" untuk petugas, lalu uji dengan kredensial asli RS.
- [ ] 2.7 **Koding diagnosis dan tindakan.** Muat katalog ICD-10 dan ICD-9-CM resmi dengan versi yang dipakai E-Klaim. Katalog harus mendukung beberapa versi sekaligus, karena aplikasi E-Klaim terbaru sudah memuat kolom transisi iDRG. Tambahkan peran koder dan pemeriksaan kelengkapan koding sebelum kunjungan ditutup.
- [ ] 2.8 **Surat dari template** (B5): surat sakit, rujukan keluar, rencana kontrol, keterangan sehat, dan resume rawat jalan, mengikuti format RS.
- [ ] 2.9 **Kasir rawat jalan.** Terapkan diskon dan pembulatan sesuai keputusan (C3, C4). SEP terhubung ke invoice penjamin, sehingga pasien BPJS tercatat sebagai piutang BPJS dan tidak ditagih.
- [ ] 2.10 **Pasien lama.** Lakukan uji coba impor data pasien dan No. RM lama (hasil 1.9) ke database uji, lalu periksa duplikat.
- [x] 2.11 **Laporan harian rawat jalan.** Selesai 24 Des 2026 (Sprint 8, [panduan](PANDUAN-WAKTU-LAYANAN.md)). Kunjungan per poli, per penjamin dan per dokter, serta waktu tunggu. Laporan ini dipakai RS sejak hari pertama pilot.
- [ ] 2.12 **Uji end-to-end.** Jalankan skenario pasien umum, BPJS dan asuransi di 3 poli, termasuk saat koneksi BPJS dan SATUSEHAT putus. Skenarionya ditulis sebagai tes browser otomatis.

**Gate 2 (siap pilot):** UAT rawat jalan ditandatangani PIC, bridging BPJS lulus UAT BPJS, SATUSEHAT rawat jalan lulus uji dengan kredensial RS, dan jalur production 7A selesai.

## Fase 3 · IGD dan rawat inap lengkap

Di akhir fase ini, pasien bisa dilayani dari IGD, dirawat, pindah ruang, sampai pulang, dirujuk atau meninggal, lengkap dengan SEP, SATUSEHAT dan tagihannya. Perkiraan: 7–9 minggu. Fase ini dimulai setelah pilot rawat jalan stabil, supaya masukan dari pilot ikut terpakai.

- [ ] 3.1 Penyesuaian hasil validasi alur IGD dan rawat inap dari paket 1.3, beserta keputusan visite, titip kamar dan BHP.
- [ ] 3.2 **Kelengkapan IGD.** SEP gawat darurat tanpa rujukan, pasien tanpa identitas, kasus medikolegal (visum, kecelakaan lalu lintas dengan penjamin Jasa Raharja), observasi, dan disposisi: pulang, dirawat, dirujuk atau meninggal.
- [ ] 3.3 **Rujukan keluar** melalui SISRUTE dan rujukan VClaim, beserta catatan serah terima pasien.
- [x] 3.4 **Rawat inap harian** (F1–F5, ✅ 22 Des, [panduan](PANDUAN-RAWAT-INAP-HARIAN.md)): visite dokter dan biayanya, balance cairan per shift, konsultasi, rawat bersama dan ganti DPJP, rencana pulang dengan obat pulang dan edukasi, serta pemeriksaan tagihan per kategori.
- [ ] 3.5 **CPPT terintegrasi.** Catatan dokter, perawat, apoteker dan gizi tampil dalam satu linimasa format SOAP, dengan verifikasi DPJP. Bentuknya dicocokkan dengan kebutuhan akreditasi RS.
- [ ] 3.6 **Early Warning Score** dewasa, anak dan obstetri, dihitung dari tanda vital, dengan eskalasi otomatis ke dokter.
- [ ] 3.7 **Kelas rawat** (F6): titip kamar, naik kelas, dan selisih biaya terhadap hak kelas BPJS, sesuai keputusan RS. Data ini dibutuhkan E-Klaim.
- [ ] 3.8 **SEP rawat inap.** SPRI, SEP rawat inap, dan pembaruan tanggal serta cara pulang di VClaim.
- [ ] 3.9 **Ketersediaan tempat tidur** dikirim ke Aplicares (BPJS) dan SIRANAP (Kemenkes) langsung dari manajemen bed.
- [ ] 3.10 **SATUSEHAT IGD dan rawat inap** (G8): kunjungan gawat darurat dan rawat inap, triase, lokasi bed, serta cara dan kondisi pulang.
- [ ] 3.11 **Dokumen pulang.** Resume medis pulang dan surat kematian dengan sebab kematian berkode ICD-10.
- [ ] 3.12 **Keselamatan obat.** Peringatan interaksi obat dan duplikasi terapi saat dokter meresepkan dan saat apoteker menelaah. Sifatnya peringatan, bukan pemblokiran, dan isinya dikelola di master formularium.
- [ ] 3.13 **Kolom untuk laporan RL.** Pastikan cara masuk, cara keluar (hidup, meninggal kurang dari 48 jam, meninggal 48 jam atau lebih), lama rawat dan kelas tercatat. Tanpa kolom ini, BOR, ALOS, NDR dan GDR di Fase 6 tidak bisa dihitung.
- [ ] 3.14 **Uji end-to-end.** Skenario: IGD lalu rawat inap, pindah ruang, pulang, sampai piutang BPJS. Ditambah IGD dirujuk, IGD meninggal, dan titip kamar.

**Gate 3 (go-live IGD dan rawat inap):** UAT IGD dan rawat inap ditandatangani PIC, SEP rawat inap lulus uji BPJS, SATUSEHAT IGD dan rawat inap lulus uji, dan jalur production 7B selesai.

## Fase 4 · Klaim BPJS dan keuangan

Di akhir fase ini, klaim BPJS satu bulan bisa dikirim dari Aluraya tanpa diketik ulang, dan bagian keuangan bisa menutup buku satu bulan. Perkiraan: 5–6 minggu. Sebagian paket boleh dimulai lebih awal, karena data rawat jalan sudah mengalir sejak pilot.

- [ ] 4.1 **Kategori tarif E-Klaim.** Setiap tarif di master harus punya kategori tarif E-Klaim (konsultasi, keperawatan, laboratorium, radiologi, kamar, obat, BMHP, alkes, sewa alat, dan seterusnya), dengan validasi supaya tidak ada tarif tanpa kategori. Daftar kategorinya dicocokkan dengan manual web service resmi yang terpasang di RS.
- [ ] 4.2 **Bridging E-Klaim.** Kirim data klaim (SEP, tanggal, kelas, cara pulang, diagnosis, prosedur, rincian tarif), lalu jalankan grouping, finalisasi dan pengiriman. Sediakan jalur koreksi dan pengiriman ulang. Versi grouper (termasuk transisi iDRG) disimpan bersama klaim.
- [ ] 4.3 **Berkas dan verifikasi klaim.** Paket digital berisi resume, hasil penunjang, SEP dan rincian biaya. Tambahkan verifikasi internal sebelum kirim, serta daftar klaim pending, dispute dan umpan balik BPJS.
- [ ] 4.4 **Penjamin lain.** Klaim non-INA-CBG (obat kronis, alkes tertentu), Jasa Raharja, dan asuransi swasta.
- [ ] 4.5 **Piutang** (H3): pelunasan banyak piutang sekaligus dan lebih bayar, umur piutang per penjamin, dan pencocokan pembayaran BPJS dengan klaim. Pelunasan banyak piutang, titipan lebih bayar dan umur piutang per penjamin selesai 24 Des 2026 (Sprint 7, [panduan](PANDUAN-LAPORAN-KEUANGAN.md)). Sisa: pencocokan pembayaran BPJS dengan klaim, dan pemakaian titipan (keputusan no. 37).
- [ ] 4.6 **Laporan keuangan** (H1, H2): laba rugi, posisi keuangan, arus kas, buku besar dan laporan jurnal, dengan format sesuai standar akuntansi yang dipakai RS. Semua laporan tersedia sejak 24 Des 2026 (Sprint 7, [panduan](PANDUAN-LAPORAN-KEUANGAN.md)). Sisa: format sesuai standar RS (keputusan no. 27).
- [ ] 4.7 **Pajak** (H5): PPN dan PPh untuk pembelian dan obat, serta PPh 21 di payroll, sesuai keputusan RS dan konsultan pajaknya.
- [ ] 4.8 **Laporan pembelian** (H4): riwayat harga per barang dan pemasok, HPP obat, dan margin. Riwayat harga selesai 24 Des 2026 (Sprint 7, [panduan](PANDUAN-LAPORAN-KEUANGAN.md)). Sisa: HPP obat dan margin.
- [ ] 4.9 **Jasa pelayanan dokter.** Jasa medis dihitung dari tindakan dan visite, lalu masuk payroll sesuai aturan pembagian RS.
- [ ] 4.10 **Uji siklus satu bulan.** Jalankan transaksi sebulan, tutup buku, buat laporan, buka kembali, lalu cocokkan subledger dengan buku besar.

**Gate 4:** klaim BPJS satu bulan terkirim lewat Aluraya, dan bagian keuangan menerima hasil tutup buku satu bulan.

## Fase 5 · Penunjang dan layanan khusus RS tipe C

Di akhir fase ini, semua unit yang benar-benar ada di RS Cantia sudah memakai Aluraya. Yang dibangun hanya layanan yang tercantum di profil layanan (paket 1.2), sesuai urutan prioritas RS. Perkiraan: 10–14 minggu kalau semua layanan di bawah dipakai.

- [ ] 5.1 **Kamar operasi dan anestesi** (F8): jadwal OK, checklist keselamatan bedah (sign in, time out, sign out), laporan operasi dan anestesi, pemakaian BHP dan alkes di OK, biaya tim operasi yang mengalir ke jasa medis, dan ruang pulih.
- [ ] 5.2 **Kebidanan dan perinatologi:** kamar bersalin, partograf, laporan persalinan, bayi baru lahir yang terhubung ke data ibu, surat keterangan lahir, perawatan bayi, dan klaim persalinan.
- [ ] 5.3 **ICU/HCU:** lembar observasi per jam, ventilator, input/output cairan, skor keparahan sesuai pilihan RS, dan biaya rawat intensif.
- [ ] 5.4 **Bank darah RS** (T15): permintaan darah, uji silang, stok kantong, serah terima, dan pelaporan reaksi transfusi.
- [ ] 5.5 **Gizi** (T17): order diet dari dokter, alergi makanan, daftar distribusi per bed, konsultasi gizi, dan asuhan gizi di CPPT.
- [ ] 5.6 **Layanan pendukung:** CSSD, linen/laundry, dan housekeeping yang menandai bed siap pakai di manajemen bed.
- [ ] 5.7 **Layanan lain bila ada:** fisioterapi, hemodialisis, ambulans, dan MCU.
- [ ] 5.8 **Integrasi alat:** alat laboratorium ke LIS (HL7/ASTM) dan radiologi ke PACS (DICOM), sesuai alat dan vendor di RS. Selama belum tersambung, alur manual yang sudah ada tetap dipakai.
- [ ] 5.9 **Uji end-to-end per layanan:** operasi elektif dan cito, persalinan normal dan sesar, transfusi, dan pasien ICU.

**Gate 5:** setiap layanan yang aktif di RS lulus UAT unitnya.

## Fase 6 · Laporan wajib, mutu dan dashboard

Di akhir fase ini, laporan ke Kemenkes, laporan mutu dan dashboard direksi keluar dari Aluraya tanpa hitung manual. Perkiraan: 4–6 minggu. Laporan bisa dibuat belakangan karena kolom datanya sudah dicatat sejak Fase 2 dan 3 (aturan 2).

- [ ] 6.1 **Kamus metrik.** Tetapkan rumus, periode dan versi untuk BOR, ALOS, TOI, BTO, NDR, GDR, waktu tunggu, kunjungan, pendapatan, klaim, stok dan SDM. Definisinya diambil dari matriks data wajib (paket 1.6).
- [ ] 6.2 **Laporan SIRS.** Buat RL 1–5 sesuai juknis terbaru, lalu kirim lewat SIRS Online dan RS Online, dengan bridging bila tersedia. Format RL berubah dari waktu ke waktu, misalnya pelaporan PPRA di RL 3.19 per Juni 2026. Karena itu, isi laporan dibaca dari tabel definisi yang bisa diubah tanpa mengubah kode.
- [ ] 6.3 **Mutu dan keselamatan** (T21): indikator nasional mutu dan indikator mutu RS, surveilans PPI/HAI, serta insiden keselamatan lengkap (investigasi, grading, tindak lanjut).
- [ ] 6.4 **Dashboard direksi:** kunjungan, pendapatan, klaim, BOR, stok kritis dan waktu tunggu, per hari dan per bulan.
- [ ] 6.5 **Laporan unit:** pemakaian obat, narkotika dan psikotropika, lab, radiologi, gizi dan SDM.
- [ ] 6.6 **Laporan ke dinas kesehatan:** 10 besar penyakit dan surveilans penyakit.
- [ ] 6.7 **Ekspor** semua laporan ke Excel dan PDF.

**Gate 6:** laporan RL bulan berjalan dibuat dari Aluraya, dan angkanya cocok dengan hitungan manual bagian rekam medis.

## Fase 7 · Kesiapan production dan go-live

Fase ini berjalan sejajar dengan fase lain dan dibagi tiga: 7A harus selesai sebelum pilot rawat jalan, 7B sebelum IGD dan rawat inap, dan 7C sebelum seluruh RS memakai Aluraya. Fitur yang lengkap tidak ada gunanya kalau data pasien hilang atau server mati di malam hari.

### 7A · Sebelum pilot rawat jalan

- [ ] 7A.1 Server production sesuai keputusan 1.8, memakai `deploy/compose.production.yaml`, dengan HTTPS dan domain RS.
- [ ] 7A.2 Backup: backup otomatis harian, salinan terenkripsi di luar server, pemulihan ke titik waktu (WAL archiving), dan uji restore setiap bulan. Kunci enkripsi identitas disimpan di dua tempat aman, karena kehilangan kunci berarti data identitas tidak bisa dibaca.
- [ ] 7A.3 Monitoring dan alarm untuk server mati, error, disk penuh, outbox yang gagal kirim ke BPJS/SATUSEHAT, dan sertifikat yang hampir kedaluwarsa.
- [ ] 7A.4 Keamanan: pemeriksaan OWASP dasar, MFA untuk admin, kebijakan sandi, firewall, serta perjanjian kerahasiaan dan PDP dengan RS.
- [ ] 7A.5 Perangkat: printer label dan thermal, pemindai barcode, dan layar antrean diuji di lokasi.
- [ ] 7A.6 Migrasi pasien lama: impor final, lalu cocokkan jumlah dan sampel data dengan bagian rekam medis.
- [ ] 7A.7 SOP downtime: formulir kertas cadangan dan cara input susulan, lalu dilatih.
- [ ] 7A.8 Pelatihan petugas rawat jalan (loket, perawat, dokter, farmasi, kasir) dengan akun pribadi, ditambah satu super user per unit.
- [ ] 7A.9 Cutover: pilot 1–2 poli selama 2 minggu, lalu semua poli, dengan pendampingan dan hotline selama 2 minggu.

### 7B · Sebelum IGD dan rawat inap

- [ ] 7B.1 Uji beban sesuai jumlah pengguna dan tempat tidur RS.
- [ ] 7B.2 Server cadangan (replika database siaga), karena IGD buka 24 jam.
- [ ] 7B.3 Saldo awal: stok per depo dari hasil opname, dan piutang pasien yang masih dirawat.
- [ ] 7B.4 Pelatihan IGD dan rawat inap, termasuk shift malam, dilanjutkan cutover dan pendampingan 2 minggu.

### 7C · Sebelum seluruh RS

- [ ] 7C.1 Saldo awal akuntansi dengan tanggal cutoff yang disetujui bagian keuangan.
- [ ] 7C.2 Audit hak akses semua akun, serta latihan pemulihan bencana (server utama dianggap hilang).
- [ ] 7C.3 Kontrak dukungan: jam layanan, waktu respons, dan biaya pemeliharaan.

## Fase 8 · Setelah stabil dan RS berikutnya

Fase ini dimulai setelah Gate 6 dan 7C. Isinya fitur kenyamanan pasien dan perluasan ke RS lain. Semuanya dibangun di atas alur yang sudah stabil, sehingga tidak mengubah alur inti.

- [ ] 8.1 **Portal pasien** (T22): jadwal, booking pasien non-BPJS, hasil lab yang sudah dirilis, tagihan dan resume.
- [ ] 8.2 **Notifikasi WhatsApp** lewat penyedia resmi: pengingat kontrol, status antrean, dan pemberitahuan hasil siap, tanpa membuka data klinis di pesan.
- [ ] 8.3 **Anjungan pendaftaran mandiri** (E1), termasuk cetak SEP mandiri.
- [ ] 8.4 **Tanda tangan elektronik tersertifikasi** dari PSrE untuk resume, surat dan hasil penunjang.
- [ ] 8.5 **Pembayaran digital** (QRIS dinamis, virtual account) memakai kontrak gateway yang sudah ada.
- [ ] 8.6 **Telemedicine**, bila RS memutuskan memakainya.
- [ ] 8.7 **RS kedua** (misalnya RS Gunung Maria Tomohon): ulangi Fase 1 untuk RS itu, lalu buat fasilitas baru. Perbedaan antar-RS diatur lewat master dan konfigurasi, bukan dengan memisahkan kode. Susun juga paket dan panduan onboarding agar RS ketiga dan seterusnya lebih cepat.
- [ ] 8.8 **Rilis bulanan:** change request dari RS dikumpulkan, dinilai, lalu dirilis sebulan sekali dengan catatan rilis.

## Daftar keputusan RS yang harus dikunci

Ada 29 keputusan yang harus disetujui RS sebelum fase yang membutuhkannya dimulai. Selama belum diputuskan, Aluraya memakai perilaku paling aman di kolom "Perilaku sementara". Keputusan nomor 19 lama (draft invoice otomatis) sudah diputuskan pada 20 Desember 2026, jadi tidak dicantumkan.

| No | Keputusan | Kode | Perlu sebelum | Perilaku sementara | Status |
|---|---|---|---|---|---|
| 1 | Penomoran No. RM: melanjutkan nomor lama atau mulai baru | 1.9, 2.10 | Fase 1 | Nomor baru per fasilitas | |
| 2 | Layanan yang aktif di RS dan urutan prioritasnya | 1.2 | Fase 1 | Semua layanan dianggap mungkin | |
| 3 | Server di RS atau di cloud | 1.8, 7A.1 | Fase 1 | Server uji lokal | |
| 4 | Matriks hak akses per peran | 1.10 | Fase 1 | Peran bawaan Aluraya | |
| 5 | Masa simpan data dan aturan akses darurat | 1.10 | Fase 1 | Break-glass bawaan, tanpa batas simpan | |
| 6 | Batas diskon tanpa persetujuan | C3 | Fase 2 | Semua diskon lewat persetujuan | |
| 7 | Aturan pembulatan tagihan | C4 | Fase 2 | Tanpa pembulatan | |
| 8 | Cara bayar yang dipakai RS | C1 | Fase 2 | Daftar bawaan, bisa diubah admin | |
| 9 | Isi dan ukuran label pasien | B2 | Fase 2 | Isi bawaan, 50 x 30 mm | |
| 10 | Logo RS di kop cetak | B1 | Fase 2 | Kop teks saja | |
| 11 | Cetak ulang perlu alasan atau persetujuan | B1, B3 | Fase 2 | Bebas, bernomor, tercatat di audit | |
| 12 | Daftar surat dan formatnya | B5, 2.8 | Fase 2 | Belum dibuat | |
| 13 | Daftar keluhan untuk checklist | A4 | Fase 2 | Contoh sintetis | |
| 14 | Kode booking per dokter | Papan rawat jalan | Fase 2 | Belum dibuat | |
| 15 | Obat boleh diserahkan sebelum bayar untuk pasien penjamin | D1 | Fase 2 | Hanya penanda, tanpa pemblokiran | |
| 16 | BHP yang sudah termasuk tarif tindakan | G6b | Fase 2 | Ditagih bila punya tarif sendiri | |
| 17 | Poli pertama dan jadwal pilot | 7A.9 | Fase 2 | Belum ditentukan | |
| 18 | Titip kamar, naik kelas dan selisih bayar | F6, 3.7 | Fase 3 | Belum dibuat | |
| 19 | Perawat mencatat visite atas nama dokter | F1 | Fase 3 | Hanya dokter yang mencatat | |
| 20 | Interval skrining ulang dari komite RS | 3d-2 | Fase 3 | Belum dibuat | |
| 21 | Tindakan perawat tanpa order dokter | G6a | Fase 3 | Sesuai kewenangan perawat per kode | |
| 22 | Siapa boleh mencatat BHP | G6b | Fase 3 | Semua perawat/bidan yang bertugas di unit | |
| 23 | Pembatalan BHP mengarantina seluruh batch | G6b | Fase 3 | Mengikuti aturan Supply | |
| 24 | Format CPPT dan asesmen sesuai akreditasi | 3.5 | Fase 3 | Format Aluraya sekarang | |
| 25 | Jenis skor EWS yang dipakai | 3.6 | Fase 3 | Belum dibuat | |
| 26 | Aturan PPN dan PPh untuk obat dan pembelian | H5, 4.7 | Fase 4 | Belum dibuat | |
| 27 | Standar akuntansi dan format laporan keuangan | 4.6 | Fase 4 | Format Aluraya sekarang | |
| 28 | Aturan pembagian jasa medis | 4.9 | Fase 4 | Belum dibuat | |
| 29 | Alat lab dan radiologi yang diintegrasikan | 5.8 | Fase 5 | Alur manual | |
| 30 | Jam shift untuk balance cairan | F2, 3.4 | Fase 3 | Pagi 07–14, sore 14–21, malam 21–07 WIB | |
| 31 | Visite kedua oleh dokter yang sama di hari yang sama | F1, 3.4 | Fase 3 | Tetap ditagih, dengan peringatan | |
| 32 | Komponen tarif visite per kelas, dokter atau spesialisasi | F1, 3.4 | Fase 3 | Tarif visite di master untuk penjamin dan kelas | |
| 33 | Konsulen/rawat bersama wajib punya penugasan di unit pasien | F3, 3.4 | Fase 3 | Cukup akun dokter aktif; alih DPJP tetap diperiksa | |
| 34 | Siapa mencetak rencana pulang | F4, 3.4 | Fase 3 | Dokter yang membuka RME | |
| 35 | Biaya dari kunjungan lain menggugurkan tanda periksa tagihan | F5, 3.4 | Fase 3 | Ya, periksa ulang | |
| 36 | Dokter rawat bersama/konsulen melihat data asuhan keperawatan | F2, F3, 3.4 | Fase 3 | Belum bisa; hanya RME | |
| 37 | Titipan lebih bayar penjamin: dipakai untuk invoice lain atau dikembalikan | H3, 4.5 | Fase 4 | Hanya dicatat sebagai liabilitas | |
| 38 | Penjamin membayar kurang dari tagihan | H3, 4.5 | Fase 4 | Sisanya tetap piutang penjamin | |
| 39 | Batas waktu tunggu yang dianggap terlalu lama | I3, 2.3 | Fase 2 | Hanya angka, tanpa warna | |
| 40 | Kapan pelayanan farmasi mulai dan selesai | I2, 2.3 | Fase 2 | Resep diterima sampai semua obat diserahkan | |
| 41 | Siapa yang melihat laporan harian rawat jalan | I4, 2.11 | Fase 2 | Admin dan manajemen | |
| 42 | Jam yang lupa dicatat boleh diisi belakangan | I2, 2.3 | Fase 2 | Tidak boleh; dihitung tidak lengkap | |

## Template kerja per paket dan prompt Claude Code

Satu paket dikerjakan dalam satu sesi Claude Code yang baru, supaya konteksnya bersih dan tidak melebar ke paket lain. Salin prompt di bawah, lalu isi bagian dalam kurung siku.

```text
Kerjakan paket [NOMOR] dari docs/RENCANA-INDUK.md: [NAMA PAKET].

Konteks
- Baca dulu: docs/RENCANA-INDUK.md (bagian aturan supaya tidak kerja ulang),
  docs/keputusan/, docs/IMPLEMENTATION-STATUS.md dan AGENTS.md.
- Keputusan RS yang berlaku: [FILE KEPUTUSAN]. Jangan menebak aturan yang belum
  diputuskan: pakai perilaku sementara di daftar keputusan, lalu tanyakan ke saya.

Langkah
1. Periksa kode yang sudah ada untuk paket ini. Tulis rencana singkat (file yang
   diubah, migrasi, API, layar, tes) dan tunggu persetujuan saya.
2. Cek matriks data wajib: kolom apa yang dibutuhkan E-Klaim, SATUSEHAT, laporan RL
   dan akuntansi dari fitur ini. Pastikan semuanya tercatat.
3. Kerjakan sampai definisi selesai: migrasi, API dengan hak akses dan audit, layar
   desktop dan HP 390 px, tes Go, tes web, dan satu skenario browser.
4. Integrasi eksternal dibuat dengan simulator dan nonaktif sampai kredensial ada.
5. Jalankan make check dan perbaiki sampai lulus.
6. Tulis panduan di docs/, perbarui IMPLEMENTATION-STATUS.md, dan centang paket
   ini di docs/RENCANA-INDUK.md.
7. Commit dengan pesan "feat(<modul>): <ringkas> (<nomor paket>)", lalu push ke staging.

Batas
- Jangan ubah alur atau fitur di luar paket ini. Masalah di tempat lain dicatat
  sebagai temuan, tidak langsung diubah.
- Jangan menyentuh database production.
```

### Isi change request (disimpan di `docs/keputusan/`)

- tanggal dan siapa yang meminta
- perubahan yang diminta dan alasannya
- dampak: fitur dan data yang berubah, perkiraan biaya dan waktu
- keputusan (diterima, ditunda atau ditolak), siapa yang memutuskan, dan dimasukkan ke paket mana
