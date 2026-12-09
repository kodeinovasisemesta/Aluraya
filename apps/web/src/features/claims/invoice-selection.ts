import type { InvoiceContext, Patient } from "../billing/types";

/** Do not carry an earlier selection across an invoice, identity, or version change. */
export function invoiceSelectionMatches(context: InvoiceContext | null, invoiceID: string, patient: Patient | null): boolean {
  return !!context && context.item.id === invoiceID && (!patient ||
    (context.patient.canonical.id === patient.id && context.patient.canonical.version === patient.version));
}
