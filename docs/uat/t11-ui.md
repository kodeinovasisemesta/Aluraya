# T11 — Panduan layar billing, kasir dan klaim

Tanggal: 1 Desember 2026, Asia/Jakarta. Lingkup: frontend development Next.js/Chakra UI pada kontrak Revenue/Finance T11. Penerimaan SOP, akun profesi, kode akun, bukti kas dan profil penjamin tetap mengikuti pemilik proses RS.

## Ruang kerja dan kewenangan

- `/billing`: sumber charge/paket, invoice/piutang, review paket, shift, pembayaran, deposit, koreksi, refund, rekonsiliasi dan Finance.
- `/billing/invoices/{id}`: identitas aktif, sumber invoice, bagian pasien/penjamin, receipt/alokasi, kredit/refund dan histori.
- `/claims`: worklist kelengkapan, daftar kasus, pembuatan dari invoice penjamin serta profil skema.
- `/claims/cases/{id}`: sumber klinis final, coding, bukti/grouper, versi paket, handoff/respons dan histori.

Baseline teknis memakai akun administrator ber-MFA dengan permission `billing.read/write/review`, `claims.read/write/review` serta permission Finance yang sesuai. Kontrol reviewer dinonaktifkan bagi pengusul sendiri. Server tetap memeriksa actor, sumber, versi, identitas dan pemisahan kewenangan saat aksi serta replay; pembatasan tampilan tidak menggantikannya.

## SOP sumber sampai penerimaan

1. Pilih pasien melalui pencarian MPI, cocokkan nama/MRN dan pembeda identitas. Detail identitas aktif diambil ulang sebelum pemilihan dipakai. Hasil pencarian lama dibuang ketika kriteria berubah; permintaan lama tidak boleh menimpa pilihan baru.
2. Pada **Sumber & paket**, periksa charge aktual, encounter, bagian pasien/penjamin dan masalah rekonsiliasi. Sumber yang tidak layak tidak dapat dipilih. Pilihan dipertahankan antarhalaman, tetapi tidak boleh mencampurkan encounter atau menggandakan komponen paket.
3. Untuk paket, pilih versi tarif, jumlah paket utuh, waktu layanan serta kontrak/penjamin/kelas bila berlaku. Waktu awal mengikuti `effective_at` charge komponen aktual terakhir; daftar tarif dibaca dengan parameter `at` yang sama. Tanggal WIB wajib sama dengan komponen terakhir dan perubahan charge/waktu menghapus pilihan tarif lama. Reviewer berbeda memeriksa pemenuhan komponen dan selisih alokasi terhadap charge asal. Kelompok paket approved dapat diikat ke invoice sekali; sumber historis tetap tersedia.
4. Buat draft invoice dari charge aktual atau kelompok paket approved, isi jatuh tempo dan bukti. Role **Petugas invoice** terbatas memilih charge langsung yang belum terikat dari worklist, mengambil konteks identitas terkini dari Billing, membuat draft dan menerbitkan tanpa akses MPI umum. Invoice dari paket memerlukan petugas lain yang berwenang. Petugas invoice dapat mengajukan pembatalan draft sendiri untuk reviewer berbeda; lihat [panduan pembatalan draft](../PANDUAN-PEMBATALAN-DRAFT-INVOICE.md). Telaah rincian dan terbitkan invoice. Status invoice dipisahkan dari status saldo dan penerimaan uang; penerbitan tidak mengubah fakta pulang klinis.
5. Buka shift kas sendiri dengan kas awal aktual. Pada invoice issued, pilih bagian pasien atau penjamin, jumlah rupiah utuh, shift terbuka serta waktu dan bukti uang diterima. Transaksi tunai harus menghasilkan receipt, alokasi dan Finance bersama; kegagalan owner tidak dinyatakan sebagai penerimaan sukses.
6. Deposit diterima atas pasien dan mempunyai receipt sendiri. Aplikasi deposit ke invoice mengurangi kewajiban pasien dari saldo deposit yang tersedia, tanpa receipt penerimaan kedua. Saldo yang dicadangkan untuk refund tetap dibedakan dari saldo bebas.
7. Hitung kas fisik saat menutup shift. Status closing membekukan pergerakan tunai baru, lalu reviewer berbeda meninjau kas diharapkan, hasil hitung dan selisih. Reviewer dapat mengembalikan hitungan untuk diperbaiki; pemilik mengajukan hitung ulang dan bukti. Pergerakan tunai tetap beku sepanjang proses dan histori mempertahankan hitungan serta keputusan sebelumnya. Selisih tidak dihapus sebagai write-off otomatis.

Seluruh nominal tetap berupa string IDR utuh dan disajikan tanpa konversi ke floating point. Tampilan penjumlahan menggunakan integer presisi; kalkulasi dan batas transaksi tetap ditetapkan owner backend. Form penerimaan dan aplikasi deposit mempertahankan key yang sama untuk intent yang sama, termasuk sesudah respons berhasil sampai form ditutup. Waktu awal form dibekukan saat intent dibuka sehingga retry tidak berubah hanya karena rerender.

## Pembayaran digital dan hasil belum pasti

Pilihan digital mengikuti `/revenue/billing/capabilities`. Adapter yang belum dikonfigurasi tidak menampilkan pilihan penerimaan digital aktif. Form tidak menerima status paid, tanda tangan provider atau klaim sukses dari pengguna.

Intent yang dibuat belum menjadi uang diterima. Dispatch dan rekonsiliasi meminta kontrak provider melalui server; pending/dispatching/unknown mempertahankan reservasi sampai bukti definitif. Tautan checkout yang sah dapat dibuka, tetapi redirect browser tidak mengonfirmasi pembayaran. Receipt hanya ditampilkan setelah konfirmasi yang diverifikasi owner.

## Koreksi, retur dan refund

Untuk credit note bersumber retur farmasi, administrator dapat menetapkan akun **Petugas pengajuan retur** dan **Reviewer kredit retur** yang berbeda. Kedua role memerlukan MFA sesuai konfigurasi, dan kewenangannya tidak mencakup pembayaran, refund, diskon, void atau kredit umum. Lihat [panduan role kredit retur](../PANDUAN-ROLE-KREDIT-RETUR.md).

1. Ajukan diskon, credit note atau void dengan alokasi pasien/penjamin dan bukti. Reviewer berbeda meninjau sumber terbaru. Kredit dapat mengurangi kewajiban atau membentuk kelebihan pembayaran yang dapat direfund; charge klinis historis tidak ditulis ulang.
2. Bila credit note berasal dari retur farmasi, petugas Billing dapat membuka tab **Retur farmasi** untuk melihat retur yang belum memiliki keputusan finansial. Daftar menunjukkan nomor RM, waktu dan kandidat invoice, termasuk retur yang belum memiliki invoice. Jika status **Kredit menunggu review**, buka **Review koreksi** alih-alih mengajukan ulang. Untuk retur lainnya, pilih **Buka invoice terkait**. Alternatifnya, buka rincian retur di Farmasi dan pilih **Cari invoice terkait** jika memiliki akses Billing; pilih kandidat lalu **Buka invoice terkait**. Jika tidak memiliki akses Billing, sampaikan ID retur lengkap yang ditampilkan kepada petugas Billing. Cocokkan pasien dan invoice, buka pengajuan credit note, lalu jalankan **Periksa valuasi retur**. Pencarian kandidat bukan valuasi atau persetujuan dan dapat menghasilkan daftar kosong. Retur line langsung memakai proporsi kumulatif sumber dan pembulatan IDR owner; nominal ditampilkan sebagai hasil owner. Retur komponen paket memerlukan valuasi manual dalam batas alokasi paket dan persetujuan dua pihak. Retur bernilai nol tetap dapat direview tanpa menciptakan uang.
3. Ajukan refund dari pembayaran confirmed atau saldo deposit yang tersedia. Proposal pending belum mengeluarkan uang. Reviewer menyetujui/menolak, kemudian executor mencatat pengeluaran tunai aktual dari shift sendiri dengan waktu serta referensi penerima. Digital refund memerlukan adapter dan bukti provider yang sah.
4. Receipt penerimaan asal tetap immutable. Persetujuan refund, eksekusi uang keluar, alokasi deposit serta koreksi mempunyai jejak terpisah; klik ulang atau pengajuan paralel tetap diperiksa owner terhadap saldo sumber.

## Casemix dan paket klaim

1. Siapkan profil skema/grouper, dokumen wajib dan mode sumber yang disahkan. VClaim reference dan E-Klaim handoff terpisah; profil manual tidak mengaktifkan koneksi jaringan. Profil draft dapat diedit; revisi aktif dibuat sebagai draft baru dan diperiksa reviewer berbeda.
2. Buat kasus dari invoice terbit dengan bagian penjamin positif. Jenis penjamin profil wajib cocok dengan snapshot historis invoice yang diverifikasi server. Pilihan profil menampilkan jenisnya, dan detail kasus menampilkan jenis penjamin dari owner. UI membaca ulang identitas, encounter dan versi melalui owner invoice. Fakta klinis final ditampilkan sebagai sumber, bukan RME yang dapat diedit coder.
3. Catat coding dari katalog aktif dengan sistem/versi owner, posisi diagnosis serta referensi klinis. Penggantian menyimpan baris baru dan mempertahankan asal. Coding merupakan interpretasi dokumenter petugas, bukan rekomendasi diagnosis otomatis.
4. Catat ringkasan klinis final dari ID/hash owner, rincian invoice dari content hash owner, dan bukti lain secara eksplisit. Hasil grouper dimasukkan dari sumber manual dengan versi profil, nilai, referensi dan hash hasil; form tidak menjalankan grouper eksternal.
5. Tuntaskan deficiency sebelum membuat versi paket. Paket menyimpan isi/harga/sumber pada saat dibuat. Isi snapshot coding, bukti, grouper dan jumlah dapat diperiksa sebelum persetujuan; reviewer tidak hanya melihat hash. Approval memeriksa ulang sumber serta memerlukan pengakuan selisih nilai bila relevan.
6. Ekspor terlindungi hanya tersedia untuk paket reviewed. Catat handoff yang benar-benar dilakukan dengan kanal, waktu dan referensi eksternal. Ekspor/handoff tidak menyatakan acknowledgement API atau penerimaan uang.
7. Respons pending/unknown/rejected/accepted diajukan sebagai bukti lalu disetujui reviewer independen. Pending/unknown tidak dihapus dengan membuat pengiriman baru. Koreksi memakai alasan dan paket versi berikutnya, mempertahankan dokumen/respons terdahulu.
8. Rekonsiliasi receipt penjamin menentukan settlement klaim. Penerimaan pasien tidak dianggap pembayaran penjamin. Selisih accepted terhadap invoice dan sisa AR tetap terlihat, tanpa write-off otomatis. Perubahan receipt/refund atau konten finansial menampilkan kebutuhan rekonsiliasi; status paid lama tidak dipercaya sebagai keadaan terkini tanpa owner proof.

## Finance, rekonsiliasi dan batas tampilan

Mapping kas/bank/deposit/diskon memerlukan draft, submit dan reviewer berbeda dari pembuat/editor/submitter. Penerimaan juga merujuk mapping AR historis sumber. Intent Finance menampilkan baris debit/kredit dan sumber aktual, dengan status `native_pending`; UI tidak menyediakan tombol untuk mengklaim posted GL atau delivered ERP.

Rekonsiliasi ditampilkan per invoice atau per halaman dengan sisa pasien, sisa penjamin, kredit, penerimaan dan masalah sumber. Telusuri semua halaman sebelum menyimpulkan seluruh fasilitas. Batas list20 per halaman dan metadata has_more berasal dari API; referensi dan detail mengikuti batas kontrak owner.

Perubahan form dijaga saat perpindahan tab/halaman dan reload. Filter/pencarian pasien tidak diperlakukan sebagai transaksi belum tersimpan. Input actual-time menggunakan WIB dengan detik/milidetik; ID transaksi tidak diubah oleh formatting uang. Tidak ada data contoh, akun default atau pembayaran simulasi yang dipasang pada layar utama.

## Verifikasi frontend

`npm run web:lint`, `npm run web:typecheck` dan production build telah lulus pada implementasi T11, termasuk keempat route baru. Log engineering berada pada `work/t11-web-lint.log`, `work/t11-web-typecheck.log` dan `work/t11-web-build.log`.

`tests/t11-ui.mjs` merupakan verifikasi opsional pada database sintetis `--ui-review` terpisah. Script memerlukan `PLAYWRIGHT_MODULE_URL` yang menunjuk instalasi Playwright lokal serta fixture privat `work/t11-ui-fixture.json`. Kredensial dibaca ke memori dan disamarkan pada laporan. Mode `--release` menulis marker hanya jika semua pemeriksaan lulus.

Pada 1 Desember 2026, `tests/t11-ui.mjs --release` lulus **7 kelompok pemeriksaan aktual** pada fixture/database sintetis terpisah:

1. Login/TOTP dan daftar billing pada desktop1440 serta seluler390.
2. Pemilihan/pembukaan shift kas melalui UI dengan bukti kas awal.
3. Penerimaan tunai parsial1IDR melalui UI, satu receipt confirmed dan pertambahan alokasi pasien tepat1IDR terhadap keadaan awal run.
4. Credit note1IDR melalui UI; pengusul tidak dapat menyetujui sendiri, reviewer berbeda mencatat koreksi independen.
5. Coding diagnosis dan bukti rincian invoice klaim disimpan melalui UI memakai referensi owner saat ini.
6. Seluruh tab detail billing/klaim pada seluler390 tanpa overflow dokumen.
7. Screenshot desktop tanpa permintaan API gagal atau error runtime browser.

Log aktual: `work/t11-ui.log`; marker keberhasilan: `work/t11-ui-done`. Capture billing dan klaim berada pada `outputs/ALURAYA-BILLING-T11.png` serta `outputs/ALURAYA-KLAIM-T11.png` di workspace keluaran. Keduanya telah diinspeksi visual: saldo, status, deficiency, sumber dan tombol terbaca tanpa clipping pada desktop.

Run pertama menemukan guard perubahan form pada detail klaim masih memakai konteks luar. Komponen detail kemudian dipasang di dalam provider workspace yang sama dengan form/mutation, sehingga penyimpanan membersihkan status dirty/busy dan navigasi lanjut kembali bekerja. Run lulus dapat melanjutkan fixture sebelumnya: penggantian coding/bukti mempertahankan histori, dan setiap delta finansial dibandingkan dengan saldo awal run tersebut.

Alignment picker tarif historis dan label jenis penjamin ditambahkan sesudah capture browser; pemeriksaan package/frontend akhir tercatat pada log engineering. Helper waktu aktual juga diperiksa untuk leap-day historis WIB, urutan timestamp dengan offset berbeda, roundtrip `at`, input belum lengkap, sumber kosong dan timestamp invalid; hasil lulus pada `work/t11-package-time-check.log`. Bukti ini adalah verifikasi aplikasi development pada data sintetis. Pengesahan UAT klinis/keuangan RS dan aktivasi provider produksi mengikuti pemilik proses masing-masing.
