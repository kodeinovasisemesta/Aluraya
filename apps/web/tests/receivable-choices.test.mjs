import test from "node:test";
import assert from "node:assert/strict";
import { allocationGap, choosable, toggleChoice } from "../src/features/revenue/receivable-choices.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

const row = (invoice_number, suggested) => ({ invoice_number, suggested });

test("H3a: invoice yang dicentang terisi nominal yang dapat dialokasikan", () => {
  const one = toggleChoice([], row("INV-1", "70000.0000"));
  assert.deepEqual(one, [{ invoice_number: "INV-1", amount: "70000" }]);
  assert.deepEqual(toggleChoice(one, row("INV-1", "70000.0000")), []);
  assert.equal(choosable(row("INV-2", "0")), null);
  assert.deepEqual(toggleChoice(one, row("INV-2", "0")), one);
});

test("H3a: paling banyak 50 invoice per mutasi", () => {
  const full = Array.from({ length: 50 }, (_, i) => ({ invoice_number: `INV-${i}`, amount: "1" }));
  assert.equal(toggleChoice(full, row("INV-99", "5")).length, 50);
  assert.equal(toggleChoice(full, row("INV-0", "5")).length, 49);
});

test("H3a: selisih dihitung tanpa pembulatan", () => {
  const items = [
    { invoice_number: "A", amount: "9007199254740993" },
    { invoice_number: "B", amount: "2" }
  ];
  assert.deepEqual(allocationGap("9007199254740996.0000", items), { total: "9007199254740995", gap: "1" });
  assert.equal(allocationGap("10", [{ invoice_number: "A", amount: "12" }]).gap, "-2");
  assert.equal(allocationGap("10", [{ invoice_number: "A", amount: "1.5" }]), null);
});

test("H3a: proxy meneruskan daftar piutang penjamin", () => {
  assert.equal(permittedPath(["finance", "payer-receivables"]), true);
  assert.equal(permittedPath(["finance", "payer-receivables", "x"]), false);
});
