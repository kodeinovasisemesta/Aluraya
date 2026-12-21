const tabs = [
  ["sources", "Sumber & paket"],
  ["pending-procedures", "Tindakan tertunda"],
  ["invoices", "Invoice & piutang"],
  ["inpatient", "Tagihan rawat inap"],
  ["packages", "Review paket"],
  ["shifts", "Shift kas"],
  ["payments", "Pembayaran"],
  ["deposits", "Deposit"],
  ["returns", "Retur farmasi"],
  ["adjustments", "Review koreksi"],
  ["refunds", "Refund"],
  ["reconciliation", "Rekonsiliasi"],
  ["finance", "Finance"]
] as const;
export type BillingTab = (typeof tabs)[number][0];

// Dedicated operators keep their existing read-only worklists. An individual
// account can have fewer grants than its role, including no lookup permission.
const worklists = new Map<string, readonly BillingTab[]>([
  ["billing_viewer", ["invoices", "inpatient", "returns", "adjustments"]],
  ["billing_return_maker", ["invoices", "returns", "adjustments"]],
  ["billing_return_reviewer", ["invoices", "returns", "adjustments"]],
  ["billing_cashier", ["invoices", "inpatient", "shifts", "payments"]],
  ["billing_shift_reviewer", ["invoices", "shifts", "payments"]],
  ["billing_invoice_officer", ["invoices", "inpatient", "sources"]],
  ["billing_invoice_void_reviewer", ["invoices", "adjustments"]]
]);

export function billingAccess(role: string, permissions: readonly string[]) {
  const read = permissions.includes("billing.read");
  const invoiceOfficer = read && role === "billing_invoice_officer" && permissions.includes("billing.invoice.write");
  const cashierLookup = read && role === "billing_cashier" && permissions.includes("billing.cashier.write");
  const assigned = worklists.get(role);
  const visible = tabs.filter(([key]) => {
    if (!read) return false;
    if (key === "pending-procedures") return permissions.includes("billing.procedure.charge");
    if (key === "finance") return permissions.includes("finance.read");
    if (assigned && !assigned.includes(key)) return false;
    if (key === "sources") {
      // The full form searches MPI directly. Invoice officers use a separate scoped lookup.
      return invoiceOfficer || (!assigned && permissions.includes("billing.write") && permissions.includes("mpi.read"));
    }
    return true;
  });
  return { visible, invoiceOfficer, cashierLookup };
}
