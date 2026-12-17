import type { Batch, Item } from "./types";

export type Supplier = { id: string; code: string; name: string; evidence_ref: string; created_at: string };
export const orderStatuses = {
  submitted: "Menunggu persetujuan", approved: "Disetujui", partial: "Diterima sebagian",
  received: "Diterima lengkap", cancelled: "Dibatalkan",
};
export const destinations = { inventory: "Persediaan", asset: "Aset tetap" };
type Kind = keyof typeof destinations;
export type PurchaseLine = {
  id: string; item_id: string; item_code: string; item_name: string; base_unit: string; serial_tracked: boolean;
  kind: Kind; quantity: string; unit_price: string; amount: string; received: string; remaining: string; cancelled: string;
};
type Receipt = {
  receipt_id: string; receipt_number: string; line_id: string; kind: Kind; item_code: string;
  return_payable_open?: boolean; return_remaining?: string; batch_code: string; serial_number: string; location_code: string; quantity: string;
  amount: string; evidence_ref: string; occurred_at: string;
};
export type PurchaseOrder = {
  id: string; version: number; po_number: string; status: keyof typeof orderStatuses;
  destination_id?: string; destination_code?: string;
  pending_returns?: number; requisition_id?: string; request_number?: string; center_code?: string;
  supplier_code: string; supplier_name: string; evidence_ref: string; mine: boolean;
  created_at: string; approved_at?: string; approval_reason?: string; cancelled_at?: string;
  cancellation_reason?: string; total: string; lines: PurchaseLine[]; receipts: Receipt[];
};
export type DraftLine = { item: Item; kind: Kind; quantity: string; unit_price: string };

export function orderID(value: string | null) {
  return value && /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(value) ? value.toLowerCase() : "";
}

export function procurementAccess(permissions: readonly string[]) {
  const granted = (verb: string) => permissions.includes("supply." + verb) && permissions.includes("supply.procurement." + verb);
  const read = granted("read");
  return { read, write: read && granted("write"), review: read && granted("review") };
}

export function orderActions(row: PurchaseOrder, permissions: readonly string[]) {
  const open = row.status === "approved" || row.status === "partial";
  const access = procurementAccess(permissions);
  const reviewer = access.review && row.mine === false;
  return {
    approve: reviewer && row.status === "submitted",
    cancel: reviewer && (row.status === "submitted" || open),
    receive: access.write && open,
  };
}

export function documentCode(value: string) {
  if (!/^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$/.test(value)) {
    throw new Error("Awali kode atau nomor dengan huruf atau angka. Gunakan maksimal 64 karakter berupa huruf, angka, titik, garis bawah, garis miring atau tanda hubung.");
  }
  return value;
}

export function proof(value: string) {
  if (value.length < 10 || value.length > 200) throw new Error("Gunakan 10–200 karakter untuk referensi bukti atau alasan.");
  return value;
}

// PO and receipt values are decimal strings. Never round a fractional line into a payable.
const scale = 10000n;
function units(value: string, allowZero = false) {
  if (!/^\d{1,16}(?:\.\d{1,4})?$/.test(value)) throw new Error("Gunakan angka positif tanpa pemisah ribuan dengan titik untuk maksimal empat pecahan.");
  const [whole, fraction = ""] = value.split(".");
  const amount = BigInt(whole + fraction.padEnd(4, "0"));
  if (!allowZero && amount === 0n) throw new Error("Jumlah dan harga satuan harus lebih besar dari nol.");
  return amount;
}
function decimal(amount: bigint) {
  if (amount >= 10n ** 20n) throw new Error("Nilai melebihi batas 16 angka di depan titik.");
  const text = amount.toString().padStart(5, "0");
  return text.slice(0, -4) + "." + text.slice(-4);
}

export function cost(quantity: string, price: string) {
  const product = units(quantity) * units(price);
  if (product % scale !== 0n) throw new Error("Hasil kali jumlah dan harga satuan harus tepat hingga empat pecahan.");
  return decimal(product / scale);
}

export function stockLimits(minimum: string, target: string, serial: boolean) {
  const low = units(minimum, true), high = units(target);
  if (high <= low) throw new Error("Target harus lebih besar dari stok minimum.");
  if (serial && (low % scale !== 0n || high % scale !== 0n)) throw new Error("Batas barang berseri harus bulat.");
  return { minimum, target };
}

export function checkOrder(rows: DraftLine[]) {
  if (!rows.length || rows.length > 50) throw new Error("Pilih 1–50 barang.");
  const selected = new Set<string>();
  let total = 0n;
  const lines = rows.map(({ item, kind, quantity, unit_price }) => {
    if (!item.active || selected.has(item.id)) throw new Error("Pilih barang aktif satu kali per PO.");
    selected.add(item.id);
    if (kind === "asset" && (!item.serial_tracked || item.kind !== "consumable")) {
      throw new Error("Aset memerlukan barang non-obat dengan pelacakan serial.");
    }
    if (item.serial_tracked && units(quantity) % scale !== 0n) throw new Error("Jumlah barang berserial harus bulat.");
    total += units(cost(quantity, unit_price));
    return { item_id: item.id, kind, quantity, unit_price };
  });
  return { lines, total: decimal(total) };
}

export function eligibleBatch(batch: Batch, line: PurchaseLine, today: string) {
  return batch.item_id === line.item_id && batch.status === "released"
    && (!batch.expires_on || batch.expires_on >= today)
    && (!line.serial_tracked || Boolean(batch.serial_number));
}

export function canRequestReturn(receipt: Receipt) {
  return receipt.kind === "inventory" && receipt.return_payable_open === true && /[1-9]/.test(receipt.return_remaining ?? "");
}

export function returnCost(receipt: Receipt, line: PurchaseLine, quantity: string) {
  if (receipt.kind !== "inventory" || line.kind !== "inventory" || receipt.line_id !== line.id) {
    throw new Error("Pilih penerimaan persediaan sesuai baris PO.");
  }
  if (!receipt.return_payable_open) throw new Error("Faktur yang disetujui harus memiliki sisa utang yang tersedia.");
  if (!receipt.return_remaining || units(quantity) > units(receipt.return_remaining)) {
    throw new Error("Jumlah retur melebihi sisa penerimaan.");
  }
  if (line.serial_tracked && units(quantity) !== scale) throw new Error("Retur barang berseri harus satu unit.");
  return cost(quantity, line.unit_price);
}

export function receiptCost(line: PurchaseLine, quantity: string) {
  if (units(quantity) > units(line.remaining)) throw new Error("Jumlah diterima melebihi sisa PO.");
  if ((line.serial_tracked || line.kind === "asset") && units(quantity) !== scale) {
    throw new Error("Catat satu unit per nomor serial.");
  }
  return cost(quantity, line.unit_price);
}

export const qty = (value: string) => value.replace(/(\.\d*?)0+$/, "$1").replace(/\.$/, "").replace(".", ",");

export type Budget = {
  id: string; center_code: string; center_name: string; year: number; ceiling: string;
  reserved: string; committed: string; received: string; available: string; evidence_ref: string;
};
export type SupplierQuote = {
  id: string; supplier_id: string; supplier_code: string; supplier_name: string;
  unit_price: string; amount: string; evidence_ref: string; created_at: string;
};
export const requestStatuses = {
  submitted: "Pengumpulan penawaran", awarded: "Pemasok terpilih", declined: "Ditolak",
  ordered: "PO dibuat", cancelled: "PO dibatalkan", received: "Diterima lengkap",
};
export type Requisition = {
  reorder_rule_id?: string; destination_code?: string;
  id: string; version: number; mine: boolean; can_review: boolean; request_number: string;
  budget_id: string; center_code: string; center_name: string; year: number;
  item_id: string; item_code: string; item_name: string; base_unit: string; kind: Kind;
  quantity: string; estimated_price: string; estimated_amount: string; reason: string;
  created_at: string; status: keyof typeof requestStatuses; quotes: SupplierQuote[];
  awarded_quote_id?: string; decision_reason?: string; po_number?: string; po_id?: string;
};

// Always compare amounts as exact fixed-point units, including when the budget is exhausted.
export function compareAmount(limit: string, amount: string) {
  const delta = units(limit, true) - units(amount);
  return { exceeds: delta < 0n, difference: decimal(delta < 0n ? -delta : delta) };
}

export function checkRequest(budget: Budget, row: DraftLine, year: number) {
  if (budget.year !== year) throw new Error("Pilih anggaran tahun berjalan.");
  const { lines: [line], total } = checkOrder([row]);
  const balance = compareAmount(budget.available, total);
  if (balance.exceeds) throw new Error("Perkiraan biaya melebihi anggaran yang tersedia.");
  return {
    body: { budget_id: budget.id, item_id: line.item_id, kind: line.kind, quantity: line.quantity, estimated_price: line.unit_price },
    total, remaining: balance.difference,
  };
}

export function compareQuotes(row: Requisition) {
  return (row.quotes ?? []).map(quote => ({
    ...quote, ...compareAmount(row.estimated_amount, quote.amount),
  })).sort((a, b) => {
    const left = units(a.amount), right = units(b.amount);
    return left === right ? 0 : left < right ? -1 : 1;
  });
}

export function requestActions(row: Requisition, permissions: readonly string[], year: number) {
  const access = procurementAccess(permissions);
  const active = !row.po_id && row.year === year;
  const pending = row.status === "submitted" && !row.po_id;
  const awarded = row.status === "awarded" && !row.po_id;
  const independent = access.review && row.mine === false && row.can_review === true;
  const quotes = row.quotes ?? [];
  const withinEstimate = (quote: SupplierQuote) => !compareAmount(row.estimated_amount, quote.amount).exceeds;
  const comparable = quotes.length <= 10 && new Set(quotes.map(q => q.supplier_id)).size >= 2;
  return {
    quote: active && pending && access.write && quotes.length < 10,
    award: active && pending && independent && comparable && quotes.some(withinEstimate),
    decline: independent && (pending || awarded),
    order: active && awarded && access.write && comparable && quotes.some(q => q.id === row.awarded_quote_id && withinEstimate(q)),
  };
}
