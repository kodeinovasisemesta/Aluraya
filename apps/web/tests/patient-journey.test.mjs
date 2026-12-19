import assert from "node:assert/strict";
import { test } from "node:test";
import { canPrepareDemo, nextDemoStep } from "../src/features/frontdesk/daily-demo.ts";
import { billingIndicator, careItemsIndicator, careItemsSummary, ledgerIndicator, orderIndicator, paymentIndicator, sourceHref } from "../src/features/frontdesk/journey.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

const a = "11111111-1111-4111-8111-111111111111";
const b = "22222222-2222-4222-8222-222222222222";
const day = "2026-12-16";

test("daily demo controls require a local demo session, the designated admin and all required permissions", () => {
  const session = { local_demo_password_only: true, user: { role: "admin", email: "admin.test@aluraya.local" },
    permissions: ["frontdesk.read", "frontdesk.schedule.write", "frontdesk.write", "care.assign", "care.read", "emr.read",
      "mpi.read", "billing.read", "finance.read", "supply.read", "revenue.read"] };
  assert.ok(canPrepareDemo(session));
  for (const flag of [undefined, false, "true"]) assert.equal(canPrepareDemo({ ...session, local_demo_password_only: flag }), false);
  for (const user of [{ ...session.user, email: "reviewer.test@aluraya.local" }, { ...session.user, role: "pendaftaran" }]) {
    assert.equal(canPrepareDemo({ ...session, user }), false);
  }
  for (const key of session.permissions) {
    assert.equal(canPrepareDemo({ ...session, permissions: session.permissions.filter(code => code !== key) }), false, key);
  }
  assert.ok(permittedPath(["frontdesk", "daily-demo"]));
  for (const suffix of ["reset", "post", "delete", "..", a]) assert.equal(permittedPath(["frontdesk", "daily-demo", suffix]), false);
});

test("a new simulation uses only today’s patient and schedule, with no MRN in a link", () => {
  const setup = { date: day, schedule_id: a, patient_mrn: "AR-DEMO",
    checks: [{ key: "patient", ready: true }, { key: "schedule", ready: true }, { key: "cashier", ready: false }] };
  const step = nextDemoStep(setup, day);
  assert.deepEqual(step.registration, { date: day, mrn: "AR-DEMO", scheduleID: a });
  assert.equal(step.href, undefined);
  assert.equal(nextDemoStep(setup, "2026-12-17"), null);
  for (const change of [{ patient_mrn: "" }, { schedule_id: "" }, { checks: [] },
    { checks: [{ key: "patient", ready: false }, { key: "schedule", ready: true }] }]) {
    assert.equal(nextDemoStep({ ...setup, ...change }, day), null);
  }
});

test("demo re-entry continues an existing visit before a booking and never falls through from bad identifiers", () => {
  const demo = { date: day, patient_mrn: "AR-DEMO", booking_id: a };
  assert.equal(nextDemoStep(demo, day).href, `/frontdesk/bookings/${a}/check-in`);
  assert.equal(nextDemoStep({ ...demo, encounter_id: b }, day).href, `/frontdesk/encounters/${b}`);
  assert.equal(nextDemoStep({ ...demo, encounter_id: "../" }, day), null);
  assert.equal(nextDemoStep({ ...demo, booking_id: "bad" }, day), null);
});

test("order completion accounts for cancellations and drafts without marking an empty service as complete", () => {
  const row = { total: 3, completed: 1, draft: 0, cancelled: 1 };
  assert.equal(orderIndicator(row).tone, "waiting");
  assert.equal(orderIndicator({ ...row, draft: 1 }).tone, "attention");
  assert.equal(orderIndicator({ ...row, completed: 2 }).tone, "done");
  assert.equal(orderIndicator({ ...row, cancelled: 3, completed: 0 }).tone, "idle");
  assert.equal(orderIndicator({ ...row, total: 0, completed: 0, cancelled: 0 }).tone, "idle");
});

test("billing, receipts and posted journals advance independently", () => {
  const issued = { status: "issued", payment_status: "settled" };
  const row = { invoices: [issued], pending_procedures_count: 1, unbilled_count: 0 };
  assert.equal(billingIndicator(row).tone, "attention");
  assert.equal(billingIndicator({ ...row, pending_procedures_count: 0, unbilled_count: 1 }).tone, "attention");
  assert.deepEqual(billingIndicator({ ...row, pending_procedures_count: 0, pending_care_count: 2 }), { tone: "attention", label: "Tarif belum lengkap" });
  assert.equal(billingIndicator({ ...row, pending_procedures_count: 0, pending_care_count: 0 }).tone, "done");
  assert.equal(paymentIndicator(row.invoices).tone, "done");
  assert.equal(paymentIndicator([issued, { ...issued, payment_status: "partial" }]).tone, "waiting");
  assert.equal(paymentIndicator([{ ...issued, payment_status: "refund_due" }]).tone, "attention");
  assert.equal(paymentIndicator([{ status: "void" }, { status: "draft" }]).tone, "idle");
  const posted = { status: "posted", entry_id: a };
  assert.equal(ledgerIndicator([]).tone, "idle");
  assert.equal(ledgerIndicator([{ status: "posted" }]).tone, "waiting");
  assert.equal(ledgerIndicator([posted, { status: "approved" }]).tone, "waiting");
  assert.equal(ledgerIndicator([posted]).tone, "done");
  assert.equal(ledgerIndicator([{ ...posted, reversal_id: b }]).tone, "attention");
  assert.equal(ledgerIndicator([posted, { status: "reversed", reversal_id: b }]).label, "1 dari 2 dibukukan · 1 dibalik");
});

test("journal links preserve the authorized source and active journal pair", () => {
  const grants = ["finance.read"];
  for (const source_kind of ["intent", "settlement"]) {
    const source = { source_kind, source_id: a };
    const url = `/revenue/accounting?source_kind=${source_kind}&source_id=${a}`;
    assert.equal(sourceHref(source, []), null);
    assert.equal(sourceHref(source, grants), url);
    assert.equal(sourceHref({ ...source, journal_id: b }, grants), url + "&journal_id=" + b);
    for (const mismatch of [{ source_id: "bad" }, { source_kind: "secret" }, { journal_id: "../" }]) {
      assert.equal(sourceHref({ ...source, ...mismatch }, grants), null);
    }
  }
});

test("nurse procedures and consumables flag missing tariffs", () => {
  const row = { procedures: 1, consumables: 2, cancelled: 0, unpriced: 0, items: [] };
  assert.deepEqual(careItemsIndicator(row), { tone: "done", label: "3 tercatat" });
  assert.deepEqual(careItemsIndicator({ ...row, unpriced: 1 }), { tone: "attention", label: "1 tanpa tarif" });
  assert.deepEqual(careItemsIndicator({ ...row, procedures: 0, consumables: 0, cancelled: 2 }), { tone: "idle", label: "Dibatalkan" });
  assert.equal(careItemsSummary(row), "1 tindakan · 2 BHP/alkes");
  assert.equal(careItemsSummary({ ...row, cancelled: 1 }), "1 tindakan · 2 BHP/alkes · 1 dibatalkan");
});
