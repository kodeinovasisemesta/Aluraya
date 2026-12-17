import assert from "node:assert/strict";
import test from "node:test";
import { acceptsAccount, availableDecisions, journalLabel, needsAcquisitionValue, stockQuantity, valuationInput } from "./inventory-valuation.ts";

const movement = {
  movement_id: "080203f0-01f2-44c6-a86b-125445eb727a", status: "pending", version: 0, kind: "receipt", delta: "12.5000",
  inventory_locked: false, offset_dimension: "purchase_clearing",
};
const fields = { amount: "9007199254740993.0123", inventory: "STOCK", offset: "GRNI", evidence: "  Dokumen uji internal  " };

test("cost journal states never imply that an approved valuation has already been posted", () => {
  const row = { ...movement, status: "approved", amount: "10.0000", settlement_id: "cost" };
  assert.equal(journalLabel(row), "Belum dibuatkan jurnal");
  assert.equal(journalLabel({ ...row, journal_status: "approved" }), "Menunggu pembukuan");
  assert.equal(journalLabel({ ...row, journal_status: "posted" }), "Dibukukan");
  assert.equal(journalLabel({ ...row, settlement_id: undefined }), "Periksa sumber jurnal");
  assert.equal(journalLabel({ ...row, settlement_id: undefined, amount: "0.0000" }), "Nilai nol tanpa jurnal");
  assert.equal(journalLabel({ ...row, status: "returned" }), "");
  assert.equal(stockQuantity("-9007199254740993.0120"), "-9007199254740993,012");
  assert.equal(stockQuantity("25.0000"), "25");
});

test("acquisition value is the exact total for a receipt, opening or positive stock count", () => {
  for (const kind of ["receipt", "opening", "adjustment"]) {
    assert.ok(needsAcquisitionValue({ ...movement, kind }));
    assert.deepEqual(valuationInput({ ...movement, kind }, "submit", fields), {
      version: 0, inventory_account: "STOCK", offset_account: "GRNI", amount: fields.amount, evidence_ref: "Dokumen uji internal",
    });
  }
  for (const amount of ["0", "0.0000", "-1", "1e5", "1.12345", "1,000", "10000000000000000", ""]) {
    assert.throws(() => valuationInput(movement, "submit", { ...fields, amount }));
  }
  assert.throws(() => valuationInput(movement, "submit", { ...fields, offset: "stock" }));
  assert.throws(() => valuationInput(movement, "submit", { ...fields, evidence: "short" }));
});

test("automatic value and frozen accounts come only from the server snapshot", () => {
  const issue = { ...movement, delta: "-2.5000", inventory_locked: true, inventory_account: "BATCH", amount: "3.3333" };
  for (const kind of ["adjustment", "destruction", "issue"]) {
    assert.equal(needsAcquisitionValue({ ...issue, kind }), false);
    assert.equal(valuationInput({ ...issue, kind }, "submit", fields).amount, "3.3333");
  }
  const returned = { ...issue, kind: "return", amount: "0.0000", delta: "0.0001", offset_account: "ORIGINAL" };
  assert.deepEqual(valuationInput(returned, "submit", fields), {
    version: 0, inventory_account: "BATCH", offset_account: "ORIGINAL", amount: "0.0000", evidence_ref: "Dokumen uji internal",
  });
  assert.throws(() => valuationInput({ ...returned, amount: undefined }, "submit", fields));
  assert.throws(() => valuationInput({ ...returned, inventory_account: undefined }, "submit", fields));
  assert.throws(() => valuationInput({ ...returned, offset_account: undefined }, "submit", fields));
});

test("review decisions require independent MFA staff and carry no amount or account change", () => {
  const grants = ["finance.read", "finance.write", "finance.review"];
  const submitted = { ...movement, version: 1, status: "submitted", mine: false };
  assert.deepEqual(availableDecisions(movement, grants, true), ["submit"]);
  assert.deepEqual(availableDecisions({ ...movement, status: "returned" }, grants, true), ["submit"]);
  assert.deepEqual(availableDecisions(submitted, grants, true), ["approve", "return"]);
  for (const action of ["approve", "return"]) {
    assert.deepEqual(valuationInput(submitted, action, fields), { version: 1, review_ref: "Dokumen uji internal" });
  }
  for (const row of [movement, submitted]) {
    assert.deepEqual(availableDecisions(row, grants, false), []);
    assert.deepEqual(availableDecisions(row, ["finance.read"], true), []);
    assert.deepEqual(availableDecisions(row, ["finance.write", "finance.review"], true), []);
  }
  for (const patch of [{ mine: true }, { mine: undefined }, { status: "blocked" }, { status: "approved" },
    { movement_id: "invalid" }, { version: -1 }, { offset_dimension: "" }]) {
    assert.deepEqual(availableDecisions({ ...submitted, ...patch }, grants, true), []);
  }
});

test("account picker limits each side to the active category and normal balance", () => {
  for (const [dimension, category, normal] of [
    ["inventory", "asset", "debit"], ["inventory_opening", "equity", "credit"],
    ["purchase_clearing", "liability", "credit"], ["stock_variance", "expense", "debit"],
    ["stock_loss", "expense", "debit"], ["cogs", "expense", "debit"], ["unit_expense", "expense", "debit"],
  ]) {
    const row = { category, normal_balance: normal, status: "active" };
    assert.equal(acceptsAccount(dimension, row), true);
    assert.equal(acceptsAccount(dimension, { ...row, status: "retired" }), false);
    assert.equal(acceptsAccount(dimension, { ...row, normal_balance: normal === "debit" ? "credit" : "debit" }), false);
    assert.equal(acceptsAccount(dimension, { ...row, category: "revenue" }), false);
  }
});
