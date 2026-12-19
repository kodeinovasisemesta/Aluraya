import test from "node:test";
import assert from "node:assert/strict";
import { letterheadFields, letterheadLines, receiptLabel } from "../src/components/print/print-rules.ts";

test("kop RS melewati baris kosong", () => {
  const full = { name: "RS Demo", address: "Jl. Demo 1, Manado", phone: "0431-000", email: "info@demo.test", website: "demo.test", license: "123/IZIN" };
  assert.deepEqual(letterheadLines(full), ["Jl. Demo 1, Manado", "Telp. 0431-000 · info@demo.test · demo.test", "Izin operasional 123/IZIN"]);
  assert.deepEqual(letterheadLines({ ...full, address: "", phone: "", email: "", website: "", license: "" }), []);
  assert.deepEqual(letterheadLines({ ...full, phone: "", website: "" }), ["Jl. Demo 1, Manado", "info@demo.test", "Izin operasional 123/IZIN"]);
});

test("penanda cetak pertama dan cetak ulang", () => {
  assert.equal(receiptLabel({ sequence: 1, reprint: false, printed_at: "", printed_by: "" }), "Cetak pertama");
  assert.equal(receiptLabel({ sequence: 3, reprint: true, printed_at: "", printed_by: "" }), "Cetak ulang ke-3");
});

test("isian kop sama dengan batas server", () => {
  assert.deepEqual(Object.fromEntries(letterheadFields.map(f => [f.name.replace("attributes.", ""), f.max])),
    { letterhead_address: 300, letterhead_phone: 60, letterhead_email: 120, letterhead_website: 120, letterhead_license: 120 });
});
