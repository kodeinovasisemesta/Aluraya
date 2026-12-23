export const movementLabels = {
  opening: "Saldo awal",
  receipt: "Penerimaan",
  issue: "Pengeluaran",
  return: "Retur",
  adjustment: "Penyesuaian stok",
  destruction: "Pemusnahan"
};
export const valuationStatuses = {
  pending: "Belum diajukan",
  submitted: "Menunggu pemeriksaan",
  returned: "Dikembalikan",
  blocked: "Tertahan",
  approved: "Disetujui"
};
export const journalStatuses = {
  draft: "Draf jurnal",
  submitted: "Jurnal diajukan",
  approved: "Menunggu pembukuan",
  withdraw_pending: "Penarikan jurnal diajukan",
  posted: "Dibukukan"
};
export const accountRules = {
  inventory: { label: "Persediaan", category: "asset", normal: "debit" },
  inventory_opening: { label: "Saldo awal persediaan", category: "equity", normal: "credit" },
  purchase_clearing: { label: "Penampung pembelian", category: "liability", normal: "credit" },
  cogs: { label: "Harga pokok penjualan", category: "expense", normal: "debit" },
  unit_expense: { label: "Beban unit", category: "expense", normal: "debit" },
  stock_variance: { label: "Selisih stok", category: "expense", normal: "debit" },
  stock_loss: { label: "Kerugian persediaan", category: "expense", normal: "debit" }
} as const;
export type Dimension = keyof typeof accountRules;
export type Account = {
  id?: string;
  code: string;
  name: string;
  category: string;
  normal_balance: string;
  status: string;
};
export type Valuation = {
  count_id?: string;
  count_actual?: string;
  count_expected?: string;
  disposal_id?: string;
  disposal_number?: string;
  return_reference?: string;
  return_receipt_id?: string;
  po_number?: string;
  receipt_number?: string;
  supplier_name?: string;
  purchase_amount?: string;
  unit_price?: string;
  movement_id: string;
  item_code: string;
  item_name: string;
  base_unit: string;
  batch_code: string;
  location_code: string;
  kind: keyof typeof movementLabels;
  source_domain: string;
  delta: string;
  occurred_at: string;
  status: keyof typeof valuationStatuses;
  version: number;
  amount?: string;
  effective_amount?: string;
  quantity_after?: string;
  value_after?: string;
  inventory_account?: string;
  inventory_locked: boolean;
  offset_account?: string;
  offset_dimension: Exclude<Dimension, "inventory">;
  evidence_ref?: string;
  review_ref?: string;
  mine: boolean;
  settlement_id?: string;
  issue_movement_id?: string;
  blocked_reason?: string;
  journal_status?: keyof typeof journalStatuses;
};
export type Decision = "submit" | "approve" | "return";
export type ValuationFields = { amount: string; inventory: string; offset: string; evidence: string };

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const decimal = /^(?:0|[1-9]\d{0,15})(?:\.\d{1,4})?$/;

export function journalLabel(row: Valuation) {
  if (row.status !== "approved") return "";
  if (row.amount && decimal.test(row.amount) && !/[1-9]/.test(row.amount)) return "Nilai nol tanpa jurnal";
  if (!row.settlement_id) return "Periksa sumber jurnal";
  return row.journal_status ? journalStatuses[row.journal_status] : "Belum dibuatkan jurnal";
}

export function stockQuantity(value: string) {
  const [whole, raw] = value.split(".");
  const fractional = raw?.replace(/0+$/, "");
  return fractional ? whole + "," + fractional : whole;
}

export function needsAcquisitionValue(row: Valuation) {
  return (
    (row.kind === "receipt" && !row.po_number) ||
    row.kind === "opening" ||
    (row.kind === "adjustment" && !row.delta.startsWith("-"))
  );
}

export function acceptsAccount(dimension: Dimension | { category: string; normal: string }, account: Account) {
  const rule = typeof dimension === "string" ? accountRules[dimension] : dimension;
  return account.status === "active" && account.category === rule.category && account.normal_balance === rule.normal;
}

export function availableDecisions(row: Valuation, permissions: readonly string[], mfa: boolean): Decision[] {
  if (
    !mfa ||
    !permissions.includes("finance.read") ||
    !uuid.test(row.movement_id) ||
    !Object.hasOwn(accountRules, row.offset_dimension) ||
    !Object.hasOwn(movementLabels, row.kind) ||
    !Number.isSafeInteger(row.version) ||
    row.version < 0
  )
    return [];
  if (row.status === "submitted" && row.mine === false && permissions.includes("finance.review"))
    return ["approve", "return"];
  if ((row.status === "pending" || row.status === "returned") && permissions.includes("finance.write"))
    return ["submit"];
  return [];
}

// Preserve the server's rounded amount and frozen accounts for returns and issues.
export function valuationInput(
  row: Valuation,
  decision: Decision,
  fields: ValuationFields
): Record<string, string | number> {
  const reference = fields.evidence.trim();
  const size = [...reference].length;
  if (size < 10 || size > 200) throw new Error("Isi referensi atau alasan sepanjang 10–200 karakter.");
  if (decision !== "submit") return { version: row.version, review_ref: reference };
  const manual = needsAcquisitionValue(row);
  const amount = row.po_number ? (row.purchase_amount ?? "") : manual ? fields.amount.trim() : (row.amount ?? "");
  if (!decimal.test(amount) || (manual && !/[1-9]/.test(amount))) {
    throw new Error(
      manual
        ? "Isi nilai perolehan total yang positif, maksimal empat angka desimal."
        : "Nilai otomatis belum tersedia. Muat ulang mutasi."
    );
  }
  const inventory = row.inventory_locked || row.kind === "return" ? row.inventory_account : fields.inventory;
  const offset =
    row.kind === "return" || row.source_domain === "supply.purchase_return" ? row.offset_account : fields.offset;
  if (!inventory || !offset || inventory.toLowerCase() === offset.toLowerCase()) {
    throw new Error("Periksa akun persediaan dan akun lawan. Keduanya harus berbeda.");
  }
  return {
    version: row.version,
    amount,
    inventory_account: inventory,
    offset_account: offset,
    evidence_ref: reference
  };
}
