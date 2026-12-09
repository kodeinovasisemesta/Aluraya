import assert from "node:assert/strict";
import test from "node:test";
import { diagnosticCaseHref } from "../src/features/emr/diagnostic-task-link.ts";

const id = "01234567-89ab-cdef-0123-456789abcdef";
const read = ["emr.read", "diagnostics.read"];
const task = (kind = "lab", overrides = {}) => ({ kind, status: "accepted", source_domain: `diagnostics.${kind}`, source_key: id, ...overrides });

test("accepted, started, completed or cancelled diagnostics tasks link to their owning case", () => {
  for (const kind of ["lab", "radiology"]) for (const status of ["accepted", "started", "completed", "cancelled"]) {
    assert.equal(diagnosticCaseHref(task(kind, { status }), read), `/diagnostics/cases/${id}?kind=${kind}&tab=cases`);
  }
});

test("missing permission, pending task, wrong domain or unsafe IDs never produce a case link", () => {
  assert.equal(diagnosticCaseHref(task(), ["emr.read"]), null);
  for (const overrides of [
    { status: "pending" }, { status: "unknown" }, { source_domain: "diagnostics.radiology" },
    { source_domain: "pharmacy.dispensing" }, { source_key: "" },
    { source_key: "../../billing" }, { source_key: `${id}?unexpected=1` }, { source_key: undefined },
  ]) assert.equal(diagnosticCaseHref(task("lab", overrides), read), null);
  assert.equal(diagnosticCaseHref(task("prescription"), read), null);
});
