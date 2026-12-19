# Panduan tindakan keperawatan IGD dan rawat inap

Perawat atau bidan yang sedang bertugas mencatat tindakan yang ia lakukan sendiri pada pasien IGD atau rawat inap. Tindakan langsung menjadi biaya pasien bila tarifnya ada di master tarif RS.

## Siapa yang boleh mencatat

Tiga syarat yang sama dengan [akses perawat](PANDUAN-AKSES-PERAWAT.md), ditambah satu:

1. peran memiliki izin Keperawatan (`care.read`, `care.write`);
2. punya shift Care yang aktif di unit pasien;
3. pasien berada dalam episode IGD atau rawat inap yang aktif;
4. **kode tindakan itu sendiri** sudah menjadi kewenangan (privilege) yang disetujui untuk perawat tersebut di unit itu.

Daftar pilihan di layar hanya berisi kode dari syarat 4. Dokter tidak mencatat di sini; tindakan dokter tetap lewat order di RME. Tindakan yang di katalog bertanda perlu persetujuan khusus (misalnya jahit luka, kateter urin, NGT) tidak muncul dan ditolak server, karena harus lewat order dokter dengan persetujuan tindakan.

Tindakan mana yang boleh dilakukan perawat tanpa order dokter ditetapkan RS (lihat keputusan tertunda no. 13 di [rencana lanjutan](RENCANA-LANJUTAN-ALURAYA.md)). Sementara itu, yang menentukan adalah kewenangan per kode di menu **Staf & kewenangan**.

## Cara mencatat

1. Buka **IGD & rawat inap**, pilih pasien, lalu **Keperawatan & eMAR** (atau langsung `/care/encounters/{id kunjungan}`).
2. Pilih tab **Tindakan keperawatan**, lalu **Catat tindakan**.
3. Pilih tindakan dari daftar. Di bawah judul form muncul perkiraan biaya:
   - "Biaya otomatis RpX per tindakan": hanya ada satu tarif yang berlaku; server memakainya saat simpan.
   - "Ada beberapa tarif": pilih tarif yang berlaku pada kolom yang muncul.
   - "Belum ada tarif aktif atau penjamin belum lengkap": tindakan tetap tercatat tanpa biaya.
4. Isi jumlah (lebih dari 0 sampai 100) dan waktu tindakan. Bila dicatat lebih dari 15 menit setelah dilakukan, isi alasan terlambat.
5. Isi alasan dan nomor bukti, centang konfirmasi, lalu **Simpan tindakan**.

Server memeriksa ulang shift, kewenangan, katalog, penjamin dan tarif saat simpan. Bila ada beberapa tarif dan perawat tidak memilih, simpan ditolak: server tidak pernah memilih tarif pertama atau termurah.

## Koreksi

Catatan yang sudah disimpan tidak bisa diubah. Bila salah, tekan **Batalkan dengan alasan**:

- catatan tetap terlihat dengan status "Dibatalkan" dan alasannya;
- biaya yang belum masuk invoice ditarik otomatis (muncul baris pembalik/reversal di Revenue);
- biaya yang sudah masuk invoice atau paket tidak bisa ditarik dari sini; koreksinya lewat billing yang ditinjau.

Lalu catat ulang tindakan yang benar.

## Yang dilihat billing

Biaya tindakan perawat masuk daftar kerja petugas invoice (**Billing → sumber biaya**) dengan sumber `care.nursing_procedure`. Billing memeriksa ke modul keperawatan bahwa tindakan masih berstatus dilakukan dan cocok dengan kode, jumlah dan waktu pada biaya.

## Data demo lokal

Untuk mencoba di komputer lokal (data sintetis):

```
ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-akun-coa-demo.mjs
ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-tindakan-perawat-igd.mjs
```

Skrip pertama melengkapi akun COA DEMO yang dipakai pemetaan keuangan; tanpa akun itu semua biaya baru ditolak "missing source account". Skrip kedua memberi `perawat.igd@aluraya.local` kewenangan IGD-INFUS, IGD-INJEKSI, IGD-NEBULISASI, IGD-OKSIGEN dan IGD-GDS-STIK di unit DEMO IGD serta shift 4 jam. Keduanya hanya menambah data dan aman dijalankan ulang.

## Belum termasuk

- Pemakaian BHP dan alkes dari stok unit (G6b).
- Tampilan tindakan perawat pada panel perjalanan pasien dan ringkasan biaya episode (G6c).
