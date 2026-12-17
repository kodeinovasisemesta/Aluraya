export type ProcurementPayment = {
  id: string; status: "submitted" | "approved"; reference: string; amount: string;
  account_code: string; cash_account_id: string; method: "bank" | "cash"; statement_id: string | null;
  matched: boolean; source_id: string | null; entry_id: string | null;
};

export type ProcurementReturn = {
  id: string; receipt_id: string; reference: string; status: "submitted" | "approved"; quantity: string; amount: string;
  movement_id: string | null; valuation_status: "submitted" | "approved" | "returned" | null;
  valuation_source_id: string | null; valuation_entry_id: string | null;
  credit_reference: string | null; credit_status: "submitted" | "approved" | null;
  credit_source_id: string | null; credit_entry_id: string | null;
};

export type Delivery = {
  request_number?: string; center_code?: string; requisition_id?: string; returns: ProcurementReturn[];
  receipt_id: string; receipt_number: string; po_id: string; po_number: string;
  supplier_name: string; supplier_code: string; item_code: string; item_name: string;
  kind: "inventory" | "asset"; batch_code: string; serial_number?: string; location_code: string;
  quantity: string; unit_price: string; amount: string; occurred_at: string;
  recognition_status: "pending" | "submitted" | "approved" | "returned"; asset_code?: string;
  receipt_source_id?: string; receipt_entry_id?: string; invoice_source_id?: string; invoice_entry_id?: string;
  invoice_id?: string; invoice_status?: "submitted" | "approved"; invoice_reference?: string; invoice_amount?: string;
  outstanding?: string; payments: ProcurementPayment[];
};

export function paymentMatched(payment: ProcurementPayment) {
  return payment.status === "approved" && payment.matched === true &&
    (payment.method === "bank" ? !!payment.statement_id : payment.method === "cash" && !payment.statement_id);
}

// Keep the three decisions distinct. Paying an invoice does not prove that
// the bank evidence is valid or that every source was posted to the ledger.
export function procurementStep(row: Delivery) {
  if (row.recognition_status !== "approved") {
    if (row.recognition_status === "submitted") return row.kind === "asset" ? "Periksa kartu aset" : "Periksa valuasi";
    return row.kind === "asset" ? "Buat kartu aset" : "Nilai persediaan";
  }
  if (!row.invoice_id) return "Siapkan faktur";
  if (row.invoice_status !== "approved") return "Periksa faktur";
  const returns = row.returns ?? [];
  if (returns.some(r => r.status !== "approved")) return "Periksa retur gudang";
  if (returns.some(r => r.valuation_status !== "approved")) return "Valuasi retur";
  if (returns.some(r => !r.credit_status)) return "Ajukan nota kredit";
  if (returns.some(r => r.credit_status !== "approved")) return "Periksa nota kredit";
  if (row.payments.some(p => p.status === "submitted")) return "Periksa pembayaran";
  if (row.payments.some(p => !paymentMatched(p))) return "Periksa bukti pembayaran";
  if (!row.outstanding || !/^0(?:\.0{1,4})?$/.test(row.outstanding) || (!row.payments.length && !returns.length)) return "Catat pembayaran";
  if (returns.some(r => !r.valuation_entry_id || !r.credit_entry_id)) return "Lengkapi pembukuan";
  if (!row.receipt_entry_id || !row.invoice_entry_id || row.payments.some(p => !p.entry_id)) return "Lengkapi pembukuan";
  return "Selesai";
}
