# Panduan asesmen awal perawat: checklist keluhan dan instrumen skrining

Asesmen awal untuk **rawat jalan, IGD dan rawat inap** di menu **Keperawatan & eMAR**, tombol **Buat asesmen awal**) kini diisi dengan pilihan:

- **Keluhan utama** dipilih dari daftar (Demam, Batuk, Nyeri kepala, dan lainnya). Catatan keluhan hanya untuk hal tambahan, misalnya lama keluhan atau lokasi nyeri. Server merangkai teks keluhan dari pilihan, sehingga teks dan pilihan selalu sama.
- **Skrining keperawatan** (nyeri, risiko jatuh, gizi, status fungsional) memakai **instrumen yang disahkan RS** melalui Governance. Butir, pilihan, skor dan kategori risiko seluruhnya berasal dari instrumen tersebut. Aplikasi tidak memiliki skor bawaan.
- **Tanda vital dan riwayat alergi** tetap seperti sebelumnya.

Bila belum ada instrumen terbit, formulir menampilkan "Belum ada instrumen skrining terbit dari RS". Asesmen tetap bisa disimpan, dan hasil skrining manual dapat ditulis di catatan tambahan.

## Cara kerja skor

1. Perawat memilih instrumen, lalu menjawab setiap butir dengan satu pilihan. Layar menampilkan **pratinjau** skor dan kategori.
2. Saat disimpan, **server menghitung ulang** skor dan kategori dari instrumen terbit. Angka dari layar tidak dipakai. Server menolak bila:
   - hash instrumen sudah berubah,
   - ada butir yang belum dijawab,
   - ada pilihan yang tidak ada di instrumen, atau
   - satu jenis skrining dicatat dua kali.
3. Catatan menyimpan ID dan hash instrumen, judulnya, jawaban beserta skor tiap butir, total, kategori, tindak lanjut dan acuan. Setelah difinalisasi, isi ini dikunci oleh hash catatan. Koreksi memakai addendum.
4. Dokter melihat hasilnya di **Rekam medis → Asesmen awal perawat**.

Kategori dan tindak lanjut hanya informasi. Aplikasi tidak membuat order atau tugas otomatis.

## Format instrumen di Governance

Buat dokumen **clinical_template** dengan tipe isi `application/json`:

```json
{
  "purpose": "nursing_screening",
  "domain": "fall_risk",
  "source": "Nomor dan tanggal SK/SOP RS serta nama instrumen",
  "applies_to": "Pasien dewasa rawat jalan",
  "settings": ["outpatient"],
  "items": [
    { "code": "RIWAYAT_JATUH", "label": "…", "options": [
      { "code": "TIDAK", "label": "Tidak", "score": 0 },
      { "code": "YA", "label": "Ya", "score": 0 }
    ] }
  ],
  "bands": [
    { "code": "RENDAH", "label": "…", "min_score": 0, "max_score": 0 },
    { "code": "TINGGI", "label": "…", "min_score": 0, "max_score": 0, "follow_up": "…" }
  ]
}
```

Angka 0 dan tanda "…" di atas hanya penanda tempat. Isilah sesuai instrumen yang ditetapkan RS.

| Bagian | Aturan |
| --- | --- |
| `domain` | `pain`, `fall_risk`, `nutrition`, `functional`, atau `other` |
| `source` | Wajib, 5–300 karakter; tampil di layar dan catatan |
| `applies_to` | Opsional, untuk siapa instrumen dipakai |
| `settings` | Opsional, tempat pakai: `outpatient` (rawat jalan), `emergency` (IGD), `inpatient` (rawat inap). Isi 1–3 nilai tanpa ganda. **Bila tidak diisi, instrumen hanya untuk rawat jalan.** Formulir hanya menawarkan instrumen yang cocok dengan jenis kunjungan, dan server menolak instrumen di luar tempat pakainya |
| `items` | 1–30 butir, kode unik (huruf besar, angka, `_` atau `-`), masing-masing 2–20 pilihan |
| `score` | Bilangan bulat 0–100 |
| `bands` | 1–10 kategori, kode dan label unik. Kategori harus **berurutan tanpa celah atau tumpang tindih** dan **menutup seluruh rentang skor**, dari jumlah skor terkecil sampai terbesar yang mungkin |
| `follow_up` | Opsional, saran tindak lanjut yang ditetapkan RS |

Kolom lain ditolak. Bila format salah, Governance menolak saat simpan, ajukan, setujui dan terbit, dengan pesan **"Instrumen skrining belum sesuai format"**. Pemeriksaan ini hanya soal bentuk. **Kebenaran klinis butir dan skornya tetap tanggung jawab RS** (komite keperawatan dan komite medik).

## Langkah mengesahkan instrumen

1. Admin (pembuat) membuka **SOP & template**, membuat dokumen baru dengan isi di atas, lalu mengajukannya.
2. Admin lain (reviewer) menyetujui dan menerbitkan. Pembuat tidak dapat menyetujui dokumennya sendiri.
3. Untuk mengubah instrumen, buat revisi. Catatan lama tetap menyimpan hash versi yang dipakai saat itu.

Semua langkah tercatat di **Jejak audit**.

## Data uji di database lokal

Tersedia dokumen **"UJI SINTETIS · Skrining risiko jatuh"** (kode `UJI-SKRINING-…`, rawat jalan) dan beberapa **"UJI SINTETIS · Skrining nyeri khusus rawat inap"** (kode `UJI-SKR-RI-…`, `settings: ["inpatient"]`). Semuanya berisi butir sintetis berlabel UJI dan **bukan instrumen RS**. Pensiunkan di Governance bila tidak diperlukan.

Untuk IGD: asesmen awal dicatat **sebagai catatan terpisah setelah triase**. Triase tetap memakai formulir triase, dan server menolak satu catatan yang berisi triase sekaligus asesmen. Perawat IGD membukanya dari tombol "Asesmen awal keperawatan (setelah triase)" di halaman episode atau langsung dari Keperawatan & eMAR. Dokter penanggung jawab melihat ringkasannya di tab Keadaan episode. Pasien sintetis uji: **Ny. Y Nyeri Dada 1301**.

**Skrining ulang.** Selama kunjungan masih berjalan, perawat atau bidan yang bertugas di unit pasien dapat mengulang skrining lewat tombol **Skrining ulang** di Keperawatan & eMAR. Setiap skrining ulang menjadi satu catatan observasi berisi satu instrumen; skor dan kategori dihitung server dari instrumen terbit. Catatan final terkunci, dan koreksi memakai addendum. Jadwal skrining ulang belum diatur sistem; jarak waktunya mengikuti SOP unit sampai komite menetapkannya di instrumen.

**Riwayat skrining.** Di Keperawatan, RME dokter dan halaman episode IGD tampil riwayat skor per jenis skrining, terbaru di atas. Riwayat menggabungkan skrining dari asesmen awal dan skrining ulang. Perubahan skor ("naik dari", "turun dari", "sama dengan sebelumnya") hanya dibandingkan dengan skrining sebelumnya yang memakai **instrumen yang sama**, tanpa tafsiran tambahan; artinya mengikuti kategori dan tindak lanjut di instrumen. Perawat juga melihat draft (berlabel Draft); dokter hanya melihat yang final.

**Daftar tugas perawat.** Di Ringkasan, tugas "Asesmen awal belum selesai" mencantumkan pasien di unit tempat perawat sedang bertugas yang belum punya asesmen awal final: kunjungan rawat jalan, serta episode IGD dan rawat inap yang masih terbuka. Asesmen yang masih draft tetap dihitung sebagai tugas. Pasien sintetis uji: **DEMO Pasien Tugas Asesmen IGD**.

Untuk rawat inap: pasien sintetis **Mr. X Kecelakaan 1812** di DEMO Bangsal Bedah. Akun **perawat.rj@aluraya.local** juga diberi penugasan, kewenangan dan shift 12 jam di bangsal ini untuk pengujian.

Poli sintetis untuk mencoba formulir: **DEMO Poli Umum (rawat jalan)** dengan akun **perawat.rj@aluraya.local** (perawat) dan **dokter.rj@aluraya.local** (dokter). Sandinya ada di `akun-demo-lokal.txt`. Shift perawat dibuat 12 jam; buat penugasan baru di Care bila sudah berakhir.

## Pengujian otomatis

- `apps/web/tests/screening-rules.test.mjs`: pembacaan instrumen, pratinjau skor dan kategori, penolakan kategori bercelah atau skor pecahan, dan teks keluhan.
- `backend/internal/modules/governance/screening_test.go`: format instrumen diterima atau ditolak, dan penghitungan skor.
- `backend/internal/modules/care/assessment_screening_test.go`: skor dihitung server, hash berubah ditolak, jawaban kurang, ganda atau asing ditolak, hasil kiriman klien ditolak, dan JSON asesmen lama tidak berubah sehingga hash catatan final lama tetap cocok.
