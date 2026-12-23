# Panduan Rawat Inap Harian (Sprint 6: F1–F5)

Panduan ini untuk dokter, perawat dan petugas billing yang menangani pasien rawat inap. Sebagian fitur juga berlaku untuk IGD (cairan, konsultasi, rencana pulang). Semua data contoh di lingkungan uji adalah data sintetis.

## Ringkasan

| Kode | Fitur | Siapa | Di mana |
|---|---|---|---|
| F1 | Visite dokter dan biayanya | DPJP, dokter rawat bersama | RME → Dokumen → "Visite dokter (rawat inap)" |
| F2 | Pemantauan cairan | Perawat/bidan yang bertugas | Asuhan keperawatan → tab "Cairan" |
| F3 | Konsultasi, rawat bersama, alih DPJP | DPJP mengajukan, dokter tujuan menjawab | Halaman episode → panel "Konsultasi, rawat bersama & DPJP"; papan episode → "Permintaan konsultasi untuk Anda" |
| F4 | Rencana pulang | DPJP | RME → Dokumen → "Rencana pulang (IGD/rawat inap)" → Cetak |
| F5 | Pemeriksaan tagihan | Petugas invoice (periksa), kasir dan viewer (lihat) | Billing → tab "Tagihan rawat inap" |

## F1 · Visite dokter

1. Buka RME pasien rawat inap, pilih **Buat dokumen**, jenis **Visite dokter (rawat inap)**.
2. Isi SOAP seperti biasa, lalu pilih **kode visite** (kode berawalan `VISITE` atau `RI-VISITE` dari master katalog tindakan, misalnya `RI-VISITE-UMUM`).
3. Bila kode punya lebih dari satu tarif untuk penjamin dan kelas pasien, pilih tarifnya. Bila hanya satu, dipakai otomatis.
4. Bila Anda sudah mencatat visite hari ini, layar memberi peringatan. Visite tetap bisa disimpan dan tetap ditagih (keputusan tertunda no. 21).
5. Saat dokumen difinalisasi, sistem mencatat visite dan biayanya. Visite tanpa tarif tetap tercatat dan muncul di billing untuk ditetapkan tarifnya (lihat F5).
6. Salah catat: dokter yang mencatat (atau admin) membatalkan visite dengan alasan. Biaya yang belum masuk invoice ditarik otomatis. Biaya yang sudah masuk invoice atau paket dikoreksi lewat kasir.

Yang boleh menulis visite adalah DPJP saat ini atau dokter rawat bersama yang aktif (F3). Perawat belum bisa mencatat atas nama dokter (keputusan tertunda no. 9).

## F2 · Pemantauan cairan

1. Buka asuhan keperawatan pasien IGD atau rawat inap, pilih tab **Cairan**.
2. **Catat cairan**: pilih arah (masuk/keluar), jalur (infus, oral, urine, drain, dan lain-lain), volume dalam ml (misalnya `250` atau `12.5`), dan waktu kejadian.
3. Pencatatan lebih dari 1 jam setelah kejadian wajib diberi alasan terlambat. Waktu di masa depan ditolak.
4. Tabel di atas menampilkan masuk, keluar dan balance per shift serta 24 jam. Hari cairan dimulai pukul 07.00 WIB, jadi pukul 02.00 masih termasuk hari sebelumnya. Shift sementara: pagi 07–14, sore 14–21, malam 21–07 (keputusan tertunda no. 20).
5. Catatan tidak bisa diubah. Bila salah, **Batalkan dengan alasan**; balance dihitung ulang tanpa catatan itu.

Hanya perawat/bidan yang sedang bertugas pada pasien yang bisa mencatat. DPJP dapat melihat; dokter rawat bersama belum bisa membuka data asuhan keperawatan (keputusan tertunda no. 26). Pasien rawat inap harus sudah ditempatkan di bed.

## F3 · Konsultasi, rawat bersama dan alih DPJP

DPJP membuka halaman episode pasien. Panel **Konsultasi, rawat bersama & DPJP** berisi riwayat DPJP dan daftar permintaan.

| Jenis | Kapan dipakai | Hak dokter tujuan | Selesai bila |
|---|---|---|---|
| Konsultasi | Minta pendapat sekali | Membaca RME selama belum menjawab | Dokter tujuan menjawab atau menolak |
| Rawat bersama | Merawat bersama dalam jangka waktu | Membaca RME dan menulis SOAP/visite miliknya | DPJP atau dokter rawat bersama mengakhiri dengan alasan |
| Alih DPJP (rawat inap) | Menyerahkan tanggung jawab | Menjadi DPJP setelah menerima | Dokter tujuan menerima atau menolak |

Langkah:

1. DPJP memilih **Ajukan konsultasi / rawat bersama / alih DPJP**, memilih dokter tujuan, menulis pertanyaan atau alasan.
2. Dokter tujuan melihat permintaan di papan episode (**Permintaan konsultasi untuk Anda**), membuka permintaan, lalu menjawab, menerima atau menolak dengan alasan.
3. Untuk alih DPJP, hanya dokter yang punya penugasan dan kewenangan di unit pasien yang bisa dipilih. Setelah dokter tujuan menerima, DPJP lama tidak lagi bisa menulis RME pasien ini.
4. Permintaan yang belum dijawab dapat dibatalkan oleh DPJP dengan alasan.

Riwayat DPJP (siapa, mulai, selesai) dibaca dari riwayat episode dan dipakai untuk klaim dan audit. Dokter konsulen dan rawat bersama sementara cukup punya akun dokter aktif (keputusan tertunda no. 23).

## F4 · Rencana pulang

1. DPJP membuat dokumen **Rencana pulang (IGD/rawat inap)** di RME.
2. Isi tanggal rencana pulang, edukasi pasien dan keluarga (wajib saat final), jadwal kontrol (tanggal dan poli/dokter tujuan) dan catatan untuk pasien.
3. **Obat pulang** dipilih dari e-resep kunjungan ini yang sudah dikirim. Buat dulu e-resep obat pulang di tab order bila belum ada. Isi resep (dosis, aturan pakai) disalin ke dokumen dan diperiksa ulang saat finalisasi; resep yang dibatalkan tidak bisa dipakai.
4. Setelah final, buka dokumen dan pilih **Cetak rencana pulang**. Setiap cetak dan cetak ulang diberi nomor dan tercatat di audit.
5. Perubahan setelah final dibuat sebagai addendum.

## F5 · Pemeriksaan tagihan rawat inap

1. Buka **Billing → Tagihan rawat inap**. Daftar berisi pasien rawat inap yang masih dirawat dan status tagihannya: belum diperiksa, sudah diperiksa, atau perlu diperiksa ulang.
2. Pilih **Periksa tagihan**. Biaya yang belum masuk invoice dikelompokkan: kamar, visite, tindakan, obat, BHP, laboratorium, radiologi, dengan total per kelompok.
3. **Visite belum bertarif** tampil di atas. Pilih tarif yang berlaku lalu **Tetapkan** (perlu izin `billing.procedure.charge`).
4. Bila semua biaya layak dan tidak ada visite tanpa tarif, pilih **Tandai sudah diperiksa** (petugas invoice).
5. Episode yang sudah diperiksa muncul paling atas di **Sumber → siap ditagih**, dengan draft invoice sekali klik, walaupun pasien belum pulang. Identitas tetap dikonfirmasi petugas.
6. Bila muncul biaya baru untuk pasien setelah diperiksa, tanda periksa gugur dan episode perlu diperiksa ulang (keputusan tertunda no. 25).

## Catatan teknis

- Migrasi: `000128_emr_doctor_visits`, `000129_care_fluid_balance`, `000130_episode_consultations`, `000131_emr_discharge_plan`, `000132_billing_episode_reviews`.
- Semua tabel baru tidak bisa dihapus oleh aplikasi. Koreksi dilakukan dengan pembatalan beralasan atau baris baru.
- Rincian API ada di [IMPLEMENTATION-STATUS.md](IMPLEMENTATION-STATUS.md).
