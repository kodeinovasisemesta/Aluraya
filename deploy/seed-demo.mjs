#!/usr/bin/env node
// Seed data DEMO Aluraya (data sintetis, bukan data RS nyata) lewat API publik.
//
// Membuat (bila belum ada, berdasarkan kode/email — aman dijalankan ulang):
//   - akun reviewer + satu akun contoh per role RS (pendaftaran, dokter, perawat, apoteker, lab, radiologi,
//     rekam medis, casemix, gudang, manajemen) termasuk contoh akun dengan menu dibatasi
//   - template persetujuan tindakan umum dan protokol triase IGD ATS 5 tingkat + Hitam
//   - katalog 48 tindakan & pemeriksaan (IGD, rawat inap, administrasi, lab, radiologi) dengan penanda
//     persetujuan khusus (mapping.consent_required)
//   - tarif umum untuk semua entri katalog (+ kamar DEMO_KMR_201 Kelas 2 bila kamar tersebut ada)
//   - penjamin BPJS, asuransi dan perusahaan beserta kontrak dan contoh tarif kontrak
//   - kebijakan biaya kamar per 24 jam
// Semua entri master memakai alur maker–checker: admin membuat/mengajukan, reviewer menyetujui.
//
// Prasyarat: aplikasi berjalan, migrasi terbaru sudah diterapkan, dan sudah ada akun admin (bootstrap).
// Pakai:
//   ADMIN_PASSWORD=... node deploy/seed-demo.mjs
// Variabel opsional:
//   ALURAYA_URL      (bawaan http://localhost:3100)   alamat web Aluraya
//   ALURAYA_ORIGIN   (bawaan = ALURAYA_URL)            header Origin yang dipercaya server
//   ADMIN_EMAIL      (bawaan admin@aluraya.local)
//   REVIEWER_EMAIL   (bawaan reviewer@aluraya.local)   dibuat sebagai admin kedua bila belum ada
//   DEMO_PASSWORD    (bila kosong, dibuat acak dan ditampilkan sekali di akhir)  sandi untuk reviewer & akun demo baru
// Catatan: login dibatasi 10x per akun / 15 menit; skrip ini hanya login 2 kali.

import { randomUUID } from "node:crypto";
import { resolveDemoPassword } from "./demo-password.mjs";

const BASE = (process.env.ALURAYA_URL ?? "http://localhost:3100").replace(/\/$/, "");
const ORIGIN = process.env.ALURAYA_ORIGIN ?? BASE;
const ADMIN_EMAIL = process.env.ADMIN_EMAIL ?? "admin@aluraya.local";
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD;
const REVIEWER_EMAIL = process.env.REVIEWER_EMAIL ?? "reviewer@aluraya.local";
const { password: DEMO_PASSWORD, generated: DEMO_PASSWORD_GENERATED } = resolveDemoPassword();
if (!ADMIN_PASSWORD) {
  console.error("Set ADMIN_PASSWORD untuk akun admin (mis. ADMIN_PASSWORD=... node deploy/seed-demo.mjs).");
  process.exit(1);
}

const today = new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });
const log = (...args) => console.log(...args);

async function login(email, password) {
  const response = await fetch(`${BASE}/api/backend/auth/login`, { method: "POST", headers: { "Content-Type": "application/json", Origin: ORIGIN }, body: JSON.stringify({ email, password }) });
  const value = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(`Login ${email} gagal (${response.status}): ${value?.error?.message ?? ""}`);
  const cookie = (response.headers.getSetCookie?.() ?? [response.headers.get("set-cookie") ?? ""]).map(c => c.split(";")[0]).filter(c => c.startsWith("aluraya_session=")).join("; ");
  return { email, cookie, csrf: value.csrf_token, user: value.user };
}

async function api(session, method, route, body) {
  const headers = { Origin: ORIGIN, Cookie: session.cookie, "X-CSRF-Token": session.csrf };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const response = await fetch(`${BASE}/api/backend/${route}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const value = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(`${method} ${route} → ${response.status}: ${value?.error?.message ?? JSON.stringify(value).slice(0, 200)}`);
  return value;
}
const item = value => value.item ?? value;

async function listAll(session, route, key = "items") {
  const out = [];
  for (let offset = 0; offset < 5000; offset += 100) {
    const sep = route.includes("?") ? "&" : "?";
    const page = (await api(session, "GET", `${route}${sep}limit=100&offset=${offset}`))[key] ?? [];
    out.push(...page);
    if (page.length < 100) break;
  }
  return out;
}

// ---------- Data ----------
const P = (code, name, category, icd, consent) => ({ kind: "procedure", code, name, mapping: { kategori: category, ...(icd ? { icd9cm: icd } : {}), consent_required: consent } });
const E = (code, name, category, icd) => ({ kind: "examination", code, name, mapping: { kategori: category, ...(icd ? { icd9cm: icd } : {}) } });
const catalog = [
  // [entri, tarif umum (IDR), jenis tarif]
  [P("IGD-PERIKSA-UMUM", "Pemeriksaan dokter umum di IGD", "IGD", "89.03", false), 75000],
  [P("IGD-KONSUL-SP", "Konsultasi dokter spesialis di IGD", "IGD", "89.07", false), 150000],
  [P("IGD-INFUS", "Pemasangan infus (akses intravena)", "IGD", "38.93", false), 60000],
  [P("IGD-INJEKSI", "Pemberian injeksi IV/IM", "IGD", "99.29", false), 25000],
  [P("IGD-NEBULISASI", "Nebulisasi", "IGD", "93.94", false), 50000],
  [P("IGD-OKSIGEN", "Pemberian oksigen", "IGD", "93.96", false), 35000],
  [P("IGD-EKG", "Rekam EKG 12 lead", "IGD", "89.52", false), 75000],
  [P("IGD-GDS-STIK", "Cek gula darah kapiler (stik)", "IGD", "", false), 25000],
  [P("IGD-HECTING-KECIL", "Penjahitan luka sampai 5 cm", "IGD", "86.59", true), 100000],
  [P("IGD-HECTING-BESAR", "Penjahitan luka lebih dari 5 cm", "IGD", "86.59", true), 175000],
  [P("IGD-RAWAT-LUKA", "Perawatan luka / debridement ringan", "IGD", "86.28", false), 75000],
  [P("IGD-BIDAI", "Pemasangan bidai / spalk", "IGD", "93.54", false), 85000],
  [P("IGD-KATETER-URIN", "Pemasangan kateter urin", "IGD", "57.94", true), 85000],
  [P("IGD-NGT", "Pemasangan selang NGT", "IGD", "96.07", true), 75000],
  [P("IGD-CORPUS-ALIENUM", "Ekstraksi benda asing (corpus alienum)", "IGD", "98.20", true), 125000],
  [P("IGD-RJP", "Resusitasi jantung paru (RJP)", "IGD", "99.60", false), 350000],
  [P("IGD-INTUBASI", "Intubasi endotrakeal", "IGD", "96.04", true), 300000],
  [P("RI-VISITE-UMUM", "Visite dokter umum rawat inap", "Rawat inap", "89.03", false), 50000],
  [P("RI-VISITE-SP", "Visite dokter spesialis rawat inap", "Rawat inap", "89.07", false), 100000],
  [P("RI-KONSUL-SP", "Konsultasi antar spesialis", "Rawat inap", "89.07", false), 125000],
  [P("RI-ASKEP-HARIAN", "Asuhan keperawatan per hari", "Rawat inap", "", false), 75000],
  [P("RI-GANTI-VERBAN", "Ganti verban / perawatan luka", "Rawat inap", "93.57", false), 40000],
  [P("RI-TRANSFUSI", "Transfusi darah per kantong", "Rawat inap", "99.04", true), 100000],
  [P("RI-SUCTION", "Suction jalan napas", "Rawat inap", "96.04", false), 35000],
  [P("RI-PASANG-INFUS", "Pemasangan / ganti infus", "Rawat inap", "38.93", false), 50000],
  [P("ADM-PENDAFTARAN", "Administrasi pendaftaran pasien", "Administrasi", "", false), 25000, "support"],
  [P("ADM-REKAM-MEDIS", "Kartu dan berkas rekam medis", "Administrasi", "", false), 15000, "support"],
  [P("ADM-SURAT-KET", "Surat keterangan / resume medis", "Administrasi", "", false), 50000, "support"],
  [P("AMB-DALAM-KOTA", "Ambulans rujukan dalam kota", "Penunjang", "", false), 250000, "support"],
  [P("AMB-LUAR-KOTA", "Ambulans rujukan luar kota (per km)", "Penunjang", "", false), 7500, "support"],
  [E("LAB-DARAH-LENGKAP", "Darah lengkap (hematologi rutin)", "Laboratorium", "90.59"), 75000],
  [E("LAB-GDS", "Glukosa darah sewaktu", "Laboratorium", "90.59"), 25000],
  [E("LAB-UREUM", "Ureum", "Laboratorium", "90.59"), 40000],
  [E("LAB-KREATININ", "Kreatinin", "Laboratorium", "90.59"), 40000],
  [E("LAB-SGOT", "SGOT / AST", "Laboratorium", "90.59"), 40000],
  [E("LAB-SGPT", "SGPT / ALT", "Laboratorium", "90.59"), 40000],
  [E("LAB-ELEKTROLIT", "Elektrolit (Na, K, Cl)", "Laboratorium", "90.59"), 120000],
  [E("LAB-URINALISIS", "Urinalisis lengkap", "Laboratorium", "91.39"), 50000],
  [E("LAB-TROPONIN", "Troponin I", "Laboratorium", "90.59"), 200000],
  [E("LAB-GOLDAR", "Golongan darah dan rhesus", "Laboratorium", "90.59"), 30000],
  [E("LAB-WIDAL", "Tes Widal", "Laboratorium", "90.59"), 60000],
  [E("LAB-NS1", "Antigen dengue NS1", "Laboratorium", "90.59"), 175000],
  [E("RAD-THORAX-PA", "Foto thorax PA", "Radiologi", "87.44"), 120000],
  [E("RAD-THORAX-AP", "Foto thorax AP (pasien berbaring)", "Radiologi", "87.44"), 130000],
  [E("RAD-EKSTREMITAS", "Foto ekstremitas 2 posisi", "Radiologi", "88.33"), 140000],
  [E("RAD-BNO", "Foto polos abdomen (BNO)", "Radiologi", "88.19"), 120000],
  [E("RAD-USG-ABDOMEN", "USG abdomen", "Radiologi", "88.76"), 250000],
  [E("RAD-CT-KEPALA", "CT scan kepala tanpa kontras", "Radiologi", "87.03"), 850000],
];

const atsProtocol = {
  purpose: "emergency_triage", scale: "ATS",
  source: "Australasian Triage Scale (ACEM) — target waktu tunggu maksimal; pemetaan warna mengikuti kebijakan RS",
  levels: [
    { code: "ATS1", label: "Kategori 1 · Merah — Resusitasi (segera)", color: "merah", max_wait_minutes: 0 },
    { code: "ATS2", label: "Kategori 2 · Merah — Emergensi (≤ 10 menit)", color: "merah", max_wait_minutes: 10 },
    { code: "ATS3", label: "Kategori 3 · Kuning — Urgen (≤ 30 menit)", color: "kuning", max_wait_minutes: 30 },
    { code: "ATS4", label: "Kategori 4 · Hijau — Semi-urgen (≤ 60 menit)", color: "hijau", max_wait_minutes: 60 },
    { code: "ATS5", label: "Kategori 5 · Hijau — Tidak urgen (≤ 120 menit)", color: "hijau", max_wait_minutes: 120 },
    { code: "HITAM", label: "Hitam — Meninggal saat tiba (DOA)", color: "hitam", max_wait_minutes: null },
  ],
};
const templates = [
  { type: "clinical_template", code: "TRIASE_ATS_5", title: "Protokol triase IGD — ATS 5 tingkat + Hitam", content_type: "application/json", body: JSON.stringify(atsProtocol) },
  { type: "clinical_template", code: "PERSETUJUAN-TINDAKAN-UMUM", title: "Persetujuan tindakan medis (umum)", content_type: "text/plain", body: "Saya yang bertanda tangan menyatakan telah mendapat penjelasan mengenai tindakan, manfaat, risiko dan alternatifnya, dan menyetujui tindakan tersebut. (Contoh demo — bukan formulir resmi RS.)" },
];

// unit: "igd" | "ward" | "default"; permissions: null = ikut role
const demoUsers = [
  ["pendaftaran@aluraya.local", "DEMO Petugas Pendaftaran", "pendaftaran", "igd"],
  ["pendaftaran.igd@aluraya.local", "DEMO Admisi IGD (menu terbatas)", "pendaftaran", "igd", ["mpi.read", "mpi.write", "episodes.read", "episodes.write", "files.read"]],
  ["dokter.igd@aluraya.local", "DEMO dr. Andi IGD", "dokter", "igd"],
  ["perawat.igd@aluraya.local", "DEMO Ns. Dewi IGD", "perawat", "igd"],
  ["perawat.bedah@aluraya.local", "DEMO Ns. Rina Bangsal Bedah", "perawat", "ward"],
  ["apoteker@aluraya.local", "DEMO apt. Farmasi", "apoteker", "ward"],
  ["apoteker2@aluraya.local", "DEMO apt. Farmasi 2 (verifikator)", "apoteker", "ward"],
  ["lab@aluraya.local", "DEMO Analis Laboratorium", "laboratorium", "default"],
  ["radiologi@aluraya.local", "DEMO Radiografer", "radiologi", "default"],
  ["rekam.medis@aluraya.local", "DEMO Petugas Rekam Medis", "rekam_medis", "default"],
  ["casemix@aluraya.local", "DEMO Petugas Casemix", "casemix", "default"],
  ["gudang@aluraya.local", "DEMO Petugas Gudang", "gudang", "default"],
  ["manajemen@aluraya.local", "DEMO Direktur", "manajemen", "default"],
  ["kasir@aluraya.local", "DEMO Kasir", "billing_cashier", "default"],
  ["invoice@aluraya.local", "DEMO Petugas Invoice", "billing_invoice_officer", "default"],
  ["supervisor.kasir@aluraya.local", "DEMO Pemeriksa Shift Kasir", "billing_shift_reviewer", "default"],
];

const guarantors = [
  { code: "BPJS-KESEHATAN", name: "BPJS Kesehatan (JKN)", kind: "bpjs" },
  { code: "ASURANSI-SEHAT-SEJAHTERA", name: "Asuransi Sehat Sejahtera (contoh)", kind: "insurance" },
  { code: "PT-NIKEL-MINSEL", name: "PT Contoh Nikel Minsel (karyawan)", kind: "corporate" },
];
const contracts = [
  { code: "KONTRAK-BPJS-2026", name: "Kerja sama BPJS Kesehatan 2026", guarantor: "BPJS-KESEHATAN", coverage_percent: "100", discount_percent: "0" },
  { code: "KONTRAK-ASURANSI-SS-2026", name: "Kontrak Asuransi Sehat Sejahtera 2026 (90%, diskon 10%)", guarantor: "ASURANSI-SEHAT-SEJAHTERA", coverage_percent: "90", discount_percent: "10" },
  { code: "KONTRAK-PT-NIKEL-2026", name: "Kontrak karyawan PT Contoh Nikel (100%, plafon Rp2 juta per tagihan)", guarantor: "PT-NIKEL-MINSEL", coverage_percent: "100", coverage_cap: "2000000", discount_percent: "0" },
];
const contractTariffs = [
  { code: "TRF-ASR-IGD-PERIKSA", name: "Pemeriksaan dokter umum IGD — tarif Asuransi Sehat Sejahtera", contract: "KONTRAK-ASURANSI-SS-2026", service_kind: "procedure", service_code: "IGD-PERIKSA-UMUM", price: 100000 },
  { code: "TRF-ASR-LAB-DL", name: "Darah lengkap — tarif Asuransi Sehat Sejahtera", contract: "KONTRAK-ASURANSI-SS-2026", service_kind: "examination", service_code: "LAB-DARAH-LENGKAP", price: 90000 },
  { code: "TRF-NIKEL-VISITE-SP", name: "Visite spesialis — tarif karyawan PT Contoh Nikel", contract: "KONTRAK-PT-NIKEL-2026", service_kind: "procedure", service_code: "RI-VISITE-SP", price: 125000 },
];
const room = { code: "DEMO_KMR_201", classCode: "DEMO_KELAS_2", general: 350000, insurance: 450000 };

// ---------- Jalankan ----------
async function main() {
  log(`Aluraya seed demo → ${BASE}`);
  const admin = await login(ADMIN_EMAIL, ADMIN_PASSWORD);
  const facility = admin.user.facility_id;

  // Reviewer (admin kedua) untuk persetujuan maker–checker.
  let users = await api(admin, "GET", "admin/users").then(v => v.users ?? []);
  const reviewerExists = users.some(u => u.email === REVIEWER_EMAIL);
  if (reviewerExists && DEMO_PASSWORD_GENERATED && !process.env.REVIEWER_PASSWORD) {
    console.error(`Akun ${REVIEWER_EMAIL} sudah ada. Isi REVIEWER_PASSWORD (atau DEMO_PASSWORD) dengan sandinya, karena sandi demo tidak lagi memakai nilai bawaan.`);
    process.exit(1);
  }
  if (!reviewerExists) {
    await api(admin, "POST", "admin/users", { email: REVIEWER_EMAIL, name: "DEMO Reviewer Lokal", role: "admin", password: DEMO_PASSWORD, facility_id: facility, unit_id: admin.user.unit_id });
    log(`+ akun reviewer ${REVIEWER_EMAIL}`);
  }
  const reviewer = await login(REVIEWER_EMAIL, process.env.REVIEWER_PASSWORD ?? DEMO_PASSWORD);

  // Unit kerja: IGD dan bangsal dicari dari master unit; fallback unit admin.
  const units = await listAll(admin, "master/organization/units");
  const findUnit = pattern => units.find(u => pattern.test(`${u.code} ${u.name}`))?.id;
  const unitOf = { igd: findUnit(/gawat darurat|igd/i) ?? admin.user.unit_id, ward: findUnit(/bangsal|rawat inap|ward/i) ?? admin.user.unit_id, default: admin.user.unit_id };

  // Akun demo per role.
  const roles = await api(admin, "GET", "admin/roles").then(v => (v.roles ?? []).map(r => r.code));
  for (const [email, name, role, unit, permissions] of demoUsers) {
    if (users.some(u => u.email === email)) continue;
    if (!roles.includes(role)) { log(`! role ${role} belum ada (jalankan migrasi terbaru); ${email} dilewati`); continue; }
    await api(admin, "POST", "admin/users", { email, name, role, password: DEMO_PASSWORD, facility_id: facility, unit_id: unitOf[unit], ...(permissions ? { permissions } : {}) });
    log(`+ akun ${email} (${role})`);
  }

  // Template klinis: admin menyusun & mengajukan, reviewer menyetujui & menerbitkan.
  const docs = await listAll(admin, "governance/documents");
  for (const t of templates) {
    if (docs.some(d => d.code === t.code)) continue;
    let d = item(await api(admin, "POST", "governance/documents", t));
    d = item(await api(admin, "POST", `governance/documents/${d.id}/submit`, { version: d.version }));
    d = item(await api(reviewer, "POST", `governance/documents/${d.id}/approve`, { version: d.version }));
    await api(reviewer, "POST", `governance/documents/${d.id}/publish`, { version: d.version });
    log(`+ template ${t.code}`);
  }

  // Katalog tindakan & pemeriksaan.
  const existing = new Set((await listAll(admin, "master/catalogs")).map(c => `${c.kind}:${c.code}`.toUpperCase()));
  for (const [entry] of catalog) {
    if (existing.has(`${entry.kind}:${entry.code}`.toUpperCase())) continue;
    let c = item(await api(admin, "POST", "master/catalogs", { ...entry, code_system: "Katalog tindakan RS (lokal)", code_version: "2026", effective_from: "2026-01-01" }));
    c = item(await api(admin, "POST", `master/catalogs/${c.id}/submit`, { version: c.version }));
    await api(reviewer, "POST", `master/catalogs/${c.id}/approve`, { version: c.version });
    log(`+ katalog ${entry.code}`);
  }

  // Tarif umum (tanpa kelas & kontrak) + kamar contoh.
  const tariffCodes = new Set((await listAll(admin, "revenue/tariffs")).map(t => t.code));
  const createTariff = async input => {
    if (tariffCodes.has(input.code)) return;
    let t = item(await api(admin, "POST", "revenue/tariffs", { currency: "IDR", service_class_id: null, contract_id: null, effective_from: today, ...input, price: Number(input.price).toFixed(4) }));
    t = item(await api(admin, "POST", `revenue/tariffs/${t.id}/submit`, { version: t.version }));
    await api(reviewer, "POST", `revenue/tariffs/${t.id}/approve`, { version: t.version });
    tariffCodes.add(input.code);
    log(`+ tarif ${input.code}`);
  };
  for (const [entry, price, tariffKind] of catalog) {
    await createTariff({ code: `TRF-${entry.code}`, name: entry.name, service_kind: tariffKind ?? entry.kind, service_code: entry.code, price });
  }
  const rooms = await listAll(admin, "master/organization/rooms");
  const classes = await listAll(admin, "master/organization/service-classes");
  const roomRow = rooms.find(r => r.code === room.code), classRow = classes.find(c => c.code === room.classCode);
  if (roomRow && classRow) await createTariff({ code: `TRF-${room.code.replace(/_/g, "-")}`, name: "Kamar 201 Kelas 2 per hari", service_kind: "room", service_code: room.code, service_class_id: classRow.id, price: room.general });
  else log(`- kamar ${room.code}/${room.classCode} tidak ditemukan; tarif kamar dilewati`);

  // Penjamin, kontrak & tarif kontrak.
  const guarantorRows = await api(admin, "GET", "revenue/guarantors?limit=100").then(v => v.items ?? []);
  for (const g of guarantors) {
    if (guarantorRows.some(r => r.code === g.code)) continue;
    guarantorRows.push(item(await api(admin, "POST", "revenue/guarantors", g)));
    log(`+ penjamin ${g.code}`);
  }
  const contractRows = await listAll(admin, "revenue/contracts");
  for (const k of contracts) {
    if (contractRows.some(r => r.code === k.code)) continue;
    const { guarantor, ...rest } = k;
    let c = item(await api(admin, "POST", "revenue/contracts", { ...rest, currency: "IDR", guarantor_id: guarantorRows.find(g => g.code === guarantor).id, effective_from: today }));
    c = item(await api(admin, "POST", `revenue/contracts/${c.id}/submit`, { version: c.version }));
    contractRows.push(item(await api(reviewer, "POST", `revenue/contracts/${c.id}/approve`, { version: c.version })));
    log(`+ kontrak ${k.code}`);
  }
  const contractId = code => contractRows.find(r => r.code === code)?.id;
  for (const t of contractTariffs) {
    const { contract, ...rest } = t;
    await createTariff({ ...rest, contract_id: contractId(contract) });
  }
  if (roomRow && classRow) await createTariff({ code: "TRF-ASR-KMR-201", name: "Kamar 201 Kelas 2 — tarif Asuransi Sehat Sejahtera", service_kind: "room", service_code: room.code, service_class_id: classRow.id, contract_id: contractId("KONTRAK-ASURANSI-SS-2026"), price: room.insurance });

  // Kebijakan biaya kamar per 24 jam.
  const action = extra => ({ idempotency_key: randomUUID(), reason: "Seed data demo Aluraya", evidence_ref: "SEED-DEMO", ...extra });
  const policies = await listAll(admin, "frontdesk/adt/room-policies");
  if (!policies.some(p => p.code === "KAMAR-PER-24-JAM")) {
    let p = item(await api(admin, "POST", "frontdesk/adt/room-policies", action({ code: "KAMAR-PER-24-JAM", name: "Biaya kamar per 24 jam (dibulatkan ke atas)", mode: "elapsed_24h_ceiling" })));
    p = item(await api(admin, "POST", `frontdesk/adt/room-policies/${p.id}/submit`, action({ version: p.version })));
    await api(reviewer, "POST", `frontdesk/adt/room-policies/${p.id}/approve`, action({ version: p.version }));
    log("+ kebijakan kamar KAMAR-PER-24-JAM");
  }

  log("Selesai. Daftar akun demo: akun-demo-lokal.txt. Data ini sintetis dan bukan tarif/katalog resmi RS.");
  if (DEMO_PASSWORD_GENERATED) log(`Sandi akun demo yang baru dibuat (simpan sekarang, tidak ditampilkan lagi): ${DEMO_PASSWORD}`);
}

main().catch(error => { console.error(`Seed gagal: ${error.message}`); process.exit(1); });
