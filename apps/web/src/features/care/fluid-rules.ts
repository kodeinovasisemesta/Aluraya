// F2 Pemantauan cairan. Aturan tampilan murni agar bisa diuji tanpa browser.
export type FluidDirection = "intake" | "output";
export type FluidEntry = {
  id: string;
  direction: FluidDirection;
  route: string;
  volume_ml: string;
  occurred_at: string;
  note?: string;
  late_reason?: string;
  status: "recorded" | "cancelled";
  cancel_reason?: string;
  version: number;
  created_at: string;
};
export type FluidTotals = { intake_ml: string; output_ml: string; balance_ml: string; entries: number };
export type FluidShift = { code: string; label: string; start_hour: number; end_hour: number };
export type FluidDay = {
  items: FluidEntry[];
  can_record: boolean;
  shifts: FluidShift[];
  routes: Record<FluidDirection, Record<string, string>>;
  summary: { day_start: string; day_end: string; shifts: Record<string, FluidTotals>; day: FluidTotals };
};

export const directionLabels: Record<FluidDirection, string> = { intake: "Cairan masuk", output: "Cairan keluar" };

// Volume dalam ml: lebih dari 0 sampai 10.000, paling banyak satu desimal (titik).
export function volumeValid(value: string) {
  if (!/^\d{1,5}(?:\.\d)?$/.test(value)) return false;
  const n = Number(value);
  return n > 0 && n <= 10000;
}

export function balanceLabel(value: string) {
  const n = Number(value);
  if (!Number.isFinite(n)) return "—";
  const text = `${Math.abs(n).toLocaleString("id-ID", { maximumFractionDigits: 1 })} ml`;
  return n > 0 ? `+${text}` : n < 0 ? `−${text}` : "0 ml";
}

export const mlLabel = (value: string) => `${Number(value).toLocaleString("id-ID", { maximumFractionDigits: 1 })} ml`;

export function shiftHours(shift: FluidShift) {
  const pad = (h: number) => `${String(h).padStart(2, "0")}.00`;
  return `${pad(shift.start_hour)}–${pad(shift.end_hour)}`;
}

// Hari cairan dimulai 07.00 WIB: pukul 00.00–06.59 masih termasuk hari sebelumnya.
export function fluidDayOf(date: Date) {
  const wib = new Date(date.getTime() + 7 * 3600 * 1000);
  if (wib.getUTCHours() < 7) wib.setUTCDate(wib.getUTCDate() - 1);
  return wib.toISOString().slice(0, 10);
}

export function routeLabel(routes: FluidDay["routes"] | undefined, entry: Pick<FluidEntry, "direction" | "route">) {
  return routes?.[entry.direction]?.[entry.route] ?? entry.route;
}
