#!/usr/bin/env node
// Contoh SINTETIS daftar keluhan utama (A4) untuk master katalog jenis "complaint".
//
// Daftar nyata menunggu keputusan RS (keputusan tertunda no. 6). Kode SNOMED di sini
// dipakai sebagai contoh pemetaan dan wajib diperiksa ulang oleh RS sebelum dipakai.
// Hanya menambah lewat API resmi (buat, ajukan, setujui), tidak menghapus apa pun, dan
// aman dijalankan ulang: kode yang sudah ada dilewati.
// Pakai:
//   ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-keluhan-demo.mjs
// Opsional: ADMIN_EMAIL, REVIEWER_EMAIL, API_PORT (bawaan 8080).

import { fileURLToPath } from "node:url";
import { localAPI } from "./local-demo-api.mjs";

export const complaints = [
  ["DEMO_KEL_DEMAM", "Demam", "386661006", "Fever"],
  ["DEMO_KEL_BATUK", "Batuk", "49727002", "Cough"],
  ["DEMO_KEL_SAKIT_KEPALA", "Sakit kepala", "25064002", "Headache"],
  ["DEMO_KEL_MUAL", "Mual", "422587007", "Nausea"],
  ["DEMO_KEL_MUNTAH", "Muntah", "422400008", "Vomiting"],
  ["DEMO_KEL_DIARE", "Diare", "62315008", "Diarrhea"],
  ["DEMO_KEL_NYERI_PERUT", "Nyeri perut", "21522001", "Abdominal pain"],
  ["DEMO_KEL_NYERI_DADA", "Nyeri dada", "29857009", "Chest pain"],
  ["DEMO_KEL_SESAK", "Sesak napas", "267036007", "Dyspnea"],
  ["DEMO_KEL_PUSING", "Pusing", "404640003", "Dizziness"],
].map(([code, name, snomed, display]) => ({
  kind: "complaint", code, name, code_system: "Keluhan utama (contoh sintetis)", code_version: "2026", effective_from: "2026-01-01",
  mapping: { snomed: { system: "http://snomed.info/sct", code: snomed, display } },
}));

async function main() {
  const { ADMIN_PASSWORD, REVIEWER_PASSWORD } = process.env;
  if (!ADMIN_PASSWORD || !REVIEWER_PASSWORD) throw new Error("Isi ADMIN_PASSWORD dan REVIEWER_PASSWORD.");
  const { request } = localAPI(Number(process.env.API_PORT ?? 8080));
  const admin = await request("auth/login", null, { email: process.env.ADMIN_EMAIL ?? "admin@aluraya.local", password: ADMIN_PASSWORD });
  const reviewer = await request("auth/login", null, { email: process.env.REVIEWER_EMAIL ?? "reviewer@aluraya.local", password: REVIEWER_PASSWORD });
  if (!admin.user.email.endsWith("@aluraya.local")) throw new Error("Skrip ini hanya untuk fasilitas demo lokal.");
  const post = async (route, body, session = admin) => (await request(route, session, body)).item;
  const existing = new Set(((await request("master/catalogs?kind=complaint&limit=100", admin)).items ?? []).map(c => c.code.toUpperCase()));
  let added = 0;
  for (const entry of complaints) {
    if (existing.has(entry.code)) continue;
    let c = await post("master/catalogs", entry);
    c = await post(`master/catalogs/${c.id}/submit`, { version: c.version });
    await post(`master/catalogs/${c.id}/approve`, { version: c.version }, reviewer);
    added++;
  }
  console.log(`keluhan baru ${added}, sudah ada ${complaints.length - added}. Data ini contoh sintetis.`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch(error => { console.error(error.message); process.exit(1); });
}
