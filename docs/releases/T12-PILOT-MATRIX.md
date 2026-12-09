# T12 — Matriks kapabilitas dan penerimaan pilot

Tanggal: 1 Desember 2026. Kandidat: rawat jalan pada satu unit. Status: matriks engineering untuk ditelaah pemilik RS; belum manifest production yang disahkan. Paket aplikasi `/pilot` menyimpan versi scope, bukti serta keputusan aktualnya.

| Kapabilitas | Requirement acuan | Batas yang harus dipertahankan | Sumber bukti engineering |
| --- | --- | --- | --- |
| MPI | FR-CORE-01/02 | Identitas lokal, alias dan merge terkontrol; verifikasi identitas petugas belum verifikasi instansi | T04, T12 alur lintas domain |
| Akun/audit | FR-CORE-05/06 | Admin MFA dan clinician/viewer baseline; matriks per profesi/unit RS perlu diterima | Platform, T03, T07, uji akses T12 |
| Jadwal/antrean rawat jalan | FR-FO-01/03 | Scope poli/dokter dan kuota; notifikasi eksternal belum aktif | T06 dan T12 |
| Registrasi | FR-FO-02 — parsial | Rawat jalan tersedia; IGD/rawat inap mengikuti T13, sehingga FR penuh tetap parsial | T06 dan T12 |
| Rujukan/penjamin | FR-FO-04 — parsial | Administratif/manual; belum eligibility/SEP eksternal | T06, T11 dan dependency mitra |
| RME/order | FR-EMR-01/02/03/06 — cakupan rawat jalan | Relasi dokter, dokumen final/addendum, order/e-resep; profesi/triase/eMAR dan TTE tersertifikasi belum lengkap | T07, T09/T10 dan T12 |
| Lab/radiologi manual | FR-DX-01/02/04/05/07 — cakupan manual | Custody, hasil/release/amendemen; QC/perangkat fisik/PACS perlu bukti unit, tanpa klaim citra/alat terkoneksi | T09 dan T12 |
| Farmasi | FR-PHARM-01/02/03/04/05/07 — cakupan tahap aktif | Telaah manual, partial/racikan/retur/recall; bukan mesin dosis/interaksi, eMAR atau manufaktur penuh | T08/T10 dan T12 |
| Billing/kasir | FR-REV-02/03/04/07 — cakupan sumber aktif | Diagnostics/Pharmacy aktual, invoice/deposit/receipt/refund/shift; layanan lain menunggu consumer | T05/T11 dan T12 |
| Casemix manual | FR-REV-05/06 — parsial | Coding/bukti/packet/handoff dan settlement; grouper/API nasional belum dijalankan | T11 dan T12 |
| Finance | FR-FIN — kontrak pendahuluan | Intent DR/CR native_pending; buku besar/closing/ERP T19 tetap di luar paket ini | T05/T11, rekonsiliasi T12 |
| Integrasi BPJS/grouper/SATUSEHAT/vendor | Jalur I01–I05 | Default belum verified; kebutuhan aktif scope wajib lolos gate mitra, tidak boleh dianggap selesai karena demo manual | Fakta runtime dan bukti mitra yang masih diperlukan |
| Recovery/operasi | NFR keamanan/ketersediaan, gate rilis | Drill lokal terisolasi; HA/PITR/offsite, target kapasitas dan RTO/RPO RS belum diterima | Panduan operasi dan hasil T12 |

Status di atas menjelaskan irisan fitur. ID FR yang mencakup layanan/profesi lebih luas tetap parsial meskipun skenario rawat jalan lulus. Dokumen ini tidak menyatakan seluruh requirement P0 produk penuh selesai.

## Bukti minimum sebelum keputusan operasional

| Gate | Pemilik penerimaan | Artefak yang harus diperiksa |
| --- | --- | --- |
| Scope/otorisasi unit | Pemilik layanan dan pimpinan RS | Unit, periode, kapabilitas/pengecualian dan matriks kewenangan yang disahkan |
| Alur menyeluruh | QA, champion unit | Aktor berbeda, sumber aktual, happy path/koreksi/failure, rekonsiliasi dan defect |
| UAT | Pemilik requirement RS | Acceptance criteria, kontrol P0 use case aktif, versi SOP serta hasil UAT |
| Migrasi | Rekam medis, master, farmasi, Finance | Cutoff, sumber/target, ID/mapping, saldo per unit/pihak, persetujuan dan control totals |
| Integrasi | PIC mitra dan RS | Otorisasi/endpoint/schema, mapping, response/unknown/retry dan rekonsiliasi nyata |
| Beban | Platform dan pemilik SLA | Workload RS, volume data, dependency, latency/error/throughput dan batas kapasitas |
| Restore | Operasi dan pemilik data | Backup/kunci/file, restore aplikasi, hak akses, hasil rekonsiliasi serta target recovery |
| Downtime | Champion unit dan keselamatan | Formulir/nomor sementara, alur pelayanan, kembali online, duplikasi dan selisih |
| Pelatihan | Kepala unit dan koordinator training | Daftar peserta/peran, versi panduan, latihan, kompetensi dan kontak bantuan |
| Cutover | Pemilik rilis/on-call/RS | Go/no-go, jadwal satu unit, freeze/backup, monitoring, eskalasi dan otoritas rollback |

## Catatan go/no-go

Isi melalui paket berversi pada aplikasi atau formulir penerimaan RS yang ditautkan sebagai bukti: release/scope hash, unit/periode, penelaah, hasil gate, isu terbuka, alasan, referensi dan waktu keputusan. Jangan menandatangani atas nama petugas RS atau mitra yang belum memberi persetujuan. Tidak ada aktivasi unit otomatis dari keputusan ini.
