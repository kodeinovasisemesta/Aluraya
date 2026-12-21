// F7. "Menunggu dijemput": bed sudah direservasi untuk pasien baru (admisi atau
// pindahan) tetapi pasien belum ditempatkan di bed. Sumbernya reservasi bed aktif;
// tidak ada data baru yang dicatat.
import type { BedSnapshot } from "./types";

export type PickupAllocation = {
  id: string;
  episode_id: string;
  status: string;
  claim_start_at: string;
  claim_end_at?: string | null;
  unit_id: string;
  bed_snapshot?: BedSnapshot;
};

export function pickupQuery(unitID: string): string {
  return `&status=reserved${unitID ? `&unit_id=${unitID}` : ""}`;
}

// Menit sejak reservasi dibuat, dibulatkan ke bawah; tidak pernah negatif.
export function waitingMinutes(since: string, now: number): number {
  const start = Date.parse(since);
  return Number.isNaN(start) ? 0 : Math.max(0, Math.floor((now - start) / 60000));
}

export function waitingLabel(minutes: number): string {
  if (minutes < 1) return "baru saja";
  if (minutes < 60) return `${minutes} menit`;
  const h = Math.floor(minutes / 60),
    m = minutes % 60;
  return m ? `${h} jam ${m} menit` : `${h} jam`;
}

export function pickupBedLabel(a: PickupAllocation): string {
  const b: BedSnapshot = a.bed_snapshot ?? {};
  const unit = b.unit_name ?? b.unit?.name,
    room = b.room_name ?? b.room?.name ?? b.room_code,
    bed = b.bed_name ?? b.bed?.name ?? b.bed_code ?? b.bed?.code;
  return [unit, room, bed].filter(Boolean).join(" · ") || "Bed";
}
