# Panduan antrean kerja: dijemput ke bangsal, status bayar farmasi, tab tahap (F7, D1, D2)

## Menunggu dijemput (F7)

Di **Bed & kamar → Bed board** ada panel **Menunggu dijemput**. Isinya pasien yang bed-nya sudah direservasi (admisi baru atau pindahan) tetapi belum ditempatkan di bed.

- Setiap baris berisi unit, ruang dan bed, jam bed disiapkan, lama menunggu, dan batas reservasi.
- Tombol **Buka episode pasien** membuka episode untuk melihat identitas dan asal pasien.
- Filter unit di atas papan juga menyaring panel ini, jadi perawat bangsal cukup memilih unitnya.
- Kartu bed yang direservasi juga diberi label **Menunggu dijemput**.

Penanda hilang dengan sendirinya setelah pasien ditempatkan di bed, atau bila reservasi dibatalkan atau kedaluwarsa. Tidak ada data baru yang dicatat. Sumbernya reservasi bed aktif (`GET frontdesk/adt/allocations?status=reserved`, izin `adt.read`).

## Status bayar di antrean farmasi (D1)

Di **Farmasi → Resep menunggu** dan **Pelayanan farmasi**, setiap resep atau kasus diberi penanda:

| Penanda | Artinya |
|---|---|
| Menunggu bayar | Pasien masih punya sisa tagihan pada invoice terbit, atau pasien umum yang invoicenya belum terbit |
| Sudah bayar | Bagian pasien pada semua invoice terbit sudah lunas |
| Ditanggung penjamin | Tagihan ditanggung penjamin (BPJS, asuransi, perusahaan) dan pasien tidak punya bagian bayar |

Penanda ini **tidak memblokir** penyerahan obat. Aturan boleh tidaknya obat diserahkan sebelum bayar menunggu keputusan RS (keputusan tertunda no. 7). Nominal tagihan tidak ditampilkan di farmasi.

## Tab per tahap kerja (D2)

**Farmasi → Pelayanan farmasi** punya tab dengan jumlah kasus: Semua, Menunggu telaah, Siap disiapkan, Disiapkan, Diserahkan sebagian, Selesai, Batal.

**Laboratorium** dan **Radiologi → Kasus penunjang** punya tab: Semua, Diterima, Dikerjakan, Menunggu hasil, Hasil dirilis, Batal. Petugas lab hanya menghitung kasus lab, dan petugas radiologi hanya kasus radiologi.

Jumlah dibaca dari `GET pharmacy/dispensing/case-counts` dan `GET diagnostics/case-counts?kind=lab|radiology`. Isinya hanya angka per status, tanpa data pasien. Tekan **Muat ulang** untuk memperbarui angka.
