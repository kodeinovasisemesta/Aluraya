export type ReportPeriod = {
  id: string;
  code: string;
  name: string;
  status: string;
  start_date: string;
  end_date: string;
};
export type AmountPair = { current: string; previous: string };

const day = (value: string) =>
  new Date(`${value}T00:00:00Z`).toLocaleDateString("id-ID", {
    day: "numeric",
    month: "long",
    year: "numeric",
    timeZone: "UTC"
  });

export const reportDay = day;

/** Laba rugi mencakup satu rentang; posisi keuangan adalah keadaan pada satu tanggal. */
export function reportSpan(kind: "range" | "date", period: { start_date: string; end_date: string }) {
  return kind === "range" ? `${day(period.start_date)} – ${day(period.end_date)}` : `Per ${day(period.end_date)}`;
}

export function incomeLabel(value: string) {
  return value.startsWith("-") ? "Rugi periode" : "Laba periode";
}
