import { test } from "node:test";
import assert from "node:assert/strict";
import { BHP, tariffsToCreate } from "./seed-bhp-unit-igd.mjs";

test("BHP demo leaves the IV catheter unpriced and never duplicates a consumable tariff", () => {
  assert.deepEqual(tariffsToCreate([]).map(b => b.code), ["DEMO_BHP_KASA", "DEMO_BHP_SPUIT3", "DEMO_BHP_SARUNG"]);
  const existing = [{ service_kind: "consumable", service_code: "demo_bhp_kasa" }, { service_kind: "procedure", service_code: "DEMO_BHP_SPUIT3" }];
  assert.deepEqual(tariffsToCreate(existing).map(b => b.code), ["DEMO_BHP_SPUIT3", "DEMO_BHP_SARUNG"]);
  assert.ok(BHP.every(b => b.code.startsWith("DEMO_") && b.name.startsWith("DEMO ")));
});
