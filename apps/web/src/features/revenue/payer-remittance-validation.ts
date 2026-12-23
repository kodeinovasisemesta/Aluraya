export type Statement = {
  id: string;
  version: number;
  reference: string;
  booked_date: string;
  direction: string;
  status: string;
  binding_kind: string;
  amount: string;
  transfer_status?: "submitted" | "confirmed";
};
export type Allocation = { invoice_number: string; amount: string };
export type Check = {
  line: number;
  amount: string;
  available?: string;
  reserved?: string;
  claim_status?: string;
  claim_remaining?: string;
  status: string;
};
export type Preview = {
  items: Check[];
  matches: boolean;
  total: string;
  statement_amount: string;
  difference: string;
  overpayment?: string;
};
export type Submission = {
  statement_id: string;
  version: number;
  guarantor_code: string;
  items: Allocation[];
  overpayment_account_id?: string;
};
export type Batch = {
  id: string;
  statement_id: string;
  statement_reference: string;
  booked_date: string;
  received_at: string;
  guarantor_code: string;
  evidence_ref: string;
  amount: string;
  created_by: string;
  created_at: string;
  status: "submitted" | "confirmed" | "rejected";
  version: number;
  overpayment?: string;
  overpayment_account_code?: string;
  overpayment_account_name?: string;
  overpayment_settlement_id?: string;
  reviewed_by?: string;
  reviewed_at?: string;
  review_ref?: string;
  items: (Allocation & { receipt_number?: string; settlement_id?: string; receipt_id?: string; invoice_id?: string })[];
};

export const batchLabels = {
  submitted: "Menunggu pemeriksaan",
  confirmed: "Penerimaan dikonfirmasi",
  rejected: "Ditolak"
};

export function isTransferStatement(row: Statement) {
  return row.direction === "in" && row.status === "approved" && row.binding_kind === "none" && !row.transfer_status;
}

export function canReviewTransfer(batch: Batch, actor: string, permissions: readonly string[]) {
  return (
    !!actor &&
    !!batch.created_by &&
    actor !== batch.created_by &&
    batch.status === "submitted" &&
    permissions.includes("finance.read") &&
    permissions.includes("finance.review")
  );
}

// Compare whole IDR without rounding numeric(20,4) values through Number.
function whole(value: string): bigint | null {
  return typeof value === "string" && /^\d{1,16}(?:\.0{1,4})?$/.test(value) ? BigInt(value.split(".")[0]) : null;
}

/** Bagian mutasi yang dicatat sebagai titipan penjamin; "0" bila tidak ada. */
export const heldAmount = (row: { overpayment?: string }) => whole(row.overpayment ?? "0")?.toString() ?? "0";

// The invoices and the held money together must equal the bank statement.
function validAllocations(amount: string, rows: Allocation[], overpayment = "0") {
  const held = whole(overpayment);
  if (held === null || !Array.isArray(rows) || rows.length < (held > 0n ? 1 : 2) || rows.length > 50) return false;
  const numbers = new Set<string>();
  let total = 0n;
  for (const row of rows) {
    const number = typeof row?.invoice_number === "string" ? row.invoice_number.trim().toUpperCase() : "";
    const value = whole(row?.amount);
    if (!number || numbers.has(number) || !value) return false;
    numbers.add(number);
    total += value;
  }
  return total > 0n && total + held === whole(amount);
}

export function matchesPreview(preview: Preview, amount: string, rows: Allocation[]) {
  const held = whole(preview.overpayment ?? "0");
  return (
    preview.matches === true &&
    held !== null &&
    validAllocations(amount, rows, preview.overpayment) &&
    whole(preview.statement_amount) === whole(amount) &&
    whole(preview.total) === (whole(amount) ?? 0n) - held &&
    whole(preview.difference) === held &&
    Array.isArray(preview.items) &&
    preview.items.length === rows.length &&
    preview.items.every(
      (item, i) =>
        item?.line === i + 1 && item.status === "within_limit" && whole(item.amount) === whole(rows[i].amount)
    )
  );
}

export function validBatch(batch: Batch) {
  if (
    !batch?.id ||
    !batch.created_by ||
    !batch.statement_id ||
    !batch.statement_reference ||
    !Object.hasOwn(batchLabels, batch.status) ||
    !Number.isSafeInteger(batch.version) ||
    batch.version <= 0 ||
    !validAllocations(batch.amount, batch.items, batch.overpayment)
  )
    return false;
  if (batch.status !== "confirmed") return true;
  const receipts = batch.items.map(row => row.receipt_number);
  return (
    receipts.every(number => typeof number === "string" && !!number.trim()) &&
    new Set(receipts).size === receipts.length
  );
}
