import test from "node:test";
import assert from "node:assert/strict";
import {
  canArrive,
  minutesLabel,
  pointValue,
  spanValue,
  timelineStages
} from "../src/features/frontdesk/visit-times.ts";
import { cardActions, statusLabel, waitLabel, waitMinutes } from "../src/features/frontdesk/outpatient-board.ts";

test("lama tunggu ditulis jam dan menit", () => {
  assert.equal(minutesLabel(0), "< 1 mnt");
  assert.equal(minutesLabel(45), "45 mnt");
  assert.equal(minutesLabel(60), "1 jam");
  assert.equal(minutesLabel(135), "2 jam 15 mnt");
});

test("waktu kosong tidak pernah menjadi angka", () => {
  assert.equal(spanValue({ key: "desk", state: "missing" }), "Tidak tercatat");
  assert.equal(spanValue({ key: "desk", state: "pending" }), "Belum selesai");
  assert.equal(spanValue({ key: "desk", state: "recorded", minutes: 6 }), "6 mnt");
  assert.equal(pointValue({ key: "arrived", state: "missing" }), "Tidak tercatat");
  assert.equal(pointValue({ key: "arrived", state: "recorded", at: "2026-12-24T01:05:00Z" }), "08.05 WIB");
});

test("tahap yang tidak berlaku tidak ditampilkan", () => {
  const stages = timelineStages({
    points: [
      { key: "arrived", state: "missing" },
      { key: "registered", state: "recorded", at: "2026-12-24T01:05:00Z" },
      { key: "prescribed", state: "none" },
      { key: "billed", state: "recorded", at: "2026-12-24T02:05:00Z" },
      { key: "paid", state: "none" }
    ],
    waits: []
  });
  assert.deepEqual(
    stages.map(stage => [stage.title, stage.points.length]),
    [
      ["Kedatangan", 2],
      ["Kasir", 1]
    ]
  );
});

test("tombol Pasien datang hanya sekali, pada hari layanan, sebelum check-in", () => {
  const row = { status: "booked", arrived_at: null, encounter_id: null },
    allowed = ["frontdesk.write"];
  assert.equal(canArrive(row, "2026-12-24", "2026-12-24", allowed), true);
  assert.equal(canArrive(row, "2026-12-25", "2026-12-24", allowed), false);
  assert.equal(canArrive({ ...row, arrived_at: "2026-12-24T01:00:00Z" }, "2026-12-24", "2026-12-24", allowed), false);
  assert.equal(canArrive({ ...row, status: "checked_in" }, "2026-12-24", "2026-12-24", allowed), false);
  assert.equal(canArrive(row, "2026-12-24", "2026-12-24", ["frontdesk.read"]), false);
});

test("aksi dan status papan mengikuti jam datang", () => {
  const card = { id: "b1", status: "booked", encounter_id: null, patient_id: "" };
  const keys = (b, today) => cardActions(b, ["frontdesk.write", "mpi.read"], "", "desk", today).map(a => a.key);
  assert.deepEqual(keys(card, true), ["arrive", "checkin"]);
  assert.deepEqual(keys(card, false), ["checkin"]);
  assert.deepEqual(keys({ ...card, arrived_at: "2026-12-24T01:00:00Z" }, true), ["checkin"]);
  assert.equal(statusLabel("booked", true).label, "Datang, belum check-in");
  assert.equal(statusLabel("cancelled", true).label, "Dibatalkan");
});

test("tunggu saat ini di papan memakai jam layar", () => {
  assert.equal(waitLabel({ stage: "doctor", state: "waiting", since: "" }), "Menunggu dokter");
  assert.equal(waitLabel({ stage: "checkin", state: "waiting", since: "" }), "Menunggu check-in");
  assert.equal(waitLabel({ stage: "pharmacy", state: "serving", since: "" }), "Dilayani farmasi");
  assert.equal(waitMinutes("2026-12-24T01:00:00Z", "2026-12-24T01:25:59Z"), 25);
  // Jam komputer petugas lebih lambat dari server: tidak menjadi angka negatif.
  assert.equal(waitMinutes("2026-12-24T01:00:00Z", "2026-12-24T00:59:00Z"), 0);
});
