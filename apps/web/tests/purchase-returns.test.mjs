import { test } from "node:test";
import assert from "node:assert/strict";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";
import { canRequestReturn, returnCost } from "../src/features/supply/purchase.ts";

test("purchase returns are restricted to the collection and two review actions", () => {
  const path = ["supply", "purchase-returns"], id = "06a96bf9-ab50-43f7-a344-8ad9667bf838";
  assert.ok(permittedPath(path));
  for (const action of ["approve", "reject"]) assert.ok(permittedPath([...path, id, action]));
  for (const suffix of [[id], ["id", "approve"], [id, "cancel"], [id, "approve", "force"], ["..", "reject"]]) {
    assert.equal(permittedPath([...path, ...suffix]), false);
  }
});

test("return preview respects linked inventory, pending quantities, serials and exact cost", () => {
  const receipt = { line_id: "item-1", kind: "inventory", return_payable_open: true, return_remaining: "1.25" };
  const line = { id: "item-1", kind: "inventory", unit_price: "10.5" };
  assert.ok(canRequestReturn(receipt));
  for (const excluded of [{ kind: "asset" }, { return_remaining: "0.0000" }, { return_payable_open: false }]) {
    assert.equal(canRequestReturn({ ...receipt, ...excluded }), false);
    assert.throws(() => returnCost({ ...receipt, ...excluded }, line, "1"));
  }
  assert.equal(returnCost(receipt, line, "1.25"), "13.1250");
  for (const quantity of ["1.2501", "0", "-1", "1.00001", "0.0001"]) {
    assert.throws(() => returnCost(receipt, line, quantity));
  }
  assert.throws(() => returnCost({ ...receipt, return_remaining: "0" }, line, "1"));
  assert.throws(() => returnCost(receipt, { ...line, id: "item-2" }, "1"));
  assert.throws(() => returnCost(receipt, { ...line, serial_tracked: true }, "0.5"));
});
