import assert from "node:assert/strict";
import test from "node:test";
import { chargeLabel, needsTariffChoice, priceHint, quantityValid, rupiah } from "../src/features/care/nursing-procedure-rules.ts";

const tariff = (id, price) => ({ id, code: "IGD-INFUS", name: "Pasang infus", price });

test("rupiah shows whole rupiah with dots", () => {
  assert.equal(rupiah("75000.0000"), "Rp75.000");
  assert.equal(rupiah("1250000"), "Rp1.250.000");
  assert.equal(rupiah(null), "—");
  assert.equal(rupiah("abc"), "—");
});

test("quantity stays above zero and at most 100", () => {
  for (const ok of ["1", "2.5", "100", "0.25"]) assert.equal(quantityValid(ok), true, ok);
  for (const bad of ["0", "0.0", "100.5", "101", "-1", "1e2", "1,5", "", "2.12345"]) assert.equal(quantityValid(bad), false, bad);
});

test("price hint follows what the server offers", () => {
  const auto = { code: "A", name: "A", tariffs: [tariff("t1", "50000")], auto_tariff: { tariff_id: "t1", unit_price: "50000.0000", net_amount: "50000", patient_amount: "50000", payer_amount: "0" } };
  assert.match(priceHint(auto), /otomatis Rp50\.000/);
  const many = { code: "B", name: "B", tariffs: [tariff("t1", "1"), tariff("t2", "2")] };
  assert.equal(needsTariffChoice(many), true);
  assert.match(priceHint(many), /pilih tarif/);
  const none = { code: "C", name: "C", tariffs: [] };
  assert.equal(needsTariffChoice(none), false);
  assert.match(priceHint(none), /tetap tercatat/);
  assert.equal(needsTariffChoice(auto), false);
});

test("charge label tells nurse and billing what happened", () => {
  const base = { id: "x", code: "A", name: "A", quantity: "1", occurred_at: "", staff_id: "s", tariff_id: null, charge_id: null, version: 1, created_at: "" };
  assert.match(chargeLabel({ ...base, status: "recorded" }), /Tanpa biaya/);
  assert.equal(chargeLabel({ ...base, status: "recorded", tariff_id: "t", charge_id: "c" }), "Masuk biaya pasien");
  assert.equal(chargeLabel({ ...base, status: "cancelled", tariff_id: "t", charge_id: "c" }), "Biaya dibatalkan");
});

import { consumableNeedsTariff, consumablePriceHint, consumableQuantityValid, stockKey, stockLabel } from "../src/features/care/nursing-procedure-rules.ts";

const stock = { item_id: "i", item_code: "SYN_KASA", item_name: "Kasa steril", batch_id: "b1", batch_code: "B-01", location_id: "l1", location_code: "IGD-RAK1", base_unit: "LEMBAR", available: "10.0000", expires_on: "2027-01-31", balance_version: 3, tariffs: [] };

test("unit stock is labelled with batch, location, remaining and expiry", () => {
  assert.equal(stockKey(stock), "b1|l1");
  assert.equal(stockLabel(stock), "Kasa steril · batch B-01 · IGD-RAK1 · sisa 10 LEMBAR · ED 2027-01-31");
});

test("BHP quantity stays within 1000 and the remaining stock", () => {
  assert.equal(consumableQuantityValid("2", stock.available), true);
  assert.equal(consumableQuantityValid("10", stock.available), true);
  assert.equal(consumableQuantityValid("10.5", stock.available), false);
  assert.equal(consumableQuantityValid("0"), false);
  assert.equal(consumableQuantityValid("1001"), false);
});

test("BHP price hint is per base unit", () => {
  assert.match(consumablePriceHint({ ...stock, auto_tariff: { tariff_id: "t", unit_price: "5000.0000", net_amount: "5000", patient_amount: "5000", payer_amount: "0" } }), /Rp5\.000 per LEMBAR/);
  assert.match(consumablePriceHint(stock), /tetap tercatat/);
  assert.equal(consumableNeedsTariff({ ...stock, tariffs: [{ id: "a" }, { id: "b" }] }), true);
});
