# ADR-0026: Mutasi akun per periode

Status: fondasi baca saja untuk development. Posting dan pembalikan operasional belum diaktifkan.

## Konteks

Petugas Finance perlu melihat debit dan kredit per akun pada periode yang dipilih, serta menelusuri entri asalnya. Pembalikan dapat memakai periode yang berbeda dari entri asal dan tidak boleh secara diam-diam dipindahkan ke periode asal.

## Keputusan

Sajikan mutasi pada satu periode fasilitas berdasarkan baris entri yang menggunakan periode itu dan baris pembalikan yang menggunakan periode itu. Tampilkan debit/kredit entri dan debit/kredit pembalikan terpisah, kemudian jumlahkan sebagai mutasi periode. Entri asal tetap dihitung pada periodenya walaupun telah dibalik pada periode lain. Identitas akun dikelompokkan berdasarkan ID dan kode; nama dan status akun ditampilkan sebagai data katalog saat ini. Akun yang dinonaktifkan setelah pencatatan tidak dihilangkan dari riwayat.

Jumlah dihitung dengan numerik presisi di database dan dikirim sebagai string desimal tanpa pembulatan atau konversi floating point; total agregat tidak dibatasi skala maksimum satu transaksi. Total ringkasan mencakup seluruh akun dalam periode, bukan hanya halaman yang ditampilkan. Rincian akun memperlihatkan baris entri dan pembalikan serta tautan ke entri asal.

Sebelum menampilkan laporan, periksa kelengkapan dan konsistensi data yang tercakup; bila ditemukan data tidak valid, gagalkan laporan dan arahkan pemeriksaan, jangan menghilangkan baris atau menyajikan total parsial. Setiap permintaan memakai snapshot konsisten dan audit gagal-tertutup; hasil dan halaman dari permintaan berbeda dapat berubah saat data berubah. Indeks periode membantu membatasi pembacaan, tetapi kapasitas dan waktu migrasi pada volume rumah sakit tetap perlu diuji sebelum penerapan luas.

## Batas

Mutasi periode bukan saldo awal/akhir, neraca, laba rugi, laporan keuangan resmi, bukti kelengkapan fasilitas atau rekonsiliasi kas/bank/ERP. Data hanya mencakup ledger native yang tersimpan pada fasilitas dan periode yang dipilih. Pengguna tetap harus memeriksa kebijakan Finance, saldo awal, koreksi, pembukuan dan rekonsiliasi sebelum laporan resmi diaktifkan.
