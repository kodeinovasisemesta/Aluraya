#!/usr/bin/env node
// Data DEMO untuk tindakan keperawatan IGD (G6a). Data sintetis, bukan kewenangan nyata.
//
// Hanya menambah data lewat API resmi, tidak menghapus apa pun, aman dijalankan ulang:
//   - kewenangan (privilege) perawat.igd di unit DEMO IGD untuk beberapa tindakan katalog IGD
//     yang tidak memerlukan persetujuan khusus, memakai STR sintetis yang sudah disetujui
//   - shift asuhan IGD 4 jam untuk perawat.igd (bila belum ada shift aktif)
// Kode tindakan dan tarifnya berasal dari katalog demo (deploy/seed-demo.mjs). RS nyata menetapkan
// sendiri tindakan apa saja yang boleh dilakukan perawat tanpa order dokter.
//
// Pakai:
//   ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-tindakan-perawat-igd.mjs
// Opsional: ADMIN_EMAIL, REVIEWER_EMAIL, NURSE_EMAIL (bawaan perawat.igd@aluraya.local), API_PORT.

import { randomUUID } from "node:crypto";
import { localAPI } from "./local-demo-api.mjs";

export const IGD_UNIT = "22222222-2222-4222-8222-222222222222";
export const NURSE_CODES = ["IGD-INFUS", "IGD-INJEKSI", "IGD-NEBULISASI", "IGD-OKSIGEN", "IGD-GDS-STIK"];
const iso = (days = 0) => new Date(Date.now() + days * 86400000).toISOString();
const items = v => v.items ?? [];

// Kode yang masih perlu ditambahkan: belum punya kewenangan aktif (draft/submitted/approved) di unit itu.
export function missingCodes(privileges, staffID, unitID, codes = NURSE_CODES) {
  const held = new Set(privileges.filter(p => p.staff_id === staffID && p.unit_id === unitID && ["draft", "submitted", "approved"].includes(p.status)).map(p => p.action_code));
  return codes.filter(code => !held.has(code));
}

async function main() {
  const { ADMIN_PASSWORD, REVIEWER_PASSWORD } = process.env;
  if (!ADMIN_PASSWORD || !REVIEWER_PASSWORD) throw new Error("Isi ADMIN_PASSWORD dan REVIEWER_PASSWORD.");
  const api = localAPI(Number(process.env.API_PORT ?? 8080)), { request } = api;
  try {
    const admin = await request("auth/login", null, { email: process.env.ADMIN_EMAIL ?? "admin@aluraya.local", password: ADMIN_PASSWORD });
    const reviewer = await request("auth/login", null, { email: process.env.REVIEWER_EMAIL ?? "reviewer@aluraya.local", password: REVIEWER_PASSWORD });
    if (!admin.user.email.endsWith("@aluraya.local")) throw new Error("Skrip ini hanya untuk fasilitas demo lokal.");
    const post = async (route, body, session = admin) => (await request(route, session, body)).item;
    const nurseEmail = process.env.NURSE_EMAIL ?? "perawat.igd@aluraya.local";
    const users = (await request("admin/users", admin)).users ?? [];
    const nurseUser = users.find(u => u.email === nurseEmail);
    if (!nurseUser) throw new Error(`Akun ${nurseEmail} belum ada; jalankan deploy/seed-demo.mjs.`);
    const staff = items(await request("people/staff?limit=100", admin)).find(s => s.user_id === nurseUser.id);
    if (!staff) throw new Error("Data SDM perawat demo belum ada.");
    const now = Date.now();
    const credential = items(await request("people/credentials?limit=100", admin)).find(c => c.staff_id === staff.id && c.status === "approved" && Date.parse(c.valid_from) <= now && Date.parse(c.valid_until) > now + 86400000);
    if (!credential) throw new Error("Perawat demo belum punya STR sintetis yang disetujui.");
    const privileges = items(await request("people/privileges?limit=100", admin));
    const add = missingCodes(privileges, staff.id, IGD_UNIT);
    for (const code of add) {
      const row = await post("people/privileges", { staff_id: staff.id, credential_id: credential.id, unit_id: IGD_UNIT, action_code: code, effective_from: iso(-0.01), effective_until: credential.valid_until < iso(300) ? credential.valid_until : iso(300) });
      const submitted = await post(`people/privileges/${row.id}/submit`, { version: row.version });
      await post(`people/privileges/${row.id}/approve`, { version: submitted.version }, reviewer);
    }
    console.log(`kewenangan tindakan baru: ${add.length ? add.join(", ") : "tidak ada (sudah lengkap)"}`);
    const active = items(await request("care/assignments?limit=100", admin)).find(a => a.user_id === nurseUser.id && a.unit_id === IGD_UNIT && a.status === "active" && Date.parse(a.shift_end) > now + 30 * 60000);
    if (active) {
      console.log(`shift IGD aktif sampai ${active.shift_end}`);
    } else {
      const held = items(await request("people/privileges?limit=100", admin)).find(p => p.staff_id === staff.id && p.unit_id === IGD_UNIT && p.status === "approved");
      const shift = await post("care/assignments", { idempotency_key: randomUUID(), reason: "Shift simulasi IGD untuk uji tindakan keperawatan", evidence_ref: "SYN-IGD-SHIFT-DEMO", user_id: nurseUser.id, staff_id: staff.id, unit_id: IGD_UNIT, action_code: held.action_code, shift_start: new Date(now - 60000).toISOString(), shift_end: new Date(now + 4 * 3600000).toISOString() });
      console.log(`shift IGD 4 jam dibuat (${shift.status})`);
    }
  } finally {
    await api.close();
  }
}

if (process.argv[1]?.endsWith("seed-tindakan-perawat-igd.mjs")) {
  main().catch(error => { console.error(`Seed gagal: ${error.message}`); process.exit(1); });
}
