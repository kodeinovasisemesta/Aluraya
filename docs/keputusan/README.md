# Keputusan RS dan change request

Folder ini menyimpan keputusan RS yang mengikat pekerjaan Aluraya, dan perubahan setelah keputusan itu dikunci. Dasarnya aturan 1 dan 5 di [RENCANA-INDUK.md](../RENCANA-INDUK.md):

- Keputusan RS ditulis dan disetujui PIC RS **sebelum** modulnya dikerjakan.
- Perubahan atas keputusan yang sudah dikunci masuk sebagai **change request**. Kode tidak diubah tanpa catatan itu.

Keputusan teknis internal (pilihan library, desain database, dan sejenisnya) tetap ditulis di [docs/adr](../adr/), bukan di sini.

## Jenis file dan penamaan

| Jenis | Nama file | Template |
|---|---|---|
| Keputusan RS | `KEP-<nomor>-<ringkas>.md`, misalnya `KEP-07-pembulatan-tagihan.md` | [TEMPLATE-KEPUTUSAN.md](TEMPLATE-KEPUTUSAN.md) |
| Change request | `CR-<urut 3 digit>-<ringkas>.md`, misalnya `CR-001-diskon-karyawan.md` | [TEMPLATE-CHANGE-REQUEST.md](TEMPLATE-CHANGE-REQUEST.md) |

- Nomor KEP mengikuti nomor di tabel "Daftar keputusan RS yang harus dikunci" di RENCANA-INDUK.md (1–29). Keputusan baru di luar tabel melanjutkan dari 30, lalu ditambahkan ke tabel itu.
- Nomor CR berurutan dan tidak pernah dipakai ulang, juga untuk CR yang ditolak.
- Satu file untuk satu keputusan. Kalau satu rapat memutuskan beberapa hal, buat beberapa file.

## Alur

1. **Draf.** Developer atau PIC mengisi template dengan pilihan dan dampaknya. Status `draf`.
2. **Dibahas** di rapat mingguan PIC (paket 1.1). Notulen rapat dirujuk di file.
3. **Disetujui.** Isi nama dan jabatan penyetuju serta tanggalnya, lalu ubah status menjadi `disetujui`. Sejak saat ini keputusan **terkunci**.
4. **Catat di rencana.** Di tabel keputusan RENCANA-INDUK.md, isi kolom Status dengan tanggal dan tautan ke file KEP.
5. **Dikerjakan.** Prompt paket menyebut file KEP yang berlaku di bagian "Keputusan RS yang berlaku".
6. **Berubah?** Jangan sunting isi keputusan yang terkunci. Buat CR baru. Bila CR diterima, keputusan lama diberi status `diganti oleh CR-xxx`, dan isinya tetap tersimpan sebagai riwayat.

Selama keputusan belum disetujui, Aluraya memakai **perilaku sementara** di tabel keputusan. Developer tidak menebak aturan RS.

## Status yang dipakai

- Keputusan: `draf`, `disetujui`, `diganti oleh CR-xxx`
- Change request: `diajukan`, `dinilai`, `diterima`, `ditunda`, `ditolak`, `selesai`

## Bukti persetujuan

Persetujuan cukup berupa salah satu dari: notulen rapat yang ditandatangani, email atau pesan resmi dari PIC, atau tanda tangan di cetakan file ini. Simpan pindaian bukti di luar repo bila berisi data pribadi, lalu tulis rujukannya saja di file.
