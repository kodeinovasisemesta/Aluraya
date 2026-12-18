import test from "node:test";
import assert from "node:assert/strict";
import { clinicalState, isEpisode, visitKindLabel } from "../src/features/frontdesk/visit-kind.ts";

test("visit kind label falls back to outpatient", () => {
  assert.equal(visitKindLabel("emergency"), "IGD");
  assert.equal(visitKindLabel("inpatient"), "Rawat inap");
  assert.equal(visitKindLabel("outpatient"), "Rawat jalan");
  assert.equal(visitKindLabel(undefined), "Rawat jalan");
  assert.equal(isEpisode("emergency"), true);
  assert.equal(isEpisode("outpatient"), false);
});

test("episodes close on their clinical outcome, visits on the doctor's review", () => {
  assert.deepEqual(clinicalState("outpatient", "completed"), { tone: "done", label: "Selesai klinis" });
  assert.equal(clinicalState("outpatient", "open").tone, "waiting");
  assert.deepEqual(clinicalState("emergency", "admitted"), { tone: "done", label: "Dirawat inap" });
  assert.deepEqual(clinicalState("inpatient", "discharged"), { tone: "done", label: "Pulang" });
  assert.equal(clinicalState("emergency", "pending").tone, "waiting");
  assert.equal(clinicalState("emergency", "completed").tone, "waiting");
});
