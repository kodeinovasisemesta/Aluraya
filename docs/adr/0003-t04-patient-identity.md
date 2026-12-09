# ADR-0003 — Identitas pasien, koreksi dan penggabungan MPI

Tanggal: 24 November 2026. Scope: T04 pada development dengan data sintetis. Pemilik proses operasional tetap rekam medis/pendaftaran RS.

## Keputusan

MPI menjadi pemilik identitas pasien dalam modular monolith. Domain berikutnya memakai kontrak `mpi/api`, menyimpan patient UUID asli serta snapshot identitas yang diperlukan pada transaksi, dan tidak menulis tabel MPI langsung. Satu record berada dalam fasilitas sesi; baseline ini tidak membentuk MPI lintas RS independen atau izin berbagi rekam medis.

UUID internal stabil merupakan identitas teknis pasien. MRN diterbitkan secara atomik dan unik dalam fasilitas. NIK, nomor peserta, paspor dan nomor lama merupakan identifier alternatif; NIK bukan primary key dan tidak wajib. Tanggal lahir dan jenis kelamin yang belum diketahui dapat dinyatakan belum diketahui. Bayi memiliki identitas tersendiri dan dapat ditautkan ke identitas ibu; hubungan tersebut tidak menyatukan keduanya.

Pencarian, pencarian kandidat duplikat dan resolusi MRN memakai POST dengan body JSON. Data pencarian sensitif tidak ditempatkan dalam URL, telemetry atau audit. Hasil berhalaman memuat pembeda identitas; kemiripan merupakan petunjuk untuk pemeriksaan petugas, bukan probabilitas kepastian atau izin merge otomatis.

Identitas sementara mendukung perekaman awal saat identitas belum lengkap. Sumber verifikasi dan catatan bukti dicatat terpisah dari status identitas. Status diverifikasi berarti pemeriksaan petugas berdasarkan sumber yang dicatat; tidak mengklaim verifikasi otomatis ke Dukcapil, BPJS atau SATUSEHAT.

Koreksi demografi, identifier dan hubungan keluarga diusulkan dengan alasan, provenance serta versi dasar. Petugas lain memutuskan pengajuan. Persetujuan yang memakai versi lama ditolak. Snapshot versi yang sudah dicatat tetap dipertahankan; payload pribadi tidak disalin ke audit umum.

## Merge dan pemulihan

Merge memerlukan sumber dan tujuan yang dipilih eksplisit, dua identitas aktif pada fasilitas sama, versi keduanya, alasan serta bukti. Reviewer berbeda dari pengaju. Arah sumber → tujuan menentukan pasien kanonis. Sistem mempertahankan UUID, MRN, identifier, kepemilikan data asli serta snapshot; tidak menulis ulang dokumen klinis.

Resolusi mengikuti rantai alias di server dengan batas kedalaman dan pemeriksaan siklus. MRN/UUID lama tetap menunjuk identitas yang dapat ditelusuri sampai pasien kanonis. Mencocokkan nama atau NIK tidak menjalankan merge. Identitas ibu dan bayi yang tertaut langsung tidak boleh digabungkan satu sama lain.

Pemulihan merge merupakan pengajuan baru dengan reviewer berbeda, bukan penghapusan histori merge. Jalur otomatis hanya menerima keadaan setelah merge yang masih sesuai versi/fingerprint, tanpa merge lanjutan yang bergantung dan tanpa penggunaan referensi baru oleh domain lain. Keadaan yang tidak memenuhi syarat ditolak untuk penelaahan serta rekonsiliasi terkontrol. Tidak ada pemindahan balik transaksi klinis berdasarkan tebakan.

Kontrak pencatatan penggunaan referensi menerima transaksi pemilik domain, patient ID asli dan kunci objek domain. Hook menyimpan ID asli/kanonis dan versinya tanpa payload klinis. Domain encounter/order/billing yang dibangun berikutnya wajib memakai kontrak tersebut saat mengikat pasien. Pemeriksaan pemulihan mengunci identitas yang sama dan menolak penggunaan setelah versi merge, sehingga tidak bergantung hanya pada perbandingan waktu.

Kunci objek menyertakan penanda revisi/mutasi yang immutable. Retry key yang sama hanya diterima pada binding dan versi MPI yang sama; jika versi identitas berubah, key lama ditolak. Semua error hook harus membatalkan transaksi pemanggil beserta penulisan/auditnya. Saat commit, konsumen memanggil hook, melakukan resolusi/otorisasi ulang dan mengambil snapshot di bawah lock yang sama sebelum menulis objek domain.

## Akses dan bukti hubungan

Permission MPI terpisah: `mpi.read`, `mpi.write`, `mpi.review`, `mpi.merge`, `mpi.recover`. Pada increment development, permission diberikan kepada admin dengan MFA dalam fasilitasnya. Clinician dan viewer belum mendapat pencarian MPI bebas; relasi pelayanan dan policy petugas pendaftaran/rekam medis khusus harus ditetapkan sebelum penerapan operasional. Privilege klinis T03 atau break-glass platform tidak membuka MPI melalui route ini.

Related person menyimpan hubungan, kontak, rujukan pasien terkait bila ada, bukti dan masa berlaku. Sumber bukti berupa referensi administratif yang dicatat petugas. Record ini tidak memverifikasi kepemilikan berkas eksternal, memberikan consent medis atau membuka akun portal. Consent klinis serta verifikasi dan otorisasi portal mengikuti tahap terkait.

Semua pembacaan dan perubahan sensitif memeriksa fasilitas dari sesi, bukan field client. Mutasi, snapshot dan audit sukses berada dalam satu transaksi. Audit mencatat tindakan/objek/petugas; nama, MRN, nilai identifier, isi pencarian dan narasi bukti tidak ditempatkan pada label metrik atau log request.

## Batas dan validasi

T04 menyediakan identitas administratif. Encounter, jadwal, label/gelang, booking, tagihan dan RME mengikuti tahap berikutnya. Format migrasi adalah kontrak penyiapan/review data; tidak mengotorisasi import massal atau merge otomatis.

Verifikasi mencakup PostgreSQL nyata, race detector serta alur Next proxy → Go → PostgreSQL dengan dua petugas MFA. Kasus pokok: nama sama, tanpa NIK, bayi, identitas sementara, koreksi salah/stale, duplikasi identifier, scope fasilitas, reviewer berbeda, konkurensi MRN/approval, resolusi alias bertingkat dan pemulihan yang diterima/ditolak. Bukti akhir dicatat pada `docs/uat/t04.md` serta `docs/IMPLEMENTATION-STATUS.md` setelah pengujian selesai.
