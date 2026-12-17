import { test } from "node:test";
import assert from "node:assert/strict";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";
import {
  balanceIssue, controlActions, difference, movementQuantity, maxQuantity, proofFields, transferActions,
} from "../src/features/supply/warehouse.ts";

const maker = ["supply.read", "supply.write"];
const reviewer = ["supply.read", "supply.review"];
const admin = [...maker, "supply.review"];
const id = "0af51409-6f87-48a9-a35b-b57728471960";
const today = "2026-12-17";
const row = {
  item_kind: "consumable", batch_status: "released", expires_on: "2026-12-25",
  on_hand: "8.0001", reserved: "1.0002", available: "6.9999", blocked: false,
};

test("warehouse proxy restricts stage actions to their document and UUID", () => {
  const routes = {
    transfers: ["dispatch", "reject", "receive", "return"],
    counts: ["submit", "cancel", "approve", "reject", "history"],
    disposals: ["cancel", "approve", "reject", "history"],
  };
  for (const [kind, actions] of Object.entries(routes)) {
    const path = ["supply", kind];
    assert.equal(permittedPath(path), true);
    assert.equal(permittedPath([...path, id]), false);
    for (const verb of [...new Set(Object.values(routes).flat()), "edit", "delete", ""]) {
      assert.equal(permittedPath([...path, id, verb]), actions.includes(verb));
      assert.equal(permittedPath([...path, "invalid", verb]), false);
      assert.equal(permittedPath([...path, id, verb, "extra"]), false);
    }
  }
});

test("only another operator can dispatch, receive, or return a transfer", () => {
  const request = { status: "requested", requested_by: "unit", can_dispatch: true, can_reject: true };
  assert.deepEqual(transferActions(request, admin, "unit"), []);
  assert.deepEqual(transferActions(request, maker, "other"), []);
  assert.deepEqual(transferActions(request, reviewer, "other"), ["dispatch", "reject"]);
  assert.deepEqual(transferActions({ ...request, can_dispatch: false }, reviewer, "other"), ["reject"]);
  const sent = { ...request, dispatched_by: "other", status: "in_transit", can_receive: true, can_return: true };
  assert.deepEqual(transferActions(sent, admin, "other"), []);
  assert.deepEqual(transferActions(sent, reviewer, "unit"), []);
  assert.deepEqual(transferActions(sent, maker, "unit"), ["receive", "return"]);
  assert.deepEqual(transferActions({ ...sent, can_receive: false }, maker, "unit"), ["return"]);
  for (const status of ["received", "returned", "rejected", "unknown"]) {
    assert.deepEqual(transferActions({ ...sent, status }, admin, "unit"), []);
  }
});

test("count cutoff and pending decisions enforce actor separation, stale balance and reservation floor", () => {
  const cutoff = { created_by: "counter", status: "cutoff", stale: false };
  assert.deepEqual(controlActions(cutoff, maker, "counter"), ["submit", "cancel"]);
  assert.deepEqual(controlActions(cutoff, maker, "other"), []);
  assert.deepEqual(controlActions(cutoff, reviewer, "other"), ["reject"]);
  assert.deepEqual(controlActions({ ...cutoff, stale: true }, maker, "counter"), ["cancel"]);
  const pending = { ...cutoff, status: "pending", reserved_quantity: "5", counted_quantity: "5.0000" };
  assert.deepEqual(controlActions(pending, admin, "counter"), ["cancel"]);
  assert.deepEqual(controlActions(pending, [], "other"), []);
  assert.deepEqual(controlActions(pending, ["supply.review"], "other"), []);
  assert.deepEqual(controlActions(pending, reviewer, "other"), ["approve", "reject"]);
  assert.deepEqual(controlActions({ ...pending, stale: true }, reviewer, "other"), ["reject"]);
  assert.deepEqual(controlActions({ ...pending, counted_quantity: "4.9999" }, reviewer, "other"), ["reject"]);
  for (const status of ["approved", "cancelled", "rejected"]) {
    assert.deepEqual(controlActions({ ...pending, status }, admin, "other"), []);
  }
});

test("disposal preserves reserved stock and accepts only recalled, quarantined or expired consumables", () => {
  const recalled = { ...row, batch_status: "recalled", available: "0", blocked: true };
  assert.equal(maxQuantity("disposals", recalled), "6.9999");
  assert.equal(balanceIssue("disposals", recalled, today), "");
  assert.equal(balanceIssue("disposals", { ...row, batch_status: "quarantine" }, today), "");
  assert.equal(balanceIssue("disposals", { ...row, expires_on: "2026-12-16" }, today), "");
  assert.ok(balanceIssue("disposals", { ...row, expires_on: today }, today));
  assert.ok(balanceIssue("disposals", { ...recalled, item_kind: "drug" }, today));
  assert.ok(balanceIssue("disposals", { ...recalled, reserved: recalled.on_hand }, today));
  assert.ok(balanceIssue("transfers", recalled, today));
  assert.ok(balanceIssue("counts", { ...row, asset_purchase: true }, today));
  assert.equal(movementQuantity("disposals", recalled, "6.9999"), "6.9999");
  assert.throws(() => movementQuantity("disposals", recalled, "7"));
});

test("warehouse calculations preserve precision, enforce serial units and validate evidence", () => {
  assert.equal(difference("9999999999999999.9999", "9999999999999999.9998"), "0.0001");
  assert.equal(difference("0", "0.001"), "-0.001");
  assert.equal(difference("1.0000", "1"), "0");
  assert.equal(movementQuantity("transfers", { ...row, serial_number: "SN01" }, "1.00"), "1.00");
  assert.throws(() => movementQuantity("transfers", { ...row, serial_number: "SN01" }, "0.5"));
  for (const input of ["7", "0", "-1", "0.00001", "1e1", "1,5"]) assert.throws(() => movementQuantity("transfers", row, input));
  const data = new FormData();
  data.set("evidence_ref", "  ");
  data.set("reason", "Inventarisasi unit");
  assert.throws(() => proofFields(data));
  data.set("evidence_ref", " REF-01 ");
  assert.deepEqual(proofFields(data), { reason: "Inventarisasi unit", evidence_ref: "REF-01" });
});
