import test from "node:test";
import assert from "node:assert/strict";
import {
  canCancelVisit,
  sameDayWarning,
  visitChargeLabel,
  visitDocumentKinds,
  visitPayload,
  visitTariffState
} from "../src/features/emr/visit-rules.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

const option = (tariffs, auto) => ({
  code: "VISITE_SP",
  name: "Visite spesialis",
  tariffs: tariffs.map(id => ({ id })),
  auto_tariff: auto ? { tariff_id: tariffs[0], net_amount: "150000.0000" } : null
});

test("F1: visite hanya untuk rawat inap", () => {
  assert.equal(visitDocumentKinds("inpatient"), true);
  assert.equal(visitDocumentKinds("emergency"), false);
  assert.equal(visitDocumentKinds("outpatient"), false);
});

test("F1: pilihan tarif visite", () => {
  assert.equal(visitTariffState(undefined), "none");
  assert.equal(visitTariffState(option(["a"], true)), "auto");
  assert.equal(visitTariffState(option(["a", "b"])), "choose");
  assert.equal(visitTariffState(option([])), "pending");
  assert.equal(visitTariffState(option(["a"], false)), "pending");
  assert.deepEqual(visitPayload("VISITE_SP", "b", option(["a", "b"])), { code: "VISITE_SP", tariff_id: "b" });
  assert.deepEqual(
    visitPayload("VISITE_SP", "b", option(["a"], true)),
    { code: "VISITE_SP" },
    "tarif tunggal dipilih server"
  );
  assert.equal(visitPayload("", "b"), undefined);
});

test("F1: peringatan visite hari yang sama dan status biaya", () => {
  assert.equal(sameDayWarning(0), "");
  assert.match(sameDayWarning(1), /sudah mencatat 1 visite/);
  assert.equal(visitChargeLabel({ status: "recorded", charge_id: "x" }), "Sudah ditagihkan");
  assert.equal(visitChargeLabel({ status: "recorded", charge_id: null }), "Menunggu tarif dari kasir");
  assert.equal(visitChargeLabel({ status: "cancelled", charge_id: "x" }), "Dibatalkan, biaya dibalik");
});

test("F1: alamat API visite diizinkan proxy", () => {
  assert.equal(permittedPath(["emr", "encounters", "e1", "visit-options"]), true);
  assert.equal(permittedPath(["emr", "encounters", "e1", "visits"]), true);
  assert.equal(permittedPath(["emr", "visits", "v1", "cancel"]), true);
  assert.equal(permittedPath(["emr", "visits", "v1", "charge"]), true);
  assert.equal(permittedPath(["emr", "visits", "v1", "delete"]), false);
});

test("F1: tombol batal hanya untuk dokter pencatat atau admin", () => {
  const visit = { status: "recorded", doctor_user_id: "andi" };
  assert.equal(canCancelVisit(visit, { id: "andi", role: "dokter" }, ["emr.write"]), true);
  assert.equal(canCancelVisit(visit, { id: "citra", role: "dokter" }, ["emr.write"]), false);
  assert.equal(canCancelVisit(visit, { id: "x", role: "admin" }, ["emr.write"]), true);
  assert.equal(canCancelVisit({ ...visit, status: "cancelled" }, { id: "andi", role: "dokter" }, ["emr.write"]), false);
});
