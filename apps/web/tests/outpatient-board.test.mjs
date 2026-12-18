import test from "node:test";
import assert from "node:assert/strict";
import { ageLabel, boardQuery, cardHref, sepLabel, statusLabel, tabBookings, tabCount, visitLabel } from "../src/features/frontdesk/outpatient-board.ts";

const card = over => ({ id: "b1", patient_id: "p1", patient_name: "DEMO Uji", mrn: "AR-1", sex: "female", unit_id: "u", unit_name: "Poli", payer: "bpjs", payer_name: "BPJS", sep_externally_verified: false, visit: "self", status: "booked", priority: "normal", encounter_id: null, schedule_starts_at: "", created_at: "", verification_pending: true, ...over });

test("umur ditulis tahun-bulan, bayi sampai hari", () => {
  assert.equal(ageLabel({ years: 64, months: 2, days: 24 }), "64 thn 2 bln");
  assert.equal(ageLabel({ years: 0, months: 1, days: 26 }), "1 bln 26 hr");
  assert.equal(ageLabel({ years: 0, months: 0, days: 5 }), "5 hr");
  assert.equal(ageLabel(undefined), "Umur belum diketahui");
});

test("label kunjungan, status dan SEP", () => {
  assert.equal(visitLabel("control"), "Kontrol");
  assert.equal(visitLabel("referral"), "Rujukan");
  assert.equal(visitLabel("self"), "Datang sendiri");
  assert.deepEqual(statusLabel("booked"), { label: "Menunggu kedatangan", tone: "waiting" });
  assert.equal(statusLabel("checked_in").tone, "arrived");
  assert.equal(statusLabel("aneh").label, "Status tidak dikenal");
  assert.equal(sepLabel(card({ payer: "other" })), null);
  assert.equal(sepLabel(card({})), "Belum ada referensi SEP");
  assert.equal(sepLabel(card({ sep_reference: "SYN-1" })), "Ref. SEP SYN-1 (dicatat petugas)");
});

test("tab per kolom dokter dan hitungannya", () => {
  const doctor = { bookings: [card({}), card({ id: "b2", payer: "other" })], counts: { total: 7, bpjs: 5, other: 2 } };
  assert.equal(tabBookings(doctor, "all").length, 2);
  assert.deepEqual(tabBookings(doctor, "bpjs").map(b => b.id), ["b1"]);
  assert.deepEqual(tabBookings(doctor, "other").map(b => b.id), ["b2"]);
  assert.equal(tabCount(doctor, "all"), 7);
  assert.equal(tabCount(doctor, "bpjs"), 5);
  assert.equal(tabCount(doctor, "other"), 2);
});

test("klik kartu: kunjungan bila sudah ada, check-in hanya untuk yang berhak", () => {
  assert.equal(cardHref(card({ encounter_id: "e1", status: "checked_in" }), false), "/frontdesk/encounters/e1");
  assert.equal(cardHref(card({}), true), "/frontdesk/bookings/b1/check-in");
  assert.equal(cardHref(card({}), false), null);
  assert.equal(cardHref(card({ status: "cancelled" }), true), null);
});

test("pencarian satu huruf tidak dikirim", () => {
  assert.equal(boardQuery("2026-12-18", "", "A"), "frontdesk/outpatient-board?date=2026-12-18");
  assert.equal(boardQuery("2026-12-18", "d1", " Ayu "), "frontdesk/outpatient-board?date=2026-12-18&doctor_staff_id=d1&q=Ayu");
});

test("proxy web hanya meneruskan alamat papan yang tepat", async () => {
  const { permittedPath } = await import("../src/lib/api/proxy-policy.ts");
  assert.equal(permittedPath(["frontdesk", "outpatient-board"]), true);
  assert.equal(permittedPath(["frontdesk", "outpatient-board", "x"]), false);
});
