// Logika murni asesmen awal keperawatan: pilihan keluhan dan instrumen
// skrining dari Governance. Butir, skor dan kategori risiko hanya berasal dari
// instrumen terbit yang disahkan RS; aplikasi tidak memiliki skor bawaan.
// Hasil di layar hanya pratinjau: server menghitung ulang dari instrumen terbit.
// Panduan: docs/PANDUAN-INSTRUMEN-SKRINING.md

export type ScreeningOption = { code: string; label: string; score: number };
export type ScreeningItem = { code: string; label: string; options: ScreeningOption[] };
export type ScreeningBand = { code: string; label: string; min_score: number; max_score: number; follow_up?: string };
export type ScreeningInstrument = { domain: string; source: string; applies_to?: string; settings?: string[]; items: ScreeningItem[]; bands: ScreeningBand[] };
export type InstrumentRef = { id: string; title: string; content_hash: string; instrument: ScreeningInstrument };
export type ScreeningPreview = { complete: boolean; total: number; band: ScreeningBand | null };

export const screeningDomains: Record<string, string> = {
  pain: "Skrining nyeri",
  fall_risk: "Risiko jatuh",
  nutrition: "Skrining gizi",
  functional: "Status fungsional",
  other: "Skrining lain",
};

export const screeningSettings: Record<string, string> = { outpatient: "Rawat jalan", emergency: "IGD", inpatient: "Rawat inap" };
// Bentuk di tengah kalimat; "IGD" tetap huruf besar.
export const screeningSettingsInline: Record<string, string> = { outpatient: "rawat jalan", emergency: "IGD", inpatient: "rawat inap" };

// Instrumen tanpa "settings" hanya untuk rawat jalan (sama dengan aturan server).
export function screeningAppliesTo(instrument: ScreeningInstrument, encounterKind: string) {
  return instrument.settings?.length ? instrument.settings.includes(encounterKind) : encounterKind === "outpatient";
}

// Sama dengan aturan server. Di IGD asesmen awal dicatat terpisah setelah triase.
export function structuredAssessmentAllowed(encounterKind: string) {
  return encounterKind === "outpatient" || encounterKind === "inpatient" || encounterKind === "emergency";
}

export function settingLabels(instrument: ScreeningInstrument) {
  return (instrument.settings?.length ? instrument.settings : ["outpatient"]).map(code => screeningSettings[code] ?? code).join(", ");
}

// Daftar keluhan untuk mempercepat isian; bukan aturan klinis dan tidak memberi skor.
export const complaintOptions = [
  "Demam", "Batuk", "Pilek", "Sakit tenggorokan", "Sesak napas", "Nyeri dada", "Nyeri kepala", "Pusing",
  "Nyeri perut", "Mual", "Muntah", "Diare", "Sulit buang air besar", "Nyeri saat buang air kecil",
  "Nyeri sendi / otot", "Luka", "Gatal / ruam kulit", "Gangguan penglihatan", "Gangguan pendengaran",
  "Lemas", "Kontrol rutin", "Ambil hasil pemeriksaan",
];

const code = /^[A-Z0-9][A-Z0-9_-]{0,39}$/;
const whole = (v: unknown, lo: number, hi: number): v is number => typeof v === "number" && Number.isInteger(v) && v >= lo && v <= hi;
const label = (v: unknown, lo: number, hi: number): v is string => typeof v === "string" && v.trim() === v && v.length >= lo && v.length <= hi;

// Sama dengan aturan server; bila tidak sah, instrumen tidak ditawarkan.
export function parseScreeningInstrument(body: string | undefined): ScreeningInstrument | null {
  let raw: Record<string, unknown>;
  try { raw = JSON.parse(body ?? ""); } catch { return null; }
  if (!raw || raw.purpose !== "nursing_screening" || !(String(raw.domain) in screeningDomains) || !label(raw.source, 5, 300)) return null;
  const settings = raw.settings;
  if (settings !== undefined && (!Array.isArray(settings) || !settings.length || settings.length > 3 || new Set(settings).size !== settings.length || settings.some(v => !(String(v) in screeningSettings)))) return null;
  const items = raw.items, bands = raw.bands;
  if (!Array.isArray(items) || items.length < 1 || items.length > 30 || !Array.isArray(bands) || bands.length < 1 || bands.length > 10) return null;
  let min = 0, max = 0;
  const itemCodes = new Set<string>();
  for (const item of items) {
    if (!item || !code.test(item.code) || !label(item.label, 2, 300) || itemCodes.has(item.code) || !Array.isArray(item.options) || item.options.length < 2 || item.options.length > 20) return null;
    itemCodes.add(item.code);
    const optionCodes = new Set<string>();
    for (const option of item.options) {
      if (!option || !code.test(option.code) || !label(option.label, 1, 200) || optionCodes.has(option.code) || !whole(option.score, 0, 100)) return null;
      optionCodes.add(option.code);
    }
    const scores = item.options.map((option: ScreeningOption) => option.score);
    min += Math.min(...scores); max += Math.max(...scores);
  }
  let next = min;
  const bandCodes = new Set<string>();
  for (const band of [...bands].sort((a, b) => a.min_score - b.min_score)) {
    if (!band || !code.test(band.code) || bandCodes.has(band.code) || !label(band.label, 2, 100) || !whole(band.min_score, 0, 3000) || !whole(band.max_score, 0, 3000) || band.min_score !== next || band.max_score < band.min_score) return null;
    bandCodes.add(band.code); next = band.max_score + 1;
  }
  if (next - 1 !== max) return null;
  return { domain: String(raw.domain), source: String(raw.source), applies_to: typeof raw.applies_to === "string" ? raw.applies_to : undefined, settings: Array.isArray(settings) ? settings.map(String) : undefined, items, bands };
}

export function screeningInstruments(rows: { id: string; title?: string; content_hash?: string; body?: string; snapshot?: { body?: string } }[]): InstrumentRef[] {
  return rows.flatMap(row => {
    const instrument = parseScreeningInstrument(row.body ?? row.snapshot?.body);
    return instrument && row.content_hash ? [{ id: row.id, title: row.title ?? row.id, content_hash: row.content_hash, instrument }] : [];
  });
}

export function previewScreening(instrument: ScreeningInstrument, answers: Record<string, string>): ScreeningPreview {
  let total = 0, complete = true;
  for (const item of instrument.items) {
    const option = item.options.find(row => row.code === answers[item.code]);
    if (option) total += option.score; else complete = false;
  }
  const band = complete ? instrument.bands.find(row => total >= row.min_score && total <= row.max_score) ?? null : null;
  return { complete, total, band };
}

export function complaintText(options: string[], note: string) {
  const trimmed = note.trim();
  return options.join(", ") + (trimmed ? `. Catatan: ${trimmed}` : "");
}
