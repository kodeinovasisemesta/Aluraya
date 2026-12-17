import assert from "node:assert/strict";
import test from "node:test";
import { canPay, canReview, difference, evidenceRef, paymentTime, receiptTotal, supplierDocumentHref, supplierInput, wibToday } from "./supplier-document.ts";

const id = "28349c76-2406-415f-aaeb-e9896aa9c986";
const second = "f735fc4d-486f-4737-bad5-804520f6a414";
const receipt = { movement_id: id, amount: "9007199254740993.0123", clearing_account: "GRNI", can_correct: true };
const other = { ...receipt, movement_id: second, amount: "1.0007" };
const draft = { kind: "supplier_invoice", receipts: [receipt, other], reference: "INV/TEST-01", supplierCode: "SYN",
  supplierName: "Pemasok uji", invoiceDate: "2025-01-04", dueDate: "2025-01-31", payable: "AP",
  amount: "9007199254740994.013", evidence: "  Referensi uji  " };
const now = Date.parse("2025-01-07T17:00:00Z");

test("supplier invoice preserves exact totals across selections and checks clearing and payable accounts", () => {
  assert.equal(receiptTotal(draft.receipts), "9007199254740994.0130");
  assert.deepEqual(supplierInput(draft, now), {
    kind: "supplier_invoice", amount: "9007199254740994.0130", evidence_ref: "Referensi uji", movement_ids: [id, second],
    reference: "INV/TEST-01", supplier_name: "Pemasok uji", supplier_code: "SYN", invoice_date: "2025-01-04",
    due_date: "2025-01-31", payable_account: "AP",
  });
  for (const patch of [{ receipts: [] }, { receipts: [receipt, receipt] }, { amount: "9007199254740994.0131" },
    { receipts: [receipt, { ...other, clearing_account: "OTHER" }] }, { payable: "grni" },
    { dueDate: "2025-01-03" }, { invoiceDate: "2025-01-09" }, { dueDate: "2025-02-29" }, { supplierCode: ".X" },
    { supplierName: "a" }, { reference: "ABC?x" }, { receipts: Array(51).fill(receipt) }]) {
    assert.throws(() => supplierInput({ ...draft, ...patch }, now));
  }
});

test("correction submits the revised total, checks origin and disallows a zero difference", () => {
  const correction = { ...draft, kind: "price_correction", receipts: [receipt], amount: "9007199254740993.0122" };
  assert.equal(difference(correction.amount, receipt.amount), "-0.0001");
  assert.deepEqual(supplierInput(correction, now), { kind: "price_correction", evidence_ref: "Referensi uji",
    reference: "INV/TEST-01", previous_amount: receipt.amount, amount: correction.amount, movement_ids: [id] });
  for (const amount of [receipt.amount, "", "0", "-1", "1.23456", "1,25", "1e3", "10000000000000000"]) {
    assert.throws(() => supplierInput({ ...correction, amount }, now));
  }
  assert.throws(() => supplierInput({ ...correction, receipts: [other, receipt] }, now));
  assert.throws(() => supplierInput({ ...correction, receipts: [{ ...receipt, can_correct: false }] }, now));
});

const invoice = { id, kind: "supplier_invoice", status: "approved", invoice_date: draft.invoiceDate, outstanding: "75", available: "60.0000" };
const cash = { kind: "cash", cash_account_id: second, cutoff_at: "2025-01-06T09:30:00+07:00" };
const payment = { ...draft, kind: "supplier_payment", invoice, fund: cash, amount: "25", paidAt: "2025-01-07T09:30" };
const bank = { ...cash, kind: "bank", statement_id: id, reference: "_OUT-01", booked_date: "2025-01-07", amount: "60.0000" };

test("cash and bank payments reserve only available amounts and preserve bank evidence", () => {
  const expected = { kind: "supplier_payment", evidence_ref: "Referensi uji", amount: "25.0000", reference: draft.reference,
    invoice_id: id, cash_account_id: second, paid_at: "2025-01-07T02:30:00.000Z" };
  assert.deepEqual(supplierInput(payment, now), expected);
  assert.deepEqual(supplierInput({ ...payment, fund: bank }, now), { ...expected, statement_id: id, reference: bank.reference, amount: "60.0000" });
  for (const patch of [{ amount: "60.0001" }, { fund: { ...bank, amount: "60.0001" } },
    { fund: { ...bank, statement_id: undefined } }, { fund: { ...cash, statement_id: id } }, { fund: { ...bank, reference: "x/y" } }]) {
    assert.throws(() => supplierInput({ ...payment, ...patch }, now));
  }
  for (const patch of [{ available: "0.0000" }, { status: "submitted" }, { kind: "supplier_payment" }, { id: "wrong" }]) {
    assert.equal(canPay({ ...invoice, ...patch }), false);
  }
});

test("payment boundaries use WIB, cutoff, invoice date and statement booking date", () => {
  assert.equal(wibToday(now), "2025-01-08");
  assert.equal(paymentTime("2025-01-06T09:30:00.000", draft.invoiceDate, cash, now), "2025-01-06T02:30:00.000Z");
  for (const time of ["2025-01-06T09:29:59", "2025-01-08T00:00:01", "2025-01-07T25:00", "2025-01-07"]) {
    assert.throws(() => paymentTime(time, draft.invoiceDate, cash, now));
  }
  assert.throws(() => paymentTime(payment.paidAt, "2025-01-08", cash, now));
  assert.throws(() => paymentTime("2025-01-06T09:30", draft.invoiceDate, bank, now));
});

test("only independent reviewers with MFA may decide a valid submitted supplier document", () => {
  const row = { id, kind: "supplier_payment", status: "submitted", mine: false, version: 1 };
  const permissions = ["finance.read", "finance.review"];
  assert.ok(canReview(row, permissions, true));
  for (const patch of [{ mine: true }, { mine: undefined }, { version: 2 }, { status: "approved" }, { status: "returned" }, { kind: "other" }]) {
    assert.equal(canReview({ ...row, ...patch }, permissions, true), false);
  }
  assert.equal(canReview(row, permissions, false), false);
  assert.equal(canReview(row, ["finance.write", "finance.read"], true), false);
  for (const ref of ["x", "x".repeat(201), "123456789\n1234"]) assert.throws(() => evidenceRef(ref));
});

test("supplier worklist links accept exact document or outgoing bank references", () => {
  const base = "/revenue/accounting?tab=supplier-documents";
  assert.equal(supplierDocumentHref("INV/2025"), base + "&reference=INV%2F2025");
  assert.equal(supplierDocumentHref("_OUT-01"), base + "&reference=_OUT-01");
  for (const ref of ["", "A&b=1", "A%20", "A".repeat(65)]) assert.equal(supplierDocumentHref(ref), base);
});
