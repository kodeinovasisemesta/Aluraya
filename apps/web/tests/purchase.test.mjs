import { test } from "node:test";
import assert from "node:assert/strict";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";
import { checkOrder, cost, documentCode, eligibleBatch, orderActions, orderID, procurementAccess, proof, receiptCost, stockLimits } from "../src/features/supply/purchase.ts";

const id = "06a96bf9-ab50-43f7-a344-8ad9667bf838";
const stock = { item: { id, active: true, kind: "consumable", serial_tracked: false }, kind: "inventory", quantity: "2.25", unit_price: "10.2" };
const asset = { item: { ...stock.item, id: "A", serial_tracked: true }, kind: "asset", quantity: "2", unit_price: "1200000" };

test("Minimum stock may be zero, with a larger target and whole thresholds for serial items", () => {
  assert.deepEqual(stockLimits("0", "1", true), { minimum: "0", target: "1" });
  assert.deepEqual(stockLimits("0.0001", "0.0002", false), { minimum: "0.0001", target: "0.0002" });
  assert.throws(() => stockLimits("2.0", "2", false), /lebih besar/);
  assert.throws(() => stockLimits("0", "1.5", true), /bulat/);
  assert.throws(() => stockLimits("-1", "2", false));
});

test("Supply accepts the scoped purchase routes and UUIDs only", () => {
  assert.equal(orderID(id.toUpperCase()), id);
  assert.equal(orderID(id + "/receive"), "");
  for (const path of ["purchase-orders", "suppliers", ...["approve", "cancel", "receive"].map(action => "purchase-orders/" + id + "/" + action)]) {
    assert.equal(permittedPath(["supply", ...path.split("/")]), true, path);
  }
  for (const path of ["suppliers/delete", "purchase-orders/../approve", "purchase-orders/id/receive", "purchase-orders/" + id, "purchase-orders/" + id + "/post", "purchase-orders/" + id + "/approve/force"]) {
    assert.equal(permittedPath(["supply", ...path.split("/")]), false, path);
  }
});

test("orders use exact rupiah amounts and send line inputs without client prices beyond unit price", () => {
  assert.deepEqual(checkOrder([stock, asset]), {
    total: "2400022.9500",
    lines: [{ item_id: id, kind: "inventory", quantity: "2.25", unit_price: "10.2" }, { item_id: "A", kind: "asset", quantity: "2", unit_price: "1200000" }],
  });
  assert.equal(cost("1", "9999999999999999.9999"), "9999999999999999.9999");
  assert.throws(() => checkOrder([{ ...stock, quantity: "1", unit_price: "9999999999999999.9999" }, asset]));
  for (const value of ["0", "1.00001", "1e5", "1,00", "-1", " ", "NaN"]) assert.throws(() => cost(value, "1"));
  assert.throws(() => cost("0.1", "0.0001"));
  assert.throws(() => cost("1000000000", "1000000000"));
});

test("rejects duplicate lines, disabled items, non-serialized assets and fractional serials", () => {
  for (const rows of [[], [stock, stock], [{ ...stock, item: { ...stock.item, active: false } }], [{ ...stock, kind: "asset" }],
    [{ ...asset, item: { ...asset.item, kind: "drug" } }], [{ ...asset, quantity: "0.2" }],
    Array.from({ length: 51 }, (_, i) => ({ ...stock, item: { ...stock.item, id: String(i) } }))]) assert.throws(() => checkOrder(rows));
  assert.equal(documentCode("PO/2026-001"), "PO/2026-001");
  assert.throws(() => documentCode("A?"));
  assert.throws(() => proof("too short"));
});

test("only independent reviewers can decide, only writers receive, completed orders are read-only", () => {
  const all = ["supply.read", "supply.review", "supply.write", "supply.procurement.read", "supply.procurement.review", "supply.procurement.write"], none = { approve: false, cancel: false, receive: false };
  for (const missing of ["supply.read", "supply.procurement.read"]) {
    assert.deepEqual(procurementAccess(all.filter(value => value !== missing)), { read: false, write: false, review: false });
  }
  for (const verb of ["write", "review"]) for (const scope of ["supply.", "supply.procurement."]) {
    assert.equal(procurementAccess(all.filter(value => value !== scope + verb))[verb], false);
  }
  const pending = { status: "submitted", mine: false };
  assert.deepEqual(orderActions(pending, all), { approve: true, cancel: true, receive: false });
  assert.deepEqual(orderActions({ ...pending, mine: true }, all), none);
  assert.deepEqual(orderActions({ status: "submitted" }, all), none);
  assert.deepEqual(orderActions(pending, ["supply.read", "supply.write"]), none);
  for (const status of ["approved", "partial"]) {
    assert.deepEqual(orderActions({ status, mine: false }, all), { approve: false, cancel: true, receive: true });
    assert.deepEqual(orderActions({ status, mine: true }, all), { ...none, receive: true });
    assert.deepEqual(orderActions({ status, mine: false }, ["supply.read"]), none);
  }
  for (const status of ["received", "cancelled", "unknown"]) assert.deepEqual(orderActions({ status, mine: false }, all), none);
});

test("partial and serial receipts respect the open quantity, exact price and batch release date", () => {
  const line = { item_id: id, remaining: "1.2500", unit_price: "100.04" };
  assert.equal(receiptCost(line, "0.25"), "25.0100");
  assert.throws(() => receiptCost(line, "1.2501"));
  assert.throws(() => receiptCost({ ...line, serial_tracked: true }, "0.2"));
  assert.throws(() => receiptCost({ ...line, kind: "asset", remaining: "3" }, "2"));
  const batch = { status: "released", expires_on: "2026-12-17", item_id: id };
  assert.equal(eligibleBatch(batch, line, "2026-12-17"), true);
  assert.equal(eligibleBatch(batch, line, "2026-12-18"), false);
  assert.equal(eligibleBatch(batch, { ...line, serial_tracked: true }, "2026-12-17"), false);
  assert.equal(eligibleBatch(batch, { ...line, item_id: "other" }, "2026-12-17"), false);
  for (const status of ["quarantine", "recalled"]) assert.equal(eligibleBatch({ ...batch, status }, line, "2026-12-17"), false);
});
