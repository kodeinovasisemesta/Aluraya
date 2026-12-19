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

test("pilihan papan dibaca dari dan ditulis ke alamat halaman", async () => {
  const { readBoardParams, boardPageURL, dayHint } = await import("../src/features/frontdesk/outpatient-board.ts");
  const today = "2026-12-19", doctor = "2209cd7e-3335-418e-a383-b2023d97c568";
  assert.deepEqual(readBoardParams(new URLSearchParams(""), today), { date: today, doctor: "", q: "" });
  assert.deepEqual(readBoardParams(new URLSearchParams(`date=2026-12-18&doctor=${doctor}&q=Ayu`), today), { date: "2026-12-18", doctor, q: "Ayu" });
  assert.deepEqual(readBoardParams(new URLSearchParams("date=2026-02-30&doctor=x&q=A"), today), { date: today, doctor: "", q: "" });
  assert.equal(boardPageURL({ date: today, doctor: "", q: "" }, today), "/frontdesk/papan");
  assert.equal(boardPageURL({ date: "2026-12-18", doctor, q: " Ayu " }, today), `/frontdesk/papan?date=2026-12-18&doctor=${doctor}&q=Ayu`);
  const back = readBoardParams(new URL("http://x" + boardPageURL({ date: "2026-12-18", doctor: "", q: "" }, today)).searchParams, today);
  assert.equal(back.date, "2026-12-18");
  assert.equal(dayHint(26, "2026-12-18", today), "dari 26 pasien pada tanggal ini");
  assert.equal(dayHint(3, today, today), "dari 3 pasien hari ini");
});

test("kartu membawa alamat papan dan check-in hanya menerima alamat papan", async () => {
  const { boardBackHref, cardHref } = await import("../src/features/frontdesk/outpatient-board.ts");
  const card = { id: "b1", status: "booked", encounter_id: null };
  assert.equal(cardHref(card, true, "/frontdesk/papan?date=2026-12-18"), "/frontdesk/bookings/b1/check-in?kembali=%2Ffrontdesk%2Fpapan%3Fdate%3D2026-12-18");
  assert.equal(cardHref({ ...card, encounter_id: "e1" }, true, "/frontdesk/papan"), "/frontdesk/encounters/e1");
  assert.equal(boardBackHref("/frontdesk/papan?date=2026-12-18&q=Ayu&x=1"), "/frontdesk/papan?date=2026-12-18&q=Ayu");
  assert.equal(boardBackHref("/frontdesk/papan"), "/frontdesk/papan");
  for (const bad of [null, "", "https://contoh.invalid/frontdesk/papan", "//contoh.invalid/frontdesk/papan", "/frontdesk/papanx", "/frontdesk/papan/../admin", "/admin?x=/frontdesk/papan"]) {
    assert.equal(boardBackHref(bad), null, String(bad));
  }
});

test("A1: menu kartu mengikuti tahap kunjungan dan hak akses", async () => {
  const { cardActions } = await import("../src/features/frontdesk/outpatient-board.ts");
  const desk = ["frontdesk.read", "frontdesk.write", "mpi.read", "frontdesk.queue"];
  const keys = (b, perms) => cardActions(b, perms, "/frontdesk/papan").map(a => a.key);
  assert.deepEqual(keys(card({}), desk), ["checkin", "patient"]);
  assert.equal(cardActions(card({}), desk, "/frontdesk/papan")[0].href, "/frontdesk/bookings/b1/check-in?kembali=%2Ffrontdesk%2Fpapan");
  assert.deepEqual(keys(card({}), ["frontdesk.read"]), []);
  const arrived = card({ status: "checked_in", encounter_id: "e1", queue: { ticket_id: "t1", stage: "clinic", number: "P003", status: "waiting", version: 2 } });
  assert.deepEqual(keys(arrived, desk), ["summary", "call", "patient"]);
  assert.equal(cardActions(arrived, desk).find(a => a.key === "call").label, "Panggil P003 (poli)");
  assert.deepEqual(keys({ ...arrived, queue: { ...arrived.queue, status: "called" } }, desk), ["summary", "patient"]);
  assert.deepEqual(keys(arrived, ["frontdesk.read"]), ["summary"]);
});

test("A2: jejak tahap kartu dari daftar sampai bayar", async () => {
  const { journeySteps, journeySummary } = await import("../src/features/frontdesk/outpatient-board.ts");
  const states = b => journeySteps(b).map(s => s.state);
  assert.deepEqual(states(card({})), ["pending", "none", "none", "none", "none", "none"]);
  assert.deepEqual(states(card({ status: "no_show" })), ["none", "none", "none", "none", "none", "none"]);
  const visit = card({ status: "checked_in", encounter_id: "e1", stages: { assessment: "done", exam: "pending", support: "done", pharmacy: "none", payment: "none" } });
  assert.deepEqual(states(visit), ["done", "done", "pending", "done", "none", "none"]);
  assert.deepEqual(journeySteps(visit).map(s => s.label), ["Daftar", "Asesmen", "Periksa", "Penunjang", "Farmasi", "Bayar"]);
  assert.match(journeySummary(journeySteps(visit)), /^Daftar selesai, Asesmen selesai, Periksa berjalan/);
});
