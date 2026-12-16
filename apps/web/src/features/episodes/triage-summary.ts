export const TRIAGE_CODES = ["ATS1", "ATS2", "MERAH", "ATS3", "KUNING", "ATS4", "HIJAU", "ATS5", "HITAM"] as const;
export type TriageCode = typeof TRIAGE_CODES[number];

/** Jumlah pasien per kategori triase pada daftar papan; kode tak dikenal masuk "other", tanpa triase masuk "untriaged". */
export function triageSummary(items: { id: string }[], triage: Record<string, { level_code: string }> = {}) {
  const counts = Object.fromEntries(TRIAGE_CODES.map(code => [code, 0])) as Record<TriageCode, number>;
  let untriaged = 0, other = 0;
  for (const item of items) {
    const code = triage[item.id]?.level_code;
    if (!code) untriaged++;
    else if ((TRIAGE_CODES as readonly string[]).includes(code)) counts[code as TriageCode]++;
    else other++;
  }
  return { counts, untriaged, other };
}
