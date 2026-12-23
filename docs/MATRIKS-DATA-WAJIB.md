# Matriks data wajib (paket 1.6)

24 Desember 2026 · disusun dari pemeriksaan skema dan kode Aluraya. **Status: draf teknis, belum disahkan RS.**

Matriks ini menjawab satu pertanyaan sebelum formulir baru dibuat: *data apa yang harus dicatat saat pelayanan karena nanti diminta pihak lain?* Data yang lupa dicatat saat pasien masih di RS sulit dilengkapi belakangan.

## Cara membaca

| Tanda | Arti |
| --- | --- |
| ✅ Ada | Tercatat sebagai kolom terstruktur dan siap dipakai |
| 🟡 Sebagian | Ada, tetapi teks bebas, belum berkode, opsional, atau hanya untuk sebagian jenis kunjungan |
| ❌ Belum | Belum ada tempat mencatatnya |

Pemakai data: **K** = E-Klaim, **S** = SATUSEHAT, **L** = laporan RL/SIRS dan indikator, **A** = Antrean BPJS, **F** = akuntansi.

### Seberapa pasti kebutuhannya

Kolom "Dipakai" menunjukkan perkiraan kebutuhan, **bukan** kutipan spesifikasi. Yang sudah dicocokkan dengan sumber yang terbaca hanya dua:

- SATUSEHAT: riwayat status kunjungan wajib memuat `arrived`, `in-progress` dan `finished` beserta waktu mulai dan selesai ([dokumentasi Encounter](https://dokumentasisatusehat-stg.dto.kemkes.go.id/resource-and-terminologi/daftar-resources-and-terminologi/encounter)).
- Antrean BPJS: arti tahap 3–7 menurut [artikel jurnal](https://jurnal.syntaxliterate.co.id/index.php/syntax-literate/article/download/61440/11822/), sumber sekunder.

Selebihnya **harus dicocokkan dengan dokumen resmi** sebelum adapter dibuat: manual web service E-Klaim yang terpasang di RS, katalog Antrean RS dari BPJS, modul IGD/rawat inap SATUSEHAT, dan petunjuk teknis SIRS 6.3.

## 1. Identitas pasien (semua kunjungan)

| Data | Dipakai | Di Aluraya | Catatan |
| --- | --- | --- | --- |
| No. RM, nama, tanggal lahir, jenis kelamin | K S L A | ✅ | `mpi.patients` |
| NIK | K S A | ✅ | Identifier `nik`, formatnya diperiksa. Pasien tanpa NIK tetap bisa didaftarkan |
| Nomor kartu BPJS | K A | 🟡 | Dapat dicatat sebagai identifier, tetapi jenis dan formatnya belum dibakukan |
| Nomor telepon | A | ✅ | Opsional |
| Alamat | S L | 🟡 | Teks bebas. Kode provinsi sampai kelurahan belum ada, jadi asal pasien per kabupaten belum bisa dihitung |
| Status kawin, pendidikan, pekerjaan, agama | L | ❌ | Kebutuhannya menunggu format rekam medis RS |
| Hubungan bayi dengan ibu | S L | ✅ | `infant_of_patient_id` |

## 2. Kunjungan

| Data | Dipakai | RJ | IGD | RI | Catatan |
| --- | --- | --- | --- | --- | --- |
| Jenis kunjungan, unit, dokter | K S L A | ✅ | ✅ | ✅ | |
| Penjamin dan kelas layanan | K L F | ✅ | ✅ | ✅ | |
| Hak kelas peserta BPJS (dibedakan dari kelas yang ditempati) | K F | — | — | ❌ | Bagian dari titip kamar dan naik kelas (F6) |
| Nomor SEP | K A | 🟡 | 🟡 | 🟡 | Dicatat manual; belum diverifikasi ke BPJS |
| Rujukan masuk | K L A | 🟡 | ❌ | ❌ | Jenis, nomor dan sumber sebagai teks; kode faskes perujuk belum ada |
| Kunjungan baru atau lama | L | 🟡 | 🟡 | 🟡 | Bisa dihitung dari kunjungan sebelumnya; definisi RS belum dikunci |
| Waktu datang | S A L | ✅ | 🟡 | 🟡 | RJ: tombol "Pasien datang" (Sprint 8). IGD/RI memakai waktu pendaftaran |
| Mulai dan selesai dilayani | S A L | ✅ | 🟡 | ✅ | RJ dari tombol antrean, lihat bagian 6 |
| Triase | S L | — | ✅ | — | Tingkat dan protokol tersimpan |
| Cara pulang | K S L | 🟡 | 🟡 | 🟡 | Ada: pulang, dirujuk, meninggal, dirawat (IGD). Belum ada: pulang atas permintaan sendiri dan melarikan diri |
| Waktu keluar | K S L | ✅ | ✅ | ✅ | |
| Meninggal kurang/lebih dari 48 jam | L | — | 🟡 | 🟡 | Dapat dihitung dari waktu masuk dan waktu kejadian; belum ada laporannya |
| Sebab kematian berkode | S L | — | ❌ | ❌ | Paket 3.11 |
| Lama rawat dan perpindahan ruang/kelas | K L F | — | — | ✅ | Dari alokasi bed |

## 3. Klinis

| Data | Dipakai | Di Aluraya | Catatan |
| --- | --- | --- | --- |
| Diagnosis utama dan sekunder | K S L | ✅ | Dari katalog; katalog ICD-10 resmi belum dimuat (2.7) |
| Tindakan | K S L | 🟡 | Kode dari katalog; pemetaan ICD-9-CM resmi belum dimuat (2.7) |
| Keluhan utama | S | ✅ | Berkode katalog, daftar RS menunggu keputusan |
| Tanda vital beserta waktu | S K | ✅ | Kode dan satuan tersimpan per nilai |
| Alergi | S | ✅ | |
| Resep dan penyerahan obat | S K | ✅ | Kode obat nasional disimpan di `mapping`; belum diwajibkan |
| Hasil lab dan radiologi | S K | ✅ | Kode pemeriksaan nasional perlu dipetakan |
| Berat lahir | K L | ❌ | Paket 5.2 |
| Hari dan jam ICU, ventilator | K L | ❌ | Paket 5.3 |
| Resume pulang | K S | ✅ | |

## 4. Biaya

| Data | Dipakai | Di Aluraya | Catatan |
| --- | --- | --- | --- |
| Rincian biaya per layanan | K F | ✅ | `revenue.charges` dengan cuplikan tarif |
| Kategori tarif E-Klaim pada setiap tarif | K | ❌ | **Paling mendesak sebelum tarif asli RS dimuat** (4.1) |
| Porsi pasien dan porsi penjamin | K F | ✅ | |
| Coding klaim, hasil grouper dan versinya | K | ✅ | Dicatat manual sampai bridging E-Klaim ada |
| Akun, periode dan sumber jurnal | F | ✅ | |
| Pusat biaya per unit | F L | ❌ | Bentuknya menunggu keputusan bagian keuangan |

## 5. Tenaga kesehatan dan lokasi

| Data | Dipakai | Di Aluraya | Catatan |
| --- | --- | --- | --- |
| Nama dan profesi | K S L A | ✅ | |
| STR/SIP dan masa berlaku | S L | ✅ | |
| NIK dan nomor SATUSEHAT petugas | S | ❌ | Baru ada untuk satu petugas uji di konfigurasi sandbox |
| Kode dokter dan poli BPJS | K A | ❌ | Perlu pemetaan di master sebelum 2.4 dan 2.5 |
| Nomor SATUSEHAT unit dan bed | S | ❌ | Perlu pemetaan di master sebelum 2.6 |

## 6. Waktu setiap tahap rawat jalan

| Tahap Antrean BPJS* | Titik waktu di Aluraya | Sumber |
| --- | --- | --- |
| 1–2 · admisi | Pasien datang; mulai dilayani loket | Tombol "Pasien datang"; antrean loket |
| 3 · selesai admisi, menunggu poli | Selesai loket | Antrean loket |
| 4 · mulai dilayani poli | Mulai diperiksa dokter | Antrean dokter |
| 5 · selesai poli | Selesai diperiksa dokter | Antrean dokter |
| 6 · farmasi mulai | Resep diterima farmasi | Pelayanan resep |
| 7 · obat diserahkan | Obat diserahkan | Pelayanan resep |

*Arti tahap 1–2, serta batas tepat setiap tahap, harus dicocokkan dengan katalog resmi BPJS. Aluraya mencatat asesmen perawat terpisah, sehingga tahap 3–4 bisa dipecah tanpa mengubah data.

## Kekurangan yang disarankan ditutup lebih dulu

Urut menurut mahalnya memperbaiki belakangan:

1. **Kategori tarif E-Klaim di master tarif.** Harus ada sebelum tarif asli diimpor, supaya tidak diisi dua kali.
2. **Kode wilayah alamat pasien** dan **nomor kartu BPJS yang dibakukan.** Harus ada sebelum impor pasien lama.
3. **Cara pulang yang lengkap** (atas permintaan sendiri, melarikan diri) untuk rawat jalan, IGD dan rawat inap.
4. **Pemetaan kode dokter, poli, unit dan petugas** ke BPJS dan SATUSEHAT di master.
5. **Hak kelas peserta**, dikerjakan bersama titip kamar (F6).
6. Rujukan masuk IGD dan kode faskes perujuk.
7. Data persalinan, ICU dan sebab kematian, mengikuti paket masing-masing.

## Yang perlu disahkan RS

- Rekam medis: definisi kunjungan baru/lama, daftar cara pulang, dan data sosial pasien yang wajib.
- Casemix: kategori tarif menurut versi E-Klaim yang terpasang.
- Keuangan: pusat biaya.
