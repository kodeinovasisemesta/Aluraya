import { test } from "node:test";
import assert from "node:assert/strict";
import { isBillingRole, isFinanceRole, isSupplyRole, roleHome, roleLabel } from "../src/lib/role-navigation.ts";

test("Finance roles open only their Finance workspace as default", () => {
  for (const role of ["finance_viewer", "finance_maker", "finance_reviewer", "finance_poster"]) {
    assert.equal(isFinanceRole(role), true);
    assert.equal(isBillingRole(role), false);
    assert.equal(roleHome(role), "/revenue/accounting");
    assert.notEqual(roleLabel(role), role);
  }
  for (const role of ["admin", "clinician", "viewer", "unknown"]) {
    assert.equal(isFinanceRole(role), false);
    assert.equal(roleHome(role), "/workspace");
  }
});

test("existing Billing roles retain the Billing destination", () => {
  for (const role of ["billing_viewer", "billing_return_maker", "billing_return_reviewer", "billing_cashier", "billing_shift_reviewer", "billing_invoice_officer", "billing_invoice_void_reviewer"]) {
    assert.equal(isBillingRole(role), true);
    assert.equal(roleHome(role), "/billing");
  }
});

test("procurement roles open Supply without a billing or accounting destination", () => {
  for (const role of ["supply_maker", "supply_reviewer"]) {
    assert.equal(isSupplyRole(role), true);
    assert.equal(isBillingRole(role), false);
    assert.equal(isFinanceRole(role), false);
    assert.equal(roleHome(role), "/supply?tab=procurement");
    assert.notEqual(roleLabel(role), role);
  }
  assert.equal(isSupplyRole("gudang"), false);
  assert.equal(roleHome("gudang"), "/workspace");
});

test("IPSRS roles open the equipment register", () => {
  for (const role of ["ipsrs_technician", "ipsrs_reviewer"]) {
    assert.equal(isSupplyRole(role), true);
    assert.match(roleLabel(role), /IPSRS/);
    assert.equal(roleHome(role), "/supply?tab=equipment");
  }
});
