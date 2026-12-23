import assert from "node:assert/strict";
import test from "node:test";
import {
  canReviewTransfer,
  heldAmount,
  isTransferStatement,
  matchesPreview,
  validBatch
} from "./payer-remittance-validation.ts";

const statement = { binding_kind: "none", direction: "in", status: "approved" };
const rows = [
  { invoice_number: "INV-01", amount: "9007199254740992" },
  { invoice_number: "INV-02", amount: "1.0000" }
];
const total = "9007199254740993.0000";
const preview = {
  matches: true,
  total,
  statement_amount: total,
  difference: "0.0000",
  items: rows.map((row, i) => ({ line: i + 1, amount: row.amount, status: "within_limit" }))
};
const batch = {
  id: "batch",
  created_by: "maker",
  statement_id: "line",
  statement_reference: "ST-01",
  status: "submitted",
  version: 1,
  amount: total,
  items: rows
};

test("only free, approved incoming statements can be selected", () => {
  assert.ok(isTransferStatement(statement));
  for (const patch of [
    { binding_kind: "receipt" },
    { direction: "out" },
    { status: "draft" },
    { transfer_status: "submitted" },
    { transfer_status: "confirmed" }
  ]) {
    assert.equal(isTransferStatement({ ...statement, ...patch }), false);
  }
});

test("a matching preview must correspond to every checked allocation and exact total", () => {
  assert.ok(matchesPreview(preview, total, rows));
  for (const patch of [
    { matches: false },
    { difference: "1" },
    { statement_amount: "9007199254740992" },
    { total: "9007199254740994" },
    { items: [] },
    { items: [...preview.items].reverse() },
    { items: [preview.items[0], { ...preview.items[1], amount: "0.01" }] },
    { items: [preview.items[0], { ...preview.items[1], status: "exceeds_due" }] }
  ]) {
    assert.equal(matchesPreview({ ...preview, ...patch }, total, rows), false);
  }
});

test("duplicate invoices and missing or duplicate confirmation receipts are rejected", () => {
  assert.ok(validBatch(batch));
  assert.equal(validBatch({ ...batch, items: [rows[0], { ...rows[1], invoice_number: " inv-01 " }] }), false);
  assert.equal(validBatch({ ...batch, amount: "9007199254740992" }), false);
  const confirmed = { ...batch, status: "confirmed" };
  assert.equal(validBatch(confirmed), false);
  assert.equal(validBatch({ ...confirmed, items: rows.map(row => ({ ...row, receipt_number: "R-01" })) }), false);
  assert.ok(validBatch({ ...confirmed, items: rows.map((row, i) => ({ ...row, receipt_number: "R-" + i })) }));
});

test("review is restricted to an independent reviewer on an open transfer", () => {
  const permissions = ["finance.read", "finance.review"];
  assert.ok(canReviewTransfer(batch, "reviewer", permissions));
  assert.equal(canReviewTransfer(batch, "maker", permissions), false);
  assert.equal(canReviewTransfer(batch, "reviewer", ["finance.review"]), false);
  assert.equal(canReviewTransfer(batch, "reviewer", ["finance.read", "finance.write"]), false);
  for (const status of ["confirmed", "rejected"])
    assert.equal(canReviewTransfer({ ...batch, status }, "reviewer", permissions), false);
});

test("H3b: invoices plus the held money must equal the statement", () => {
  const one = [{ invoice_number: "INV-01", amount: "10" }];
  const held = {
    matches: true,
    total: "10.0000",
    statement_amount: "100.0000",
    difference: "90.0000",
    overpayment: "90.0000",
    items: [{ line: 1, amount: "10.0000", status: "within_limit" }]
  };
  assert.ok(matchesPreview(held, "100.0000", one));
  assert.equal(matchesPreview({ ...held, overpayment: "80.0000" }, "100.0000", one), false);
  assert.equal(matchesPreview({ ...held, overpayment: undefined }, "100.0000", one), false);
  assert.equal(
    matchesPreview({ ...held, items: [{ ...held.items[0], status: "allocate_first" }] }, "100.0000", one),
    false
  );
  assert.ok(validBatch({ ...batch, amount: "100.0000", items: one, overpayment: "90.0000" }));
  assert.equal(validBatch({ ...batch, amount: "10.0000", items: one, overpayment: "0.0000" }), false);
  assert.equal(heldAmount({ overpayment: "90.0000" }), "90");
  assert.equal(heldAmount({}), "0");
});
