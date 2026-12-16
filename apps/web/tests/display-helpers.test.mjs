import assert from "node:assert/strict";
import test from "node:test";
import { maskName } from "../src/lib/privacy.ts";
import { ageLabel } from "../src/lib/age.ts";
import { countLabel } from "../src/lib/count.ts";

test("names are masked word by word, keeping titles", () => {
  assert.equal(maskName("Andi Kurniawan"), "An** Ku*******");
  assert.equal(maskName("dr. Andi"), "dr. An**");
  assert.equal(maskName("Ns. Rina Sari"), "Ns. Ri** Sa**");
  assert.equal(maskName("Al"), "A*");
  assert.equal(maskName("  Budi   Santoso "), "Bu** Sa*****");
  assert.equal(maskName(""), "—");
});

test("age is a calendar age in WIB with the right unit", () => {
  const now = new Date("2026-12-16T03:00:00Z");
  assert.equal(ageLabel("1990-12-17", now), "35 thn");
  assert.equal(ageLabel("1990-12-16", now), "36 thn");
  assert.equal(ageLabel("2026-05-01", now), "7 bln");
  assert.equal(ageLabel("2026-12-10", now), "6 hr");
  assert.equal(ageLabel(null, now), "Usia belum diketahui");
  assert.equal(ageLabel("2027-01-01", now), "Usia belum diketahui");
});

test("WIB date is used near midnight UTC", () => {
  // 16 Des 18:00 UTC = 17 Des 01:00 WIB, jadi ulang tahun 17 Des sudah tiba.
  assert.equal(ageLabel("1990-12-17", new Date("2026-12-16T18:00:00Z")), "36 thn");
});

test("counts at the API page limit are shown as a lower bound", () => {
  assert.equal(countLabel(0, 100), "0");
  assert.equal(countLabel(42, 100), "42");
  assert.equal(countLabel(100, 100), "100+");
});
