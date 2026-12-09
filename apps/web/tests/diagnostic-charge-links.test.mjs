import assert from "node:assert/strict";
import test from "node:test";
import { diagnosticChargeLinks } from "../src/features/diagnostics/charge-links.ts";

const id = "03f0f71e-028b-4de2-bf4a-6b42f74071d6";
const released = { status: "released", released_at: "2026-12-01T02:00:00Z", charge_snapshot: { charge_id: id } };

test("released result links to its charge and billing independently by permission", () => {
  assert.deepEqual(diagnosticChargeLinks(released, ["revenue.read", "billing.read"]), { charge: `/revenue/charges/${id}`, billing: "/billing" });
  assert.deepEqual(diagnosticChargeLinks(released, ["revenue.read"]), { charge: `/revenue/charges/${id}`, billing: null });
  assert.deepEqual(diagnosticChargeLinks(released, ["billing.read"]), { charge: null, billing: "/billing" });
  assert.deepEqual(diagnosticChargeLinks(released, []), { charge: null, billing: null });
});

test("unreleased cases or missing, invalid and unsafe charge identifiers have no finance link", () => {
  const perms = ["revenue.read", "billing.read"], none = { charge: null, billing: null };
  for (const row of [
    { ...released, status: "performed" },
    { ...released, status: "cancelled" },
    { ...released, released_at: null },
    { ...released, charge_snapshot: null },
    { ...released, charge_snapshot: { charge_id: "../../billing" } },
    { ...released, charge_snapshot: { charge_id: `${id}?patient=abc` } },
  ]) assert.deepEqual(diagnosticChargeLinks(row, perms), none);
});
