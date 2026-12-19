#!/usr/bin/env node
// Data DEMO untuk dokter jaga IGD (G5). Data sintetis, bukan dokter atau kewenangan nyata.
//
// Hanya menambah data lewat API resmi, tidak menghapus apa pun, aman dijalankan ulang:
//   - akun dokter.jaga@aluraya.local (role Dokter, unit DEMO IGD)
//   - data SDM dokter, STR/SIP sintetis yang disetujui, penugasan di DEMO IGD
//   - kewenangan DEMO_IGD_PERIKSA di DEMO IGD (sama dengan dokter.igd)
// Dengan dua dokter IGD, dokter jaga bisa mengambil alih pasien dari papan IGD
// dan dokter penanggung jawab bisa mendelegasikan pasien.
//
// Pakai:
//   ADMIN_PASSWORD=... REVIEWER_PASSWORD=... DEMO_PASSWORD=... node deploy/seed-dokter-jaga-igd.mjs
// DEMO_PASSWORD hanya dipakai bila akun dokter jaga belum ada.
// Opsional: ADMIN_EMAIL, REVIEWER_EMAIL, DOCTOR_EMAIL, API_PORT.

import { localAPI } from "./local-demo-api.mjs";
import { IGD_UNIT } from "./seed-tindakan-perawat-igd.mjs";

export const ACTION_CODE = "DEMO_IGD_PERIKSA";
export const EMPLOYEE_CODE = "DEMO-DR-JAGA-IGD";
const iso = (days = 0) => new Date(Date.now() + days * 86400000).toISOString();
const items = v => v.items ?? [];

// Langkah yang masih perlu dibuat untuk satu staf; dipakai juga oleh tes.
export function missingSteps({ staff, credential, assignment, privilege }) {
  return [!staff && "staff", !credential && "credential", !assignment && "assignment", !privilege && "privilege"].filter(Boolean);
}

async function main() {
  const { ADMIN_PASSWORD, REVIEWER_PASSWORD, DEMO_PASSWORD } = process.env;
  if (!ADMIN_PASSWORD || !REVIEWER_PASSWORD) throw new Error("Isi ADMIN_PASSWORD dan REVIEWER_PASSWORD.");
  const api = localAPI(Number(process.env.API_PORT ?? 8080)), { request } = api;
  try {
    const admin = await request("auth/login", null, { email: process.env.ADMIN_EMAIL ?? "admin@aluraya.local", password: ADMIN_PASSWORD });
    const reviewer = await request("auth/login", null, { email: process.env.REVIEWER_EMAIL ?? "reviewer@aluraya.local", password: REVIEWER_PASSWORD });
    if (!admin.user.email.endsWith("@aluraya.local")) throw new Error("Skrip ini hanya untuk fasilitas demo lokal.");
    const post = async (route, body, session = admin) => (await request(route, session, body)).item;
    const email = process.env.DOCTOR_EMAIL ?? "dokter.jaga@aluraya.local";
    let user = ((await request("admin/users", admin)).users ?? []).find(u => u.email === email);
    if (!user) {
      if (!DEMO_PASSWORD) throw new Error(`Akun ${email} belum ada; isi DEMO_PASSWORD untuk membuatnya.`);
      await request("admin/users", admin, { email, name: "DEMO dr. Citra Jaga IGD", role: "dokter", password: DEMO_PASSWORD, facility_id: admin.user.facility_id, unit_id: IGD_UNIT });
      user = ((await request("admin/users", admin)).users ?? []).find(u => u.email === email);
      console.log(`+ akun ${email}`);
    }
    const now = Date.now();
    let staff = items(await request("people/staff?limit=100", admin)).find(s => s.user_id === user.id);
    let credential = staff && items(await request("people/credentials?limit=100", admin)).find(c => c.staff_id === staff.id && c.status === "approved" && Date.parse(c.valid_until) > now + 30 * 86400000);
    let assignment = staff && items(await request("people/assignments?limit=100", admin)).find(a => a.staff_id === staff.id && a.unit_id === IGD_UNIT && a.active);
    let privilege = staff && items(await request("people/privileges?limit=100", admin)).find(p => p.staff_id === staff.id && p.unit_id === IGD_UNIT && p.action_code === ACTION_CODE && p.status === "approved");
    const todo = missingSteps({ staff, credential, assignment, privilege });
    if (!staff) staff = await post("people/staff", { employee_code: EMPLOYEE_CODE, name: "DEMO dr. Citra Jaga IGD", profession: "doctor", user_id: user.id });
    if (!credential) {
      const row = await post("people/credentials", { staff_id: staff.id, document_type: "DEMO-STR-SIP", number: "DEMO-STR-JAGA-IGD", issuer: "DEMO Penerbit", valid_from: iso(-1), valid_until: iso(365) });
      const submitted = await post(`people/credentials/${row.id}/submit`, { version: row.version });
      credential = await post(`people/credentials/${row.id}/approve`, { version: submitted.version }, reviewer);
    }
    if (!assignment) assignment = await post("people/assignments", { staff_id: staff.id, unit_id: IGD_UNIT, effective_from: iso(-0.01) });
    if (!privilege) {
      const row = await post("people/privileges", { staff_id: staff.id, credential_id: credential.id, unit_id: IGD_UNIT, action_code: ACTION_CODE, effective_from: iso(-0.01), effective_until: credential.valid_until });
      const submitted = await post(`people/privileges/${row.id}/submit`, { version: row.version });
      await post(`people/privileges/${row.id}/approve`, { version: submitted.version }, reviewer);
    }
    console.log(`dokter jaga IGD: ${todo.length ? `dibuat ${todo.join(", ")}` : "sudah lengkap"}`);
  } finally {
    await api.close();
  }
}

if (process.argv[1]?.endsWith("seed-dokter-jaga-igd.mjs")) {
  main().catch(error => { console.error(`Seed gagal: ${error.message}`); process.exit(1); });
}
