import { test } from "node:test";
import assert from "node:assert/strict";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";
import { permissionLabel } from "../src/lib/permission-catalog.ts";
import { roleHome, roleLabel } from "../src/lib/role-navigation.ts";
import { lastPeriod, payPreview, payRequest, peopleAccess, shiftTimes, wibInput } from "../src/features/people/operations.ts";

const id = "32b360ad-2023-4be4-8b3f-037ddffe1e50";
const hours = { staff_id: id, employee_code: "A", open_count: 0, paid_minutes: 480, overtime_minutes: 30 };
const line = { base_pay: "3000000", minute_rate: "100", overtime_rate: "200", service_fee: "30000", service_ref: "REC-01", deductions: "20000" };

test("Roster and salary menus require the appropriate read grant and role", () => {
  const permissions = ["people.attendance.read", "people.payroll.read"];
  for (const role of ["hr_maker", "hr_reviewer", "payroll_maker", "payroll_reviewer"]) {
    assert.equal(roleHome(role), role.startsWith("hr") ? "/people/attendance" : "/people/payroll");
    assert.notEqual(role, roleLabel(role));
    assert.equal(peopleAccess(role, permissions, "attendance"), true);
    assert.equal(peopleAccess(role, permissions, "payroll"), role.startsWith("payroll"));
    assert.equal(peopleAccess(role, ["people.read"], "attendance"), false);
    assert.equal(peopleAccess(role, ["people.payroll.write"], "payroll"), false);
  }
  for (const role of ["admin", "finance_maker", "clinician", "manajemen"]) {
    assert.equal(peopleAccess(role, permissions, "payroll"), false);
  }
  for (const grant of permissions) assert.notEqual(permissionLabel(grant), grant);
});

test("Proxy permits only known payroll and shift actions for valid UUIDs", () => {
  for (const route of ["people/attendance-assignments", "people/shifts", "people/payroll-runs", "people/payroll-runs/inputs",
    "people/payroll-runs/" + id, "finance/payroll",
    ...["record", "approve", "reject", "history"].map(a => "people/shifts/" + id + "/" + a),
    ...["approve", "return"].map(a => "people/payroll-runs/" + id + "/" + a),
    ...["funds", "accrue", "pay", "approve", "return"].map(a => "finance/payroll/" + id + "/" + a)]) {
    assert.equal(permittedPath(route.split("/")), true, route);
  }
  for (const route of ["people/shifts/id/approve", "people/payroll-runs/inputs/approve", "people/payroll-runs/" + id + "/pay",
    "people/payroll-runs/" + id + "/approve/other", "people/attendance-assignments/" + id, "people/shifts/" + id + "/delete",
    "finance/payroll/id/pay", "finance/payroll/" + id + "/slips", "finance/payroll/" + id + "/funds/other"]) {
    assert.equal(permittedPath(route.split("/")), false, route);
  }
});

test("Payroll months, overnight shifts and actual hours use WIB independently of the computer timezone", () => {
  assert.equal(lastPeriod(new Date("2027-01-31T17:00:00Z")), "2027-01");
  assert.equal(lastPeriod(new Date("2027-01-31T16:59:59Z")), "2026-12");
  const [starts_at, ends_at] = shiftTimes("2026-10-31T23:00", "2026-11-01T07:00");
  assert.equal(starts_at, "2026-10-31T16:00:00.000Z");
  assert.equal(wibInput(ends_at), "2026-11-01T07:00");
  assert.throws(() => shiftTimes("2026-11-01T07:00", "2026-11-01T09:00", { starts_at, ends_at }), /beririsan/);
  assert.throws(() => shiftTimes("2026-10-31T23:00", "2026-10-31T07:00"));
  assert.throws(() => shiftTimes("2026-10-31T00:00", "2026-11-01T00:01"));
});

test("Gross and net estimates use exact integer rates and block invalid input", () => {
  assert.deepEqual(payPreview(hours, line), { regular: "48000", overtime: "6000", gross: "3084000", net: "3064000" });
  assert.equal(payPreview({ ...hours, paid_minutes: 0, overtime_minutes: 0 }, line).net, "3010000");
  for (const v of ["-1", "1.2", "", "100,000", "1e5", "9999999999999999"]) {
    assert.throws(() => payPreview(hours, { ...line, base_pay: v }));
  }
  assert.throws(() => payPreview(hours, { ...line, deductions: "3084000" }));
});

test("All staff with approved shifts and distinct service recaps are required, without disclosing names in payroll submissions", () => {
  assert.deepEqual(payRequest([hours], { [id]: line }), [{ staff_id: id, ...line }]);
  assert.throws(() => payRequest([hours, { ...hours, staff_id: "B" }], { [id]: line, B: { ...line, service_ref: "rec-01" } }), /dua kali/);
  assert.throws(() => payRequest([hours], { [id]: { ...line, service_ref: "" } }));
  assert.throws(() => payRequest([hours], { [id]: { ...line, service_fee: "0" } }));
  assert.throws(() => payRequest([hours], {}));
  assert.throws(() => payRequest([{ ...hours, open_count: 1 }], { [id]: line }));
});
