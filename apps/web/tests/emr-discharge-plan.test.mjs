import test from "node:test";
import assert from "node:assert/strict";
import {
  dateLabel,
  dischargePlanKinds,
  dischargePlanPayload,
  medicationLine,
  prescriptionChoices
} from "../src/features/emr/discharge-plan-rules.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

test("F4: rencana pulang untuk IGD dan rawat inap", () => {
  assert.equal(dischargePlanKinds("inpatient"), true);
  assert.equal(dischargePlanKinds("emergency"), true);
  assert.equal(dischargePlanKinds("outpatient"), false);
});

test("F4: obat pulang hanya resep yang sudah dikirim", () => {
  const orders = [
    { id: "a", kind: "prescription", status: "submitted" },
    { id: "b", kind: "prescription", status: "draft" },
    { id: "c", kind: "lab", status: "submitted" },
    { id: "d", kind: "prescription", status: "cancelled" }
  ];
  assert.deepEqual(
    prescriptionChoices(orders).map(o => o.id),
    ["a"]
  );
});

test("F4: isian dibentuk tanpa resep ganda", () => {
  const values = {
    plan_planned_date: "2026-12-24",
    plan_education: "Minum obat teratur",
    plan_control_date: "",
    plan_control_place: "",
    plan_patient_notes: ""
  };
  const plan = dischargePlanPayload(name => values[name] ?? "", ["a", "a", "b"]);
  assert.deepEqual(plan.medications, [{ order_id: "a" }, { order_id: "b" }]);
  assert.equal(plan.planned_date, "2026-12-24");
});

test("F4: baris obat dan tanggal untuk lembar pasien", () => {
  const line = medicationLine({
    order_id: "a",
    code: "AMX",
    instructions: "Sesudah makan",
    drug: { name: "Amoksisilin 500 mg" },
    prescription: { dose: "500", dose_unit: "mg", route: "oral", frequency: "3x sehari", duration: "5 hari" }
  });
  assert.equal(line, "Amoksisilin 500 mg · 500 mg, oral, 3x sehari, selama 5 hari · Sesudah makan");
  assert.equal(dateLabel("2026-12-24"), "24 Desember 2026");
  assert.equal(dateLabel(""), "—");
});

test("F4: alamat cetak rencana pulang diizinkan proxy", () => {
  assert.equal(permittedPath(["emr", "documents", "d1", "prints"]), true);
});
