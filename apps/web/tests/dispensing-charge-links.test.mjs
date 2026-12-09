import assert from "node:assert/strict";
import test from "node:test";
import { dispensingChargeLinks } from "../src/features/dispensing/charge-links.ts";

const preparation = { id: "fcac06da-31ef-48ae-879b-0ba5fc38b702", status: "committed" };
const charge = "41fb07d1-d0e7-46e9-9b11-c52ab4cf59fb";
const line = { preparation_id: preparation.id, issue_movement_id: "938a054b-b745-4e09-852b-6593c5d73db4", charge_snapshot: { charge_id: charge } };

test("handoff after committed and issued line respects each destination permission", () => {
  assert.deepEqual(dispensingChargeLinks(preparation, line, ["revenue.read", "billing.read"]), { charge: `/revenue/charges/${charge}`, billing: "/billing" });
  assert.deepEqual(dispensingChargeLinks(preparation, line, ["revenue.read"]), { charge: `/revenue/charges/${charge}`, billing: null });
  assert.deepEqual(dispensingChargeLinks(preparation, line, ["billing.read"]), { charge: null, billing: "/billing" });
  assert.deepEqual(dispensingChargeLinks(preparation, line, []), { charge: null, billing: null });
});

test("uncommitted, unrelated, unissued or malformed lines do not link to finance", () => {
  const noLinks = { charge: null, billing: null }, permissions = ["revenue.read", "billing.read"];
  for (const status of ["prepared", "verified", "cancelled"]) assert.deepEqual(dispensingChargeLinks({ ...preparation, status }, line, permissions), noLinks);
  for (const changed of [
    { preparation_id: "another-preparation" }, { issue_movement_id: null },
    { issue_movement_id: "not-an-id" }, { charge_snapshot: null },
    { charge_snapshot: { charge_id: "../../billing" } },
  ]) assert.deepEqual(dispensingChargeLinks(preparation, { ...line, ...changed }, permissions), noLinks);
});
