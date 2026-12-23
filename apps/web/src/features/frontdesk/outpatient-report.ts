// Laporan harian rawat jalan (I4). Tanpa nama pasien atau data klinis.
export type ReportCounts = {
  bookings: number;
  visits: number;
  finished: number;
  cancelled: number;
  no_show: number;
  not_come: number;
  incomplete: number;
};
export type ReportGroup = { id: string; name: string; counts: ReportCounts };
export type ReportWait = {
  key: string;
  count: number;
  average_minutes?: number;
  median_minutes?: number;
  longest_minutes?: number;
  missing: number;
  pending: number;
};
export type ReportVisit = {
  date: string;
  unit: string;
  doctor: string;
  payer: string;
  status: "visit" | "cancelled" | "no_show" | "not_come";
  encounter_id?: string;
  timeline?: {
    points: { key: string; state: string; at?: string }[];
    waits: { key: string; state: string; minutes?: number }[];
  };
};
export type OutpatientReport = {
  from: string;
  to: string;
  generated_at: string;
  totals: ReportCounts;
  units: ReportGroup[];
  doctors: ReportGroup[];
  payers: ReportGroup[];
  waits: ReportWait[];
  visits: ReportVisit[];
};

export const reportStatusLabels: Record<ReportVisit["status"], string> = {
  visit: "Berkunjung",
  cancelled: "Dibatalkan",
  no_show: "Tidak hadir",
  not_come: "Belum check-in"
};

const isDate = (v: string) =>
  /^\d{4}-\d{2}-\d{2}$/.test(v) &&
  !Number.isNaN(Date.parse(`${v}T00:00:00Z`)) &&
  new Date(`${v}T00:00:00Z`).toISOString().slice(0, 10) === v;

/** Pesan bila rentang tidak sah; server memeriksa aturan yang sama. */
export function rangeProblem(from: string, to: string, today: string): string {
  if (!isDate(from) || !isDate(to)) return "Isi tanggal awal dan akhir.";
  if (to < from) return "Tanggal akhir tidak boleh sebelum tanggal awal.";
  if (to > today) return "Tanggal laporan tidak boleh melewati hari ini.";
  if ((Date.parse(to) - Date.parse(from)) / 86_400_000 >= 31) return "Rentang laporan paling lama 31 hari.";
  return "";
}

export const reportQuery = (from: string, to: string) => new URLSearchParams({ from, to }).toString();

const dayLabel = (day: string) => day.split("-").reverse().join("/");
export const rangeLabel = (from: string, to: string) =>
  from === to ? dayLabel(from) : `${dayLabel(from)} – ${dayLabel(to)}`;

// Sel yang diawali = + - @ dapat dijalankan sebagai rumus oleh aplikasi lembar kerja.
export function csvCell(value: string | number | undefined): string {
  let text = value === undefined ? "" : String(value);
  if (/^[=+\-@\t\r]/.test(text)) text = `'${text}`;
  return /[";\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
}

/** Satu baris per booking. Pemisah titik koma agar langsung terbuka per kolom di Excel Indonesia. */
export function reportCSV(
  report: OutpatientReport,
  points: Record<string, string>,
  waits: Record<string, string>
): string {
  const clock = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
  const header = [
    "Tanggal",
    "Poli",
    "Dokter",
    "Penjamin",
    "Status",
    "No. kunjungan",
    ...Object.values(points).map(label => `${label} (WIB)`),
    ...Object.values(waits).map(label => `${label} (menit)`),
    "Waktu lengkap"
  ];
  const rows = report.visits.map(visit => {
    const at = new Map(visit.timeline?.points.map(p => [p.key, p.at]));
    const spans = new Map(visit.timeline?.waits.map(w => [w.key, w]));
    return [
      visit.date,
      visit.unit,
      visit.doctor,
      visit.payer,
      reportStatusLabels[visit.status],
      visit.encounter_id,
      ...Object.keys(points).map(key => {
        const time = at.get(key);
        return time ? clock.format(new Date(time)) : "";
      }),
      ...Object.keys(waits).map(key => spans.get(key)?.minutes),
      visit.timeline ? (visit.timeline.waits.some(w => w.state === "missing") ? "Tidak" : "Ya") : ""
    ];
  });
  return "\uFEFF" + [header, ...rows].map(row => row.map(csvCell).join(";")).join("\r\n") + "\r\n";
}
