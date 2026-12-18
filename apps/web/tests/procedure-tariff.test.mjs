import test from "node:test";
import assert from "node:assert/strict";
import { automaticTariff, procedureTariffInput } from "../src/features/emr/procedure-tariff.ts";

const item = { id: "tariff-a", price: "75000.0000" };
const preview = { tariff_id: item.id, unit_price: item.price, net_amount: "150000.0000",
  patient_amount: "150000.0000", payer_amount: "0.0000", token: "a".repeat(64) };
const data = { items: [item], coverage: { pricing_status: "self_pay" }, auto_tariff: preview };

test("only a unique, confirmed preview can preselect a rate for billable visits", () => {
  assert.equal(automaticTariff("outpatient", data), preview);
  for (const kind of ["emergency", "inpatient"]) assert.equal(automaticTariff(kind, data), preview);
  for (const kind of ["", "daycare", "OUTPATIENT"]) assert.equal(automaticTariff(kind, data), undefined);
  for (const changes of [
    { items: [] }, { items: [item, { id: "other" }] }, { items: [{ id: "other" }] },
    { coverage: undefined }, { coverage: { pricing_status: "pending_contract" } },
    { coverage: { pricing_status: "not_selected" } }, { coverage: { pricing_status: "self_pay", contract_id: "c" } },
    { auto_tariff: undefined }, { auto_tariff: { ...preview, token: "" } },
  ]) assert.equal(automaticTariff("outpatient", { ...data, ...changes }), undefined);
});

test("contract and class must match the visit context", () => {
  const coverage = { pricing_status: "contract_reference", contract_id: "c", guarantor_id: "g", service_class_id: "k" };
  const items = [{ ...item, contract_id: "c", service_class_id: "k" }];
  assert.equal(automaticTariff("outpatient", { ...data, coverage, items }), preview);
  for (const changes of [{ contract_id: "wrong" }, { guarantor_id: null }, { service_class_id: "wrong" }]) {
    assert.equal(automaticTariff("outpatient", { ...data, coverage: { ...coverage, ...changes }, items }), undefined);
  }
});

test("automatic pricing sends only the rate and preview hash, deferral sends neither price nor token", () => {
  assert.deepEqual(procedureTariffInput(item.id, preview), { tariff_id: item.id, auto_tariff_token: preview.token });
  assert.deepEqual(procedureTariffInput("", preview), { tariff_id: null });
  assert.deepEqual(procedureTariffInput("manual"), { tariff_id: "manual" });
});
