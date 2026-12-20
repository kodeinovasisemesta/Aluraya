// Cara bayar kasir (C1). Daftar berasal dari master; tunai memakai shift kas,
// non-tunai dicatat manual dengan nomor referensi dan belum terhubung ke bank.
export type PaymentMethod = { id?: string; code: string; name: string; settlement: "cash" | "noncash"; requires_reference: boolean; active: boolean; sort_order: number; version?: number };
export type Tender = { channel: string; amount: string; reference: string };

export const MAX_TENDERS = 5;
export const defaultMethodNames: Record<string, string> = { TUNAI: "Tunai", TRANSFER: "Transfer bank", DEBIT: "Kartu debit", KREDIT: "Kartu kredit", QRIS: "QRIS" };
const baseLabels: Record<string, string> = { cash: "Tunai", digital: "Non-tunai (digital)", bank_transfer: "Transfer bank penjamin" };

export function methodLabel(method: string, channel?: string | null, methods: readonly PaymentMethod[] = []): string {
  if (channel) return methods.find(m => m.code === channel)?.name ?? defaultMethodNames[channel] ?? channel;
  return baseLabels[method] ?? method;
}

function whole(value: string): bigint | null {
  return /^[0-9]+(?:\.0{1,4})?$/.test(value.trim()) ? BigInt(value.trim().split(".")[0]) : null;
}

export function tenderTotal(tenders: readonly Tender[]): bigint | null {
  let total = 0n;
  for (const t of tenders) {
    const n = whole(t.amount);
    if (n === null) return null;
    total += n;
  }
  return total;
}

// tenderProblem returns the first reason a split payment cannot be sent, or "".
export function tenderProblem(tenders: readonly Tender[], available: string, methods: readonly PaymentMethod[]): string {
  if (tenders.length < 1 || tenders.length > MAX_TENDERS) return `Pembayaran gabungan berisi 1 sampai ${MAX_TENDERS} cara bayar.`;
  const seen = new Set<string>();
  for (const t of tenders) {
    const m = methods.find(row => row.code === t.channel && row.active);
    if (!m) return "Pilih cara bayar yang aktif untuk setiap baris.";
    if (seen.has(t.channel)) return `${m.name} dipilih lebih dari sekali.`;
    seen.add(t.channel);
    const n = whole(t.amount);
    if (n === null || n <= 0n) return `Jumlah ${m.name} harus rupiah utuh lebih dari nol.`;
    if (m.requires_reference && t.reference.trim().length < 3) return `Nomor referensi ${m.name} wajib diisi.`;
  }
  const total = tenderTotal(tenders), limit = whole(available);
  if (total !== null && limit !== null && total > limit) return "Total gabungan melebihi sisa tagihan pasien.";
  return "";
}

export function activeMethods(methods: readonly PaymentMethod[]): PaymentMethod[] {
  return methods.filter(m => m.active).sort((a, b) => a.sort_order - b.sort_order || a.code.localeCompare(b.code));
}
