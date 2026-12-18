import type { Balance } from "./types";

export function stockAccess(permissions: readonly string[]) {
  const read = permissions.includes("supply.read");
  const write = read && permissions.includes("supply.write");
  const review = read && permissions.includes("supply.review");
  return { read, write, review, reorder: write || review };
}

export type WarehouseKind = "counts" | "disposals" | "transfers";
export const transferStatus = {
  requested: "Menunggu pengiriman", in_transit: "Dalam perjalanan", received: "Diterima",
  returned: "Kembali ke asal", rejected: "Ditolak",
};
export const controlStatus = {
  cutoff: "Menunggu hitung fisik", pending: "Menunggu pemeriksaan",
  approved: "Disetujui", rejected: "Ditolak", cancelled: "Dibatalkan",
};
type RecordBase = {
  id: string; version: number; created_at: string; evidence_ref: string; reason: string;
  item_code: string; item_name: string; base_unit: string; batch_code: string; batch_id: string;
  serial_number?: string;
};
export type Transfer = RecordBase & {
  source_key: string; from_location_id: string; to_location_id: string; from_code: string; to_code: string;
  base_quantity: string; status: keyof typeof transferStatus;
  requested_by: string; dispatched_by?: string; dispatched_at?: string; closed_by?: string; closed_at?: string;
  dispatch_reason?: string; dispatch_evidence_ref?: string; close_reason?: string; close_evidence_ref?: string;
  out_movement_id?: string; in_movement_id?: string; can_dispatch: boolean; can_reject: boolean;
  can_receive: boolean; can_return: boolean; blocked_reason?: string;
};
export type Control = RecordBase & {
  status: keyof typeof controlStatus; location_code: string; balance_version: number;
  expected_quantity: string; reserved_quantity?: string | null; stale: boolean; created_by: string; decided_by?: string; decided_at?: string;
  approved_by?: string; approved_at?: string; movement_id?: string; decision_reason?: string;
  decision_evidence_ref?: string; counted_quantity?: string | null; counted_at?: string | null;
  base_quantity?: string; witness_ref?: string; document_number?: string; batch_status: string;
  delta?: string | null; expires_on?: string | null;
};
export type TransferAction = "dispatch" | "reject" | "receive" | "return";
export type ControlAction = "submit" | "cancel" | "approve" | "reject";

export function transferActions(row: Transfer, permissions: readonly string[], actor: string): TransferAction[] {
  const actions: TransferAction[] = [];
  if (!actor || !permissions.includes("supply.read")) return actions;
  if (row.status === "requested" && permissions.includes("supply.review") && row.requested_by && row.requested_by !== actor) {
    if (row.can_dispatch) actions.push("dispatch");
    if (row.can_reject) actions.push("reject");
  }
  if (row.status === "in_transit" && permissions.includes("supply.write") && row.dispatched_by && row.dispatched_by !== actor) {
    if (row.can_receive) actions.push("receive");
    if (row.can_return) actions.push("return");
  }
  return actions;
}

export function belowReservation(row: Control) {
  return row.counted_quantity != null && row.reserved_quantity != null && units(row.counted_quantity) < units(row.reserved_quantity);
}

export function controlActions(row: Control, permissions: readonly string[], actor: string): ControlAction[] {
  const actions: ControlAction[] = [];
  if (!actor || !row.created_by || !permissions.includes("supply.read") || !["cutoff", "pending"].includes(row.status)) return actions;
  if (actor === row.created_by && permissions.includes("supply.write")) {
    if (!row.stale && row.status === "cutoff") actions.push("submit");
    actions.push("cancel");
  } else if (actor !== row.created_by && permissions.includes("supply.review")) {
    if (!row.stale && row.status === "pending" && !belowReservation(row)) actions.push("approve");
    actions.push("reject");
  }
  return actions;
}

function units(value: string) {
  if (!/^\d{1,16}(?:\.\d{1,4})?$/.test(value)) throw new Error("Gunakan maksimal 16 angka dan empat desimal dengan titik.");
  const [whole, fraction = ""] = value.split(".");
  return BigInt(whole + fraction.padEnd(4, "0"));
}

export function difference(actual: string, expected: string) {
  const delta = units(actual) - units(expected);
  const digits = (delta < 0n ? -delta : delta).toString().padStart(5, "0");
  const fraction = digits.slice(-4).replace(/0+$/, "");
  return (delta < 0n ? "-" : "") + digits.slice(0, -4) + (fraction ? "." + fraction : "");
}

export function maxQuantity(kind: "disposals" | "transfers", balance: Balance) {
  return kind === "disposals" ? difference(balance.on_hand, balance.reserved) : balance.available;
}

export function movementQuantity(kind: "disposals" | "transfers", balance: Balance, input: string) {
  const amount = units(input);
  if (amount === 0n || amount > units(maxQuantity(kind, balance))) throw new Error("Isi jumlah positif sampai batas stok yang dapat diproses.");
  if (balance.serial_number && amount !== 10000n) throw new Error("Gunakan tepat satu unit untuk barang berseri.");
  return input;
}

export function balanceIssue(kind: WarehouseKind, row: Balance, today: string) {
  if (row.asset_purchase) return "Gunakan register aset untuk aset tetap dari PO.";
  if (kind === "counts") return "";
  if (kind === "transfers") return row.blocked || units(row.available) === 0n ? "Tidak tersedia untuk pengiriman." : "";
  if (row.item_kind === "drug") return "Gunakan alur pemusnahan obat di Farmasi.";
  if (row.batch_status !== "recalled" && row.batch_status !== "quarantine" && (!row.expires_on || row.expires_on >= today)) {
    return "Hanya batch recall, karantina atau kedaluwarsa yang dapat dimusnahkan.";
  }
  return units(row.on_hand) <= units(row.reserved) ? "Tidak ada sisa fisik di luar reservasi." : "";
}

export function proofFields(data: FormData) {
  const evidence_ref = String(data.get("evidence_ref") ?? "").trim();
  const reason = String(data.get("reason") ?? "").trim();
  if (evidence_ref.length < 3 || evidence_ref.length > 500) throw new Error("Isi referensi bukti 3–500 karakter.");
  if (reason.length < 10 || reason.length > 1000) throw new Error("Isi alasan 10–1.000 karakter.");
  return { evidence_ref, reason };
}
