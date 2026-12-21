import test from "node:test";
import assert from "node:assert/strict";
import {
  diagnosticStages,
  paymentLabel,
  pharmacyStages,
  stageCount,
  stageFilter
} from "../src/features/platform/stage-tabs-rules.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

test("D2: tab tahap kerja dan jumlahnya", () => {
  const counts = { accepted: 3, reviewed: 1, preparing: 0, partial: 2, completed: 5, cancelled: 1 };
  assert.equal(stageCount(counts, "all"), 12);
  assert.equal(stageCount(counts, "partial"), 2);
  assert.equal(stageCount(counts, "tidak-ada"), 0);
  assert.equal(stageCount(undefined, "all"), undefined, "belum dimuat: tanpa angka");
  assert.equal(stageFilter("all"), "");
  assert.equal(stageFilter("reviewed"), "&status=reviewed");
  assert.deepEqual(
    pharmacyStages.map(t => t.key),
    ["all", "accepted", "reviewed", "preparing", "partial", "completed", "cancelled"]
  );
  assert.deepEqual(
    diagnosticStages.map(t => t.key),
    ["all", "accepted", "started", "performed", "released", "cancelled"]
  );
  assert.equal(permittedPath(["pharmacy", "dispensing", "case-counts"]), true);
  assert.equal(permittedPath(["diagnostics", "case-counts"]), true);
});

test("D1: penanda status bayar farmasi", () => {
  assert.equal(paymentLabel("awaiting_payment").label, "Menunggu bayar");
  assert.equal(paymentLabel("paid").label, "Sudah bayar");
  assert.equal(paymentLabel("payer").label, "Ditanggung penjamin");
  assert.equal(paymentLabel(undefined), null);
  assert.equal(paymentLabel("aneh"), null);
});
