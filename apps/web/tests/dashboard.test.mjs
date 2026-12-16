import assert from "node:assert/strict";
import test from "node:test";
import { dashboardCards } from "../src/features/platform/dashboard-cards.ts";
import { triageSummary } from "../src/features/episodes/triage-summary.ts";

test("dashboard cards follow the session permissions", () => {
  assert.deepEqual(dashboardCards(["frontdesk.read"]), ["bookings", "queue"]);
  assert.deepEqual(dashboardCards([]), []);
  assert.deepEqual(dashboardCards(["episodes.read", "frontdesk.read"]), ["bookings", "queue", "acute", "untriaged"]);
  assert.deepEqual(dashboardCards(["episodes.read"]), ["acute", "untriaged"]);
});

test("triage summary counts known levels, unknown codes and untriaged patients", () => {
  const items = [{ id: "a" }, { id: "b" }, { id: "c" }, { id: "d" }];
  const summary = triageSummary(items, { a: { level_code: "ATS1" }, b: { level_code: "ATS3" }, c: { level_code: "XYZ" } });
  assert.equal(summary.counts.ATS1, 1);
  assert.equal(summary.counts.ATS3, 1);
  assert.equal(summary.counts.HITAM, 0);
  assert.equal(summary.other, 1);
  assert.equal(summary.untriaged, 1);
});

test("triage summary ignores triage entries for patients not on the list", () => {
  const summary = triageSummary([{ id: "a" }], { a: { level_code: "KUNING" }, z: { level_code: "MERAH" } });
  assert.equal(summary.counts.KUNING, 1);
  assert.equal(summary.counts.MERAH, 0);
  assert.equal(summary.untriaged, 0);
});
