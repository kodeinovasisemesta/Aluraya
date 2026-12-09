# T12 — Quick guide petugas, downtime dan cutover pilot

Tanggal: 1 Desember 2026. Dokumen latihan engineering; isi PIC, kontak, unit, waktu dan persetujuan dengan data RS yang benar sebelum operasional.

## Tanggung jawab dan bukti latihan

| Peran | Latihan minimum | Bukti yang disimpan |
| --- | --- | --- |
| Pendaftaran/rekam medis | Cocokkan pembeda identitas, cari MPI, booking/check-in, antrean, koreksi/alias dan eskalasi duplikasi | Skenario UAT, ID latihan sintetis, hasil cocok/tidak cocok dan evaluasi petugas |
| Dokter | Hubungan pelayanan/privilege, asesmen/SOAP final, addendum, keselamatan/consent, order dan tindak lanjut hasil | Dokumen/skenario final sintetis, langkah koreksi dan acknowledgement hasil |
| Penunjang | Profil/kewenangan, spesimen/studi, custody/mismatch, validasi/release, hasil kritis dan amendemen | Bukti identitas, QC/sumber manual, reviewer, rilis serta komunikasi aktual |
| Farmasi/gudang | Telaah, klarifikasi, FEFO, partial/racikan, verifikasi independen, serah, retur/quarantine/recall | Ledger/charge sintetis, label, bukti penyerahan, reviewer dan rekonsiliasi |
| Kasir/Finance | Invoice/split, penerimaan parsial/deposit, receipt, credit/retur/refund dan tutup shift | Bukti uang sintetis, pemisahan pembuat/reviewer/executor, selisih kas dan rekonsiliasi |
| Casemix | Coding dari sumber final, deficiency, grouper manual, packet/review/handoff/respons dan settlement | Versi/hash packet, bukti manual, koreksi/resubmit dan selisih accepted/AR |
| Supervisor/PIC pilot | Scope/matriks FR, gate/evidence, issue, independent review dan go/no-go | Paket pilot, manifest/hash keputusan, daftar PIC serta tindakan lanjut |
| Platform/helpdesk | Health/akses, pemulihan, worker, ketergantungan mitra, downtime dan eskalasi | Runbook, log aman, drill terisolasi serta evaluasi kapasitas/pemulihan |

Catatan latihan privat harus memuat role/unit, petugas/pelatih, waktu, versi SOP, skenario, hasil praktik, kebutuhan pengulangan dan persetujuan supervisor. Sertifikat, profesi, kewenangan dan pelatihan tidak diisi otomatis dari status engineer. Template tabel ini belum menjadi daftar hadir atau bukti latihan RS.

## Sebelum membuka satu unit

1. Tetapkan scope/unit/periode, kapabilitas aktif/parsial/di luar rilis, requirement aktif, ukuran keberhasilan dan SOP efektif. Satu FR yang dipenuhi sebagian tetap `partial`.
2. Pastikan petugas, unit, privilege, master/tarif/akun, saldo dan data yang disepakati telah diverifikasi oleh owner. Pastikan setiap petugas dapat login dan menyelesaikan kewajiban MFA sesuai akun.
3. Ulangi alur pasien sampai kasir/klaim/laporan dengan aktor berbeda; cocokkan identitas, dokumen final, task, stok, charge, uang dan hasil rekonsiliasi. Semua hasil latihan memakai data sintetis terpisah.
4. Verifikasi integrasi production yang dibutuhkan scope. Pilot JKN memerlukan proses eligibility/SEP dan klaim yang benar-benar tersedia. `configured`, handoff manual atau redirect pembayaran belum menjadi bukti verifikasi mitra.
5. Sediakan backup yang dapat dipulihkan, kunci yang disimpan terpisah, target pemulihan dan jalur downtime yang diterima RS. Arsip drill dengan passphrase dibuang tidak boleh dipakai sebagai backup operasional.
6. Lengkapi kontak bantuan aktual dan jalur eskalasi: champion unit→supervisor/PIC pelayanan→PIC platform/vendor, berikut pihak yang berwenang menghentikan pilot dan memutuskan lanjut. Jangan memakai nama/kontak contoh sebagai PIC nyata.
7. Tinjau issue. Salah pasien, kerahasiaan/kehilangan catatan, stok/uang ganda atau hambatan layanan inti menjadi blocker. Simpan keputusan independen dan manifest yang tepat untuk scope saat itu.

Keputusan `engineering_rehearsal_only` hanya catatan latihan. Status GO pada paket aplikasi tidak menyalakan integrasi, memindahkan database atau mengaktifkan pelayanan secara otomatis. Pilot operasional menunggu penerimaan RS serta kondisi runtime dan evidence yang masih berlaku.

## Saat gangguan atau downtime

1. PIC mengumumkan mode gangguan dan scope layanan terdampak melalui kanal yang disahkan. Catat waktu mulai, alasan, penanggung jawab, formulir/SOP yang dipakai serta jalur bantuan.
2. Petugas mencocokkan identitas dengan pembeda yang ditetapkan RS dan mencatat pengenal formulir sementara yang unik. Jangan menyimpulkan pasien sama dari nama saja atau membuat NIK/tanggal lahir rekaan untuk melanjutkan layanan.
3. Dokumentasikan layanan/pemberian/hasil/uang yang benar-benar terjadi dengan waktu kejadian, petugas, sumber dan bukti. Pisahkan waktu kejadian dari waktu input ulang. Gunakan SOP klinis dan keuangan downtime yang disahkan pemilik proses.
4. Pembayaran/refund digital berstatus pending/unknown ditahan untuk rekonsiliasi provider. Jangan membuat penerimaan atau pengembalian baru hanya karena browser gagal atau belum ada callback.
5. Setelah pulih, supervisor membagi tugas pencocokan pasien, input ulang owner dan review. Cari transaksi yang sudah tersimpan sebelum membuat transaksi baru; gunakan referensi sumber/key yang sama bila sesuai kontrak.
6. Cocokkan jumlah formulir, dokumen/order/hasil, obat/stock, invoice/receipt/deposit/refund dan packet klaim. Tindak lanjuti yang hilang, ganda, berbeda atau belum pasti; jangan menghapus ledger lama untuk menutupi selisih.

Input downtime tetap memakai owner dan kewenangan aktif. Jika bentuk pencatatan yang diperlukan RS belum didukung, scope tersebut tetap NO-GO sampai alur, SOP dan UAT diselesaikan; status sukses tidak dipaksakan untuk melewati dependency.

## Pemantauan dan penghentian pilot

Pantau health/readiness, kegagalan autentikasi/akses, antrean/task layanan, hasil yang belum ditindaklanjuti, quarantine/recall, charge belum terikat, saldo kas/deposit/refund, unknown provider dan issue pilot. Tampilan rekonsiliasi berhalaman harus ditelusuri sebelum menyimpulkan seluruh fasilitas.

Pada akhir siklus, PIC mencatat jumlah layanan dan transaksi, backlog, issue, tindakan koreksi dan rekonsiliasi. Perubahan scope, SOP, master atau integrasi yang material memerlukan penelaahan serta revisi paket; manifest historis tidak diubah untuk menggambarkan kondisi terbaru.

Jika pilot dihentikan, amankan catatan/sumber dan hentikan penerimaan transaksi baru pada scope yang ditetapkan PIC. Tentukan layanan yang dilanjutkan lewat prosedur downtime, sumber data otoritatif dan komunikasi pasien sesuai SOP RS. Restore database lama tidak dilakukan di atas transaksi baru tanpa rencana rekonsiliasi dan keputusan pemilik proses; helper engineering hanya membuat target terisolasi baru.
