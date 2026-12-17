import { test } from "node:test";
import assert from "node:assert/strict";
import { studyResource, equipmentIssue } from "../src/features/diagnostics/study-equipment.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

test("radiology device choices are scoped to a single case", () => {
  const path = ["diagnostics", "cases", "82fd8ab1-75be-454f-b49f-0249eb6517fb", "equipment"];
  assert.equal(permittedPath(path), true);
  for (const invalid of [path.slice(0, 1).concat("equipment"), [...path, "damage"], [...path, "history"]]) {
    assert.equal(permittedPath(invalid), false);
  }
});

test("rescheduling binds a real device and the study revision without overriding the modality", () => {
  assert.deepEqual(studyResource("id", "", 3), { equipment_id: "id", study_version: 3 });
  assert.deepEqual(studyResource("", " CT "), { modality: "CT" });
  assert.throws(() => studyResource("", "  "));
  assert.throws(() => studyResource("id", "CT"));
});

test("only an explicit empty issue signals a ready device", () => {
  assert.equal(equipmentIssue(""), "");
  for (const issue of ["booked", "required", "unavailable", "unknown", undefined]) {
    assert.ok(equipmentIssue(issue));
  }
});
