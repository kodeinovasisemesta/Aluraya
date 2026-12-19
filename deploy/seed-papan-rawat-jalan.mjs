#!/usr/bin/env node
// Data DEMO untuk papan rawat jalan per dokter (data sintetis, bukan data pasien nyata).
//
// Hanya menambah data lewat API resmi, tidak menghapus apa pun, aman dijalankan ulang:
//   - 5 unit poli spesialis berjenis layanan "Rawat jalan"
//   - 5 dokter demo (tanpa akun login) dengan penempatan, STR sintetis dan kewenangan pemeriksaan poli
//   - jadwal praktik hari ini per dokter
//   - 25 pasien DEMO (nama berawalan "DEMO", alamat fiktif) dan booking hari ini:
//     campuran BPJS (kontrak KONTRAK-BPJS-2026) dan umum, sebagian dengan referensi SEP SINTETIS
//     yang dicatat manual (bukan SEP terbit dari BPJS), sebagian sudah check-in.
//
// Prasyarat: stack lokal berjalan, deploy/seed-demo.mjs sudah dijalankan (penjamin BPJS, kontrak,
// katalog) dan katalog tindakan DEMO_RJ_PERIKSA aktif.
// Pakai:
//   ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-papan-rawat-jalan.mjs
// Opsional: ADMIN_EMAIL (bawaan admin@aluraya.local), REVIEWER_EMAIL (bawaan reviewer@aluraya.local),
//           API_PORT (bawaan 8080).

import { randomUUID } from "node:crypto";
import { localAPI } from "./local-demo-api.mjs";

const ACTION = "DEMO_RJ_PERIKSA";
const today = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta" }).format(new Date());
const stamp = today.replaceAll("-", "");
const iso = (days = 0) => new Date(Date.now() + days * 86400000).toISOString();
const items = v => v.items ?? v.users ?? [];

// Nama dokter, poli dan pasien di bawah ini fiktif.
export const clinics = [
  { unit: "DEMO_POLI_DALAM", unitName: "DEMO Poli Penyakit Dalam", staff: "DEMO_PP_DOK_DALAM", doctor: "DEMO dr. Andi Wijaya, Sp.PD" },
  { unit: "DEMO_POLI_ANAK", unitName: "DEMO Poli Anak", staff: "DEMO_PP_DOK_ANAK", doctor: "DEMO dr. Maria Lestari, Sp.A" },
  { unit: "DEMO_POLI_SARAF", unitName: "DEMO Poli Saraf", staff: "DEMO_PP_DOK_SARAF", doctor: "DEMO dr. Yohanes Pratama, Sp.N" },
  { unit: "DEMO_POLI_BEDAH", unitName: "DEMO Poli Bedah", staff: "DEMO_PP_DOK_BEDAH", doctor: "DEMO dr. Rudi Hartono, Sp.B" },
  { unit: "DEMO_POLI_GIGI", unitName: "DEMO Poli Gigi", staff: "DEMO_PP_DOK_GIGI", doctor: "DEMO drg. Lina Kusuma" },
];

const first = ["Adi", "Budi", "Citra", "Dewi", "Eka", "Fajar", "Gita", "Hadi", "Indah", "Joko", "Kiki", "Lia", "Made", "Nina", "Oki", "Putri", "Rina", "Sinta", "Tono", "Umi", "Vina", "Wawan", "Yani", "Zaki", "Ayu"];
const last = ["Santoso", "Rahayu", "Pratama", "Lestari", "Saputra", "Wulandari", "Hidayat", "Kurnia", "Siregar", "Nugroho"];

// Rencana 25 pasien yang dapat diulang (tanpa acak) agar skrip idempoten.
// payer: bpjs atau umum; sep: referensi SEP sintetis tercatat; visit: self/kontrol/rujukan; arrived: sudah check-in.
export function plan() {
  return first.map((name, i) => {
    const clinic = clinics[i % clinics.length];
    const child = clinic.unit === "DEMO_POLI_ANAK";
    const year = child ? 2014 + (i % 10) : 1950 + ((i * 7) % 50);
    const payer = i % 4 === 3 ? "umum" : "bpjs";
    const visit = i % 3 === 0 ? "kontrol" : payer === "bpjs" && i % 3 === 1 ? "rujukan" : "self";
    return {
      code: `DEMO-PAPAN-${String(i + 1).padStart(2, "0")}`,
      name: `DEMO ${name} ${last[i % last.length]}`,
      sex: i % 2 === 0 ? "male" : "female",
      birth_date: `${year}-${String((i % 12) + 1).padStart(2, "0")}-${String((i % 27) + 1).padStart(2, "0")}`,
      address: `Jl. Contoh No. ${i + 1}, Kelurahan Demo, Kota Fiktif`,
      clinic: clinic.unit, payer, visit,
      sep: payer === "bpjs" && Math.floor(i / clinics.length) % 2 === 0, // tersebar di semua poli
      arrived: i % 3 === 2,
    };
  });
}

// Pilih jadwal hari ini untuk satu dokter tanpa menghapus apa pun:
//   - pakai jadwal terbit dengan kode hari ini bila ada;
//   - pakai draf hanya bila jam mulainya masih di depan (draf yang sudah lewat tidak bisa diterbitkan);
//   - selain itu buat jadwal baru dengan kode berikutnya (_2, _3, ...) yang dimulai setelah
//     jadwal terbit dokter yang masih berjalan, misalnya jadwal kemarin yang berakhir dini hari.
export function scheduleFor(schedules, base, doctorID, now = Date.now()) {
  const ours = schedules.filter(s => s.code === base || s.code.startsWith(base + "_"));
  const published = ours.find(s => s.status === "published");
  if (published) return { reuse: published };
  const draft = ours.find(s => s.status === "draft" && Date.parse(s.starts_at) > now + 60000);
  if (draft) return { draft };
  const taken = new Set(schedules.map(s => s.code));
  let code = base;
  for (let n = 2; taken.has(code); n++) code = `${base}_${n}`;
  const busyUntil = schedules
    .filter(s => s.status === "published" && s.doctor_staff_id === doctorID && Date.parse(s.ends_at) > now)
    .reduce((latest, s) => Math.max(latest, Date.parse(s.ends_at) + 60000), 0);
  const start = Math.max(now + 180000, busyUntil);
  return { create: { code, starts_at: new Date(start).toISOString(), ends_at: new Date(start + 6 * 3600000).toISOString() } };
}

async function main() {
  const { ADMIN_PASSWORD, REVIEWER_PASSWORD } = process.env;
  if (!ADMIN_PASSWORD || !REVIEWER_PASSWORD) throw new Error("Isi ADMIN_PASSWORD dan REVIEWER_PASSWORD.");
  const api = localAPI(Number(process.env.API_PORT ?? 8080)), { request } = api;
  try {
    const admin = await request("auth/login", null, { email: process.env.ADMIN_EMAIL ?? "admin@aluraya.local", password: ADMIN_PASSWORD });
    const reviewer = await request("auth/login", null, { email: process.env.REVIEWER_EMAIL ?? "reviewer@aluraya.local", password: REVIEWER_PASSWORD });
    const post = async (route, body, session = admin) => (await request(route, session, body)).item;
    const approve = async (route, data) => {
      const row = await post(route, data);
      const submitted = await post(`${route}/${row.id}/submit`, { version: row.version });
      return post(`${route}/${row.id}/approve`, { version: submitted.version }, reviewer);
    };
    const facility = admin.user.facility_id;
    // Pengaman: API hanya di localhost (local-demo-api), akun admin @aluraya.local, dan fasilitas sudah berisi unit DEMO_.
    const demoUnits = items(await request("master/organization/units?limit=100", admin)).filter(u => u.code.startsWith("DEMO_"));
    if (!admin.user.email.endsWith("@aluraya.local") || !demoUnits.length) throw new Error("Skrip ini hanya untuk fasilitas demo lokal yang sudah berisi unit DEMO_.");

    const catalog = items(await request("master/catalogs?kind=procedure&limit=100", admin));
    if (!catalog.some(c => c.code === ACTION && c.status === "active")) throw new Error(`Katalog ${ACTION} belum aktif; jalankan penyiapan poli umum lebih dulu.`);
    const guarantors = items(await request("revenue/guarantors?limit=100", admin));
    const bpjs = guarantors.find(g => g.kind === "bpjs" && g.active !== false);
    const contracts = items(await request("revenue/contracts?limit=100", admin));
    const bpjsContract = contracts.find(c => c.guarantor_id === bpjs?.id && c.status === "active");
    if (!bpjs || !bpjsContract) throw new Error("Penjamin BPJS dan kontrak aktifnya belum ada; jalankan deploy/seed-demo.mjs.");

    // 1. Unit poli, dokter, kewenangan dan jadwal hari ini
    const units = items(await request("master/organization/units?limit=100", admin));
    const staffRows = items(await request("people/staff?limit=100", admin));
    const schedules = items(await request("frontdesk/schedules?limit=100", admin));
    const scheduleOf = {};
    for (const c of clinics) {
      let unit = units.find(u => u.code === c.unit);
      if (!unit) unit = await post("master/organization/units", { parent_id: facility, code: c.unit, name: c.unitName, attributes: { service_setting: "outpatient" } });
      let doctor = staffRows.find(s => s.employee_code === c.staff);
      if (!doctor) {
        doctor = await post("people/staff", { employee_code: c.staff, name: c.doctor, profession: "doctor" });
        await post("people/assignments", { staff_id: doctor.id, unit_id: unit.id, effective_from: iso(-1), effective_until: iso(365) });
        const cred = await approve("people/credentials", { staff_id: doctor.id, document_type: "SYNTHETIC-LICENSE", number: `SYN-${c.staff}`, issuer: "Demo lokal", valid_from: iso(-1), valid_until: iso(360) });
        await approve("people/privileges", { staff_id: doctor.id, credential_id: cred.id, unit_id: unit.id, action_code: ACTION, effective_from: iso(-0.5), effective_until: iso(300) });
      }
      const code = `DEMO_PP_${c.unit.replace("DEMO_POLI_", "")}_${stamp}`;
      const choice = scheduleFor(schedules, code, doctor.id);
      let schedule = choice.reuse;
      if (!schedule) {
        schedule = choice.draft ?? await post("frontdesk/schedules", { ...choice.create, name: `Praktik ${c.unitName}`, unit_id: unit.id, doctor_staff_id: doctor.id, action_code: ACTION, equipment_id: "", quota: 12, reason: "Simulasi papan rawat jalan lokal" });
        schedule = await post(`frontdesk/schedules/${schedule.id}/publish`, { version: schedule.version, reason: "Simulasi papan rawat jalan lokal" });
        schedules.push(schedule);
      }
      scheduleOf[c.unit] = schedule;
      console.log(`poli ${c.unit}: ${c.doctor}, jadwal ${schedule.code}`);
    }

    // 2. Pasien, booking dan check-in
    const counts = { pasien: 0, booking: 0, bpjs: 0, sep: 0, checkin: 0 };
    for (const row of plan()) {
      const identifier = { system: "local_demo", value: row.code };
      let patient = items(await request("mpi/patients/search", admin, { identifier }))[0];
      if (!patient) {
        await request("mpi/patients", admin, { name: row.name, sex: row.sex, birth_date: row.birth_date, address: row.address, identity_status: "unverified", identity_kind: "known", verification_source: "patient_statement", evidence_note: "Data sintetis untuk papan rawat jalan", identifiers: [identifier] });
        patient = items(await request("mpi/patients/search", admin, { identifier }))[0];
        counts.pasien++;
      }
      const schedule = scheduleOf[row.clinic];
      const existing = items(await request("frontdesk/bookings/search?limit=100", admin, { patient_id: patient.id })).find(b => b.schedule_id === schedule.id && b.status !== "cancelled");
      if (existing) continue;
      const identity = { patient_id: patient.id, expected_patient_version: patient.version, identity_confirmed: true };
      const referral = row.visit === "kontrol" ? { kind: "internal", source: "Kontrol pasca rawat jalan/rawat inap", reference: `SYN-KONTROL-${row.code}` }
        : row.visit === "rujukan" ? { kind: "external", source: "DEMO Puskesmas Kota Fiktif", reference: `SYN-RUJUKAN-${row.code}` } : { kind: "self", source: "", reference: "" };
      const verification = row.sep ? { status: "manual", source: "Referensi SEP sintetis dicatat petugas (simulasi, bukan dari BPJS)", reference: `SYN-SEP-${stamp}-${row.code.slice(-2)}`, reason: "" }
        : { status: "pending", source: "synthetic_intake", reference: "", reason: "" };
      const booking = await post("frontdesk/bookings", { ...identity, idempotency_key: randomUUID(), schedule_id: schedule.id, referral, verification, guarantor_id: row.payer === "bpjs" ? bpjs.id : "", contract_id: row.payer === "bpjs" ? bpjsContract.id : "", priority: "normal", priority_reason: "" });
      counts.booking++;
      if (row.payer === "bpjs") counts.bpjs++;
      if (row.sep) counts.sep++;
      if (row.arrived) {
        await post(`frontdesk/bookings/${booking.id}/check-in`, { ...identity, idempotency_key: randomUUID(), version: booking.version });
        counts.checkin++;
      }
    }
    console.log(`pasien baru ${counts.pasien}, booking baru ${counts.booking} (BPJS ${counts.bpjs}, referensi SEP sintetis ${counts.sep}), check-in ${counts.checkin}`);
    console.log("Data ini sintetis. Referensi SEP-nya bukan SEP terbit dari BPJS.");
  } finally {
    await api.close();
  }
}

if (process.argv[1]?.endsWith("seed-papan-rawat-jalan.mjs")) {
  main().catch(error => { console.error(`Seed gagal: ${error.message}`); process.exit(1); });
}
