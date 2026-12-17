# SDM dan penggajian bulanan

Sprint 8 · SOP-16 dan SOP-15 · UAT-18A · Migrasi 115–117

Gunakan data sintetis untuk latihan. Setiap fasilitas memiliki satu penggajian aktif per bulan kalender WIB. Pilih bulan yang sudah berakhir. Pastikan semua pegawai yang akan dibayar memiliki shift dan periode akuntansi untuk tanggal beban serta pembayaran masih terbuka.

## Petugas dan akses

Administrator dapat menyiapkan akun terpisah melalui [Pengguna & akses](http://localhost:3100/access). Migrasi menambahkan peran tanpa membuat akun atau memberikan hak baru kepada admin. Gunakan [masuk dengan verifikasi](http://localhost:3100/login?verify=1) dan selesaikan aktivasi autentikator bila diminta. Sesi demo yang hanya menggunakan kata sandi tidak cukup untuk pekerjaan ini.

| Petugas | Menu dan tugas |
|---|---|
| `hr_maker` | [SDM → Roster & presensi](http://localhost:3100/people/attendance) untuk mengajukan shift, kehadiran dan koreksi. |
| `hr_reviewer` | Memeriksa shift, bukti kehadiran, lembur dan koreksi. |
| `payroll_maker` | [SDM → Payroll & slip](http://localhost:3100/people/payroll) untuk memeriksa rekap dan menghitung gaji. |
| `payroll_reviewer` | Memeriksa komponen setiap staf, mengembalikan atau mengesahkan penggajian. |
| `finance_maker` dan `finance_reviewer` | [Akuntansi → Penggajian](http://localhost:3100/revenue/accounting?tab=payroll) untuk memproses rekap, dokumen beban dan pembayaran secara terpisah. |
| `finance_poster` | Membukukan jurnal yang telah diperiksa ke buku besar native. |
| `finance_viewer` | Menelusuri rekap keuangan sesuai hak baca. |

Hanya dua peran payroll yang dapat melihat rincian gaji dan slip. Keuangan menerima nilai total per periode. Pisahkan pembuat, pemeriksa, penerima gaji dan petugas pembukuan. Hubungkan identitas staf dengan akun yang tepat agar pemeriksaan persetujuan diri berlaku. Jangan mencantumkan nama, nomor rekening pribadi atau nominal per staf dalam referensi dokumen untuk Keuangan.

## 1. Terbitkan shift dan periksa kehadiran

1. Pilih **Ajukan shift**. Cari penugasan staf di unit yang aktif sepanjang shift. Masukkan awal dan akhir dalam WIB, alasan serta referensi bukti. Durasi maksimal 24 jam. Shift yang melewati tengah malam masuk ke bulan tanggal mulai.
2. Pemeriksa lain memilih **Setujui shift** atau **Tolak**. Selesaikan usulan yang masih tertunda sebelum membuat jadwal pengganti yang bertumpang tindih.
3. Pilih **Catat presensi**. Isi jam masuk dan pulang untuk **Hadir**, atau pilih **Izin / cuti** atau **Tidak hadir** setelah shift berakhir. Menit kerja dihitung dari waktu hadir di dalam shift. Kelebihan waktu di luar shift masuk ke rekap lembur setelah diperiksa. Izin dan tidak hadir menyumbang nol menit.
4. Pemeriksa mencocokkan bukti dan memilih **Setujui presensi**. Jika ada kekeliruan, gunakan **Ajukan koreksi** dan periksa **Riwayat**. Penolakan koreksi mempertahankan catatan yang sebelumnya disahkan.

Selesaikan presensi yang tertunda sebelum penonaktifan rutin staf. Bila penugasan sudah berakhir dan presensi tertahan, eskalasikan ke penanggung jawab SDM. Pencabutan akses klinis tetap mengikuti waktu efektifnya. Presensi yang sudah disahkan tetap diperhitungkan.

## 2. Kunci rekap dan terbitkan slip

1. Pilih **Hitung gaji**. Periksa jumlah staf dan shift dengan daftar pegawai RS. Rekap mencakup 1–1.000 staf dengan shift pada bulan tersebut. Staf tanpa shift tidak muncul. Selesaikan semua usulan dan catatan yang belum disetujui sebelum mengajukan.
2. Masukkan nilai rupiah bulat sesuai keputusan RS. Rumus `IDR-MIN-1` menghitung **bruto = gaji pokok + menit kerja × tarif reguler + menit lembur × tarif lembur + jasa medis**. Nilai **neto = bruto − potongan** harus positif per staf. Untuk jasa medis positif, isi referensi rekap unik per staf yang telah disahkan.
3. Periksa pratinjau, isi referensi persetujuan komponen dan pilih **Kunci presensi & ajukan**. Bila data berubah selama pengisian, muat ulang dan periksa lagi.
4. Pemeriksa memilih **Kembalikan** dengan alasan bila presensi harus diubah. SDM dapat mengoreksi dan memeriksa ulang. Pembuat memilih **Hitung ulang** lalu **Ajukan versi baru**. Versi terdahulu tersimpan.
5. Pemeriksa independen memilih **Periksa & sahkan**. Setelah final, buka **Lihat slip**. Pengesahan mengunci data dan meneruskan satu rekap ke Keuangan. Slip final belum membuktikan bahwa dana telah dibayarkan.

## 3. Bukukan beban dan cocokkan bank

1. Di **Penggajian**, pilih **Ajukan beban gaji**. Pilih akun beban, utang gaji dan, bila ada, utang potongan. Tanggal beban mengikuti hari terakhir bulan gaji. Isi referensi bukti dan minta pemeriksa lain memverifikasi.
2. Setelah dokumen disetujui, siapkan jurnal dari sumber. Periksa dan bukukan melalui [alur buku besar](PANDUAN-BUKU-BESAR-NATIVE.md). Tahap **Cocokkan mutasi bank** terbuka setelah jurnal beban dibukukan.
3. Di [Kas & bank](http://localhost:3100/revenue/cash-bank), siapkan satu mutasi keluar yang sudah disetujui dan belum digunakan. Tanggal buku harus berada setelah batas awal rekening dan pada atau setelah akhir bulan gaji. Nilai harus persis sebesar total neto. Jika pembayaran terpecah atau nominal berbeda, hentikan pencocokan dan telusuri bukti.
4. Kembali ke **Penggajian**, pilih mutasi lalu **Ajukan pembayaran**. Pemeriksa mencocokkan bukti. Setelah disetujui, siapkan, periksa dan bukukan jurnal pembayaran. Periksa status **Pembayaran dibukukan**, aktivitas rekening, rekonsiliasi bank, arus kas dan saldo akun.
5. Sebelum [tutup buku](PANDUAN-PERIODE-AKUNTANSI.md), cocokkan penggajian final dengan beban serta setiap pembayaran yang sedang diproses dengan jurnalnya. Utang yang sudah dibukukan dan belum dibayar dapat berlanjut ke periode berikutnya.

## Latihan dua staf

Pilih tanggal 2 bulan lalu. Gunakan referensi uji baru untuk setiap latihan. Untuk mengulang skenario tanpa mengisi aplikasi lokal, jalankan `make test-payroll` dari akar proyek. Pengujian memakai PostgreSQL sementara yang terpisah dan menghapus database uji setelah selesai.

| Komponen | Staf A | Staf B |
|---|---:|---:|
| Shift | 08.00–16.00 | 08.00–16.00 |
| Presensi awal → koreksi | 08.00–16.30 → 08.00–16.45 | Izin disetujui |
| Gaji pokok | Rp1.000.000 | Rp500.000 |
| Tarif kerja per menit | Rp500 | Rp100 |
| Tarif lembur per menit | Rp1.000 | Rp200 |
| Jasa medis | Rp50.000 | Rp0 |
| Potongan | Rp20.000 | Rp0 |
| Neto setelah koreksi | Rp1.315.000 | Rp500.000 |

Draf pertama menghasilkan neto Rp1.800.000. Kembalikan draf, setujui koreksi 15 menit, lalu hitung ulang. Neto menjadi **Rp1.815.000**. Pastikan pemeriksa yang ikut membuat versi sebelumnya tidak bisa mengesahkan. Tolak mutasi dengan nilai berbeda. Setelah pembukuan, pengiriman ulang permintaan yang sama tetap menghasilkan dua jurnal berikut.

| Sumber | Debit | Kredit |
|---|---|---|
| Beban | Beban gaji Rp1.835.000 | Utang gaji Rp1.815.000 dan utang potongan Rp20.000 |
| Pembayaran | Utang gaji Rp1.815.000 | Bank Rp1.815.000 |

Saldo utang gaji untuk contoh ini nol. Utang potongan Rp20.000 masih terbuka.

## Batas Sprint 8

Tarif, potongan dan jasa medis berasal dari rekap manual. Belum ada pembagian jasa otomatis dari Billing, perhitungan pajak, penyetoran potongan, transfer dana, pembayaran bertahap, pembatalan payroll final, tukar shift atau publikasi otomatis ke jadwal poli. Jika dokumen final keliru, hentikan langkah berikutnya dan eskalasikan ke SDM dan Keuangan. Jangan membuat periode pengganti atau membukukan pembayaran kedua.
