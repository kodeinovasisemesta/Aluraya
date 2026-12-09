# T12 — Panduan ruang kerja persiapan pilot

Tanggal: 1 Desember 2026, Asia/Jakarta. Lingkup: persiapan rilis rawat jalan pada aplikasi development, bukti yang dapat ditelaah dan keputusan pilot yang dibatasi cakupannya. Pengesahan proses RS dicatat oleh pihak berwenang berdasarkan pemeriksaan nyata.

## Ruang kerja dan pemisahan tugas

Ruang kerja `/pilot` memuat paket pilot pada fasilitas sesi. Detail `/pilot/releases/{id}` menampilkan cakupan, kapabilitas, gate, bukti, masalah, keputusan dan histori. Akun memerlukan MFA serta izin `pilot.read`, `pilot.write` atau `pilot.review` sesuai tugasnya. Reviewer harus berbeda dari pembuat atau pengusul yang ditelaah; server memeriksa ulang kewenangan dan versi saat tindakan dilakukan.

Paket pilot membatasi unit dan kapabilitas yang akan diterima. Status pengembangan, bukti engineering, pernyataan petugas RS serta kesiapan integrasi mempunyai sumber berbeda dan ditampilkan bersama asalnya. Ketiadaan bukti tetap terlihat sebagai pekerjaan terbuka. Pencatatan bukti atau keputusan pada layar tidak mengaktifkan layanan maupun koneksi mitra secara otomatis.

## Alur penyiapan

1. Buat paket dengan kode rilis, nama, unit, ruang lingkup layanan dan referensi penanggung jawab. Gunakan pengenal yang dapat ditelusuri ke dokumen rilis internal tanpa memasukkan data pasien pada catatan umum.
2. Tetapkan matriks kapabilitas dan requirement yang disertakan, dipenuhi sebagian atau dikecualikan. Cantumkan alasan, batas layanan serta cara menangani ketergantungan. Requirement parsial tetap ditandai parsial.
3. Periksa gate dan hasil pemeriksaan sistem. Tautkan bukti aktual untuk scope/master, UAT, migrasi/rekonsiliasi, integrasi yang diperlukan, beban, pemulihan, downtime, pelatihan dan cutover. Simpan sumber, versi/hash, waktu dan pihak yang bertanggung jawab sebagaimana dokumen sumber.
4. Catat masalah dengan tingkat dampak dan tindak lanjut. Masalah salah pasien, akses, kehilangan catatan atau stok/uang ganda harus tetap memblokir go sampai diselesaikan dan dibuktikan.
5. Ajukan bukti dan paket untuk penelaahan. Reviewer memeriksa isi, sumber dan cakupan terkini. Perubahan setelah penelaahan memerlukan penilaian ulang; snapshot dan histori terdahulu tetap tersedia.
6. Periksa evaluasi kesiapan sebelum mencatat keputusan. Go hanya tersedia ketika semua syarat yang diwajibkan owner terpenuhi. Keputusan no-go tetap dapat dicatat beserta alasan dan pekerjaan lanjut. Review engineering tidak menggantikan penerimaan RS atau onboarding mitra yang diperlukan rilis.
7. Gunakan manifest dan snapshot yang disetujui untuk rapat go/no-go, pelatihan serta cutover terbatas. Aktivasi unit, pendampingan dan rekonsiliasi siklus nyata mengikuti rencana RS yang disahkan.

## Navigasi, bukti dan batas tampilan

Layar membaca data API tanpa fixture pada aplikasi utama. Form mempertahankan pengenal intent ketika hasil permintaan belum pasti dan menggunakan versi objek terbaru. Perpindahan tab/halaman dengan isian belum disimpan memerlukan keputusan pengguna; penyimpanan berhasil membersihkan penanda tersebut. Daftar berhalaman tidak dianggap mencakup seluruh fasilitas tanpa menelusuri halaman berikutnya.

Hash dan referensi membantu menelusuri bukti. Asal bukti dipilih secara eksplisit dari hasil engineering, pernyataan pihak RS atau pernyataan mitra. Kebutuhan asal per gate ditampilkan dari evaluasi server. Masa berlaku, bukti dari cakupan lama dan hasil review terlihat pada setiap sumber. Pemeriksaan isi berkas, otorisasi penanda tangan, mapping eksternal, kapasitas serta pelaksanaan proses nyata tetap memerlukan pemeriksaan sumber yang sesuai. Hasil lokal dan attestation operator tidak dinyatakan sebagai verifikasi API mitra atau penerimaan RS secara otomatis.

Tab **Keputusan & manifest** memisahkan kesiapan terkini dari keputusan historis. Buka **Telaah snapshot keputusan** untuk memeriksa kapabilitas, kriteria penerimaan, SOP, gate, bukti, masalah serta kondisi sistem saat keputusan. Unduhan manifest dilindungi sesi yang sama. Keputusan no-go memakai penegasan khusus tanpa menyatakan otorisasi operasional RS telah dicatat. Go latihan diberi batas engineering; go operasional memerlukan sumber dan pemeriksaan server yang sesuai.

## Bukti frontend

Lint, TypeScript dan build production final lulus setelah perbaikan pilihan unit (`work/t12-web-lint.log`, `work/t12-web-typecheck.log`, `work/t12-web-build.log`), termasuk kedua route pilot. `tests/t12-ui.mjs` menggunakan Playwright lokal yang dipilih melalui `PLAYWRIGHT_MODULE_URL` serta fixture privat sementara `work/t12-ui-fixture.json` dari mode `--ui-review` pada test terkomposisi. Kredensial tidak disimpan pada dokumen atau screenshot. Mode `--release` membuat marker `work/t12-ui-done` hanya ketika semua pemeriksaan berhasil.

Run aktual lulus **8 kelompok** pada 1 Desember 2026 melalui browser terhadap fixture sintetis terpisah:

1. Login/MFA serta daftar pilot pada desktop1440 dan seluler390.
2. Penghapusan kapabilitas melalui tombol menandai form berubah; menolak konfirmasi refresh mempertahankan isian dan batal mempertahankan scope server.
3. Edit scope tersimpan melalui UI dengan daftar requirement jamak dan versi sumber terkini.
4. Pelapor tidak dapat menyelesaikan masalah sendiri; reviewer berbeda mencatat bukti penyelesaian.
5. Bukti engineering mempertahankan hash isi sumber, masa berlaku dan cakupan; penerimaan membutuhkan reviewer berbeda dan belum menjadi penerimaan RS.
6. Gate belum lengkap hanya menawarkan no-go; snapshot keputusan menyimpan masalah/bukti dan manifest dapat diunduh melalui sesi berwenang.
7. Seluruh tab detail sesuai viewport390 tanpa overflow dokumen.
8. Screenshot desktop dibuat tanpa error runtime atau API gagal pada run final.

Log aktual: `work/t12-ui.log`; marker: `work/t12-ui-done`; screenshot sintetis: `ALURAYA-PILOT-T12.png` pada workspace keluaran. Run pertama menemukan unit lama tidak tetap terpilih saat referensi async selesai dimuat. Select unit diperbaiki menjadi controlled dan form menunggu pemuatan referensi; run akhir mencakup penyimpanan scope yang sebelumnya terhenti oleh validasi browser. Tidak ada mutation berhasil dari run yang terhenti pada form tersebut.

Screenshot diambil ulang melalui login/MFA pada database hasil restore terpisah dengan scrollTop0 sebelum capture, lalu diinspeksi visual. Sidebar, hierarki, status kesiapan, gate, sumber dan masa berlaku terbaca tanpa clipping. Pemeriksaan ulang tidak mengubah paket pilot; `work/t12-capture-ui.log` membuktikan nol mutation pilot, viewport1440×1100 dan posisi scroll0. Akun/sesi capture sintetis disiapkan hanya pada database hasil restore setelah bukti recovery awal; kredensial serta server sementara dibersihkan oleh pengendali handoff.

Fixture ditujukan untuk latihan sintetis; script tidak memerintahkan aktivasi operasional. Hasil engineering dibedakan dari UAT operasional RS.
