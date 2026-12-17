import assert from "node:assert/strict";
import test from "node:test";
import { intentChargeHref, settlementInvoiceHref, settlementReceiptHref, settlementSourceHref } from "../src/features/revenue/finance-links.ts";

const id = "03f0f71e-028b-4de2-bf4a-6b42f74071d6";

test("Finance links require a known source and the destination permission", () => {
  assert.equal(intentChargeHref("charge", id, ["revenue.read"]), `/revenue/charges/${id}`);
  assert.equal(intentChargeHref("reversal", id, ["revenue.read"]), `/revenue/charges/${id}`);
  assert.equal(intentChargeHref("payment", id, ["revenue.read"]), null);
  assert.equal(intentChargeHref("charge", id, ["finance.read"]), null);
  assert.equal(settlementInvoiceHref(id, ["billing.read"]), `/billing/invoices/${id}`);
  assert.equal(settlementInvoiceHref(id, ["finance.read"]), null);
  assert.equal(settlementReceiptHref(id, ["billing.read"]), `/api/backend/revenue/billing/receipts/${id}`);
  assert.equal(settlementReceiptHref(id, ["finance.read", "finance.review"]), null);
  assert.equal(settlementSourceHref(id, ["billing.read"]), null);
  const source = `/revenue/accounting?source_kind=settlement&source_id=${id}`;
  assert.equal(settlementSourceHref(id, ["finance.read"]), source);
  assert.equal(settlementSourceHref(id, ["finance.read"], id), source + "&journal_id=" + id);
  assert.equal(settlementSourceHref(id, ["finance.read"], "?x=1"), source);
});

test("Finance links reject missing and unsafe identifiers", () => {
  for (const id of ["", "../billing", "03f0f71e-028b-4de2-bf4a-6b42f74071d6?x=1"]) {
    assert.equal(intentChargeHref("charge", id, ["revenue.read"]), null);
    assert.equal(settlementInvoiceHref(id, ["billing.read"]), null);
    assert.equal(settlementReceiptHref(id, ["billing.read"]), null);
    assert.equal(settlementSourceHref(id, ["finance.read"]), null);
  }
  assert.equal(settlementInvoiceHref(null, ["billing.read"]), null);
});
