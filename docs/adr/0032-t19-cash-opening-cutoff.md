# ADR-0032: Penetapan cutoff saldo awal kas

Status: fondasi development; bukan posting saldo awal atau saldo resmi.

## Keputusan

Setiap master kas aktif dapat memiliki satu cutoff aktif. Petugas Finance menyimpan waktu eksplisit beserta referensi bukti sebagai draft, lalu mengajukannya; reviewer berbeda dari pembuat, editor terakhir dan pengaju menyetujui atau mengembalikannya dengan alasan. Draft dapat dibatalkan dengan alasan dan riwayat dipertahankan. Cutoff disetujui tidak dapat diubah atau dicabut pada tahap ini; prosedur koreksi memerlukan implementasi dan kebijakan tersendiri.

Tanggal cutoff menurut WIB harus sama dengan tanggal saldo awal pada master kas. Waktu dan zona disimpan sebagai instant dengan presisi maksimal mikrodetik. Daftar aktivitas kaitan aktif membaca cutoff disetujui dan sumber pada satu snapshot: kejadian yang waktunya lebih kecil ditandai **sebelum cutoff**, dan waktu yang sama atau lebih besar ditandai **pada/setelah cutoff**. Tanpa cutoff disetujui, relasi waktu tidak ditetapkan.

Klasifikasi hanya membandingkan waktu kejadian yang tercatat; tidak membuktikan transaksi sebelum cutoff sudah tercakup dalam saldo awal, atau bahwa semua transaksi sesudahnya telah ditautkan. Tidak ada perhitungan saldo, posting, perubahan master, mutasi, atau rekonsiliasi otomatis. Late entry dan sumber yang belum tercakup tetap memerlukan tindak lanjut.
