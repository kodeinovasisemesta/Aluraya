import assert from "node:assert/strict";
import { test } from "node:test";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";
import {
  checkRequest, compareAmount, compareQuotes, requestActions,
} from "../src/features/supply/purchase.ts";

const id = "78a85401-9923-4643-bc25-3374e5850894";
const year = 2026;
const budget = { id, available: "100.0000", year };
const line = { item: { id: "A", active: true, serial_tracked: false, kind: "consumable" }, kind: "inventory", quantity: "2.5", unit_price: "32.75" };
const permissions = ["read", "review", "write"].flatMap(action => ["supply." + action, "supply.procurement." + action]);
const cheap = { id: "a", supplier_id: "one", amount: "90.0000" };
const costly = { id: "b", supplier_id: "two", amount: "100.0001" };
const matched = { id: "c", supplier_id: "three", amount: "100" };
const row = {
  year, mine: false, can_review: true, status: "submitted",
  estimated_amount: "100.0000", quotes: [costly, cheap, matched],
};
const actions = (overrides = {}, access = permissions) => requestActions({ ...row, ...overrides }, access, year);
const none = { quote: false, award: false, order: false, decline: false };

test("only exposes scoped budget, request and decision routes", () => {
  for (const path of ["requisitions", "budgets", ...["order", "decline", "quotes", "award"].map(a => "requisitions/" + id + "/" + a)]) {
    assert.equal(permittedPath(["supply", ...path.split("/")]), true, path);
  }
  for (const path of ["budgets/" + id, "budgets/delete", "requisitions/" + id,
    "requisitions/../quotes", "requisitions/x/award", "requisitions/" + id + "/approve", "requisitions/" + id + "/order/force"]) {
    assert.equal(permittedPath(["supply", ...path.split("/")]), false, path);
  }
});

test("requests use available annual budget and exact arithmetic, with no client totals sent", () => {
  assert.deepEqual(checkRequest(budget, line, year), {
    total: "81.8750", remaining: "18.1250",
    body: { budget_id: id, item_id: "A", kind: "inventory", quantity: "2.5", estimated_price: "32.75" },
  });
  assert.equal(checkRequest({ ...budget, available: "81.8750" }, line, year).remaining, "0.0000");
  assert.throws(() => checkRequest({ ...budget, available: "81.8749" }, line, year));
  assert.throws(() => checkRequest({ ...budget, available: "0" }, line, year));
  assert.throws(() => checkRequest(budget, line, year + 1));
  assert.throws(() => checkRequest(budget, { ...line, kind: "asset" }, year));
  const asset = { ...line, kind: "asset", item: { ...line.item, serial_tracked: true } };
  assert.throws(() => checkRequest(budget, asset, year));
  assert.equal(checkRequest(budget, { ...asset, quantity: "1" }, year).body.kind, "asset");
  assert.deepEqual(compareAmount("9999999999999999.9999", "9999999999999999.9998"), { difference: "0.0001", exceeds: false });
  assert.throws(() => compareAmount("1", "0"));
});

test("compares total offers numerically without changing the audit order or rounding", () => {
  assert.deepEqual(compareQuotes(row).map(q => [q.id, q.exceeds, q.difference]), [
    ["a", false, "10.0000"], ["c", false, "0.0000"], ["b", true, "0.0001"],
  ]);
  assert.equal(row.quotes[0].id, "b");
  assert.deepEqual(compareQuotes({ ...row, quotes: null }), []);
});

test("awards require an independent reviewer, distinct suppliers and a conforming quote", () => {
  assert.deepEqual(actions(), { quote: true, decline: true, award: true, order: false });
  for (const patch of [{ mine: true }, { can_review: false }, { can_review: undefined }]) {
    assert.deepEqual(actions(patch), { ...none, quote: true });
  }
  for (const quotes of [[], [cheap], [cheap, cheap], [costly, { ...costly, supplier_id: "other" }]]) {
    assert.equal(actions({ quotes }).award, false);
  }
  assert.equal(actions({ quotes: [cheap, costly] }).award, true);
  assert.equal(actions({ quotes: Array.from({ length: 10 }, (_, i) => ({ ...cheap, supplier_id: String(i) })) }).quote, false);
  for (const missing of ["supply.read", "supply.procurement.read"]) {
    assert.deepEqual(actions({}, permissions.filter(p => p !== missing)), none);
  }
  assert.deepEqual(actions({}, permissions.filter(p => !p.endsWith(".review"))), { ...none, quote: true });
  assert.deepEqual(actions({}, permissions.filter(p => !p.endsWith(".write"))), { ...none, award: true, decline: true });
});

test("only awarded, open, current-year requests can produce an order and expired requests can still be declined", () => {
  const award = { status: "awarded", awarded_quote_id: cheap.id };
  assert.deepEqual(actions(award), { ...none, decline: true, order: true });
  assert.equal(actions({ ...award, awarded_quote_id: costly.id }).order, false);
  assert.equal(actions({ ...award, awarded_quote_id: "other" }).order, false);
  assert.equal(actions(award, permissions.filter(p => p !== "supply.procurement.write")).order, false);
  assert.deepEqual(actions({ ...award, po_id: id }), none);
  assert.deepEqual(actions({ ...award, year: year - 1 }), { ...none, decline: true });
  assert.deepEqual(actions({ year: year - 1 }), { ...none, decline: true });
  for (const status of ["ordered", "cancelled", "declined", "received", "unknown"]) assert.deepEqual(actions({ status }), none);
});
