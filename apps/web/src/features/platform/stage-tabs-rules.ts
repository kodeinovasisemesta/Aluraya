// D2. Tab per tahap kerja dengan jumlahnya. Satu tab = satu status kasus; "all" tanpa filter.
export type StageTab = { key: string; label: string };
export type StageCounts = Record<string, number>;

export const pharmacyStages: StageTab[] = [
  { key: "all", label: "Semua" },
  { key: "accepted", label: "Menunggu telaah" },
  { key: "reviewed", label: "Siap disiapkan" },
  { key: "preparing", label: "Disiapkan" },
  { key: "partial", label: "Diserahkan sebagian" },
  { key: "completed", label: "Selesai" },
  { key: "cancelled", label: "Batal" }
];

export const diagnosticStages: StageTab[] = [
  { key: "all", label: "Semua" },
  { key: "accepted", label: "Diterima" },
  { key: "started", label: "Dikerjakan" },
  { key: "performed", label: "Menunggu hasil" },
  { key: "released", label: "Hasil dirilis" },
  { key: "cancelled", label: "Batal" }
];

export function stageCount(counts: StageCounts | undefined, key: string): number | undefined {
  if (!counts) return undefined;
  if (key === "all") return Object.values(counts).reduce((sum, n) => sum + (Number.isFinite(n) ? n : 0), 0);
  return counts[key] ?? 0;
}

export function stageFilter(key: string): string {
  return key && key !== "all" ? `&status=${encodeURIComponent(key)}` : "";
}

// D1. Penanda status bayar di antrean farmasi; tidak memblokir penyerahan.
export type PaymentStatus = "awaiting_payment" | "paid" | "payer";
export const paymentLabels: Record<PaymentStatus, { label: string; tone: "warning" | "success" | "primary" }> = {
  awaiting_payment: { label: "Menunggu bayar", tone: "warning" },
  paid: { label: "Sudah bayar", tone: "success" },
  payer: { label: "Ditanggung penjamin", tone: "primary" }
};
export function paymentLabel(value: string | undefined) {
  return value && value in paymentLabels ? paymentLabels[value as PaymentStatus] : null;
}
