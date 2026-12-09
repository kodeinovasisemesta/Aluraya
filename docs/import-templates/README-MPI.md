# T04 — Penyiapan migrasi identitas pasien

`patients.csv` dan `related-people.csv` merupakan template tinjauan rekam medis, bukan endpoint unggah massal. Baris `DEMO_*` adalah contoh sintetis. T04 tidak membaca CSV ini ke database secara otomatis.

## Pemetaan

| Kolom | Aturan tinjauan |
| --- | --- |
| `source_record_key` | Kunci baris pada sumber lama untuk rekonsiliasi; bukan patient UUID baru |
| `legacy_mrn` | Nomor lama yang disimpan sebagai identifier alternatif setelah diperiksa; MRN utama baru diterbitkan server |
| `name`, `birth_date`, `sex` | Nama administratif, tanggal `YYYY-MM-DD` atau kosong jika belum diketahui; sex `male/female/other/unknown` |
| `identity_kind` | `known/unknown/infant`; bayi dan ibu memakai baris serta UUID yang berbeda |
| `identity_status` | `temporary/unverified/verified`; status verified memerlukan provenance dan pemeriksaan petugas |
| `verification_source`, `evidence_note` | Sumber dan catatan pemeriksaan identitas; tidak menyatakan verifikasi otomatis ke registri nasional |
| `identifiers_json` | Array objek `{ "system": "legacy_mrn", "value": "DEMO_LEGACY_001" }`; identifier NIK opsional dan hanya diisi dari sumber yang sah |
| `related_people_json` | Array hubungan/bukti sesuai kontrak API; dapat disiapkan melalui lembar related-people lalu dipetakan setelah ID pasien diketahui |
| `infant_of_source_key`, `related_patient_source_key` | Rujukan baris sumber; dipetakan ke UUID dalam fasilitas yang sama setelah pencocokan, bukan dikirim sebagai UUID literal |
| `review_status` | Kontrol tinjauan migrasi; bukan field mutasi API atau persetujuan otomatis |

Kontak bersifat opsional. Kosong bukan nilai tanggal lahir rekaan atau NIK rekaan. JSON yang mengandung koma atau tanda kutip harus mengikuti escaping CSV. Bukti hubungan tidak memberikan akses portal atau consent klinis.

## Urutan pekerjaan

1. Tetapkan fasilitas, petugas pemilik, sumber lama, cutoff dan kriteria rekonsiliasi. Simpan salinan sumber dengan akses terbatas sesuai kebijakan RS.
2. Petakan kolom sumber, jenis identifier dan provenance. Periksa format, nilai kosong, tanggal masa depan, NIK yang tidak sesuai format, rujukan ibu/bayi dan kontak yang tidak terverifikasi.
3. Cari kandidat pada MPI memakai MRN/identifier dan kombinasi atribut. Tinjau pembeda sekurangnya nama, MRN, tanggal lahir atau status identitas. Nama sama tidak berarti satu pasien.
4. Tentukan tindakan per baris: tautkan ke pasien yang sudah ada, buat identitas baru, ajukan koreksi, atau ajukan merge. Simpan alasan keputusan. Jangan mengganti UUID/MRN utama atau menggabungkan otomatis dari hasil matching.
5. Buat identitas baru melalui API/UI terotorisasi, lalu petakan identifier lama dan hubungan antarbaris. Pengajuan koreksi/merge tetap memerlukan petugas berbeda untuk review.
6. Rekonsiliasi jumlah, MRN baru, identifier/alias lama, hubungan dan hasil penolakan. Simpan mapping sumber → patient UUID, versi serta bukti keputusan sebelum pilot.

Importer besar berikutnya harus menambahkan dry run, kontrol idempotensi per sumber/baris, penanganan konflik, audit serta rencana rekonsiliasi/rollback. T04 belum mengklaim importer produksi tersebut tersedia.
