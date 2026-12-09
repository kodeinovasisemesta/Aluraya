const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

export function intentChargeHref(sourceType: string, sourceID: string, permissions: readonly string[]): string | null {
  return permissions.includes("revenue.read") && ["charge", "reversal"].includes(sourceType) && uuid.test(sourceID)
    ? `/revenue/charges/${sourceID}` : null;
}

export function settlementInvoiceHref(invoiceID: string | null | undefined, permissions: readonly string[]): string | null {
  return permissions.includes("billing.read") && uuid.test(invoiceID ?? "")
    ? `/billing/invoices/${invoiceID}` : null;
}
