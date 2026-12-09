# Panduan penyiapan jurnal draft

Tahap ini menyiapkan jurnal dari intent Finance untuk ditelaah; belum melakukan posting ke buku besar atau ERP. Finance rumah sakit tetap menetapkan tanggal akuntansi, COA dan kebijakan pengakuan yang berlaku.

## Prasyarat

1. Siapkan akun COA aktif untuk setiap kode akun pada baris sumber yang memiliki debit atau kredit. Tinjau kategori dan saldo normal sesuai kebijakan Finance. Lihat [panduan COA](PANDUAN-COA-ALURAYA.md).
2. Siapkan periode yang telah disetujui dan berstatus terbuka, dengan rentang yang mencakup tanggal akuntansi yang akan dipilih. Lihat [panduan periode](PANDUAN-PERIODE-AKUNTANSI.md).
3. Tinjau intent sumber pada **Antrean posting**. Waktu sumber dan tanggal akuntansi yang dipilih adalah informasi berbeda; tentukan tanggal dan bukti sesuai kebijakan pemilik proses.

Katalog COA dan periode pada instalasi baru tidak diisi otomatis. Jika menggunakan data demo, buat akun dan periode berlabel `DEMO`/`SIMULASI` melalui alur review yang tersedia. Gunakan dua akun staf berbeda untuk penyiapan dan persetujuan.

## Siapkan dan tinjau jurnal

1. Buka **Penjamin & tarif → Mapping & akuntansi → Jurnal draft**. Pilih **Siapkan jurnal dari intent**, atau buka sumber dari **Antrean posting**, periksa jurnal aktif terkait, lalu buka jurnal tersebut atau siapkan draft bila belum ada dan Anda berwenang.
2. Pilih sumber **Charge & pembalikan** atau **Penerimaan & koreksi**. Cocokkan sumber, waktu dan baris akun. Pilih periode terbuka, isi tanggal akuntansi, alasan dan referensi bukti, lalu **Simpan draft jurnal**.
3. Periksa snapshot akun, debit dan kredit. Hanya baris bernilai yang dimasukkan ke draft; sumber harus positif dan seimbang. Satu sumber hanya dapat memiliki satu jurnal yang masih aktif; jurnal yang dibatalkan atau persetujuannya telah ditarik tidak lagi mengikat sumber.
4. Pilih **Ajukan review**. Reviewer yang berbeda dari pembuat, editor terakhir dan pengaju dapat meninjau dan menyetujui, atau mengembalikan draft dengan alasan untuk diperbaiki dan diajukan lagi. Riwayat tetap tersimpan.
5. Jika salah memilih periode atau sumber, batalkan draft dengan alasan, lalu siapkan kembali. Jurnal yang masih aktif menghalangi pembatalan periode terkait. Draft yang sudah diajukan perlu dikembalikan untuk diperbaiki sebelum dapat dibatalkan.

Status **disetujui** hanya menunjukkan bahwa draft telah ditelaah. Untuk memperbaiki pemilihan sumber, akun, tanggal atau periode setelah persetujuan:

1. Petugas yang berwenang membuka jurnal disetujui dan memilih **Ajukan penarikan**, lalu mengisi alasan yang jelas.
2. Reviewer yang berbeda dari pemohon memilih **Tinjau penarikan** untuk menyetujui atau **Tolak penarikan** untuk menolak permintaan, lalu mengisi alasan keputusan. Selama menunggu keputusan, sumber dan periode tetap terikat pada jurnal tersebut.
3. Jika disetujui, status menjadi **Persetujuan ditarik** dan sumber dapat disiapkan lagi sebagai jurnal baru. Jika ditolak, status kembali **Disetujui** dan sumber tetap terikat. Riwayat serta snapshot jurnal sebelumnya tetap tersedia.

Penarikan ini berlaku sebelum posting dan tidak mengubah transaksi sumber atau membalik jurnal di buku besar.

## Periksa kondisi jurnal sebelum pembukuan

Buka rincian jurnal dan pilih **Periksa kondisi saat ini** pada bagian **Pemeriksaan awal jurnal**. Hasil memperlihatkan waktu serta versi jurnal yang diperiksa, status jurnal, kesesuaian sumber dengan snapshot, periode, akun dan keseimbangan debit/kredit. Tinjau bagian yang gagal dan ulangi pemeriksaan setelah penanganan sesuai kewenangan. Pemeriksaan dapat dijalankan pada jurnal mana pun, tetapi hanya jurnal berstatus disetujui yang lolos pemeriksaan status.

Hasil menunjukkan kondisi pada saat diperiksa dan dapat berubah. Semua pemeriksaan yang lulus tidak menetapkan kelayakan akuntansi atau izin posting; pemilik GL dan kebijakan Finance harus ditetapkan, dan validasi harus diulang dalam transaksi posting yang akan dikembangkan.

Intent sumber tetap `native_pending`, dan jurnal belum menjadi posting GL, saldo buku besar atau bukti pengiriman ERP. Pemilik GL, kebijakan tanggal dan akun, posting, reversal serta tutup buku mengikuti tahap pengembangan dan penerimaan Finance selanjutnya.
