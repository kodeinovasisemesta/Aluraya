import assert from "node:assert/strict";
import test from "node:test";
import { registerHooks } from "node:module";

// Native Node tests do not use Next's @/ resolver. Load the real permission
// helper for this import only, without changing the application or mocking it.
const aliases = registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === "@/lib/diagnostic-access") {
      return nextResolve(new URL("../src/lib/diagnostic-access.ts", import.meta.url).href, context);
    }
    return nextResolve(specifier, context);
  },
});
const { diagnosticCaseHref } = await import("../src/features/emr/diagnostic-task-link.ts");
aliases.deregister();

const id = "01234567-89ab-cdef-0123-456789abcdef";
const read = ["emr.read", "diagnostics.read"];
const task = (kind = "lab", overrides = {}) => ({ kind, status: "accepted", source_domain: `diagnostics.${kind}`, source_key: id, ...overrides });

test("accepted, started, completed or cancelled diagnostics tasks link to their owning case", () => {
  for (const kind of ["lab", "radiology"]) for (const status of ["accepted", "started", "completed", "cancelled"]) {
    assert.equal(diagnosticCaseHref(task(kind, { status }), read), `/diagnostics/cases/${id}?kind=${kind}&tab=cases`);
  }
});

test("a modality-specific grant opens only its own cases, even with unrelated write or review grants", () => {
  for (const [kind, other] of [["lab", "radiology"], ["radiology", "lab"]]) {
    const permissions = ["emr.read", `${kind}.read`, `${other}.write`, `${other}.review`];
    assert.equal(diagnosticCaseHref(task(kind), permissions), `/diagnostics/cases/${id}?kind=${kind}&tab=cases`);
    assert.equal(diagnosticCaseHref(task(other), permissions), null);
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
