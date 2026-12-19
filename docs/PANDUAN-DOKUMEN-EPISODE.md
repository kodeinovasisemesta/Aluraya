# Panduan dokumen pendukung episode IGD/rawat inap (G7)

Episode IGD dan rawat inap bisa menyimpan dokumen pendukung, misalnya surat rujukan, hasil penunjang dari luar, berkas penjamin, persetujuan tindakan atau identitas. Berkas disimpan di modul **Berkas privat**. Setiap berkas dikarantina dan dipindai virus (ClamAV) dulu. Hanya berkas yang lolos pemindaian yang bisa ditautkan dan diunduh.

## Mengunggah

1. Buka episode (**IGD & rawat inap** → Buka).
2. Di panel **Dokumen pendukung**, tekan **Unggah dokumen**.
3. Pilih berkas: PDF, JPEG, PNG atau teks biasa, maksimal 10 MB.
4. Pilih jenis dokumen, isi judul (3–120 karakter) dan catatan bila perlu.
5. Tekan **Unggah, pindai & tautkan**.

Jika pemindai tidak tersedia atau berkas terdeteksi virus, dokumen tidak tertaut. Pesan kesalahan tampil di panel.

## Siapa yang boleh

- **Melihat dan mengunduh**: siapa pun yang boleh membuka episode itu. Contohnya petugas pendaftaran/rekam medis, dokter penanggung jawab saat ini, dan perawat triase di unit IGD pasien. Dokter yang bukan penanggung jawab tidak bisa membuka dokumennya.
- **Mengunggah**: pengguna yang boleh membuka episode dan punya izin unggah berkas (`files.write`). Yang ditautkan hanya berkas unggahan sendiri.
- **Menarik dokumen**: pengunggahnya, atau peninjau episode (`episodes.review`). Alasan wajib 10–500 karakter.

Dokumen hanya bisa ditambah atau ditarik selama episode belum dibatalkan dan administrasinya belum selesai.

## Jejak

Dokumen tidak pernah dihapus. Dokumen yang ditarik tetap tampil dengan nama penarik, waktu dan alasan, tetapi tidak bisa diunduh lagi. Setiap unggahan, pemindaian, penautan, penarikan, pembacaan daftar dan unduhan tercatat di log audit. Satu berkas hanya bisa ditautkan ke satu dokumen episode.

## Belum termasuk

- Pratinjau berkas di dalam halaman (saat ini diunduh).
- Dokumen pada kunjungan rawat jalan.
- Lampiran dokumen ke berkas klaim (klaim memakai dokumen RME final).
