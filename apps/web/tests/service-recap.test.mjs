import test from "node:test";
import assert from "node:assert/strict";
import { serviceLabels, serviceTabs, sortedRecap } from "../src/features/billing/service-rules.ts";

test("tab layanan kasir dan rekap per layanan berurutan", () => {
  assert.deepEqual(serviceTabs.map(t => t.value), ["", "outpatient", "emergency", "inpatient"]);
  const rows = [{ service: "deposit", cash: "1", noncash: "0" }, { service: "inpatient", cash: "2", noncash: "0" }, { service: "outpatient", cash: "3", noncash: "4" }];
  assert.deepEqual(sortedRecap(rows).map(r => r.service), ["outpatient", "inpatient", "deposit"]);
  assert.equal(serviceLabels.emergency, "IGD");
  assert.deepEqual(sortedRecap(undefined), []);
});
