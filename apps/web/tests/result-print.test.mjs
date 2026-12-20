import test from "node:test";
import assert from "node:assert/strict";
import { latestReleased, sexLabel } from "../src/features/diagnostics/print-rules.ts";

test("hanya versi rilis terbaru yang dicetak", () => {
  const r = (id, revision, status) => ({ id, revision, status });
  assert.equal(latestReleased([]), null);
  assert.equal(latestReleased([r("a", 1, "draft"), r("b", 2, "validated")]), null);
  assert.equal(latestReleased([r("a", 1, "released"), r("b", 2, "draft")]).id, "a");
  assert.equal(latestReleased([r("a", 1, "released"), r("c", 3, "released"), r("b", 2, "released")]).id, "c");
  assert.equal(sexLabel("female"), "Perempuan");
  assert.equal(sexLabel(undefined), "Tidak diketahui");
});
