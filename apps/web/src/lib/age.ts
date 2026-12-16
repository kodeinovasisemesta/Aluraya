const UNKNOWN = "Usia belum diketahui";
const wibDate = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit" });

function parts(value: string) {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value);
  return match ? [Number(match[1]), Number(match[2]), Number(match[3])] as const : null;
}

/** Usia kalender (WIB) dari tanggal lahir: "36 thn", "7 bln" atau "6 hr". */
export function ageLabel(birthDate: string | null | undefined, now: Date): string {
  const born = birthDate ? parts(birthDate) : null, today = parts(wibDate.format(now));
  if (!born || !today) return UNKNOWN;
  const [by, bm, bd] = born, [ty, tm, td] = today;
  const days = Math.round((Date.UTC(ty, tm - 1, td) - Date.UTC(by, bm - 1, bd)) / 86_400_000);
  if (Number.isNaN(days) || days < 0) return UNKNOWN;
  const months = (ty - by) * 12 + (tm - bm) - (td < bd ? 1 : 0);
  if (months >= 12) return `${Math.floor(months / 12)} thn`;
  if (months >= 1) return `${months} bln`;
  return `${days} hr`;
}
