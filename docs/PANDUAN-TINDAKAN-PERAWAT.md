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
2. Pilih tab **Tindakan & BHP**, lalu **Catat tindakan**.
3. Pilih tindakan dari daftar. Di bawah judul form muncul perkiraan biaya:
   - "Biaya otomatis RpX per tindakan": hanya ada satu tarif yang berlaku; server memakainya saat simpan.
   - "Ada beberapa tarif": pilih tarif yang berlaku pada kolom yang muncul.
   - "Belum ada tarif aktif atau penjamin belum lengkap": tindakan tetap tercatat tanpa biaya.
4. Isi jumlah (lebih dari 0 sampai 100) dan waktu tindakan. Bila dicatat lebih dari 1 jam setelah dilakukan, alasan terlambat wajib diisi.
5. Isi alasan dan nomor bukti, centang konfirmasi, lalu **Simpan tindakan**.

Server memeriksa ulang shift, kewenangan, katalog, penjamin dan tarif saat simpan. Bila ada beberapa tarif dan perawat tidak memilih, simpan ditolak: server tidak pernah memilih tarif pertama atau termurah.

## Koreksi

Catatan yang sudah disimpan tidak bisa diubah. Bila salah, tekan **Batalkan dengan alasan**:

- catatan tetap terlihat dengan status "Dibatalkan" dan alasannya;
- biaya yang belum masuk invoice ditarik otomatis (muncul baris pembalik/reversal di Revenue);
- biaya yang sudah masuk invoice atau paket tidak bisa ditarik dari sini; koreksinya lewat billing yang ditinjau.

Lalu catat ulang tindakan yang benar.

## BHP dan alkes dari stok unit

Bagian **BHP dan alkes** ada di tab yang sama, di bawah tindakan. Barang diambil dari gudang yang induknya unit pasien (misalnya gudang IGD). Stok tetap dikelola modul Supply; tidak ada tabel stok kedua.

1. Tekan **Catat pemakaian BHP**.
2. Pilih barang. Daftar menampilkan batch, rak, sisa stok dan tanggal kedaluwarsa. Hanya batch yang dirilis, belum kedaluwarsa dan masih bersisa yang muncul.
3. Lihat perkiraan biaya di atas form:
   - "Biaya otomatis RpX per PCS/LEMBAR/...": ada tarif BHP yang berlaku.
   - "Belum ada tarif aktif atau penjamin belum lengkap": pemakaian tetap tercatat dan stok tetap berkurang. Biayanya dilengkapi billing (lihat di bawah).
4. Isi jumlah dalam satuan dasar barang (paling banyak 4 angka desimal, tidak melebihi sisa stok) dan waktu pemakaian.
5. Isi alasan dan nomor bukti, centang konfirmasi, lalu **Simpan pemakaian**.

Saat simpan, server memeriksa ulang shift perawat, letak gudang dan versi saldo. Bila saldo berubah sejak daftar dimuat (misalnya rekan memakai barang yang sama), simpan ditolak dan daftar perlu dimuat ulang. Stok keluar lewat Supply dengan sumber `care.consumption`.

Pembatalan BHP memakai **Batalkan dengan alasan**. Barang dikembalikan ke rak asal dan biaya yang belum masuk invoice ditarik. Sesuai aturan gudang yang sudah ada, setiap barang retur membuat **seluruh batch dikarantina** sampai petugas gudang lain (hak `supply.review`) memeriksa dan melepasnya di Supply. Selama karantina, batch itu tidak muncul di daftar stok unit.

## Yang dilihat billing

Biaya tindakan perawat dan BHP masuk daftar kerja petugas invoice (**Billing → Sumber & paket**) dengan sumber `care.nursing_procedure` atau `care.consumable_use`. Billing memeriksa ke modul keperawatan bahwa catatannya masih berstatus tercatat dan cocok dengan kode, jumlah dan waktu.

Tindakan perawat atau BHP yang tercatat **tanpa biaya** muncul di **Billing → Tindakan tertunda → Tindakan perawat dan BHP tanpa tarif**, dan sebagai tugas "Tindakan perawat atau BHP tanpa tarif" di Ringkasan. Petugas invoice:

1. Menambahkan tarif di master tarif bila belum ada. Untuk BHP pilih jenis **BHP / alkes (kode barang Supply)** dengan kode barang yang sama persis, lalu ajukan dan setujui seperti tarif lain.
2. Menekan **Lengkapi biaya**, mencocokkan pasien, memilih tarif yang berlaku pada waktu layanan, centang konfirmasi, lalu **Catat biaya**.

Biaya hanya bisa dilengkapi satu kali. Setelah itu catatan klinisnya hanya bisa dibatalkan.

## Tampil di perjalanan pasien

Halaman episode IGD dan rawat inap punya langkah **Tindakan & BHP perawat** di panel Perjalanan pasien:

- Jumlah tindakan, BHP/alkes dan catatan yang dibatalkan.
- Daftar 50 catatan terbaru yang masih berlaku: jenis, nama, jumlah dan waktu. Catatan yang belum punya biaya ditandai **Tanpa tarif**.
- Penanda kuning "N tanpa tarif" bila masih ada catatan tanpa biaya.

Langkah ini hanya tampil untuk perawat/bidan yang sedang bertugas di unit pasien (tombol **Buka tindakan & BHP**) dan untuk pengguna dengan akses billing (tombol **Lengkapi biaya** bila boleh mencatat biaya). Nominal tidak ditampilkan di langkah ini; nominal tetap di billing.

Di langkah **Billing**, biaya tindakan perawat dan BHP kini ikut dihitung dalam jumlah biaya layanan dan "belum masuk invoice". Catatan tanpa tarif muncul sebagai "N tindakan perawat atau BHP tanpa tarif", dan status billing menjadi **Tarif belum lengkap** sampai biayanya dilengkapi.

## Data demo lokal

Untuk mencoba di komputer lokal (data sintetis):

```
ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-akun-coa-demo.mjs
ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-tindakan-perawat-igd.mjs
```

ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-bhp-unit-igd.mjs
Skrip pertama melengkapi akun COA DEMO yang dipakai pemetaan keuangan; tanpa akun itu semua biaya baru ditolak "missing source account". Skrip kedua memberi `perawat.igd@aluraya.local` kewenangan IGD-INFUS, IGD-INJEKSI, IGD-NEBULISASI, IGD-OKSIGEN dan IGD-GDS-STIK di unit DEMO IGD serta shift 4 jam. Skrip ketiga membuat gudang `DEMO_GUDANG_IGD` di bawah unit DEMO IGD, rak `DEMO_IGD_RAK_BHP`, empat BHP sintetis dengan stok awal 50, dan tarif DEMO (angka contoh, bukan tarif RS) untuk kasa, spuit dan sarung tangan. `DEMO_BHP_IVCATH` sengaja tanpa tarif untuk mencoba alur billing. Semua skrip hanya menambah data dan aman dijalankan ulang.

## Belum termasuk

- Pemakaian BHP di unit rawat inap memerlukan gudang yang induknya unit rawat inap itu; belum ada data demonya.
- Nominal per catatan di panel perjalanan pasien; pemeriksaan tagihan per kategori menunggu F5.
