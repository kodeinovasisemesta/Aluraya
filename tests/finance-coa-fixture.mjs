// Synthetic COA only. Exercise the same maker/reviewer path as the mapping.
import assert from "node:assert/strict";

export async function ensureAccount({ call, item, maker, checker }, code, category = "asset", normal_balance = "debit") {
  const rows = await call("GET", `finance/accounts?q=${encodeURIComponent(code)}`, maker);
  let account = rows.items.find(row => row.code === code);
  if (!account) {
    account = await item("POST", "finance/accounts", maker, { code, name: `Synthetic ${code}`, category, normal_balance }, 201);
    account = await item("POST", `finance/accounts/${account.id}/submit`, maker, { version: account.version });
    account = await item("POST", `finance/accounts/${account.id}/approve`, checker, { version: account.version });
  }
  assert.deepEqual([account.status, account.category, account.normal_balance], ["active", category, normal_balance], code);
  return account;
}

export async function ensureMappingAccounts(context, mapping) {
  const accounts = new Map();
  for (const [field, category, side] of [
    ["patient_ar_account", "asset", "debit"], ["payer_ar_account", "asset", "debit"],
    ["unbilled_revenue_account", "revenue", "credit"], ["cash_account", "asset", "debit"],
    ["bank_account", "asset", "debit"], ["deposit_liability_account", "liability", "credit"],
    ["discount_account", "expense", "debit"],
  ]) {
    const code = mapping[field];
    if (code) accounts.set(code.toLowerCase(), await ensureAccount(context, code, category, side));
  }
  return accounts;
}
