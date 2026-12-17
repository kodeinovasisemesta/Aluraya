export const supplierKinds = {
  supplier_credit: "Nota kredit pemasok", supplier_invoice: "Faktur pemasok", supplier_payment: "Pembayaran pemasok", price_correction: "Koreksi harga perolehan",
} as const;
export const supplierStatuses = {
  submitted: "Menunggu pemeriksaan", approved: "Disetujui", returned: "Dikembalikan",
} as const;

export type Kind = keyof typeof supplierKinds;
export type PurchaseInfo = {
  po_number?: string; receipt_number?: string; purchase_kind?: "inventory" | "asset"; unit_price?: string;
};
export type Receipt = PurchaseInfo & {
  supplier_code?: string; supplier_name?: string;
  movement_id: string; item_code: string; item_name: string; batch_code: string; location_code: string; delta: string;
  amount: string; inventory_account: string; clearing_account: string; occurred_at: string; can_correct: boolean;
};
export type Fund = {
  cash_account_id: string; code: string; name: string; kind: "cash" | "bank"; coa_code: string; cutoff_at: string;
  statement_id?: string; reference?: string; booked_date?: string; amount?: string;
};
export type CreditCandidate = {
  return_id: string; reference: string; receipt_id: string; receipt_number: string; po_number: string;
  invoice_reference: string; supplier_name: string; item_name: string; batch_code: string;
  quantity: string; amount: string; payable_account: string; clearing_account: string; occurred_at: string;
};
export type SupplierDocument = {
  return_id?: string; return_reference?: string; return_receipt_id?: string;
  id: string; kind: Kind; status: keyof typeof supplierStatuses; version: number; amount: string;
  reference: string; supplier_code: string; supplier_name: string; invoice_date?: string; due_date?: string;
  invoice_id?: string; invoice_reference?: string; movement_ids: string[]; previous_amount?: string; corrected_amount?: string;
  cash_account_id?: string; cash_account_code?: string; statement_id?: string; debit_account: string; credit_account: string;
  evidence_ref: string; review_ref?: string; mine: boolean; occurred_at: string; created_at: string; reviewed_at?: string;
  settlement_id?: string; journal_status?: string; outstanding: string; available: string;
  receipts: (Pick<Receipt, "movement_id" | "item_code" | "batch_code" | "amount"> & PurchaseInfo & { quantity?: string })[];
};
export type Draft = {
  credit?: CreditCandidate; creditedAt?: string; receiptID?: string;
  kind: Kind; reference: string; amount: string; evidence: string; receipts: Receipt[];
  supplierCode: string; supplierName: string; invoiceDate: string; dueDate: string; payable: string;
  invoice?: SupplierDocument; fund?: Fund; paidAt: string;
};

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const referencePattern = /^[a-z0-9][a-z0-9._/-]{0,63}$/i;
const bankPattern = /^[A-Za-z0-9_.-]{1,64}$/;

export function supplierDocumentHref(reference: string) {
  return "/revenue/accounting?tab=supplier-documents" + (referencePattern.test(reference) || bankPattern.test(reference)
    ? "&reference=" + encodeURIComponent(reference) : "");
}

// Monetary inputs and totals stay in ten-thousandths of a rupiah.
function units(value: string): bigint {
  if (!/^(?:0|[1-9]\d{0,15})(?:\.\d{1,4})?$/.test(value)) throw new Error("Periksa nominal rupiah. Gunakan titik untuk maksimal empat angka desimal.");
  const [whole, fraction = ""] = value.split(".");
  return BigInt(whole + fraction.padEnd(4, "0"));
}

function decimal(amount: bigint) {
  const text = (amount < 0n ? -amount : amount).toString().padStart(5, "0");
  return (amount < 0n ? "-" : "") + text.slice(0, -4) + "." + text.slice(-4);
}

export function receiptTotal(rows: Receipt[]) {
  return decimal(rows.reduce((total, row) => total + units(row.amount), 0n));
}

export function difference(after: string, before: string) {
  try { return decimal(units(after) - units(before)); } catch { return ""; }
}

export function canReview(row: SupplierDocument, permissions: readonly string[], mfa: boolean) {
  return mfa && permissions.includes("finance.read") && permissions.includes("finance.review") && row.status === "submitted" &&
    row.version === 1 && row.mine === false && uuid.test(row.id) && Object.hasOwn(supplierKinds, row.kind);
}

export function canPay(row: SupplierDocument) {
  return row.kind === "supplier_invoice" && row.status === "approved" && uuid.test(row.id) && !!row.invoice_date &&
    !!row.available && !!difference(row.available, "0") && /[1-9]/.test(row.available);
}

export function evidenceRef(input: string) {
  const ref = input.trim();
  if (/[\x00\r\n]/.test(ref) || [...ref].length < 10 || [...ref].length > 200) {
    throw new Error("Isi referensi atau alasan sepanjang 10–200 karakter dalam satu baris.");
  }
  return ref;
}

export function wibToday(now = Date.now()) {
  return new Date(now + 7 * 3600000).toISOString().slice(0, 10);
}

function validDate(text: string) {
  const date = new Date(text + "T00:00:00Z");
  return /^\d{4}-\d{2}-\d{2}$/.test(text) && Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === text;
}

export function paymentTime(value: string, invoiceDate: string, fund: Fund, now: number) {
  const date = value.slice(0, 10);
  const time = Date.parse(value + "+07:00");
  if (!validDate(date) || !/T(?:[01]\d|2[0-3]):[0-5]\d(?::[0-5]\d(?:\.\d{1,3})?)?$/.test(value.slice(10)) ||
      !Number.isFinite(time) || !validDate(invoiceDate) || date < invoiceDate || time > now ||
      !Number.isFinite(Date.parse(fund.cutoff_at)) || time < Date.parse(fund.cutoff_at)) {
    throw new Error("Periksa waktu pembayaran WIB terhadap tanggal faktur, batas saldo awal dan waktu saat ini.");
  }
  if (fund.kind === "bank" && date !== fund.booked_date) throw new Error("Tanggal pembayaran WIB harus sesuai tanggal mutasi bank.");
  return new Date(time).toISOString();
}

export function sameSupplier(a: Receipt, b: Receipt) {
  return Boolean(a.po_number) === Boolean(b.po_number) && (!a.po_number ||
    (!!a.supplier_code && !!a.supplier_name && a.supplier_code === b.supplier_code && a.supplier_name === b.supplier_name));
}

export function supplierInput(draft: Draft, now = Date.now()) {
  const { kind, receipts, invoice, fund } = draft;
  const bank = kind === "supplier_payment" && fund?.kind === "bank";
  const reference = bank ? fund.reference ?? "" : draft.reference.trim();
  const amount = units(bank ? fund.amount ?? "" : draft.amount.trim());
  if (amount <= 0n) throw new Error("Isi nominal lebih besar dari nol.");
  if (!(bank ? bankPattern : referencePattern).test(reference)) throw new Error("Gunakan nomor bukti 1–64 karakter yang diawali huruf atau angka. Tanda yang diizinkan adalah titik, garis bawah, garis miring dan tanda hubung.");
  const common = { kind, reference, amount: decimal(amount), evidence_ref: evidenceRef(draft.evidence) };

  if (kind === "supplier_credit") {
    const row = draft.credit;
    if (!row || !uuid.test(row.return_id) || receipts.length || invoice || fund ||
        (draft.receiptID && draft.receiptID !== row.receipt_id)) throw new Error("Pilih retur yang sudah dinilai.");
    if (units(row.amount) !== amount) throw new Error("Nominal nota kredit harus sama dengan nilai retur.");
    const when = draft.creditedAt ?? "";
    const time = Date.parse(when + "+07:00");
    if (!validDate(when.slice(0, 10)) || !/^T(?:[01]\d|2[0-3]):[0-5]\d(?::[0-5]\d)?$/.test(when.slice(10)) ||
        !Number.isFinite(time) || !Number.isFinite(Date.parse(row.occurred_at)) ||
        time < Date.parse(row.occurred_at) || time > now) {
      throw new Error("Waktu nota kredit harus antara waktu retur dan saat ini (WIB).");
    }
    return { ...common, return_id: row.return_id, credited_at: new Date(time).toISOString() };
  }
  if (kind === "supplier_payment") {
    if (!invoice || !canPay(invoice) || amount > units(invoice.available)) throw new Error("Jumlah pembayaran melebihi sisa yang dapat dibayar.");
    if (!fund || !uuid.test(fund.cash_account_id) || (bank && !uuid.test(fund.statement_id ?? "")) ||
        (!bank && (fund.kind !== "cash" || fund.statement_id))) throw new Error("Pilih kas atau mutasi bank yang valid.");
    return { ...common, invoice_id: invoice.id, cash_account_id: fund.cash_account_id,
      ...(bank ? { statement_id: fund.statement_id } : {}),
      paid_at: paymentTime(draft.paidAt, invoice.invoice_date!, fund, now) };
  }

  const movement_ids = receipts.map(row => row.movement_id);
  if (!receipts.length || receipts.length > 50 || movement_ids.some(id => !uuid.test(id)) ||
      new Set(movement_ids.map(id => id.toLowerCase())).size !== receipts.length ||
      receipts.some(row => !row.clearing_account || row.clearing_account !== receipts[0].clearing_account || units(row.amount) <= 0n)) {
    throw new Error("Pilih 1–50 penerimaan berbeda dengan akun penampung yang sama.");
  }
  if (kind === "price_correction") {
    if (receipts.length !== 1 || receipts[0].po_number || receipts[0].can_correct !== true) throw new Error("Pilih satu penerimaan yang dapat dikoreksi.");
    if (amount === units(receipts[0].amount)) throw new Error("Nilai koreksi harus berbeda dari nilai semula.");
    return { ...common, movement_ids, previous_amount: receipts[0].amount };
  }

  if (kind !== "supplier_invoice" || decimal(amount) !== receiptTotal(receipts)) throw new Error("Nilai faktur harus sama dengan total penerimaan.");
  const supplier_name = draft.supplierName.trim(), supplier_code = draft.supplierCode.trim();
  if (receipts.some(row => !sameSupplier(receipts[0], row)) ||
      (receipts[0].po_number && (receipts[0].supplier_code !== supplier_code || receipts[0].supplier_name !== supplier_name))) {
    throw new Error("Cocokkan semua penerimaan dengan pemasok PO yang sama. Pisahkan penerimaan tanpa PO.");
  }
  if (!referencePattern.test(supplier_code) || [...supplier_name].length < 2 || [...supplier_name].length > 120 || /[\x00\r\n]/.test(supplier_name)) {
    throw new Error("Periksa kode dan nama pemasok. Nama wajib berisi 2–120 karakter.");
  }
  if (!validDate(draft.invoiceDate) || draft.invoiceDate > wibToday(now) ||
      !validDate(draft.dueDate) || draft.dueDate < draft.invoiceDate) {
    throw new Error("Tanggal faktur paling lambat hari ini dan jatuh tempo harus pada atau setelah tanggal faktur.");
  }
  if (!draft.payable || draft.payable.toLowerCase() === receipts[0].clearing_account.toLowerCase()) {
    throw new Error("Pilih akun utang yang berbeda dari akun penampung pembelian.");
  }
  return { ...common, movement_ids, supplier_code, supplier_name, invoice_date: draft.invoiceDate,
    due_date: draft.dueDate, payable_account: draft.payable };
}
