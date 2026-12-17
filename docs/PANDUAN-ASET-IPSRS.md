# Sprint 6 · Aset dan pemeliharaan alat medis

Gunakan [Aset & IPSRS](http://localhost:3100/supply?tab=equipment) untuk memastikan alat yang dipilih untuk suatu layanan masih laik sepanjang sesi. Panduan ini menjalankan SOP-12 dan FR-SUP-06 pada jadwal poli dan radiologi. Gunakan data sintetis untuk latihan.

## Persiapan

- Terapkan migrasi 109–111 sebagai satu paket sebelum menjalankan API dan web yang baru. Akun lama tidak berpindah peran. Administrator dapat menugaskan dua akun berbeda pada fasilitas yang sama melalui pengelolaan pengguna.
- Siapkan lokasi aktif di gudang aktif. Siapkan satu [kartu aset tetap](PANDUAN-ASET-TETAP.md) yang sudah disetujui dari saldo awal atau penerimaan PO berseri. Persetujuan kartu cukup untuk pendaftaran operasional. Nilai buku tetap menunggu jurnal dibukukan.
- Untuk radiologi, inventarisasi dulu seluruh modalitas dan studi manual yang belum dimulai. Sejak **alat pertama dengan kode modalitas didaftarkan** di suatu fasilitas, semua jadwal radiologi di fasilitas itu memerlukan alat terdaftar yang tersedia, termasuk selama alat pertama masih menunggu pemeriksaan. Siapkan pemeriksa dan waktu peralihan. Jadwal lama tanpa alat perlu ditautkan sebelum pemindaian. Periksa terlebih dahulu studi lama yang sudah memiliki referensi PACS karena jadwalnya terkunci.

| Peran | Tugas dan batas akses |
| --- | --- |
| Teknisi IPSRS · `ipsrs_technician` | Daftarkan aset, ubah penempatan, catat kerusakan, rencanakan pekerjaan, catat pelaksanaan dan hasil uji. |
| Pemeriksa IPSRS · `ipsrs_reviewer` | Tinjau bukti dan putuskan kelayakan. Pengaju dan setiap akun yang terlibat dalam perintah kerja tersebut tidak dapat memeriksa hasilnya sendiri. |
| Petugas jadwal | Periksa alat dan waktu, tangguhkan sesi, tindak lanjuti booking dan publikasikan penggantinya. |
| Petugas radiologi | Pilih alat dan waktu, periksa ulang saat pemindaian, ganti alat atau waktu sebelum pemeriksaan dimulai. |
| Keuangan | Tinjau kartu aset, lokasi operasional, status, tenggat dan penyusutan. Mutasi Finance tetap mengikuti verifikasi sesi dan persetujuan. |

Peran IPSRS tidak memberikan kewenangan mengelola harga pembelian, jurnal atau pembayaran. Gunakan bukti yang dapat dirujuk kembali, misalnya nomor laporan pengujian. Jangan tulis data pasien dalam tiket atau catatan teknis.

## Uji satu alat dari pendaftaran hingga kembali laik

1. Sebagai teknisi, buka **Daftarkan alat**, pilih kartu aset, periksa nomor seri, pilih lokasi, isi penanggung jawab dan referensi pemeriksaan awal. Nomor seri harus unik dalam satu fasilitas dan cocok dengan penerimaan PO bila ada. Untuk alat poli biasa, biarkan kode modalitas kosong.
2. Untuk latihan, tetapkan pemeliharaan 14 hari dan kalibrasi 60 hari dari hari ini. Simpan. Alat berstatus **Perlu pemeriksaan** dan belum dapat digunakan. Coba daftarkan kembali kartu yang sama. Kartu sudah keluar dari daftar calon.
3. Masuk sebagai pemeriksa. Buka **Periksa kelayakan** dari daftar tugas, cocokkan seri, penempatan, tanggal dan bukti, lalu simpan keputusan beserta alasan dan referensi. Setelah disetujui, pastikan alat tersedia. Teknisi mendapat tugas tenggat 30 hari. Gunakan **Ubah penempatan** untuk mencatat penanggung jawab atau lokasi baru.
4. Di [Jadwal & cuti](http://localhost:3100/frontdesk/schedules), buat sesi poli untuk besok dengan unit, dokter dan tindakan yang valid. Pilih waktu lalu alat tadi. Simpan dan publikasikan. Coba pilih alat yang sama pada sesi lain yang waktunya bertumpang tindih. Sistem menolak benturan, termasuk pemesanan lintas poli dan radiologi. Dua sesi boleh berdampingan jika akhir sesi pertama sama dengan awal sesi berikutnya.
5. Kembali ke IPSRS dan pilih **Laporkan kerusakan**. Catat nomor tiket unik, alasan dan bukti. Pastikan alat berhenti tersedia segera. Lihat jumlah sesi dan studi terdampak pada rincian alat. Petugas berwenang memeriksa [jadwal terkendala alat](http://localhost:3100/frontdesk/schedules?equipment=blocked) dan [daftar kerja radiologi](http://localhost:3100/diagnostics?kind=radiology).
6. Untuk poli, periksa booking yang masih aktif sebelum **Tangguhkan jadwal**. Tindak lanjuti pasien sesuai prosedur unit. Petugas memilih pengganti, mencatat alasan, memublikasikan ulang dan menjadwalkan ulang booking yang perlu ditindaklanjuti. Sesi yang sudah dimulai memerlukan koordinasi dengan unit untuk mengatur layanan berikutnya. Sistem tidak memindahkan pasien otomatis. Pencatatan kejadian pada layanan yang sedang berjalan tetap menjadi tanggung jawab unit.
7. Pada alat rusak pilih **Buat perintah kerja → Perbaikan**. Isi nomor baru, teknisi, waktu mulai dan akhir, pekerjaan dan bukti. Bila perlu, **Ubah jadwal kerja** sebelum dimulai. Saat waktunya tiba pilih **Mulai pekerjaan**, lalu **Catat hasil pengujian**. Riwayat mempertahankan waktu rencana, waktu aktual, pelaku, hasil dan referensi bukti.
8. Hasil gagal atau penolakan pemeriksa membuat alat berstatus **Rusak**. Buat perintah kerja baru untuk tindak lanjut. Hasil lulus masuk pemeriksaan independen. Setelah disetujui, periksa kembali ketersediaan, lokasi, status batch dan tenggat lain. Perbaikan tidak memperpanjang tenggat pemeliharaan maupun kalibrasi.
9. Untuk menguji **Pemeliharaan** atau **Kalibrasi**, mulai dari alat laik atau lewat tempo. Rencanakan pekerjaan dan ulangi langkah pelaksanaan. Isi tanggal berikutnya untuk pekerjaan yang lulus. Tanggal berubah hanya untuk jenis pekerjaan yang disetujui. Periksa riwayat dan daftar tugas setelah keputusan.
10. Buka [Akuntansi → Aset tetap](http://localhost:3100/revenue/accounting?tab=fixed-assets). Bandingkan jadwal penyusutan, nilai buku dan sumber jurnal sebelum dan sesudah pekerjaan. Kejadian IPSRS tidak membuat penyusutan, beban servis, utang atau pembayaran otomatis.

## Aturan penjadwalan

- Tanggal mengikuti WIB. Alat diblokir mulai pukul 00.00 pada tanggal jatuh tempo terdekat. Sesi yang melampaui batas ditolak sejak pemesanan. Tugas muncul untuk alat yang perlu direncanakan dalam 30 hari ke depan atau sudah lewat tempo. Filter **Jatuh tempo ≤ 30 hari** juga bisa memuat pekerjaan yang sudah ditangani.
- Jadwal pemeliharaan atau kalibrasi masih mengizinkan sesi yang selesai paling lambat pada awal pekerjaan, selama syarat lain terpenuhi. Berakhirnya jam rencana tidak mengaktifkan alat kembali. Sistem memerlukan pengujian dan persetujuan independen.
- Alat bersifat opsional untuk sesi poli tanpa kebutuhan alat. Petugas harus memilih alat untuk prosedur yang memerlukannya. Setelah jadwal beralat terbit, alat hanya dapat diganti. Kontrol berlaku untuk satu alat per sesi atau studi. Pemeriksaan ulang dilakukan saat publikasi, booking, konfirmasi, check-in dan pemanggilan atau permulaan layanan poli. Mulai layanan dokter dengan alat mengikuti interval sesi.
- Radiologi memeriksa ulang saat memindai nomor akses. Penggantian mempertahankan nomor akses dan riwayat. Alat lain dengan modalitas sama dapat dipakai bila tersedia. Jika fasilitas belum mendaftarkan alat radiologi, pemesanan manual per modalitas tetap berlaku.
- Periksa indikator **tersedia** dan jadwal aktual. Status pekerjaan saja tidak cukup jika lokasi tidak aktif atau batch ditahan, ditarik atau kedaluwarsa. Daftar tugas dan jumlah terdampak dihitung ulang ketika dimuat. Tidak ada pengiriman pesan ke pihak luar.

## Verifikasi berulang

Jalankan `make test-procurement` pada lingkungan pengembangan yang memiliki PostgreSQL lokal. Perintah ini membuat dan menghapus database uji terpisah. Skenario mencakup penerimaan PO berseri, penolakan duplikasi dan perubahan seri, akses per peran, pengujian ulang, jadwal bersinggungan, pemesanan lintas unit, kerusakan setelah publikasi, penggantian alat radiologi dan pemisahan dari penyusutan.

Lihat [arsitektur](ARSITEKTUR-ALUR-PELAYANAN-ALURAYA.md), [kontrak IPSRS](../contracts/openapi/t18-equipment.yaml), [jadwal poli](../contracts/openapi/t06-scheduling.yaml), [radiologi](../contracts/openapi/t09.yaml) dan [aset tetap](../contracts/openapi/t19-fixed-assets.yaml).
