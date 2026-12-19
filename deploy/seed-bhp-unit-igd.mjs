#!/usr/bin/env node
// Data DEMO untuk pemakaian BHP/alkes oleh perawat IGD (G6b). Semua data sintetis.
//
// Hanya menambah data lewat API resmi, tidak menghapus apa pun, aman dijalankan ulang:
//   - gudang DEMO_GUDANG_IGD (induknya unit DEMO IGD) dan rak DEMO_IGD_RAK_BHP
//   - 4 barang BHP sintetis, masing-masing satu batch dengan stok awal 50
//   - tarif DEMO jenis "BHP / alkes" untuk 3 barang; DEMO_BHP_IVCATH sengaja tanpa tarif
//     agar alur "tarif belum ada" di billing bisa dicoba
// Harga di bawah ini angka contoh untuk demo, bukan tarif RS.
//
// Pakai:
//   ADMIN_PASSWORD=... REVIEWER_PASSWORD=... node deploy/seed-bhp-unit-igd.mjs
// Opsional: ADMIN_EMAIL, REVIEWER_EMAIL, API_PORT.

import { randomUUID } from "node:crypto";
import { localAPI } from "./local-demo-api.mjs";

export const IGD_UNIT = "22222222-2222-4222-8222-222222222222";
export const BHP = [
  { code: "DEMO_BHP_KASA", name: "DEMO Kasa steril 16x16", unit: "LEMBAR", price: "3000" },
  { code: "DEMO_BHP_SPUIT3", name: "DEMO Spuit 3 mL", unit: "PCS", price: "4000" },
  { code: "DEMO_BHP_SARUNG", name: "DEMO Sarung tangan steril", unit: "PASANG", price: "9000" },
  { code: "DEMO_BHP_IVCATH", name: "DEMO IV kateter 22G", unit: "PCS", price: null },
];
const items = v => v.items ?? [];
const jakartaDay = (date = new Date()) => new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta" }).format(date);

// Barang yang perlu tarif DEMO: punya harga contoh dan belum punya tarif dengan kode itu.
export function tariffsToCreate(existing, wanted = BHP) {
  const codes = new Set(existing.filter(t => t.service_kind === "consumable").map(t => t.service_code.toUpperCase()));
  return wanted.filter(b => b.price && !codes.has(b.code));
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
    const all = async route => items(await request(`${route}${route.includes("?") ? "&" : "?"}limit=100`, admin));

    let warehouse = (await all("master/organization/warehouses")).find(w => w.code === "DEMO_GUDANG_IGD");
    if (!warehouse) warehouse = await post("master/organization/warehouses", { code: "DEMO_GUDANG_IGD", name: "DEMO Gudang BHP IGD", parent_id: IGD_UNIT, attributes: {} });
    let location = (await all("supply/locations")).find(l => l.code === "DEMO_IGD_RAK_BHP");
    if (!location) location = await post("supply/locations", { idempotency_key: randomUUID(), warehouse_id: warehouse.id, code: "DEMO_IGD_RAK_BHP", name: "DEMO Rak BHP IGD" });

    const knownItems = await all("supply/items"), knownBatches = await all("supply/batches");
    let stocked = 0;
    for (const b of BHP) {
      const item = knownItems.find(i => i.code === b.code) || await post("supply/items", { idempotency_key: randomUUID(), code: b.code, name: b.name, kind: "consumable", base_unit: b.unit, dispense_unit: b.unit, conversion_factor: "1.000000", serial_tracked: false, expiry_required: true });
      const batchCode = `${b.code}_B1`;
      const batch = knownBatches.find(x => x.code === batchCode) || await post("supply/batches", { idempotency_key: randomUUID(), item_id: item.id, code: batchCode, serial_number: "", expires_on: jakartaDay(new Date(Date.now() + 365 * 86400000)), status: "released", reason: "Batch BHP demo IGD", evidence_ref: "DEMO-BHP-IGD" });
      const movements = await all(`supply/movements?batch_id=${batch.id}`);
      if (!movements.length) {
        await request("supply/receipts", admin, { idempotency_key: batch.id, batch_id: batch.id, location_id: location.id, source_key: `DEMO-BHP-IGD-${batch.id}`, base_quantity: "50", kind: "receipt", evidence_ref: "DEMO-BHP-IGD", occurred_at: new Date().toISOString(), reason: "Stok awal BHP demo IGD" });
        stocked++;
      }
    }
    const add = tariffsToCreate(await all("revenue/tariffs"));
    for (const b of add) {
      const row = await post("revenue/tariffs", { code: `${b.code}_TARIF`, name: `DEMO Tarif ${b.name}`, currency: "IDR", service_kind: "consumable", service_code: b.code, price: b.price, effective_from: jakartaDay() });
      const submitted = await post(`revenue/tariffs/${row.id}/submit`, { version: row.version });
      await post(`revenue/tariffs/${row.id}/approve`, { version: submitted.version }, reviewer);
    }
    console.log(`gudang ${warehouse.code}, rak ${location.code}; stok awal baru: ${stocked} barang; tarif BHP baru: ${add.map(b => b.code).join(", ") || "tidak ada"}`);
  } finally {
    await api.close();
  }
}

if (process.argv[1]?.endsWith("seed-bhp-unit-igd.mjs")) {
  main().catch(error => { console.error(`Seed gagal: ${error.message}`); process.exit(1); });
}
