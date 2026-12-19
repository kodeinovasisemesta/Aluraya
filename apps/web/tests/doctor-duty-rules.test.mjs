import test from "node:test";
import assert from "node:assert/strict";
import { canDelegate, canTakeOver, doctorHistoryLabels, openForDoctorChange } from "../src/features/episodes/doctor-duty-rules.ts";

const item = { kind: "emergency", status: "active", clinical_outcome: "pending", doctor_user_id: "dpjp" };
const doctor = ["episodes.read", "episodes.clinical"];

test("only an active IGD episode without an outcome changes its doctor", () => {
  assert.equal(openForDoctorChange(item), true);
  assert.equal(openForDoctorChange({ ...item, kind: "inpatient" }), false);
  assert.equal(openForDoctorChange({ ...item, status: "exited" }), false);
  assert.equal(openForDoctorChange({ ...item, clinical_outcome: "discharged" }), false);
});

test("another doctor of the unit takes over; the responsible doctor delegates", () => {
  assert.equal(canTakeOver(item, "jaga", doctor), true);
  assert.equal(canTakeOver(item, "dpjp", doctor), false);
  assert.equal(canTakeOver(item, "jaga", ["episodes.read"]), false);
  assert.equal(canDelegate(item, "dpjp", doctor), true);
  assert.equal(canDelegate(item, "jaga", doctor), false);
  assert.equal(canDelegate(item, "admin", doctor, true), true);
  assert.equal(canDelegate({ ...item, clinical_outcome: "referred" }, "dpjp", doctor), false);
  assert.equal(doctorHistoryLabels.doctor_taken_over, "Diambil alih dokter jaga");
});
