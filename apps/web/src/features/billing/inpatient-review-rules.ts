// F5. Pemeriksaan tagihan rawat inap: charge episode dikelompokkan per
// kategori agar petugas billing mudah memeriksa sebelum invoice dibuat.
export type BillCategory = "obat" | "visite" | "tindakan" | "bhp" | "lab" | "radiologi" | "kamar" | "lainnya";
export const categoryLabels: Record<BillCategory, string> = {
  obat: "Obat",
  visite: "Visite dokter",
  tindakan: "Tindakan",
  bhp: "BHP / alat habis pakai",
  lab: "Laboratorium",
  radiologi: "Radiologi",
  kamar: "Kamar",
  lainnya: "Lainnya"
};
export const categoryOrder: BillCategory[] = [
  "kamar",
  "visite",
  "tindakan",
  "obat",
  "bhp",
  "lab",
  "radiologi",
  "lainnya"
];

type ChargeLike = {
  id: string;
  source_domain: string;
  event_kind?: string;
  component_key?: string;
  net_amount: string;
  eligible?: boolean;
  price_snapshot?: { service_kind?: string; service_code?: string };
};

export function chargeCategory(c: Pick<ChargeLike, "source_domain" | "event_kind" | "price_snapshot">): BillCategory {
  const domain = c.source_domain,
    kind = c.price_snapshot?.service_kind ?? "";
  if (domain === "emr.visit") return "visite";
  if (domain.startsWith("pharmacy") || kind === "drug") return "obat";
  if (domain.startsWith("care.consumable") || kind === "consumable") return "bhp";
  if (domain.includes("radiology") || kind === "radiology") return "radiologi";
  if (domain.includes("lab") || kind === "examination") return "lab";
  if (domain.startsWith("adt") || domain.includes("room") || kind === "room") return "kamar";
  if (domain.includes("procedure") || kind === "procedure") return "tindakan";
  return "lainnya";
}

// Rupiah disimpan sebagai desimal 4 angka; jumlahkan dalam sen agar tepat.
function cents(value: string) {
  const [whole, frac = ""] = value.replace(/^-/, "").split(".");
  const n = BigInt(whole || "0") * 10000n + BigInt((frac + "0000").slice(0, 4));
  return value.startsWith("-") ? -n : n;
}
export function formatAmount(n: bigint) {
  const negative = n < 0n,
    abs = negative ? -n : n;
  const whole = abs / 10000n,
    frac = abs % 10000n;
  return `${negative ? "-" : ""}${whole}.${frac.toString().padStart(4, "0")}`;
}

export type BillGroup = { category: BillCategory; items: ChargeLike[]; total: string };
export function groupCharges<T extends ChargeLike>(items: readonly T[]) {
  const groups = new Map<BillCategory, { items: T[]; total: bigint }>();
  let total = 0n;
  for (const item of items) {
    const key = chargeCategory(item),
      group = groups.get(key) ?? { items: [], total: 0n };
    group.items.push(item);
    group.total += cents(item.net_amount);
    total += cents(item.net_amount);
    groups.set(key, group);
  }
  return {
    groups: categoryOrder
      .filter(key => groups.has(key))
      .map(key => ({ category: key, items: groups.get(key)!.items, total: formatAmount(groups.get(key)!.total) })),
    total: formatAmount(total)
  };
}

/** Tombol "tandai sudah diperiksa" hanya bila semua charge layak dan ada isinya. */
export function canMarkReviewed(items: readonly Pick<ChargeLike, "eligible">[], pendingVisits: number) {
  return items.length > 0 && items.every(item => item.eligible !== false) && pendingVisits === 0;
}

export function reviewStatus(review: { reviewed_at?: string } | null | undefined, current: boolean) {
  if (!review?.reviewed_at) return "Belum diperiksa";
  return current ? "Sudah diperiksa" : "Perlu diperiksa ulang (ada biaya baru)";
}

/** Nama layanan beserta kodenya; kode saja sulit dicocokkan petugas. */
export function chargeName(c: {
  source_domain: string;
  price_snapshot?: { service_code?: string; service_snapshot?: { name?: string } };
}) {
  const code = c.price_snapshot?.service_code,
    name = c.price_snapshot?.service_snapshot?.name;
  return [name, code].filter(Boolean).join(" · ") || c.source_domain;
}
