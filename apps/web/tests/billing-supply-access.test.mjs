import assert from "node:assert/strict";
import { test } from "node:test";
import { billingAccess } from "../src/features/billing/access.ts";
import { stockAccess } from "../src/features/supply/warehouse.ts";

const tabs = (role, ...permissions) => billingAccess(role, permissions).visible.map(([key]) => key);

test("Billing sources require the correct lookup and draft permissions", () => {
  const read = "billing.read";
  for (const role of ["admin", "manajemen", "casemix"]) {
    assert.equal(tabs(role, read, "mpi.read").includes("sources"), false);
    assert.equal(tabs(role, read, "billing.write").includes("sources"), false);
  }
  assert.ok(tabs("admin", read, "mpi.read", "billing.write").includes("sources"));
  assert.deepEqual(tabs("billing_invoice_officer", read, "billing.invoice.write", "billing.procedure.charge"), [
    "sources",
    "pending-procedures",
    "invoices",
    "inpatient"
  ]);
  assert.deepEqual(tabs("billing_invoice_officer", read), ["invoices", "inpatient"]);
  assert.deepEqual(tabs("billing_invoice_officer", "billing.invoice.write"), []);
  assert.equal(billingAccess("billing_invoice_officer", [read]).invoiceOfficer, false);
});

test("Cashier RM lookup needs its own grant, while billing read-only worklists stay scoped", () => {
  const read = "billing.read";
  assert.ok(billingAccess("billing_cashier", [read, "billing.cashier.write"]).cashierLookup);
  assert.equal(billingAccess("billing_cashier", [read]).cashierLookup, false);
  assert.equal(billingAccess("billing_cashier", ["billing.cashier.write"]).cashierLookup, false);
  // F5: the cashier and viewer also see running inpatient bills (read only).
  assert.deepEqual(tabs("billing_cashier", read), ["invoices", "inpatient", "shifts", "payments"]);
  assert.deepEqual(tabs("billing_shift_reviewer", read), ["invoices", "shifts", "payments"]);
  assert.deepEqual(tabs("billing_viewer", read), ["invoices", "inpatient", "returns", "adjustments"]);
  for (const role of ["billing_return_maker", "billing_return_reviewer"]) {
    assert.deepEqual(tabs(role, read), ["invoices", "returns", "adjustments"]);
  }
  assert.deepEqual(tabs("billing_invoice_void_reviewer", read), ["invoices", "adjustments"]);
  assert.equal(tabs("casemix", read).includes("finance"), false);
  assert.ok(tabs("manajemen", read, "finance.read").includes("finance"));
});

test("Stock receipts require read and write, reviewers keep access to reorder rules", () => {
  assert.ok(stockAccess(["supply.read", "supply.write"]).write);
  for (const permissions of [[], ["supply.write"], ["supply.read"], ["supply.read", "supply.equipment.write"]]) {
    assert.equal(stockAccess(permissions).write, false);
    assert.equal(stockAccess(permissions).reorder, false);
  }
  const reviewer = stockAccess(["supply.read", "supply.review"]);
  assert.equal(reviewer.write, false);
  assert.equal(reviewer.reorder, true);
});
