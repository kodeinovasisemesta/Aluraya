# Rencana lanjutan Aluraya

Disusun 19 Desember 2026 dari perbandingan panduan Aido Hospita (rawat jalan, IGD, rawat inap, AR/AP dan e-klaim) dengan kode Aluraya. Sebelum dikerjakan, setiap fitur diperiksa ulang di kode, lalu dikerjakan dalam satu putaran: migrasi bila perlu, API, layar, hak akses, audit, tes dan panduan. Tanda ✅ hanya diberikan setelah diuji.

Semua butir di sini bisa dikerjakan tanpa keputusan RS. Butir yang menunggu keputusan ada di bagian terakhir.

## Sprint 1 · Rapikan yang ada dan temukan yang putus

| Kode | Fitur | Hasil yang dilihat pengguna |
|---|---|---|
| A0 | Commit perbaikan papan; tombol "Kembali ke papan" di check-in | Kembali dari check-in membuka papan yang sama |
| G0 | Uji perjalanan IGD dari daftar sampai kasir | ✅ Selesai 19 Desember: [laporan](UJI-G0-PERJALANAN-IGD.md) |
| A1 | Menu aksi (>) di kartu papan | ✅ 20 Des: ringkasan kunjungan, check-in, panggil antrean dan detail pasien dari menu kartu, sesuai hak akses ([panduan](PANDUAN-PAPAN-RAWAT-JALAN.md)) |
| A2 | Jejak perjalanan pasien di kartu | ✅ 20 Des: Daftar → Asesmen → Periksa → Penunjang → Farmasi → Bayar (selesai/berjalan/belum), hanya status tanpa isi klinis |

## Sprint 2 · Cetak

| Kode | Fitur | Hasil |
|---|---|---|
| B1 | Fondasi cetak | ✅ 20 Des: kop RS dari master fasilitas, lembar cetak A4, cetak/cetak ulang bernomor dan tercatat di audit; dokumen pertama bukti pendaftaran rawat jalan ([panduan](PANDUAN-CETAK.md)) |
| B2 | Label pasien dan tiket antrean | ✅ 20 Des: label 50 x 30 mm (nama, No. RM, L/P, tanggal lahir, barcode Code 128), 1–20 salinan per cetak; tiket antrean 80 mm tanpa nama pasien ([panduan](PANDUAN-CETAK.md)) |
| B3 | Kuitansi dan invoice | ✅ 20 Des: invoice terbit (A4, rincian dan sisa tagihan) dan kuitansi (terbilang, cara bayar, tanda tangan kasir) dari kasir, cetak ulang bernomor ([panduan](PANDUAN-CETAK.md)) |
| B4 | Hasil laboratorium dan radiologi | ✅ 20 Des: hanya versi rilis terbaru; lab dengan nilai rujukan dan penanda kritis, radiologi dengan kesan; nama validator dan kode integritas ([panduan](PANDUAN-CETAK.md)) |

## Sprint 3 · Kasir

| Kode | Fitur | Hasil |
|---|---|---|
| C1 | Bayar non-tunai dan gabungan cara bayar | ✅ 20 Des: master cara bayar (bawaan tunai, transfer, debit, kartu kredit, QRIS), non-tunai manual dengan nomor referensi dijurnal ke bank, gabungan hingga 5 cara bayar semua-atau-tidak, rekap non-tunai per shift; belum terhubung ke bank ([panduan](PANDUAN-KASIR-TUNAI.md)) |
| C2 | Draft tagihan otomatis | ✅ 20 Des: daftar "Kunjungan selesai, siap ditagih" (rawat jalan, IGD, rawat inap; 30 hari; belum ada invoice), satu klik memilih semua charge layak; identitas tetap dicocokkan petugas ([panduan](PANDUAN-PETUGAS-INVOICE.md)) |
| C5 | Tab kasir per layanan | ✅ 20 Des: invoice mencatat layanan asal (rawat jalan, IGD, rawat inap), tab layanan di daftar invoice, rekap shift per layanan tunai dan non-tunai ([panduan](PANDUAN-KASIR-TUNAI.md)) |

## Sprint 4 · Papan untuk perawat dan pendaftaran

| Kode | Fitur | Hasil |
|---|---|---|
| A3 | Papan perawat rawat jalan | ✅ 21 Des: menu Klinis → Papan perawat, kolom per dokter, hanya unit dengan penugasan aktif saat ini (diperiksa server); kartu membuka asuhan keperawatan ([panduan](PANDUAN-PAPAN-RAWAT-JALAN.md)) |
| A4 | Keluhan utama saat mendaftar | ✅ 21 Des: checklist dari master katalog "Keluhan" (10 contoh sintetis berkode SNOMED) dan catatan saat check-in; revisi tidak bisa diubah; tampil di ringkasan kunjungan, asuhan perawat, RME dokter dan kartu papan perawat ([panduan](PANDUAN-PAPAN-RAWAT-JALAN.md)) |
| F7 | "Menunggu dijemput" di rawat inap | ✅ 21 Des: panel dan label di bed board dari reservasi bed aktif, dengan lama menunggu; hilang setelah pasien ditempatkan ([panduan](PANDUAN-ANTREAN-KERJA.md)) |
| D1 | Status bayar di antrean farmasi | ✅ 21 Des: penanda menunggu bayar / sudah bayar / ditanggung penjamin di resep menunggu dan pelayanan farmasi, tanpa pemblokiran dan tanpa nominal ([panduan](PANDUAN-ANTREAN-KERJA.md)) |
| D2 | Tab per tahap kerja | ✅ 21 Des: tab dengan jumlah per status di pelayanan farmasi dan kasus lab/radiologi ([panduan](PANDUAN-ANTREAN-KERJA.md)) |

## Sprint 5 · IGD

Disusun ulang dari hasil [uji G0](UJI-G0-PERJALANAN-IGD.md): sisi klinis IGD sudah tersambung, yang putus ada di tarif, ringkasan biaya dan tugas dokter.

| Kode | Fitur | Hasil |
|---|---|---|
| G1 | Tarif otomatis untuk IGD dan rawat inap | ✅ 19 Des: tindakan IGD/rawat inap otomatis; lab/rad/farmasi otomatis untuk IGD bayar sendiri, rawat inap tetap manual |
| G2 | Ringkasan kunjungan untuk episode | ✅ 19 Des: panel perjalanan pasien di halaman episode IGD/rawat inap |
| G3 | Daftar tugas dokter IGD dan rawat inap | ✅ 19 Des: pasien tanpa hasil akhir dan hasil penunjang muncul di tugas dokter |
| G4 | Akun demo kasir dan uji bayar IGD | ✅ 19 Des: akun kasir, invoice, pemeriksa shift |
| G5 | Dokter jaga mengambil dan mendelegasikan pasien | ✅ 19 Des: dokter melihat semua pasien IGD aktif di unitnya, bisa ambil alih dari papan; DPJP mendelegasikan ke dokter yang berwenang ([panduan](PANDUAN-DOKTER-JAGA-IGD.md)) |
| G6 | Perawat mencatat tindakan, BHP dan alkes | ✅ G6a ✅ 19 Des: tindakan perawat sesuai kewenangan per kode menjadi biaya dari master tarif, batal dengan alasan ([panduan](PANDUAN-TINDAKAN-PERAWAT.md)). G6b ✅ 19 Des: BHP/alkes dari gudang unit pasien mengurangi stok Supply; ditagih bila ada tarif BHP, bila tidak masuk tugas billing "tanpa tarif" untuk dilengkapi. G6c ✅ 19 Des: langkah "Tindakan & BHP perawat" di perjalanan pasien episode; biayanya ikut dihitung di langkah Billing, yang tanpa tarif ditandai |
| G7 | Unggah dokumen pendukung ke episode | ✅ 20 Des: berkas dipindai ClamAV lalu ditautkan ke episode; dilihat/diunduh sesuai akses episode, ditarik dengan alasan ([panduan](PANDUAN-DOKUMEN-EPISODE.md)) |
| G8 | Kirim diagnosis IGD ke SATUSEHAT | ⏸ Menunggu dokumen resmi SATUSEHAT untuk kunjungan gawat darurat (Encounter kelas gawat darurat, triase, cara pulang). Kode saat ini hanya mengenal kunjungan rawat jalan (`platform/satusehat/encounter.go`, kelas `AMB`) |

## Sprint 6 · Rawat inap

| Kode | Fitur | Hasil |
|---|---|---|
| F1 | Laporan visite dokter | ✅ 22 Des: dokumen RME "Visite dokter" untuk pasien rawat inap, ditulis DPJP atau dokter rawat bersama; saat final menjadi biaya dari master tarif (satu tarif berlaku dipakai otomatis, lebih dari satu dipilih, tanpa tarif menunggu billing); peringatan visite kedua di hari yang sama; batal dengan alasan menarik biayanya ([panduan](PANDUAN-RAWAT-INAP-HARIAN.md)) |
| F2 | Pemantauan cairan | ✅ 22 Des: tab "Cairan" di asuhan keperawatan IGD/rawat inap; masuk/keluar per jalur dan ml, balance per shift dan 24 jam (hari cairan mulai 07.00 WIB); batal dengan alasan ([panduan](PANDUAN-RAWAT-INAP-HARIAN.md)) |
| F3 | Konsultasi, rawat bersama, ganti DPJP | ✅ 22 Des: DPJP mengajukan konsultasi, rawat bersama atau alih DPJP (rawat inap); konsulen membaca RME sampai menjawab, dokter rawat bersama menulis SOAP/visite sampai diakhiri; alih DPJP berlaku saat dokter tujuan menerima; riwayat DPJP dengan rentang waktu ([panduan](PANDUAN-RAWAT-INAP-HARIAN.md)) |
| F4 | Rencana pulang lengkap | ✅ 22 Des: dokumen RME "Rencana pulang" (IGD/rawat inap): tanggal pulang, obat pulang dari e-resep terkirim, edukasi, jadwal kontrol, catatan pasien; lembar pasien dicetak bernomor ([panduan](PANDUAN-RAWAT-INAP-HARIAN.md)) |
| F5 | Pemeriksaan tagihan rawat inap per kategori | ✅ 22 Des: tab billing "Tagihan rawat inap": biaya per kategori dengan total, visite tanpa tarif bisa ditetapkan di tempat, tanda "sudah diperiksa" yang gugur bila ada biaya baru; episode yang diperiksa masuk "siap ditagih" dengan draft invoice sekali klik ([panduan](PANDUAN-RAWAT-INAP-HARIAN.md)) |

## Sprint 7 · Keuangan

| Kode | Fitur | Hasil |
|---|---|---|
| H1 | Laba rugi dan posisi keuangan | ✅ 24 Des: dari jurnal yang sudah dibukukan, per periode dengan pembanding periode sebelumnya; totalnya sama dengan neraca saldo; cetak bernomor ([panduan](PANDUAN-LAPORAN-KEUANGAN.md)) |
| H2 | Buku besar dan laporan jurnal | ✅ 24 Des: buku besar per akun dengan saldo berjalan, dan laporan jurnal per periode; cetak bernomor ([panduan](PANDUAN-LAPORAN-KEUANGAN.md)) |
| H3 | Pelunasan banyak piutang sekaligus dan lebih bayar | ✅ 24 Des: umur piutang per penjamin; transfer penjamin memilih invoice dari daftar piutang; kelebihan bayar dicatat sebagai titipan di akun liabilitas yang dipilih, dengan persetujuan petugas kedua ([panduan](PANDUAN-LAPORAN-KEUANGAN.md)) |
| H4 | Laporan harga pembelian | ✅ 24 Des: tab "Riwayat harga" di Stok & gudang: harga terakhir, terendah, tertinggi, perubahan, dan perbandingan antarpemasok ([panduan](PANDUAN-LAPORAN-KEUANGAN.md)) |

## Sprint 8 · Waktu layanan rawat jalan

| Kode | Fitur | Hasil |
|---|---|---|
| I1 | Matriks data wajib | ✅ 24 Des: kolom per jenis kunjungan ditandai ada, sebagian atau belum, dengan urutan kekurangan yang disarankan ditutup ([matriks](MATRIKS-DATA-WAJIB.md)). Masih perlu dicocokkan dengan dokumen resmi dan disahkan RS |
| I2 | Jam datang dan waktu setiap tahap | ✅ 24 Des: tombol "Pasien datang", garis waktu datang sampai kasir di rincian kunjungan; panggilan ulang tidak menghapus jam panggilan pertama ([panduan](PANDUAN-WAKTU-LAYANAN.md)) |
| I3 | Lama tunggu di layar kerja | ✅ 24 Des: papan rawat jalan dan papan perawat menampilkan tahap yang ditunggu dan sejak kapan ([panduan](PANDUAN-WAKTU-LAYANAN.md)) |
| I4 | Laporan harian rawat jalan | ✅ 24 Des: kunjungan per poli, dokter dan penjamin; rata-rata, median dan terlama per tahap; jumlah waktu tidak lengkap; cetak bernomor dan CSV ([panduan](PANDUAN-WAKTU-LAYANAN.md)) |

## Nanti · Fitur besar

- B5: surat dari template (sakit, rujukan, keterangan). Mesin dan contoh sintetis bisa dibuat; format final menunggu contoh dari RS.
- F8: jadwal operasi.
- E1: anjungan nomor antrean (perlu keputusan perangkat dan printer).
- E2: antrean online BPJS dan durasi pelayanan (perlu dokumen API resmi dan kunci uji).

## Keputusan yang ditunda

Dicatat atas permintaan pemilik produk; akan ditanyakan bersama saat aplikasi sudah lebih jauh. Sampai diputuskan, fitur terkait tidak dibuat atau memakai perilaku paling aman.

| No | Keputusan | Fitur terkait | Perilaku sementara |
|---|---|---|---|
| 1 | Batas diskon tanpa persetujuan | C3 | Semua diskon lewat persetujuan (seperti sekarang) |
| 2 | Aturan pembulatan tagihan | C4 | Tanpa pembulatan |
| 3 | Daftar cara bayar yang dipakai RS | C1 | Daftar bawaan di master, bisa diubah admin |
| 4 | Isi dan ukuran label pasien | B2 | Isi bawaan, ukuran umum |
| 5 | Daftar surat dan contoh formatnya | B5 | Belum dibuat |
| 6 | Daftar keluhan untuk checklist | A4 | Contoh sintetis di master |
| 7 | Obat boleh diserahkan sebelum bayar untuk penjamin | D1 | Hanya penanda, tanpa pemblokiran |
| 8 | Titip kamar: tarif kelas yang dipesan atau kamar yang ditempati | F6 | Belum dibuat |
| 9 | Perawat mencatat visite atas nama dokter, lalu dokter mengonfirmasi | F1 | Hanya dokter yang mencatat |
| 10 | Aturan PPN dan PPh untuk obat dan pembelian | H5 | Belum dibuat |
| 11 | Kode booking per dokter (seperti CF001) | Papan rawat jalan | Belum dibuat |
| 12 | Interval skrining ulang dari komite RS | 3d-2 | Belum dibuat |
| 13 | Tindakan yang boleh dilakukan perawat tanpa order dokter | G6a | Hanya kode yang menjadi kewenangan (privilege) perawat di unit itu; tindakan yang perlu persetujuan khusus tetap lewat order dokter |
| 14 | BHP yang sudah termasuk dalam tarif tindakan | G6b | BHP hanya ditagih bila punya tarif aktif sendiri |
| 15 | Pembatalan BHP membuat seluruh batch dikarantina (aturan retur Supply) | G6b | Mengikuti aturan Supply: batch dikarantina sampai petugas gudang lain melepasnya |
| 16 | Siapa boleh mencatat BHP: semua perawat yang bertugas atau per kewenangan | G6b | Semua perawat/bidan yang sedang bertugas di unit pasien |
| 17 | Logo RS di kop cetak (berkas, ukuran, posisi) | B1 | Kop hanya teks: nama, alamat, kontak, izin |
| 18 | Cetak ulang perlu alasan atau persetujuan | B1, B3 | Cetak ulang bebas, selalu bernomor dan tercatat di audit |
| 19 | Draft invoice dibuat sistem tanpa klik saat kunjungan selesai | C2 | Diputuskan 20 Des: antrean "siap ditagih" plus satu klik; konfirmasi identitas tetap oleh petugas |
| 20 | Jam shift untuk balance cairan | F2 | Pagi 07–14, sore 14–21, malam 21–07 WIB; hari cairan mulai 07.00 |
| 21 | Visite kedua oleh dokter yang sama di hari yang sama | F1 | Tetap ditagih, dokter melihat peringatan sebelum menyimpan |
| 22 | Komponen tarif visite: per kelas, per dokter atau per spesialisasi | F1 | Memakai tarif visite yang ada di master untuk penjamin dan kelas pasien |
| 23 | Dokter konsulen/rawat bersama wajib punya penugasan dan kewenangan di unit pasien | F3 | Cukup akun dokter aktif dan permintaan dari DPJP; alih DPJP tetap memeriksa penugasan dan kewenangan di unit pasien |
| 24 | Siapa mencetak rencana pulang (dokter saja, atau perawat juga) | F4 | Dokter yang dapat membuka RME pasien |
| 25 | Biaya baru dari kunjungan lain pasien yang sama ikut menggugurkan tanda periksa tagihan | F5 | Ya, setiap biaya baru untuk pasien itu setelah diperiksa (aman: periksa ulang) |
| 26 | Dokter rawat bersama dan konsulen boleh melihat data asuhan keperawatan (termasuk cairan) | F2, F3 | Belum bisa; hanya RME. DPJP tetap bisa melihat |
| 27 | Susunan dan nama baris laporan keuangan sesuai standar akuntansi RS | H1 | Dikelompokkan menurut kategori akun di COA |
| 28 | Titipan lebih bayar penjamin: dipakai untuk invoice lain atau dikembalikan | H3 | Hanya dicatat sebagai liabilitas; belum bisa dipakai atau dikembalikan |
| 29 | Penjamin membayar kurang dari tagihan: dihapuskan, ditagih ke pasien, atau tetap ditagih | H3 | Sisanya tetap menjadi piutang penjamin |
| 30 | Batas waktu tunggu yang dianggap terlalu lama per tahap | I3, I4 | Hanya angka, tanpa warna peringatan |
| 31 | Kapan pelayanan farmasi dianggap mulai dan selesai | I2, I4 | Mulai saat resep diterima farmasi, selesai saat semua obat diserahkan |
| 32 | Siapa yang boleh melihat laporan harian rawat jalan | I4 | Admin dan manajemen (`frontdesk.report`) |
| 33 | Jam yang lupa dicatat boleh diisi belakangan | I2 | Tidak boleh; kunjungan dihitung sebagai tidak lengkap |
