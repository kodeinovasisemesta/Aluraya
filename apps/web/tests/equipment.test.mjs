import assert from "node:assert/strict";
import { test } from "node:test";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";
import {
  allowedActions, checkDowntime, equipmentAccess, testOutcome, upcomingDate,
} from "../src/features/supply/equipment.ts";

const id = "78a85401-9923-4643-bc25-3374e5850894";
const reader = ["supply.read", "supply.equipment.read"];
const writer = [...reader, "supply.equipment.write"];
const reviewer = [...reader, "supply.equipment.review"];
const row = { version: 1, status: "review", can_review: true };

test("the supply proxy exposes only the equipment collection, asset selector and scoped commands", () => {
  const route = path => permittedPath(["supply", ...path.split("/")]);
  assert.equal(route("equipment"), true);
  assert.equal(route("equipment-assets"), true);
  for (const action of ["history", "damage", "reassign", "plan", "reschedule", "start", "complete", "review"]) {
    assert.equal(route("equipment/" + id + "/" + action), true, action);
  }
  for (const path of ["equipment-assets/" + id, "equipment/" + id, "equipment/../history", "equipment/plan",
    "equipment/no-id/start", "equipment/" + id + "/delete", "equipment/" + id + "/review/approve"]) {
    assert.equal(route(path), false, path);
  }
});

test("register access requires both reading permissions and separate write or review grants", () => {
  for (const absent of reader) {
    const permissions = [...writer, ...reviewer].filter(p => p !== absent);
    assert.deepEqual(equipmentAccess(permissions), { read: false, write: false, review: false });
    assert.deepEqual(allowedActions(row, permissions), []);
  }
  assert.deepEqual(allowedActions(row, [...reader, "supply.write", "supply.review"]), []);
  assert.deepEqual(allowedActions(row, writer), ["damage"]);
  assert.deepEqual(allowedActions(row, reviewer), ["review"]);
  assert.deepEqual(allowedActions({ ...row, can_review: false }, reviewer), []);
  assert.ok(!allowedActions({ ...row, can_review: false }, [...writer, ...reviewer]).includes("review"));
  assert.deepEqual(allowedActions({ ...row, status: "working" }, reviewer), []);
});

test("only eligible states allow work orders, testing or relocation, and a fault can always be reported", () => {
  for (const status of ["damaged", "available", "overdue"]) {
    assert.deepEqual(allowedActions({ ...row, status }, writer), ["plan", "reassign", "damage"]);
  }
  assert.deepEqual(allowedActions({ ...row, status: "working" }, writer), ["complete", "damage"]);
  assert.deepEqual(allowedActions({ ...row, status: "unknown" }, writer), []);
  assert.deepEqual(allowedActions({ ...row, version: 0 }, writer), []);
});

test("planned work can be rescheduled but only started once its planned time arrives", () => {
  const job = { ...row, status: "planned", starts_at: "2026-12-17T00:00:00+07:00" };
  const start = Date.parse("2026-12-16T17:00:00Z");
  assert.deepEqual(allowedActions(job, writer, start - 1), ["reschedule", "damage"]);
  assert.deepEqual(allowedActions(job, writer, start), ["start", "reschedule", "damage"]);
  assert.deepEqual(allowedActions({ ...job, starts_at: null }, writer, start), ["reschedule", "damage"]);
});

test("planned downtime may begin today WIB, must end in the future and after the start", () => {
  const today = "2026-12-17", now = Date.parse("2026-12-17T01:00:00Z");
  const start = "2026-12-16T17:00:00Z", end = "2026-12-17T02:00:00Z";
  assert.deepEqual(checkDowntime(start, end, today, now), { starts_at: start, ends_at: end });
  assert.throws(() => checkDowntime("2026-12-16T16:59:59Z", end, today, now));
  assert.throws(() => checkDowntime(start, "2026-12-17T01:00:00Z", today, now));
  assert.throws(() => checkDowntime(end, end, today, now));
  assert.throws(() => checkDowntime("", end, today, now));
});

test("only passed maintenance or calibration can propose a new valid deadline", () => {
  const today = "2028-02-28", next = "2028-02-29";
  assert.equal(upcomingDate(next, today), next);
  for (const invalid of [today, "", "2028-2-29", "2029-02-29", "2028-02-30", "2027-01-01"]) {
    assert.throws(() => upcomingDate(invalid, today));
  }
  for (const kind of ["maintenance", "calibration"]) {
    assert.deepEqual(testOutcome(kind, "passed", next, today), { passed: true, next_due: next });
    assert.throws(() => testOutcome(kind, "passed", "", today));
    assert.deepEqual(testOutcome(kind, "failed", next, today), { passed: false });
  }
  assert.deepEqual(testOutcome("repair", "passed", next, today), { passed: true });
  assert.throws(() => testOutcome(undefined, "passed", next, today));
  assert.throws(() => testOutcome("repair", "", next, today));
});
