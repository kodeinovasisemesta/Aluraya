import assert from "node:assert/strict";
import test from "node:test";
import { invoiceSelectionMatches } from "../src/features/claims/invoice-selection.ts";

const patient = { id: "patient-a", version: 2 };
const context = { item: { id: "invoice-a" }, patient: { canonical: patient } };

test("the exact selected invoice and current canonical identity are required", () => {
  assert.equal(invoiceSelectionMatches(context, "invoice-a", patient), true);
  assert.equal(invoiceSelectionMatches(context, "invoice-b", patient), false);
  assert.equal(invoiceSelectionMatches(context, "invoice-a", { ...patient, id: "patient-b" }), false);
  assert.equal(invoiceSelectionMatches(context, "invoice-a", { ...patient, version: 3 }), false);
  assert.equal(invoiceSelectionMatches(null, "invoice-a", patient), false);
});

test("manual invoice lookup still requires a matching loaded invoice", () => {
  assert.equal(invoiceSelectionMatches(context, "invoice-a", null), true);
  assert.equal(invoiceSelectionMatches(context, "invoice-b", null), false);
});
