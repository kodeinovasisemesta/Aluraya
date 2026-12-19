import test from "node:test";
import assert from "node:assert/strict";
import { ACTION_CODE, missingSteps } from "./seed-dokter-jaga-igd.mjs";

test("doctor on duty seed only adds what is missing", () => {
  assert.equal(ACTION_CODE, "DEMO_IGD_PERIKSA");
  assert.deepEqual(missingSteps({}), ["staff", "credential", "assignment", "privilege"]);
  assert.deepEqual(missingSteps({ staff: {}, credential: {}, assignment: {}, privilege: null }), ["privilege"]);
  assert.deepEqual(missingSteps({ staff: {}, credential: {}, assignment: {}, privilege: {} }), []);
});
