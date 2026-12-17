import assert from "node:assert/strict";
import test from "node:test";
import { baseTariffOptions, firstRelease, suggestedBaseTariff, tariffReferences } from "../src/features/revenue/base-tariff.ts";

const drug = { id: "rate-1", service_code: "synthetic", service_kind: "drug", price: "25000.0000",
  status: "active", contract_id: null, service_class_id: null, priced_on: "2026-12-17" };
const exam = { ...drug, id: "rate-2", service_kind: "examination" };
const page = { items: [drug, exam], limit: 100, offset: 0 };
const options = (list, kind = "drug") => baseTariffOptions(tariffReferences(list), kind, "SYNTHETIC");
const event = "2026-12-16T17:00:00.000Z";

test("the same unique price can be shown on distinct lines, never borrowed from another service", () => {
  for (const row of [exam, drug]) {
    const list = options(page, row.service_kind);
    assert.equal(suggestedBaseTariff(list, true, event)?.id, row.id);
    assert.equal(suggestedBaseTariff(list, true, event)?.id, row.id);
    assert.equal(suggestedBaseTariff(list, false, event), undefined);
    assert.equal(suggestedBaseTariff(list, true, "2026-12-16T16:59:59.999Z"), undefined);
    assert.equal(suggestedBaseTariff(list, true, "2026-12-17T00:00:00+07:00")?.id, row.id);
    assert.equal(suggestedBaseTariff(list, true, "2026-12-17T00:00:00"), undefined);
  }
  assert.deepEqual(baseTariffOptions([drug, exam], "drug", "OTHER"), []);
  assert.deepEqual(baseTariffOptions([{ ...drug, contract_id: "contract" }, { ...drug, service_class_id: "class" }], "drug", "synthetic"), []);
});

test("defaulting fails closed on missing evidence, more than one tariff or an incomplete list", () => {
  for (const change of [{ status: "retired" }, { price: "0.0000" }, { price: undefined }, { priced_on: undefined },
    { contract_id: undefined }, { service_class_id: undefined }, { service_kind: undefined }]) {
    assert.equal(suggestedBaseTariff(options({ ...page, items: [{ ...drug, ...change }] }), true, event), undefined);
  }
  for (const change of [{ items: [] }, { items: [drug, { ...drug, id: "second" }] },
    { items: [drug, ...Array(99).fill(exam)] }, { has_more: true }, { total_count: 3 }, { offset: 100 }, { limit: 20 }]) {
    assert.equal(suggestedBaseTariff(options({ ...page, ...change }), true, event), undefined);
  }
});

test("only the first clinical release requests a tariff, even with truncated result history", () => {
  const row = { status: "performed" };
  assert.equal(firstRelease(row, { revision: 1 }, false), true);
  assert.equal(firstRelease(row, { revision: 2 }, false), false);
  assert.equal(firstRelease(row, { revision: 1, amendment_of_id: "result" }, false), false);
  assert.equal(firstRelease(row, { revision: 1 }, true), false);
  assert.equal(firstRelease({ ...row, released_at: event }, { revision: 1 }, false), false);
});
