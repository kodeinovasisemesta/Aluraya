import test from "node:test";
import assert from "node:assert/strict";
import { clinics, plan } from "./seed-papan-rawat-jalan.mjs";

test("rencana 25 pasien DEMO tetap sama setiap kali dijalankan", () => {
  assert.deepEqual(plan(), plan());
  const rows = plan();
  assert.equal(rows.length, 25);
  assert.equal(new Set(rows.map(r => r.code)).size, 25);
  assert.ok(rows.every(r => r.name.startsWith("DEMO ") && r.address.includes("Kota Fiktif")));
});

test("setiap poli mendapat pasien, campuran BPJS/umum, SEP hanya untuk BPJS", () => {
  const rows = plan();
  for (const c of clinics) assert.ok(rows.filter(r => r.clinic === c.unit).length >= 4, c.unit);
  const bpjs = rows.filter(r => r.payer === "bpjs");
  assert.ok(bpjs.length > 12 && rows.length - bpjs.length >= 5);
  assert.ok(rows.filter(r => r.sep).every(r => r.payer === "bpjs"));
  assert.ok(bpjs.some(r => r.sep) && bpjs.some(r => !r.sep));
  assert.ok(rows.some(r => r.arrived) && rows.some(r => !r.arrived));
  assert.ok(["self", "kontrol", "rujukan"].every(v => rows.some(r => r.visit === v)));
  assert.ok(rows.filter(r => r.visit === "rujukan").every(r => r.payer === "bpjs"));
  for (const c of clinics) assert.ok(rows.some(r => r.clinic === c.unit && r.sep), `SEP di ${c.unit}`);
});

test("pasien poli anak berusia anak", () => {
  for (const r of plan().filter(r => r.clinic === "DEMO_POLI_ANAK")) assert.ok(Number(r.birth_date.slice(0, 4)) >= 2014);
});
