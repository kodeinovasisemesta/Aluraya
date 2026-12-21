import test from "node:test";
import assert from "node:assert/strict";
import { pickupBedLabel, pickupQuery, waitingLabel, waitingMinutes } from "../src/features/adt/pickup-rules.ts";

test("F7: menunggu dijemput dari reservasi bed aktif", () => {
  assert.equal(pickupQuery(""), "&status=reserved");
  assert.equal(pickupQuery("u1"), "&status=reserved&unit_id=u1");
  const now = Date.parse("2026-12-21T10:00:00Z");
  assert.equal(waitingMinutes("2026-12-21T08:35:30Z", now), 84);
  assert.equal(waitingMinutes("2026-12-21T10:05:00Z", now), 0, "jam server di depan tidak membuat angka negatif");
  assert.equal(waitingMinutes("bukan tanggal", now), 0);
  assert.equal(waitingLabel(0), "baru saja");
  assert.equal(waitingLabel(45), "45 menit");
  assert.equal(waitingLabel(120), "2 jam");
  assert.equal(waitingLabel(84), "1 jam 24 menit");
  assert.equal(
    pickupBedLabel({ bed_snapshot: { unit_name: "Bangsal Bedah", room_name: "Kamar 1", bed_code: "B1" } }),
    "Bangsal Bedah · Kamar 1 · B1"
  );
  assert.equal(pickupBedLabel({ bed_snapshot: { bed: { name: "Bed 2" }, room: { name: "R2" } } }), "R2 · Bed 2");
  assert.equal(pickupBedLabel({}), "Bed");
});
