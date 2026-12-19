import type { Receipt } from "@/features/billing/types";

type OrderKind = "lab" | "radiology" | "pharmacy" | "procedure";
export type JourneyOrder = { kind: OrderKind; total: number; completed: number; cancelled: number; draft: number };
export type JourneyInvoice = {
  id: string; number: string; status: "draft" | "issued" | "void"; net_amount: string;
  patient_due: string; payer_due: string; payment_status: "unpaid" | "partial" | "settled" | "refund_due" | "not_issued" | "void";
  receipts: Omit<Receipt, "created_at">[];
};
export type JournalSource = {
  source_kind: "intent" | "settlement"; source_id: string;
  status: "none" | "draft" | "submitted" | "approved" | "withdraw_pending" | "posted" | "reversed";
  journal_id?: string; entry_id?: string; reversal_id?: string; total_dr?: string; total_cr?: string;
};
export type JourneyBilling = {
  charge_count: number; unbilled_count: number; pending_procedures_count: number;
  pending_care_count?: number; invoices: JourneyInvoice[];
};
export type JourneyFinance = { sources: JournalSource[]; cash_linked: number; cash_total: number };
// Procedures and consumables recorded by nurses on an IGD or inpatient episode.
// Cancelled rows are counted only; items are the newest 50 still recorded.
export type JourneyCareItem = { kind: "procedure" | "consumable"; name: string; quantity: string; unit: string; occurred_at: string; priced: boolean };
export type JourneyCareItems = { procedures: number; consumables: number; cancelled: number; unpriced: number; items: JourneyCareItem[] };
export type Journey = {
  orders?: JourneyOrder[];
  care_items?: JourneyCareItems;
  billing?: JourneyBilling;
  finance?: JourneyFinance;
};

export type Indicator = { tone: "done" | "waiting" | "attention" | "idle"; label: string };

export function orderIndicator(row: JourneyOrder): Indicator {
  if (!row.total) return { tone: "idle", label: "Belum ada permintaan" };
  const active = row.total - row.cancelled;
  if (!active) return { tone: "idle", label: "Dibatalkan" };
  if (row.draft) return { tone: "attention", label: `${row.draft} draf` };
  if (row.completed === active) return { tone: "done", label: "Selesai" };
  return { tone: "waiting", label: `${active - row.completed} belum selesai` };
}

export function careItemsIndicator(row: JourneyCareItems): Indicator {
  const recorded = row.procedures + row.consumables;
  if (!recorded) return { tone: "idle", label: row.cancelled ? "Dibatalkan" : "Belum ada" };
  if (row.unpriced) return { tone: "attention", label: `${row.unpriced} tanpa tarif` };
  return { tone: "done", label: `${recorded} tercatat` };
}

export function careItemsSummary(row: JourneyCareItems): string {
  const parts = [`${row.procedures} tindakan`, `${row.consumables} BHP/alkes`];
  if (row.cancelled) parts.push(`${row.cancelled} dibatalkan`);
  return parts.join(" · ");
}

export function billingIndicator(row: JourneyBilling): Indicator {
  if (row.pending_procedures_count || row.pending_care_count) return { tone: "attention", label: "Tarif belum lengkap" };
  if (row.unbilled_count) return { tone: "attention", label: "Belum masuk invoice" };
  if (row.invoices.some(i => i.status === "draft")) return { tone: "waiting", label: "Ada draf" };
  if (row.invoices.some(i => i.status === "issued")) return { tone: "done", label: "Terbit" };
  return { tone: "idle", label: row.invoices.length ? "Dibatalkan" : "Belum ada tagihan" };
}

export function paymentIndicator(invoices: JourneyInvoice[]): Indicator {
  const issued = invoices.filter(i => i.status === "issued");
  if (!issued.length) return { tone: "idle", label: "Belum ada invoice terbit" };
  if (issued.some(i => i.payment_status === "refund_due")) return { tone: "attention", label: "Tinjau pengembalian" };
  const settled = issued.filter(i => i.payment_status === "settled").length;
  if (settled === issued.length) return { tone: "done", label: "Tidak ada sisa tagihan" };
  return { tone: "waiting", label: `${issued.length - settled} invoice belum lunas` };
}

// A settled invoice, a source with native_pending, and an approved draft are
// not proof of a current ledger entry. Keep reversals visible independently.
export function ledgerIndicator(sources: JournalSource[]): Indicator {
  if (!sources.length) return { tone: "idle", label: "Belum ada sumber" };
  const reversed = sources.filter(entry => entry.status === "reversed" || entry.reversal_id).length;
  const posted = sources.filter(entry => entry.status === "posted" && entry.entry_id && !entry.reversal_id).length;
  return {
    tone: reversed ? "attention" : posted === sources.length ? "done" : "waiting",
    label: `${posted} dari ${sources.length} dibukukan` + (reversed ? ` · ${reversed} dibalik` : ""),
  };
}

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

export function sourceHref(row: JournalSource, permissions: readonly string[]) {
  if (!permissions.includes("finance.read") || !uuid.test(row.source_id)) return null;
  if (row.source_kind !== "intent" && row.source_kind !== "settlement") return null;
  if (row.journal_id && !uuid.test(row.journal_id)) return null;
  const query = new URLSearchParams({ source_kind: row.source_kind, source_id: row.source_id });
  if (row.journal_id) query.set("journal_id", row.journal_id);
  return `/revenue/accounting?${query}`;
}
