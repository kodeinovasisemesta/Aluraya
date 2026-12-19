import test from "node:test";
import assert from "node:assert/strict";
import { terbilang } from "../src/components/print/terbilang.ts";
import { canPrintInvoice, canPrintReceipt, longDate, receiptPurpose } from "../src/features/billing/print-rules.ts";

test("terbilang rupiah utuh", () => {
  const cases = {
    "0": "nol rupiah", "1": "satu rupiah", "11": "sebelas rupiah", "12": "dua belas rupiah", "19": "sembilan belas rupiah",
    "20": "dua puluh rupiah", "100": "seratus rupiah", "115": "seratus lima belas rupiah", "999": "sembilan ratus sembilan puluh sembilan rupiah",
    "1000": "seribu rupiah", "1500": "seribu lima ratus rupiah", "2000": "dua ribu rupiah", "11000": "sebelas ribu rupiah",
    "100000": "seratus ribu rupiah", "125000.0000": "seratus dua puluh lima ribu rupiah", "1000000": "satu juta rupiah",
    "1001000": "satu juta seribu rupiah", "2500750": "dua juta lima ratus ribu tujuh ratus lima puluh rupiah",
    "1000000000": "satu miliar rupiah", "3000000000000": "tiga triliun rupiah",
  };
  for (const [value, words] of Object.entries(cases)) assert.equal(terbilang(value), words, value);
  for (const bad of ["", "-1", "1.5", "1e3", "12,000", "1000000000000000"]) assert.equal(terbilang(bad), null, bad);
});

test("hanya invoice terbit dan pembayaran berkuitansi yang dicetak", () => {
  assert.equal(canPrintInvoice("issued", ["billing.read"]), true);
  for (const status of ["draft", "void"]) assert.equal(canPrintInvoice(status, ["billing.read"]), false);
  assert.equal(canPrintInvoice("issued", []), false);
  assert.equal(canPrintReceipt({ id: "r1" }, ["billing.read"]), true);
  assert.equal(canPrintReceipt(null, ["billing.read"]), false);
  assert.equal(receiptPurpose("invoice", "INV-1"), "Pembayaran invoice INV-1");
  assert.equal(receiptPurpose("deposit"), "Deposit / uang muka layanan");
});

test("jatuh tempo ditulis panjang", () => {
  assert.equal(longDate("2026-12-14"), "14 Desember 2026");
  assert.equal(longDate(null), "—");
  assert.equal(longDate("14/12/2026"), "—");
});
