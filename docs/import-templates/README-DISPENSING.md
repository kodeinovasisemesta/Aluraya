# T10 — Penyiapan pilot telaah resep dan dispensing

Dokumen ini adalah checklist penyiapan/penerimaan manual, bukan bulk importer, resep klinis atau rekomendasi dosis. Seluruh contoh `SYN_*` hanya untuk lingkungan terisolasi dengan data sintetis. Masukkan transaksi melalui layar/API terotorisasi agar resep, pasien, plan, batch, quantity, actor, audit dan ledger tercatat bersama.

## Urutan penyiapan

1. Siapkan fasilitas/unit/gudang, pengguna serta staf pharmacist tertaut akun. Assignment, credential dan privilege kode tindakan dispensing harus aktif dan ditinjau. Reviewer terpisah diperlukan untuk policy dan verifikasi penyerahan; role admin tidak menggantikan qualification profesi.
2. Tinjau formularium Pharmacy: identifier/code yang sama dengan resep T07, sediaan/kekuatan, base/dispense unit, faktor6dp, klasifikasi regular/narcotic/psychotropic/high_alert, sumber/versi dan masa berlaku. Klasifikasi dan kontrol operasional harus diterima RS; jangan memakai kode contoh sebagai obat/terminologi resmi.
3. Tinjau template keselamatan Governance published dan policy unit/action/template melalui maker-checker. Tetapkan sumber sah untuk rekonsiliasi alergi/interaksi dan jalur klarifikasi dokter. Kosong/unknown tidak berarti tidak ada risiko. History yang tampak hanya sepuluh review; proof retained owner tetap memperhitungkan seluruh current review dan versi immutable lintas grup MPI, termasuk alergi positif lama atau yang kemudian ditimpa reviewed_none. Proof hilang/tidak sah harus diselesaikan sebelum telaah, bukan dilewati sebagai review negatif.
4. Tautkan Supply item ke formularium yang sama dan cocokkan unit/faktor/sediaan/kekuatan. Siapkan batch/expiry/lokasi dan saldo awal ber-cutoff serta rekonsiliasi T08. Jangan mengganti makna unit ledger lama untuk meloloskan order.
5. Siapkan harga obat, contract/guarantor/class bila relevan serta mapping Finance approved. Pengiriman klaim, invoice, receipt, refund dan posted accounting mengikuti tahap terkait, bukan dipalsukan oleh dispense.
6. Dokter mengajukan resep berkode dan arahan eksplisit. Pharmacy menerima dengan current patient/encounter version, melakukan review bersumber lalu meminta klarifikasi bila diperlukan. Perubahan/substitusi menunggu prescriber berwenang; order EMR asal tetap immutable.
7. Tinjau persiapan normal/unit dose/compound, FEFO/alokasi, instruksi, BUD/yield dan witness. Compound memerlukan resep komponen/output yang disetujui dan stok nyata setiap bahan; proporsi/conversion tidak dibulatkan diam-diam. Yield adalah quantity output numerik, bukan label bebas. Persiapan parsial menyimpan quantity komponen yang telah dihitung proporsional secara exact. Navigasi halaman stok tidak membatasi pemeriksaan FEFO/final; seluruh kandidat dibaca sampai batas engineering10.000, lalu error eksplisit bila melampaui kapasitas.
8. Lakukan verifikasi dan handover dengan pharmacist berbeda sebelum commit stock/charge/task. Tinjau saldo/ledger, remaining Rx, trace batch-pasien, retur quarantine dan pending financial review sesudah transaksi. Retur racikan ditelaah per bahan/dispense line; quantity bahan tidak dijumlah sebagai output racikan dan tidak membuka otorisasi resep baru.

## Transport exact dan sumber

Quantity adalah string desimal maksimum4dp dalam satuan dispensing. Faktor sumber maksimum6dp. Hanya produk/proposi yang exact pada4dp diterima; nilai yang memerlukan pembulatan harus ditelaah dan dikoreksi pada plan/satuan sumber. Contoh format `"0.5000"` dan `"12.000000"` hanya menguji parser/presisi, bukan regimen.

| Data | Bukti yang ditelaah |
| --- | --- |
| Patient/encounter version | Cocokkan identitas asli/kanonis dan konteks terbaru; jangan menyalin ID pasien lain |
| Drug code/source snapshot | Revisi formularium approved dengan unit/form/strength/factor yang konsisten dengan Supply |
| Review/source | Template terbit, evidence RME terkini/riwayat alergi positif, versi keselamatan, sumber interaksi, temuan serta keputusan pharmacist |
| Clarification/effective plan | Prescriber yang masih ditugaskan menyetujui kode/regimen/quantity/komponen tanpa menimpa order lama |
| Preparation/allocations | Exact quantity per bahan/batch/lokasi, FEFO atau alasan override yang ditelaah |
| Handover/witness | Verifier independen, penerima, waktu, bukti penyerahan dan kontrol class yang relevan |
| Return/recall/disposal | Issue sumber, batas retur, karantina, trace pasien, witness/reviewer pemusnahan |
| Financial source | Tariff/coverage/price snapshot dan pending intent; status finansial tidak diartikan sebagai pembayaran |

## UAT pemilik proses

- Pasien/versi salah, dokter lain, privilege pharmacist/prescriber dicabut dan replay commit lama.
- Alergi/interaksi unknown/risk, riwayat alergi positif yang tidak boleh hilang oleh pilihan reviewed_none, evidence berubah sesudah review termasuk tambahan riwayat MPI ketika versi utama tetap, klarifikasi ditolak/disetujui, substitusi berkode dan perubahan plan sesudah persiapan.
- Dua permintaan pada stok terakhir, expiry/recall/quarantine, FEFO override, quantity/faktor/proporsi nonrepresentable dan overflow.
- Halaman awal berisi seratus batch blocked/kosong dan stok layak berada di halaman berikutnya; persiapan serta verifikasi akhir tetap menemukan stok tersebut.
- Persiapan parsial normal/racikan/unit dose, cancel reservation, reviewer berbeda, witness controlled class dan label. Cancel persiapan terakhir menjadi reviewed/partial sesuai gross penyerahan; bila persiapan lain aktif case tetap preparing, task tidak diputar kembali dan allowance tidak dibuka ulang.
- Retry commit satu efek, injected failure stock/charge/task/Quality/audit/outbox dan rollback seluruh efek domain.
- Retur melebihi issue, retur tidak membuka sisa otorisasi resep, pending financial correction, recall trace dan disposal blocked/unreserved.
- Rekonsiliasi dokumenter dan adverse-reaction intake Quality tanpa klaim eMAR/ADT/kausalitas/pengiriman eksternal.

SOP/bukti: `docs/uat/t10.md`; kontrak: `contracts/openapi/t10.yaml`. Database interaksi eksternal, printer fisik, pelaporan obat khusus/regulator, role operasional, kapasitas dan downtime tetap gate pilot. Checklist ini sendiri bukan approval operasional RS.
