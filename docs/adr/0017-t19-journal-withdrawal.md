# ADR-0017: Penarikan persetujuan jurnal pra-posting

Status: fondasi development, 3 Desember 2026. Mekanisme ini hanya berlaku pada persiapan jurnal Aluraya yang belum terposting. Aturan resmi, pemilik GL dan prosedur koreksi keuangan memerlukan penerimaan Finance rumah sakit.

## Konteks

Pada ADR-0016, jurnal yang disetujui belum bisa dikoreksi. Sumber dan periode tetap terikat pada jurnal tersebut, sehingga kesalahan penetapan tidak memiliki jalan pemulihan sebelum posting.

## Keputusan

Petugas berizin dapat mengajukan penarikan jurnal yang telah disetujui dengan alasan. Selama penarikan menunggu keputusan, jurnal tetap mengikat sumber dan periode. Reviewer yang berbeda dari pemohon dapat menyetujui atau menolak penarikan dengan alasan; keputusan dan snapshot sebelumnya tetap tercatat dalam histori serta audit.

Jika disetujui, status jurnal menjadi `withdrawn`. Sumber dapat disiapkan kembali pada jurnal baru, dan periode tidak lagi tertahan oleh jurnal yang ditarik. Jika ditolak, status kembali `approved` dan ikatan sumber/periode tetap. Versi optimistis dan pemeriksaan kewenangan mencegah keputusan dari tampilan yang sudah berubah. Snapshot asal dan bukti review awal tidak diubah, dan tidak ada transaksi uang atau stok yang dibalik.

## Batas

Penarikan persetujuan ini bukan reversal jurnal GL. Sebelum mengaktifkan posting, sistem harus mencegah penggunaan mekanisme ini untuk jurnal yang sudah terposting dan menyediakan koreksi, reversal serta rekonsiliasi sesuai prosedur Finance. Status `approved` atau `withdrawn` pada tahap ini tidak menyatakan jurnal pernah masuk buku besar atau dikirim ke ERP.
