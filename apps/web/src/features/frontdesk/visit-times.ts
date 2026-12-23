// Waktu layanan rawat jalan (I2, I3). Data dari server; waktu yang tidak
// dicatat petugas ditulis apa adanya, tidak pernah diperkirakan.
export type TimeState = "recorded" | "pending" | "missing" | "none";
export type VisitPoint = { key: string; state: TimeState; at?: string };
export type VisitSpan = { key: string; state: TimeState; minutes?: number };
export type VisitTimeline = { points: VisitPoint[]; waits: VisitSpan[] };

export const pointLabels: Record<string, string> = {
  arrived: "Pasien datang",
  registered: "Check-in",
  desk_called: "Dipanggil loket",
  desk_started: "Mulai dilayani loket",
  desk_finished: "Selesai di loket",
  nurse_called: "Dipanggil perawat",
  nurse_started: "Mulai asesmen perawat",
  nurse_finished: "Selesai asesmen perawat",
  doctor_called: "Dipanggil dokter",
  doctor_started: "Mulai diperiksa dokter",
  doctor_finished: "Selesai diperiksa dokter",
  prescribed: "Resep dikirim dokter",
  pharmacy_accepted: "Resep diterima farmasi",
  medicine_handed: "Obat diserahkan",
  billed: "Tagihan terbit",
  paid: "Pasien membayar lunas"
};

export const waitLabels: Record<string, string> = {
  desk: "Tunggu loket",
  nurse: "Tunggu perawat",
  doctor: "Tunggu dokter",
  pharmacy: "Tunggu farmasi",
  medicine: "Penyiapan obat",
  cashier: "Tunggu kasir",
  total: "Datang sampai selesai dokter"
};

const stages: [title: string, keys: string[]][] = [
  ["Kedatangan", ["arrived", "registered"]],
  ["Loket", ["desk_called", "desk_started", "desk_finished"]],
  ["Perawat", ["nurse_called", "nurse_started", "nurse_finished"]],
  ["Dokter", ["doctor_called", "doctor_started", "doctor_finished"]],
  ["Farmasi", ["prescribed", "pharmacy_accepted", "medicine_handed"]],
  ["Kasir", ["billed", "paid"]]
];

/** Tahap beserta titik waktunya; tahap yang tidak berlaku untuk kunjungan ini dilewati. */
export function timelineStages(timeline: VisitTimeline) {
  const byKey = new Map(timeline.points.map(point => [point.key, point]));
  return stages
    .map(([title, keys]) => ({
      title,
      points: keys.map(key => byKey.get(key)).filter((p): p is VisitPoint => !!p && p.state !== "none")
    }))
    .filter(stage => stage.points.length > 0);
}

export function minutesLabel(minutes: number): string {
  if (minutes < 1) return "< 1 mnt";
  const hours = Math.floor(minutes / 60),
    rest = minutes % 60;
  return [hours ? `${hours} jam` : "", rest ? `${rest} mnt` : ""].filter(Boolean).join(" ");
}

export function spanValue(span: VisitSpan): string {
  if (span.state === "recorded" && span.minutes !== undefined) return minutesLabel(span.minutes);
  return span.state === "missing" ? "Tidak tercatat" : span.state === "none" ? "Tidak ada" : "Belum selesai";
}

const clock = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
export const clockLabel = (at: string) => clock.format(new Date(at));

export function pointValue(point: VisitPoint): string {
  if (point.state === "recorded" && point.at) return `${clockLabel(point.at)} WIB`;
  return point.state === "missing" ? "Tidak tercatat" : "Belum";
}

/** Tombol "Pasien datang": booking aktif, hari layanan ini, dan belum pernah dicatat. */
export function canArrive(
  row: { status: string; arrived_at?: string | null; encounter_id?: string | null },
  day: string,
  today: string,
  permissions: readonly string[]
): boolean {
  return (
    permissions.includes("frontdesk.write") &&
    day === today &&
    !row.arrived_at &&
    !row.encounter_id &&
    (row.status === "booked" || row.status === "confirmed")
  );
}
