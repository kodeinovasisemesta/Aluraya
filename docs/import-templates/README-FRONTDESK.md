# T06 — Penyiapan dokter, jadwal dan ketidaktersediaan

CSV berikut adalah format persiapan dan review administratif. **Belum ada endpoint unggah CSV, bulk import atau seed otomatis T06.** Baris ditelaah pemilik penjadwalan/People, dipetakan ke UUID internal lalu dimasukkan melalui UI/API berizin. Tidak ada pasien, credential akun, NIK, diagnosis, kontak atau transaksi klinis pada contoh.

| Berkas | Tujuan |
| --- | --- |
| `frontdesk-doctors.csv` | Contoh staf dokter sintetis dan periode penugasan pada unit Master; menjadi prasyarat jadwal, belum persetujuan credential/privilege |
| `frontdesk-schedules.csv` | Dua sesi bertanggal dengan kuota bersama; masuk sebagai draft, tidak otomatis published |
| `frontdesk-leaves.csv` | Contoh ketidaktersediaan dokter dengan alasan umum; interval tidak otomatis menjadikan cuti HR disetujui |

Semua kode `DEMO_*` adalah contoh sintetis. `DEMO_UNIT` dan `DEMO_PROCEDURE_001` merujuk `organization.csv` dan `catalogs.csv` T03; keduanya harus aktif/efektif sebelum dipakai. `DEMO_DOCTOR_001` adalah staf baru berprofesi dokter pada contoh T06, **bukan** staf administratif `DEMO_STAFF_001` pada template T03. Jangan mengubah profesi petugas administratif hanya agar lolos validasi jadwal.

## Urutan persiapan

1. Pilih scope fasilitas yang benar. Siapkan unit dan katalog tindakan T03; ajukan dan minta reviewer berbeda mengaktifkan katalog. Kode ini tidak mengklaim ICD/terminologi resmi.
2. Siapkan dokter melalui People dan penugasan pada unit aktif. Hubungkan akun IAM bila sesuai SOP; berkas ini tidak membuat akun atau memberikan akses baru. Credential serta privilege untuk tindakan/unit dan seluruh interval sesi harus diajukan/disetujui secara terpisah oleh reviewer berwenang. Nomor/berkas credential nyata tidak disertakan pada template ini.
3. Tinjau kode/nama sesi, waktu dan kuota. Contoh tanggal Desember2026 harus diganti jika sudah tidak mendatang. Transport API memakai RFC3339 dengan timezone; hari pelayanan memakai Asia/Jakarta. Sesi maksimal24jam, quota integer1–500, interval dokter published tidak boleh bertumpang tindih.
4. Petakan kode referensi ke UUID internal dalam fasilitas yang sama; ambil versi terbaru untuk mutasi. Masukkan draft melalui `/frontdesk/schedules`; publikasi merupakan aksi terpisah dan memeriksa kembali dokter/cuti/kewenangan. Mengimpor data penyiapan tidak menyetujui jadwal atau mengonfirmasi booking.
5. Ketidaktersediaan menggunakan UUID dokter, waktu awal/akhir dan alasan umum minimal10/maksimal1000 karakter pada `/frontdesk/leaves`. Jangan memasukkan kondisi medis/HR pribadi. Cuti aktif yang bertumpang tindih ditolak; jadwal published yang terdampak ditangguhkan dan booking belum check-in memerlukan tindak lanjut eksplisit.
6. Pencabutan cuti memerlukan ID/versi terbaru dan alasan; tidak otomatis memublikasikan ulang jadwal. Perubahan dokter/interval jadwal published tidak memindahkan pasien secara diam-diam. Hubungi dan jadwalkan ulang pasien melalui SOP operasional.

## Pemetaan kolom

| Kolom persiapan | Field API / tindakan |
| --- | --- |
| `employee_code` | People staff employee code; petakan hasil create/list ke `doctor_staff_id` |
| `unit_code` | Lookup `organization.csv`/Master unit menjadi `unit_id` |
| `action_code` | Kode procedure aktif; dipertahankan sebagai kode, tidak menjadi tariff ID |
| `schedule_code` | `code` unik dalam fasilitas; immutable setelah create |
| `schedule_name` | `name` sesi administratif |
| `starts_at`, `ends_at` | Timestamp RFC3339 yang valid, awal future untuk draft/publish |
| `quota` | Integer kapasitas sesi bersama; bukan jumlah slot menit yang dijanjikan |
| `reason` | Alasan administratif umum; jangan dicopy ke public display |

Booking memakai patient ID/versi, snapshot MPI, referensi penjamin/kontrak dan konfirmasi pemeriksaan identitas di alur terpisah; tidak dimasukkan otomatis dari CSV jadwal. Penjamin BPJS tidak mengaktifkan konektor atau menyatakan SEP terbit. Tarif/charge tetap milik Revenue, dan check-in T06 tidak membuat charge layanan.

SOP dan bukti pengujian: `docs/uat/t06.md`. Untuk perpindahan data legacy yang memiliki booking/kunjungan aktif, siapkan rekonsiliasi terkontrol bersama pemilik MPI/Frontdesk; format sederhana ini tidak mengotorisasi import pasien, reschedule massal atau penimpaan encounter historis.
