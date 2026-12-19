#!/usr/bin/env node
// Akun COA DEMO yang dipakai pemetaan keuangan aktif fasilitas demo lokal (data sintetis).
//
// Sejak migrasi 000089 setiap biaya baru (charge) hanya bisa diposting bila akun pada pemetaan
// keuangan aktif benar-benar ada di COA. Fasilitas demo lama punya pemetaan DEMO_* tanpa akun,
// sehingga semua biaya baru ditolak "missing source account". Skrip ini hanya menambah akun
// yang belum ada lewat API resmi (buat → ajukan → setujui oleh reviewer). Tidak menghapus apa pun
// dan aman dijalankan ulang. Kode akun ini bukan bagan akun RS nyata.
//
// Pakai:
//   ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-akun-coa-demo.mjs
// Opsional: ADMIN_EMAIL, REVIEWER_EMAIL, API_PORT.

import { localAPI } from "./local-demo-api.mjs";

export const DEMO_ACCOUNTS = [
  { code: "DEMO_PIUTANG_PASIEN", name: "DEMO Piutang pasien", category: "asset", normal_balance: "debit" },
  { code: "DEMO_PIUTANG_PENJAMIN", name: "DEMO Piutang penjamin", category: "asset", normal_balance: "debit" },
  { code: "DEMO_PENDAPATAN_BELUM_DITAGIH", name: "DEMO Pendapatan layanan belum ditagih", category: "revenue", normal_balance: "credit" },
];

// Akun yang masih perlu dibuat: kode belum ada sama sekali (status apa pun) di COA fasilitas.
export function missingAccounts(existing, wanted = DEMO_ACCOUNTS) {
  const codes = new Set(existing.map(a => a.code.toLowerCase()));
  return wanted.filter(a => !codes.has(a.code.toLowerCase()));
}

async function main() {
  const { ADMIN_PASSWORD, REVIEWER_PASSWORD } = process.env;
  if (!ADMIN_PASSWORD || !REVIEWER_PASSWORD) throw new Error("Isi ADMIN_PASSWORD dan REVIEWER_PASSWORD.");
  const api = localAPI(Number(process.env.API_PORT ?? 8080)), { request } = api;
  try {
    const admin = await request("auth/login", null, { email: process.env.ADMIN_EMAIL ?? "admin@aluraya.local", password: ADMIN_PASSWORD });
    const reviewer = await request("auth/login", null, { email: process.env.REVIEWER_EMAIL ?? "reviewer@aluraya.local", password: REVIEWER_PASSWORD });
    if (!admin.user.email.endsWith("@aluraya.local")) throw new Error("Skrip ini hanya untuk fasilitas demo lokal.");
    const existing = [];
    for (const account of DEMO_ACCOUNTS) {
      const found = await request(`finance/accounts?limit=100&q=${encodeURIComponent(account.code)}`, admin);
      existing.push(...(found.items ?? []));
    }
    const add = missingAccounts(existing);
    const pending = existing.filter(a => DEMO_ACCOUNTS.some(d => d.code === a.code) && ["draft", "submitted"].includes(a.status));
    for (const account of add) pending.push((await request("finance/accounts", admin, account)).item);
    for (let row of pending) {
      if (row.status === "draft") row = (await request(`finance/accounts/${row.id}/submit`, admin, { version: row.version })).item;
      await request(`finance/accounts/${row.id}/approve`, reviewer, { version: row.version });
    }
    console.log(`akun COA DEMO baru: ${add.length ? add.map(a => a.code).join(", ") : "tidak ada (sudah lengkap)"}`);
  } finally {
    await api.close();
  }
}

if (process.argv[1]?.endsWith("seed-akun-coa-demo.mjs")) {
  main().catch(error => { console.error(`Seed gagal: ${error.message}`); process.exit(1); });
}
