// Central navigation policy for scoped staff roles. Server permissions remain
// authoritative; these helpers only choose appropriate UI destinations.
const attendanceRoles = new Set(["hr_maker", "hr_reviewer"]);
const payrollRoles = new Set(["payroll_maker", "payroll_reviewer"]);
const financeRoles = new Set(["finance_viewer", "finance_maker", "finance_reviewer", "finance_poster"]);
const equipmentRoles = new Set(["ipsrs_technician", "ipsrs_reviewer"]);
const supplyRoles = new Set(["supply_maker", "supply_reviewer", ...equipmentRoles]);
const billingRoles = new Set(["billing_viewer", "billing_return_maker", "billing_return_reviewer", "billing_cashier", "billing_shift_reviewer", "billing_invoice_officer", "billing_invoice_void_reviewer"]);

export function isFinanceRole(role: string): boolean { return financeRoles.has(role); }
export function isBillingRole(role: string): boolean { return billingRoles.has(role); }
export function isSupplyRole(role: string): boolean { return supplyRoles.has(role); }
export function roleHome(role: string): string {
  if (payrollRoles.has(role)) return "/people/payroll";
  if (attendanceRoles.has(role)) return "/people/attendance";
  if (equipmentRoles.has(role)) return "/supply?tab=equipment";
  if (isSupplyRole(role)) return "/supply?tab=procurement";
  return isFinanceRole(role) ? "/revenue/accounting" : isBillingRole(role) ? "/billing" : "/workspace";
}
export function roleLabel(role: string): string {
  const labels: Record<string, string> = { admin: "Superadmin", clinician: "Tenaga klinis", pendaftaran: "Pendaftaran / Admisi", dokter: "Dokter", perawat: "Perawat / Bidan", apoteker: "Apoteker / Farmasi", laboratorium: "Petugas Laboratorium", radiologi: "Petugas Radiologi", rekam_medis: "Rekam Medis", casemix: "Casemix / Klaim BPJS", gudang: "Gudang / Logistik", ipsrs_technician: "Teknisi IPSRS", ipsrs_reviewer: "Pemeriksa IPSRS", hr_maker: "Petugas SDM", hr_reviewer: "Pemeriksa SDM", payroll_maker: "Petugas penggajian", payroll_reviewer: "Pemeriksa penggajian", supply_maker: "Petugas pengadaan", supply_reviewer: "Pemeriksa pengadaan", manajemen: "Manajemen / Direksi", finance_viewer: "Peninjau keuangan", finance_maker: "Petugas keuangan", finance_reviewer: "Reviewer keuangan", finance_poster: "Petugas pembukuan", billing_viewer: "Peninjau billing", billing_cashier: "Kasir", billing_invoice_officer: "Petugas invoice", billing_shift_reviewer: "Reviewer shift kasir", billing_return_maker: "Petugas retur billing", billing_return_reviewer: "Reviewer retur billing", billing_invoice_void_reviewer: "Reviewer pembatalan invoice" };
  return labels[role] ?? role;
}
