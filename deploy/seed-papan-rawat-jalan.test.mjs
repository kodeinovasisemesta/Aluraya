import test from "node:test";
import assert from "node:assert/strict";
import { clinics, plan, scheduleFor } from "./seed-papan-rawat-jalan.mjs";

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

test("jadwal: pakai yang terbit, draf hanya bila belum lewat, selain itu buat baru setelah jadwal yang berjalan", () => {
  const now = Date.parse("2026-12-19T01:00:00Z"), base = "DEMO_PP_DALAM_20261219", dok = "dok-1";
  const at = minutes => new Date(now + minutes * 60000).toISOString();
  const published = { code: base, status: "published", doctor_staff_id: dok, starts_at: at(-60), ends_at: at(300) };
  assert.equal(scheduleFor([published], base, dok, now).reuse, published);
  const futureDraft = { code: base, status: "draft", doctor_staff_id: dok, starts_at: at(10), ends_at: at(300) };
  assert.equal(scheduleFor([futureDraft], base, dok, now).draft, futureDraft);
  // Draf lama yang jamnya lewat dan jadwal kemarin yang masih berjalan sampai 02.25 WIB.
  const staleDraft = { code: base, status: "draft", doctor_staff_id: dok, starts_at: at(-40), ends_at: at(300) };
  const yesterday = { code: "DEMO_PP_DALAM_20261218", status: "published", doctor_staff_id: dok, starts_at: at(-600), ends_at: at(85) };
  const other = { code: "LAIN", status: "published", doctor_staff_id: "dok-2", starts_at: at(-60), ends_at: at(500) };
  const { create } = scheduleFor([staleDraft, yesterday, other], base, dok, now);
  assert.equal(create.code, base + "_2");
  assert.equal(create.starts_at, at(86));
  assert.equal(Date.parse(create.ends_at) - Date.parse(create.starts_at), 6 * 3600000);
  assert.equal(scheduleFor([], base, dok, now).create.starts_at, at(3));
  assert.equal(scheduleFor([], base, dok, now).create.code, base);
});
