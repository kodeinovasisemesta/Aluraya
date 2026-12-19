// Label pasien (B2): isi bawaan, bisa diubah nanti (keputusan tertunda no. 4).
export function labelCopies(value: string): number | null {
  if (!/^\d{1,2}$/.test(value.trim())) return null;
  const n = Number(value);
  return n >= 1 && n <= 20 ? n : null;
}

export function labelSex(sex: string): string {
  return ({ male: "L", female: "P" } as Record<string, string>)[sex] ?? "-";
}

export function labelBirth(date: string | null): string {
  if (!date || !/^\d{4}-\d{2}-\d{2}$/.test(date)) return "—";
  const [y, m, d] = date.split("-");
  return `${d}-${m}-${y}`;
}
