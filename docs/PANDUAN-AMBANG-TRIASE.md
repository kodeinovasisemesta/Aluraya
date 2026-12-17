# Panduan ambang tanda bahaya triase IGD

Formulir triase IGD (dokter dan perawat) dapat menandai **tanda bahaya**: tanda vital di luar batas, GCS rendah, nyeri berat, keluhan berisiko, dan waktu tanggap yang melewati target. Semua angka dan daftar itu berasal dari **protokol triase yang disahkan RS** melalui Governance. Aplikasi tidak menyimpan angka klinis bawaan.

- **Protokol memuat ambang yang sah:** layar menampilkan "Penanda tanda bahaya aktif" beserta acuannya. Pilihan berisiko diberi warna merah, dan daftar tanda bahaya muncul di formulir serta di catatan RME.
- **Belum ada protokol yang dipilih, protokol belum memuat ambang, atau format ambang salah:** layar menampilkan "Penanda tanda bahaya tidak aktif". Formulir tetap bisa diisi dan disimpan, tetapi tidak ada penanda yang dihitung. Catatan RME menulis "Acuan tanda bahaya: tidak ada ambang dari protokol RS".
- Penanda hanya membantu. **Tingkat triase tetap dipilih petugas** dari daftar tingkat pada protokol.

## Siapa mengerjakan apa

| Langkah | Akun | Hak |
| --- | --- | --- |
| Menyusun atau merevisi protokol | Admin dengan izin Governance (pembuat) | `governance.write` |
| Menyetujui dan menerbitkan | Admin lain (reviewer) | Harus berbeda dari pembuat, pengubah terakhir dan pengaju |
| Memakai protokol saat triase | Dokter penanggung jawab IGD, atau perawat/bidan bertugas di IGD | Tidak berubah dari sebelumnya |

Setiap langkah (buat, ubah, ajukan, setujui, terbitkan) tercatat di **Jejak audit**. Catatan triase menyimpan ID dan hash protokol, sehingga ambang yang berlaku saat triase dapat ditelusuri.

## Format di body protokol

Tambahkan objek `danger_thresholds` pada body JSON protokol triase (`purpose: "emergency_triage"`):

```json
{
  "purpose": "emergency_triage",
  "levels": [ { "code": "...", "label": "...", "max_wait_minutes": 10 } ],
  "danger_thresholds": {
    "source": "Nomor dan tanggal SOP/keputusan RS",
    "age_groups": [
      {
        "code": "DEWASA",
        "label": "Remaja / dewasa ≥ 13 tahun",
        "vitals": {
          "heart_rate":       { "min": 0, "max": 0 },
          "respiratory_rate": { "min": 0, "max": 0 },
          "systolic_bp":      { "min": 0 },
          "spo2":             { "min": 0 },
          "temperature":      { "min": 0, "max": 0 }
        }
      }
    ],
    "gcs_danger_at_or_below": 0,
    "pain_danger_at_or_above": 0,
    "response_target_minutes": 0,
    "danger_signs": ["Nyeri dada", "Sumbatan total"]
  }
}
```

Angka 0 di atas hanya penanda tempat. Isilah dengan nilai yang ditetapkan RS.

| Bagian | Arti | Aturan format |
| --- | --- | --- |
| `source` | Acuan resmi, tampil di layar dan catatan RME | Wajib, 5–300 karakter |
| `age_groups` | Kelompok usia beserta batas aman tanda vital. Labelnya menggantikan pilihan "Kelompok usia" di formulir | Maksimal 10 kelompok; kode dan label unik |
| `vitals` | `systolic_bp`, `diastolic_bp`, `heart_rate`, `respiratory_rate`, `temperature`, `spo2` | Isi `min` dan/atau `max`, maksimal 1 angka desimal. Bahaya jika nilai **kurang dari `min`** atau **lebih dari `max`**; nilai yang sama persis dengan batas tidak ditandai. `min` harus lebih kecil dari `max` |
| `gcs_danger_at_or_below` | GCS total yang dianggap bahaya | Opsional, bilangan bulat 3–15 |
| `pain_danger_at_or_above` | Skala nyeri yang dianggap bahaya | Opsional, bilangan bulat 0–10 |
| `response_target_minutes` | Target waktu tanggap (dari tiba sampai kontak pertama) | Opsional, bilangan bulat 1–120 |
| `danger_signs` | Pilihan checklist yang diberi warna bahaya. Tulisan harus sama persis dengan pilihan di formulir, misalnya `Nyeri dada`, `Sumbatan total`, `Unresponsive`, `> 2 detik`, `Meninggal saat tiba (DOA)` | Maksimal 100, tidak boleh ganda |

Minimal harus ada satu aturan: batas tanda vital, `danger_signs`, GCS atau nyeri. Kolom selain yang tertulis di atas ditolak, agar tidak ada aturan tersembunyi, misalnya penentuan tingkat otomatis.

Server memeriksa format saat protokol dibuat, diubah, direvisi, diajukan, disetujui dan diterbitkan. Bila salah, muncul pesan **"Ambang tanda bahaya pada protokol triase belum sesuai format"**. Pemeriksaan ini hanya soal bentuk dan batas wajar (misalnya SpO₂ 0–100). **Kebenaran klinis nilainya tetap tanggung jawab RS.**

## Memindahkan nilai lama aplikasi

Sebelum perubahan ini, formulir memakai angka yang ditulis langsung di kode:

| Kelompok | Nadi | Napas | TD sistolik |
| --- | --- | --- | --- |
| Bayi < 1 tahun | 100–180 | 25–60 | min 70 |
| Balita 1–4 tahun | 80–160 | 20–40 | min 75 |
| Anak 5–12 tahun | 70–140 | 15–30 | min 80 |
| Remaja / dewasa ≥ 13 tahun | 40–130 | 8–30 | min 90 |

Angka lain yang dulu dipakai: SpO₂ < 92, suhu < 35 atau ≥ 40, GCS ≤ 8, nyeri ≥ 8, waktu tanggap 5 menit. Pilihan merah dulu adalah nyeri dada, penurunan kesadaran, kejang, lemah separuh badan, keracunan, sumbatan jalan napas, retraksi, napas dangkal, apnea, nadi lemah atau tidak teraba, akral dingin, sianosis, CRT > 2 detik, perdarahan aktif, AVPU Pain/Unresponsive, anisokor, kejang saat diperiksa dan DOA.

Nilai ini **belum pernah disahkan RS**. Komite medik atau penanggung jawab IGD perlu menelaahnya sebelum dimasukkan ke protokol. Untuk suhu, aturan "≥ 40" sekarang ditulis sebagai `"max": 39.9`.

## Langkah mencoba (data sintetis)

1. Masuk sebagai admin, buka **SOP & template** (`/governance`), lalu pilih protokol triase dan **Buat revisi**. Tambahkan `danger_thresholds`, lalu ajukan.
2. Masuk sebagai reviewer (akun admin lain), lalu setujui dan terbitkan.
3. Masuk sebagai dokter IGD, buka satu episode IGD, lalu pilih **Catat / tautkan triase**.
   - Sebelum memilih protokol: kotak oranye "Penanda tanda bahaya tidak aktif".
   - Pilih protokol lama tanpa ambang: tetap tidak aktif, dengan keterangan bahwa protokol belum memuat ambang.
   - Pilih protokol yang sudah direvisi: kotak "Penanda tanda bahaya aktif" beserta acuan. Isi kelompok usia, keluhan dan tanda vital di luar batas, lalu lihat kotak merah dan baris "Tanda bahaya" pada pratinjau RME.
4. Pada database demo lokal sudah ada protokol **"UJI SINTETIS · Protokol triase dengan ambang"** (kode `UJI-AMBANG-…`). Isinya nilai lama aplikasi, berlabel bukan ketetapan RS. Pensiunkan (retire) protokol ini di Governance bila tidak diperlukan lagi.

## Pengujian otomatis

- `npm run web:test`, termasuk `apps/web/tests/triage-rules.test.mjs`: tanpa protokol tidak ada penanda, dengan protokol penanda dihitung dari master, kelompok usia mengikuti protokol, dan format salah ditolak.
- `go test ./internal/modules/governance/...`, termasuk `triage_thresholds_test.go`: format diterima atau ditolak, dan dokumen konfigurasi tidak ikut diperiksa.
