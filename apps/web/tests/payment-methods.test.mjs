import test from "node:test";
import assert from "node:assert/strict";
import { activeMethods, methodLabel, tenderProblem, tenderTotal } from "../src/features/billing/payment-rules.ts";

const methods = [
  { code: "TUNAI", name: "Tunai", settlement: "cash", requires_reference: false, active: true, sort_order: 10 },
  { code: "QRIS", name: "QRIS", settlement: "noncash", requires_reference: true, active: true, sort_order: 50 },
  { code: "DEBIT", name: "Kartu debit", settlement: "noncash", requires_reference: true, active: true, sort_order: 30 },
  { code: "OLD", name: "Lama", settlement: "noncash", requires_reference: false, active: false, sort_order: 5 },
];

test("cara bayar aktif diurutkan dan diberi label", () => {
  assert.deepEqual(activeMethods(methods).map(m => m.code), ["TUNAI", "DEBIT", "QRIS"]);
  assert.equal(methodLabel("digital", "QRIS", methods), "QRIS");
  assert.equal(methodLabel("digital", "KREDIT"), "Kartu kredit");
  assert.equal(methodLabel("cash"), "Tunai");
});

test("pembayaran gabungan diperiksa sebelum dikirim", () => {
  const t = (channel, amount, reference = "") => ({ channel, amount, reference });
  assert.equal(tenderTotal([t("TUNAI", "100"), t("QRIS", "150")]), 250n);
  assert.equal(tenderTotal([t("TUNAI", "1.5")]), null);
  assert.equal(tenderProblem([t("TUNAI", "100"), t("QRIS", "150", "QR-1")], "250.0000", methods), "");
  assert.match(tenderProblem([t("TUNAI", "100"), t("QRIS", "151", "QR-1")], "250.0000", methods), /melebihi/);
  assert.match(tenderProblem([t("TUNAI", "100"), t("QRIS", "50")], "250.0000", methods), /referensi QRIS/);
  assert.match(tenderProblem([t("TUNAI", "10"), t("TUNAI", "10")], "250.0000", methods), /lebih dari sekali/);
  assert.match(tenderProblem([t("OLD", "10")], "250.0000", methods), /aktif/);
  assert.match(tenderProblem([t("TUNAI", "0")], "250.0000", methods), /lebih dari nol/);
  assert.match(tenderProblem([], "250.0000", methods), /1 sampai 5/);
});
