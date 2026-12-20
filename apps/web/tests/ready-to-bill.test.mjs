import test from "node:test";
import assert from "node:assert/strict";
import { eligibleForEncounter, todayJakarta } from "../src/features/billing/ready-rules.ts";

test("draft kunjungan selesai memilih semua charge layak milik kunjungan itu", () => {
  const rows = [
    { id: "a", eligible: true, source: { encounter_id: "E1" } },
    { id: "b", eligible: false, source: { encounter_id: "e1" } },
    { id: "c", eligibility: true, source: { encounter_id: "e1" } },
    { id: "d", eligible: true, source: { encounter_id: "e2" } },
    { id: "e", eligible: true, source: null },
  ];
  assert.deepEqual(eligibleForEncounter(rows, "e1").map(r => r.id), ["a", "c"]);
  assert.equal(todayJakarta(new Date("2026-12-20T18:00:00Z")), "2026-12-21");
});
