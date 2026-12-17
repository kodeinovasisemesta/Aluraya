// Central navigation policy for scoped staff roles. Server permissions remain
// authoritative; these helpers only choose appropriate UI destinations.
const financeRoles = new Set(["finance_viewer", "finance_maker", "finance_reviewer", "finance_poster"]);
const billingRoles = new Set(["billing_viewer", "billing_return_maker", "billing_return_reviewer", "billing_cashier", "billing_shift_reviewer", "billing_invoice_officer", "billing_invoice_void_reviewer"]);

export function isFinanceRole(role: string): boolean { return financeRoles.has(role); }
export function isBillingRole(role: string): boolean { return billingRoles.has(role); }
export function roleHome(role: string): string { return isFinanceRole(role) ? "/revenue/accounting" : isBillingRole(role) ? "/billing" : "/workspace"; }
export function roleLabel(role: string): string {
  const labels: Record<string, string> = { admin: "Superadmin", clinician: "Tenaga klinis", pendaftaran: "Pendaftaran / Admisi", dokter: "Dokter", perawat: "Perawat / Bidan", apoteker: "Apoteker / Farmasi", laboratorium: "Petugas Laboratorium", radiologi: "Petugas Radiologi", rekam_medis: "Rekam Medis", casemix: "Casemix / Klaim BPJS", gudang: "Gudang / Logistik", manajemen: "Manajemen / Direksi", finance_viewer: "Peninjau keuangan", finance_maker: "Petugas keuangan", finance_reviewer: "Reviewer keuangan", finance_poster: "Petugas pembukuan", billing_viewer: "Peninjau billing", billing_cashier: "Kasir", billing_invoice_officer: "Petugas invoice", billing_shift_reviewer: "Reviewer shift kasir", billing_return_maker: "Petugas retur billing", billing_return_reviewer: "Reviewer retur billing", billing_invoice_void_reviewer: "Reviewer pembatalan invoice" };
  return labels[role] ?? role;
}
