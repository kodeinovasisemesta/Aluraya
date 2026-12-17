export const assetAccounts = {
  asset_account: { label: "Aset tetap", category: "asset", normal: "debit" },
  opening_account: { label: "Ekuitas saldo awal", category: "equity", normal: "credit" },
  expense_account: { label: "Beban penyusutan", category: "expense", normal: "debit" },
  accumulated_account: { label: "Akumulasi penyusutan", category: "asset", normal: "credit" },
} as const;

export const purchasedAssetAccounts = {
  ...assetAccounts,
  opening_account: { label: "Penampung pembelian", category: "liability", normal: "credit" },
} as const;

export type AssetPurchase = {
  receipt_id: string; receipt_number: string; po_number: string; supplier_code: string; supplier_name: string;
  item_code: string; item_name: string; serial_number: string; location_code: string; amount: string; accounting_date: string;
};

export function assetPurchaseFields(row: AssetPurchase) {
  return { receipt_id: row.receipt_id, accounting_date: row.accounting_date, cost: row.amount };
}

export function assetSourceLabel(kind: string | undefined, lines: { dimension: string }[]) {
  if (kind === "asset_depreciation") return "Penyusutan aset tetap";
  return lines.some(line => line.dimension === "purchase_clearing") ? "Pembelian aset tetap" : "Saldo awal aset tetap";
}

export const assetLabels = { asset_opening: "Saldo awal", asset_depreciation: "Penyusutan" };
export const reviewLabels = { submitted: "Menunggu pemeriksaan", approved: "Disetujui", returned: "Dikembalikan" };

export type Asset = {
  equipment_id?: string; equipment_status?: string; equipment_available?: boolean; equipment_location?: string;
  maintenance_due?: string; calibration_due?: string;
  receipt_id?: string; receipt_number?: string; po_number?: string; supplier_code?: string; serial_number?: string; location_code?: string;
  id: string; kind: keyof typeof assetLabels; status: keyof typeof reviewLabels; mine: boolean; version: number;
  code: string; name: string; accounting_date: string; amount: string; cost: string; residual: string;
  life_months: number; installment: number; evidence_ref: string; review_ref?: string;
  created_at: string; reviewed_at?: string;
  settlement_id?: string; journal_status?: string; posted_count: number;
  posted_amount?: string; book_value?: string; next_due?: string; next_amount?: string; due: boolean;
} & Record<keyof typeof assetAccounts, string>;

const decimal = /^(?:0|[1-9]\d{0,15})(?:\.\d{1,4})?$/;

function scaled(value: string) {
  const [integer, fraction = ""] = value.split(".");
  return BigInt(integer + fraction.padEnd(4, "0"));
}

// Preview the first charge only. Subsequent installments use the server's
// cumulative targets which absorb rounding remainders through the final month.
export function firstDepreciation(cost: string, residual: string, life: string) {
  if (!decimal.test(cost) || !decimal.test(residual) || !/^[1-9]\d{0,2}$/.test(life) || Number(life) > 600) return null;
  const amount = (scaled(cost) - scaled(residual)) / BigInt(life);
  if (amount <= BigInt(0)) return null;
  const digits = amount.toString().padStart(5, "0");
  return digits.slice(0, -4) + "." + digits.slice(-4);
}

export function canDepreciate(row: Asset) {
  return row.kind === "asset_opening" && row.status === "approved" && row.journal_status === "posted" &&
    row.due === true && row.posted_count < row.life_months && !!row.next_due && !!row.next_amount &&
    decimal.test(row.next_amount) && scaled(row.next_amount) > BigInt(0);
}
