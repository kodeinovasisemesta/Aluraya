// Central navigation policy for scoped staff roles. Server permissions remain
// authoritative; these helpers only choose appropriate UI destinations.
const financeRoles = new Set(["finance_viewer", "finance_maker", "finance_reviewer"]);
const billingRoles = new Set(["billing_viewer", "billing_return_maker", "billing_return_reviewer", "billing_cashier", "billing_shift_reviewer", "billing_invoice_officer", "billing_invoice_void_reviewer"]);

export function isFinanceRole(role: string): boolean { return financeRoles.has(role); }
export function isBillingRole(role: string): boolean { return billingRoles.has(role); }
export function roleHome(role: string): string { return isFinanceRole(role) ? "/revenue/accounting" : isBillingRole(role) ? "/billing" : "/workspace"; }
export function roleLabel(role: string): string {
  const labels: Record<string, string> = { finance_viewer: "Peninjau Finance", finance_maker: "Petugas Finance", finance_reviewer: "Reviewer Finance" };
  return labels[role] ?? role;
}
