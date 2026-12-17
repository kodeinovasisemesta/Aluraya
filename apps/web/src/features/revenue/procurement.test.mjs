import assert from "node:assert/strict";
import test from "node:test";
import { needsAcquisitionValue, valuationInput } from "./inventory-valuation.ts";
import { supplierInput, sameSupplier } from "./supplier-document.ts";
import { procurementStep, paymentMatched } from "./procurement-status.ts";
import { permittedPath } from "../../lib/api/proxy-policy.ts";

const stock = {
  movement_id: "8ff31ccd-556f-4c78-a985-fc69a73c6f15", amount: "21.0000", clearing_account: "GRNI",
  po_number: "PO-1", supplier_code: "V1", supplier_name: "Pemasok satu", purchase_kind: "inventory",
};
const asset = { ...stock, movement_id: "ae1c8344-37e5-453d-8720-e32d84ee7003", amount: "100.0000", purchase_kind: "asset" };

test("PO valuation uses the exact receipt amount and never an edited price", () => {
  const row = { kind: "receipt", version: 0, po_number: "PO-1", purchase_amount: "9007199254740993.1234" };
  const fields = { inventory: "STOCK", offset: "GRNI", amount: "1", evidence: "Penerimaan barang" };
  assert.equal(needsAcquisitionValue(row), false);
  assert.equal(valuationInput(row, "submit", fields).amount, row.purchase_amount);
  assert.throws(() => valuationInput({ ...row, purchase_amount: undefined }, "submit", fields));
});

test("only the same supplier may combine serialized asset and inventory receipts", () => {
  const draft = { kind: "supplier_invoice", reference: "INV-01", amount: "121", evidence: "Faktur vendor uji", payable: "AP",
    supplierCode: "V1", supplierName: "Pemasok satu", invoiceDate: "2025-01-01", dueDate: "2025-02-01", receipts: [stock, asset] };
  assert.equal(sameSupplier(stock, asset), true);
  assert.deepEqual(supplierInput(draft).movement_ids, [stock.movement_id, asset.movement_id]);
  for (const other of [{ ...asset, supplier_code: "V2" }, { ...asset, supplier_name: "Pemasok lain" }, { ...asset, po_number: undefined }]) {
    assert.equal(sameSupplier(stock, other), false);
    assert.throws(() => supplierInput({ ...draft, receipts: [stock, other] }));
  }
  assert.throws(() => supplierInput({ ...draft, supplierCode: "V2" }));
  assert.throws(() => supplierInput({ ...draft, amount: "120.9999" }));
  assert.throws(() => supplierInput({ ...draft, kind: "price_correction", receipts: [{ ...stock, can_correct: true }] }));
});

test("settlement, bank validation and posting are independent completion gates", () => {
  const payment = { method: "bank", statement_id: "bank-line", matched: true, status: "approved", entry_id: "pay-entry" };
  const row = { kind: "asset", recognition_status: "approved", receipt_entry_id: "acquisition", invoice_id: "invoice",
    invoice_status: "approved", invoice_entry_id: "liability", outstanding: "0.0000", payments: [payment] };
  assert.equal(procurementStep(row), "Selesai");
  assert.equal(procurementStep({ ...row, recognition_status: "pending" }), "Buat kartu aset");
  assert.equal(procurementStep({ ...row, invoice_status: "submitted" }), "Periksa faktur");
  assert.equal(procurementStep({ ...row, outstanding: "0.0001" }), "Catat pembayaran");
  assert.equal(procurementStep({ ...row, payments: [payment, { ...payment, status: "submitted" }] }), "Periksa pembayaran");
  assert.equal(procurementStep({ ...row, payments: [{ ...payment, statement_id: null }] }), "Periksa bukti pembayaran");
  assert.equal(procurementStep({ ...row, receipt_entry_id: null }), "Lengkapi pembukuan");
  assert.equal(procurementStep({ ...row, payments: [{ ...payment, entry_id: null }] }), "Lengkapi pembukuan");
  assert.equal(paymentMatched({ ...payment, method: "cash", statement_id: null }), true);
  assert.equal(paymentMatched({ ...payment, matched: false }), false);
});

test("procurement trace is an exact route", () => {
  assert.equal(permittedPath(["finance", "procurement"]), true);
  assert.equal(permittedPath(["finance", "procurement", "approve"]), false);
});

test("supplier credits have one exact valued return, a WIB timestamp and no cash fields", () => {
  const credit = { return_id: stock.movement_id, receipt_id: asset.movement_id,
    occurred_at: "2026-12-15T10:30:00+07:00", amount: "9007199254740993.1234" };
  const draft = { kind: "supplier_credit", credit, receiptID: credit.receipt_id, reference: "NK-01",
    receipts: [], creditedAt: "2026-12-15T10:31", amount: credit.amount, evidence: "Nota pemasok uji" };
  const now = Date.parse("2026-12-15T10:32:00+07:00");
  assert.deepEqual(supplierInput(draft, now), { kind: "supplier_credit", reference: "NK-01",
    amount: credit.amount, return_id: credit.return_id, evidence_ref: draft.evidence, credited_at: "2026-12-15T03:31:00.000Z" });
  for (const patch of [{ credit: undefined }, { receiptID: "other" }, { amount: "9007199254740993.1235" },
    { fund: {} }, { receipts: [stock] }, { creditedAt: "2026-12-15T10:29" }, { creditedAt: "2026-12-15T10:33" }]) {
    assert.throws(() => supplierInput({ ...draft, ...patch }, now));
  }
  assert.equal(permittedPath(["finance", "supplier-documents", "returns"]), true);
  assert.equal(permittedPath(["finance", "supplier-documents", "returns", "approve"]), false);
});

test("a full credit can close an invoice only after both correction journals post", () => {
  const row = { recognition_status: "approved", receipt_entry_id: "rec", invoice_id: "invoice",
    invoice_status: "approved", invoice_entry_id: "liability", outstanding: "0.0000", payments: [] };
  const ret = { status: "approved", valuation_status: "approved", valuation_entry_id: "outbound",
    credit_status: "approved", credit_entry_id: "credit" };
  const step = patch => procurementStep({ ...row, returns: [{ ...ret, ...patch }] });
  assert.equal(procurementStep(row), "Catat pembayaran");
  assert.equal(step({ status: "submitted" }), "Periksa retur gudang");
  assert.equal(step({ valuation_status: "returned" }), "Valuasi retur");
  assert.equal(step({ credit_status: null }), "Ajukan nota kredit");
  assert.equal(step({ credit_status: "submitted" }), "Periksa nota kredit");
  assert.equal(step({ credit_entry_id: null }), "Lengkapi pembukuan");
  assert.equal(step({ valuation_entry_id: null }), "Lengkapi pembukuan");
  assert.equal(step({}), "Selesai");
});

test("purchase return valuation preserves the invoice clearing account", () => {
  const row = { kind: "adjustment", source_domain: "supply.purchase_return", amount: "22.5000", delta: "-1.0000",
    inventory_locked: true, inventory_account: "INV", offset_account: "GRNI", version: 0 };
  const fields = { inventory: "OTHER", offset: "VAR", amount: "1", evidence: "Bukti retur pembelian" };
  assert.deepEqual(valuationInput(row, "submit", fields), { version: 0, inventory_account: "INV",
    offset_account: "GRNI", amount: "22.5000", evidence_ref: fields.evidence });
});
