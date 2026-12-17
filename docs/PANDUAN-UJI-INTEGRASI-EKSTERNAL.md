# Uji lokal BPJS, SATUSEHAT dan layanan pembayaran

Gunakan pemeriksaan ini sebelum uji mitra. Semua skenario memakai data sintetis dan pengganti layanan HTTP di mesin lokal. Perintah tidak membuka basis data, mengubah status pilot, mengirim data ke mitra atau memindahkan uang. Hasil lulus membuktikan perilaku kode lokal saja.

## Menjalankan pemeriksaan

Siapkan Node.js dan versi Go di [go.mod](../backend/go.mod) beserta modul yang sudah tersedia di mesin. Jalankan dari akar proyek.

```sh
make test-integrations-offline
```

Perintah ini menjalankan `node tests/external-integrations.mjs`. Uji hanya memakai perangkat lunak yang sudah terpasang. Pengujian tidak meneruskan pengaturan konektor atau basis data dari lingkungan kerja ke proses uji Go.

Untuk memeriksa format konfigurasi pengembangan sekaligus, gunakan salah satu perintah berikut. Contoh pertama memakai nilai bawaan proyek. Contoh kedua memakai konfigurasi lokal. Variabel yang sudah diekspor di terminal didahulukan oleh Node.js.

```sh
node --env-file=.env.example tests/external-integrations.mjs --check-config
node --env-file=.env tests/external-integrations.mjs --check-config
```

Pemeriksaan tambahan hanya memanggil pembaca konfigurasi API. Keluaran tidak mencantumkan identitas fasilitas, alamat penyedia atau nilai rahasia. Pemeriksaan ini tidak memastikan bahwa kontainer yang sedang berjalan memakai konfigurasi tersebut. Jangan mengirim berkas lingkungan atau data pasien bersama laporan.

## Membaca hasil

| Jalur | Yang diuji | Batas dan langkah berikutnya |
| --- | --- | --- |
| BPJS | Profil, kelengkapan daftar dokumen, pemisahan referensi VClaim dan serah terima E-Klaim manual, kanal, bukti referensi dan waktu serah terima. | Status `manual_only`. VClaim, Antrean JKN dan pengiriman otomatis E-Klaim belum terhubung. [Skenario klaim lokal](PANDUAN-DEMO-KLAIM-PENJAMIN.md) memakai profil dengan E-Klaim nonaktif. Uji validasi memakai profil sintetis terpisah. |
| SATUSEHAT | Pembatasan fasilitas dan pasien uji, pencarian IHS, registrasi, mulai pemeriksaan, diagnosis, penutupan, koreksi dan pemeriksaan hasil setelah respons terputus. | `sandbox_patient_only` berarti hanya konfigurasi pencarian IHS tersedia. `sandbox_configured` berarti konfigurasi juga memuat organisasi, unit, lokasi, staf dan praktisi. Uji mitra tetap perlu akses sandbox dan pemetaan yang cocok dengan data uji di fasilitas. |
| Pembayaran | Permintaan bertanda tangan, status tertunda, pencarian status, refund, konfirmasi dan penolakan respons atau callback yang tidak cocok. | `configured_unverified` berarti pengaturan protokol generik `signed_gateway_v1` terbaca. Verifikasi kompatibilitas dan transaksi uji dengan penyedia masih diperlukan. |
| Pilot | Konektor terkonfigurasi tanpa bukti verifikasi tidak dapat meloloskan gerbang pilot yang membutuhkannya. | Gunakan bukti mitra dan persetujuan RS sesuai ruang lingkup pilot. |

- `not_configured` berarti jalur nonaktif. Kondisi tersebut wajar dalam demo tunai. `invalid_configuration` berarti pengaturan ditolak pembaca konfigurasi. Bandingkan kelompok variabel yang sesuai dengan [contoh lingkungan](../.env.example). Periksa `APP_ENV` serta kelengkapan pemetaan bila sandbox diaktifkan.
- Tambahkan `--json` untuk keluaran terstruktur. `contracts_ok` menunjukkan hasil uji kode. `config_ok` muncul hanya saat memeriksa konfigurasi dan dapat bernilai benar saat kedua jalur nonaktif. `live_verified` selalu bernilai salah. Kode keluar nol mensyaratkan semua uji terpilih lulus dan pemeriksaan konfigurasi yang diminta berhasil.
- Bila suatu uji hilang, dilewati atau gagal, periksa nama yang tercantum di `missing`, versi Go dan ketersediaan dependensi lokal. Perbaiki kesalahan kompilasi sebelum mengulang. Untuk layanan yang telah mendapat akses uji, ikuti [SOP pelayanan](SOP-ALUR-PELAYANAN-ALURAYA.md) dan [arsitektur integrasi](ARSITEKTUR-ALUR-PELAYANAN-ALURAYA.md).
