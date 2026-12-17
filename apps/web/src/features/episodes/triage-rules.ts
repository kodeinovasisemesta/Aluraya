// Aturan formulir triase IGD (tanpa React, dapat diuji dengan node --test).
//
// Aplikasi TIDAK memiliki angka klinis bawaan. Penanda tanda bahaya hanya
// dihitung dari objek `danger_thresholds` pada protokol triase yang diterbitkan
// melalui Governance (lihat docs/PANDUAN-AMBANG-TRIASE.md). Tanpa protokol
// yang memuat ambang sah, formulir tetap dapat diisi tetapi tidak menandai bahaya.
// Penanda hanya membantu; tingkat triase tetap dipilih petugas dari protokol RS.

export type Option = { value: string; label: string };
export type Group = { key: string; title: string; options: Option[]; multi?: boolean; required?: boolean; when?: (state: Selection) => boolean };
export type Selection = Record<string, string[]>;

export type VitalRange = { min?: number; max?: number };
export type DangerAgeGroup = { code: string; label: string; vitals: Record<string, VitalRange> };
export type DangerThresholds = { source: string; age_groups: DangerAgeGroup[]; gcs_danger_at_or_below?: number; pain_danger_at_or_above?: number; response_target_minutes?: number; danger_signs: string[] };
export type DangerParse = { thresholds: DangerThresholds | null; error: string };

export type TriageVital = { code: string; value: string; unit: string };
export type TriageChecklistResult = { complete: boolean; missing: string[]; text: string; vitals: TriageVital[]; dangers: string[]; responseMinutes: number | null };
export type TriageTiming = { arrivedAt?: string; contactAt: string; targetMinutes?: number | null; levelLabel?: string };

const opt = (label: string): Option => ({ value: label, label });

// Kategori usia bila protokol belum mendefinisikan kelompok usia sendiri.
// Ini pilihan deskriptif untuk catatan, bukan ambang klinis.
export const fallbackAgeGroups = ["Bayi < 1 tahun", "Balita 1–4 tahun", "Anak 5–12 tahun", "Remaja / dewasa ≥ 13 tahun"];

export function triageGroups(ageLabels: string[] = fallbackAgeGroups): { section: string; groups: Group[] }[] {
  return [
    { section: "Kedatangan", groups: [
      { key: "round", title: "Jenis penilaian", required: true, options: [opt("Triase awal"), opt("Triase ulang (kondisi berubah)")] },
      { key: "alive", title: "Kondisi saat tiba", required: true, options: [opt("Ada tanda kehidupan"), opt("Meninggal saat tiba (DOA)")] },
      { key: "age", title: "Kelompok usia", required: true, options: ageLabels.map(opt) },
      { key: "arrival", title: "Cara datang", required: true, options: ["Datang sendiri", "Diantar keluarga/warga", "Ambulans / 118", "Rujukan faskes lain", "Diantar polisi"].map(opt) },
      { key: "case", title: "Jenis kasus", required: true, options: [opt("Trauma"), opt("Non-trauma")] },
      { key: "mechanism", title: "Mekanisme cedera", multi: true, when: s => s.case?.includes("Trauma") ?? false, options: ["Kecelakaan lalu lintas", "Jatuh dari ketinggian", "Kekerasan / luka tusuk", "Luka bakar", "Kecelakaan kerja", "Gigitan hewan"].map(opt) },
      { key: "complaint", title: "Keluhan utama", multi: true, required: true, options: ["Nyeri dada", "Sesak napas", "Penurunan kesadaran", "Kejang", "Lemah separuh badan / bicara pelo", "Nyeri kepala hebat", "Perdarahan", "Luka / cedera", "Nyeri perut", "Muntah / diare", "Demam", "Nyeri anggota gerak", "Keracunan / overdosis", "Gangguan perilaku"].map(opt) },
    ] },
    { section: "A — Airway", groups: [
      { key: "airway", title: "Jalan napas", required: true, options: ["Paten", "Sumbatan parsial (snoring/gurgling/stridor)", "Sumbatan total"].map(opt) },
    ] },
    { section: "B — Breathing", groups: [
      { key: "breathing", title: "Pernapasan", required: true, options: ["Spontan, normal", "Takipnea / sesak", "Retraksi / otot bantu napas", "Dangkal / tidak teratur", "Apnea"].map(opt) },
    ] },
    { section: "C — Circulation", groups: [
      { key: "pulse", title: "Nadi", required: true, options: ["Kuat, teratur", "Lemah / cepat", "Tidak teraba"].map(opt) },
      { key: "skin", title: "Akral & kulit", multi: true, options: ["Akral hangat", "Akral dingin / basah", "Pucat", "Sianosis"].map(opt) },
      { key: "crt", title: "CRT", options: ["< 2 detik", "> 2 detik"].map(opt) },
      { key: "bleeding", title: "Perdarahan", options: ["Tidak ada", "Terkontrol", "Aktif, tidak terkontrol"].map(opt) },
    ] },
    { section: "D — Disability", groups: [
      { key: "avpu", title: "Kesadaran (AVPU)", required: true, options: ["Alert", "Verbal", "Pain", "Unresponsive"].map(opt) },
      { key: "pupil", title: "Pupil", options: ["Isokor", "Anisokor", "Tidak diperiksa"].map(opt) },
      { key: "seizure", title: "Kejang saat diperiksa", options: ["Tidak", "Ya"].map(opt) },
    ] },
    { section: "E — Exposure", groups: [
      { key: "exposure", title: "Temuan tubuh", multi: true, options: ["Tidak ada jejas", "Luka terbuka", "Jejas / memar", "Deformitas / curiga fraktur", "Luka bakar", "Ruam / reaksi alergi kulit"].map(opt) },
    ] },
    { section: "Riwayat singkat", groups: [
      { key: "allergy", title: "Alergi", required: true, multi: true, options: ["Tidak ada", "Alergi obat", "Alergi makanan", "Tidak diketahui"].map(opt) },
      { key: "meds", title: "Obat rutin", multi: true, options: ["Tidak ada", "Antikoagulan / antiplatelet", "Insulin / obat diabetes", "Obat hipertensi / jantung", "Obat kejang", "Tidak diketahui"].map(opt) },
      { key: "comorbid", title: "Penyakit penyerta", multi: true, options: ["Tidak ada", "Diabetes", "Hipertensi", "Penyakit jantung", "Asma / PPOK", "Riwayat stroke", "Penyakit ginjal", "Hamil"].map(opt) },
    ] },
    { section: "Perkiraan kebutuhan sumber daya", groups: [
      { key: "resources", title: "Pemeriksaan / tindakan yang diperkirakan", multi: true, options: ["Tidak ada (cukup pemeriksaan fisik)", "Laboratorium", "EKG", "Rontgen", "CT scan / USG", "Cairan infus", "Obat IV / IM / nebulisasi", "Konsul spesialis", "Tindakan sederhana (jahit/bidai)", "Tindakan kompleks / sedasi"].map(opt) },
    ] },
    { section: "Lainnya", groups: [
      { key: "pain", title: "Skala nyeri (0–10)", options: Array.from({ length: 11 }, (_, i) => opt(String(i))) },
      { key: "special", title: "Kondisi khusus", multi: true, options: ["Lansia ≥ 65 tahun", "Disabilitas", "Risiko jatuh", "Curiga infeksi menular / isolasi", "Gangguan jiwa / risiko kekerasan"].map(opt) },
    ] },
  ];
}

// Batas masuk akal input (menolak salah ketik), bukan ambang klinis. Sama dengan backend.
export const vitalFields: { code: string; label: string; unit: string; display: string; min: number; max: number }[] = [
  { code: "systolic_bp", label: "TD sistolik", unit: "mmHg", display: "mmHg", min: 0, max: 300 },
  { code: "diastolic_bp", label: "TD diastolik", unit: "mmHg", display: "mmHg", min: 0, max: 200 },
  { code: "heart_rate", label: "Nadi", unit: "beats/min", display: "x/mnt", min: 0, max: 300 },
  { code: "respiratory_rate", label: "Napas", unit: "breaths/min", display: "x/mnt", min: 0, max: 100 },
  { code: "temperature", label: "Suhu", unit: "C", display: "°C", min: 25, max: 45 },
  { code: "spo2", label: "SpO₂", unit: "%", display: "%", min: 0, max: 100 },
  { code: "weight", label: "Berat badan", unit: "kg", display: "kg", min: 0, max: 400 },
];
const thresholdVitals = ["systolic_bp", "diastolic_bp", "heart_rate", "respiratory_rate", "temperature", "spo2"];

export const gcsParts = [{ key: "E", label: "GCS Eye (1–4)", max: 4 }, { key: "V", label: "GCS Verbal (1–5)", max: 5 }, { key: "M", label: "GCS Motor (1–6)", max: 6 }];

const invalidThresholds = "Ambang tanda bahaya pada protokol ini tidak sesuai format, sehingga penanda bahaya tidak ditampilkan. Hubungi pemilik protokol di Governance.";
const isNum = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);
const whole = (v: unknown, lo: number, hi: number) => v === undefined || (isNum(v) && Number.isInteger(v) && v >= lo && v <= hi);
const text = (v: unknown, lo: number, hi: number): v is string => typeof v === "string" && v.trim() === v && [...v].length >= lo && [...v].length <= hi;

/** Membaca `danger_thresholds` dari body protokol. Format salah → tanpa penanda (fail closed). */
export function parseDangerThresholds(raw: unknown): DangerParse {
  if (raw === undefined || raw === null) return { thresholds: null, error: "" };
  const fail = { thresholds: null, error: invalidThresholds };
  if (typeof raw !== "object" || Array.isArray(raw)) return fail;
  const t = raw as Record<string, unknown>;
  const known = ["source", "age_groups", "gcs_danger_at_or_below", "pain_danger_at_or_above", "response_target_minutes", "danger_signs"];
  if (Object.keys(t).some(key => !known.includes(key))) return fail;
  const ages = t.age_groups ?? [], signs = t.danger_signs ?? [];
  if (!text(t.source, 5, 300) || !Array.isArray(ages) || ages.length > 10 || !Array.isArray(signs) || signs.length > 100) return fail;
  if (!whole(t.gcs_danger_at_or_below, 3, 15) || !whole(t.pain_danger_at_or_above, 0, 10) || !whole(t.response_target_minutes, 1, 120)) return fail;
  const groups: DangerAgeGroup[] = [], codes = new Set<string>(), labels = new Set<string>();
  let rules = 0;
  for (const item of ages) {
    if (!item || typeof item !== "object") return fail;
    const g = item as { code?: unknown; label?: unknown; vitals?: unknown };
    if (!text(g.code, 1, 64) || !/^[A-Za-z0-9][A-Za-z0-9_.-]*$/.test(g.code) || !text(g.label, 2, 100) || codes.has(g.code) || labels.has(g.label)) return fail;
    if (!g.vitals || typeof g.vitals !== "object" || Array.isArray(g.vitals) || !Object.keys(g.vitals).length) return fail;
    const vitals: Record<string, VitalRange> = {};
    for (const [code, range] of Object.entries(g.vitals as Record<string, unknown>)) {
      const field = vitalFields.find(row => row.code === code);
      if (!field || !thresholdVitals.includes(code) || !range || typeof range !== "object") return fail;
      const r = range as Record<string, unknown>;
      if (Object.keys(r).some(key => key !== "min" && key !== "max") || (r.min === undefined && r.max === undefined)) return fail;
      for (const v of [r.min, r.max]) if (v !== undefined && (!isNum(v) || v < field.min || v > field.max || Math.abs(Math.round(v * 10) - v * 10) > 1e-6)) return fail;
      if (isNum(r.min) && isNum(r.max) && r.min >= r.max) return fail;
      vitals[code] = { ...(isNum(r.min) ? { min: r.min } : {}), ...(isNum(r.max) ? { max: r.max } : {}) };
      rules++;
    }
    codes.add(g.code); labels.add(g.label);
    groups.push({ code: g.code, label: g.label, vitals });
  }
  const seen = new Set<string>();
  for (const s of signs) { if (!text(s, 1, 120) || seen.has(s)) return fail; seen.add(s); rules++; }
  if (t.gcs_danger_at_or_below !== undefined) rules++;
  if (t.pain_danger_at_or_above !== undefined) rules++;
  if (!rules) return fail;
  return { thresholds: { source: t.source, age_groups: groups, danger_signs: [...seen], ...(isNum(t.gcs_danger_at_or_below) ? { gcs_danger_at_or_below: t.gcs_danger_at_or_below } : {}), ...(isNum(t.pain_danger_at_or_above) ? { pain_danger_at_or_above: t.pain_danger_at_or_above } : {}), ...(isNum(t.response_target_minutes) ? { response_target_minutes: t.response_target_minutes } : {}) }, error: "" };
}

/** Apakah pilihan checklist ditandai bahaya menurut protokol aktif. */
export function optionIsDanger(group: string, value: string, danger: DangerThresholds | null | undefined) {
  if (!danger) return false;
  if (group === "pain") return danger.pain_danger_at_or_above !== undefined && Number(value) >= danger.pain_danger_at_or_above;
  return danger.danger_signs.includes(value);
}

function numeric(raw: string) { const value = raw.trim().replace(",", "."); return /^\d{1,3}(\.\d{1,2})?$/.test(value) ? value : ""; }

export function wib(value?: string) { if (!value) return ""; const date = new Date(value); return Number.isNaN(date.getTime()) ? "" : date.toLocaleString("id-ID", { timeZone: "Asia/Jakarta", day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }) + " WIB"; }

export function composeTriage(selection: Selection, vitals: Record<string, string>, gcs: Record<string, string>, note: string, timing: TriageTiming = { contactAt: "" }, danger: DangerThresholds | null = null): TriageChecklistResult {
  const doa = selection.alive?.includes("Meninggal saat tiba (DOA)") ?? false;
  const sections = triageGroups(danger?.age_groups.length ? danger.age_groups.map(group => group.label) : fallbackAgeGroups);
  const all = sections.flatMap(section => section.groups);
  const visible = all.filter(group => !group.when || group.when(selection));
  const essential = new Set(["round", "alive", "arrival"]);
  const missing = visible.filter(group => group.required && (!doa || essential.has(group.key)) && !(selection[group.key]?.length)).map(group => group.title);
  const arrived = timing.arrivedAt ? new Date(timing.arrivedAt).getTime() : NaN, contact = timing.contactAt ? new Date(timing.contactAt).getTime() : NaN;
  const responseMinutes = Number.isFinite(arrived) && Number.isFinite(contact) ? Math.max(0, Math.round((contact - arrived) / 60000)) : null;
  if (!timing.contactAt) missing.push("Waktu kontak pertama petugas");
  const dangers: string[] = [];
  if (danger) for (const group of visible) for (const value of selection[group.key] ?? []) if (optionIsDanger(group.key, value, danger)) dangers.push(`${group.title}: ${value}`);
  const gcsValues = gcsParts.map(part => Number(gcs[part.key] || 0));
  const gcsTotal = gcsValues.every(v => v > 0) ? gcsValues.reduce((a, b) => a + b, 0) : 0;
  if (danger?.gcs_danger_at_or_below !== undefined && gcsTotal && gcsTotal <= danger.gcs_danger_at_or_below) dangers.push(`GCS ${gcsTotal} (≤ ${danger.gcs_danger_at_or_below})`);
  const parsed: TriageVital[] = [], vitalText: string[] = [], invalid: string[] = [];
  for (const field of vitalFields) {
    const raw = vitals[field.code] ?? ""; if (!raw.trim()) continue;
    const value = numeric(raw), n = Number(value);
    if (!value || n < field.min || n > field.max) { invalid.push(field.label); continue; }
    parsed.push({ code: field.code, value, unit: field.unit });
  }
  const v = Object.fromEntries(parsed.map(item => [item.code, item.value]));
  const ageGroup = danger?.age_groups.find(group => selection.age?.includes(group.label));
  if (ageGroup) for (const field of vitalFields) {
    const range = ageGroup.vitals[field.code], raw = v[field.code];
    if (!range || raw === undefined) continue;
    const n = Number(raw), below = range.min !== undefined && n < range.min, above = range.max !== undefined && n > range.max;
    if (below || above) dangers.push(`${field.label} ${raw} ${field.display} (batas ${range.min ?? "–"}–${range.max ?? "–"}, ${ageGroup.label})`);
  }
  if (v.systolic_bp || v.diastolic_bp) vitalText.push(`TD ${v.systolic_bp ?? "-"}/${v.diastolic_bp ?? "-"} mmHg`);
  if (v.heart_rate) vitalText.push(`nadi ${v.heart_rate} x/mnt`);
  if (v.respiratory_rate) vitalText.push(`napas ${v.respiratory_rate} x/mnt`);
  if (v.temperature) vitalText.push(`suhu ${v.temperature} °C`);
  if (v.spo2) vitalText.push(`SpO₂ ${v.spo2}%`);
  if (v.weight) vitalText.push(`BB ${v.weight} kg`);
  const line = (key: string) => (selection[key] ?? []).join(", ");
  const rows: string[] = [`${line("round") || "Triase"} IGD (formulir checklist)`];
  const add = (label: string, value: string) => { if (value) rows.push(`${label}: ${value}`); };
  const target = danger?.response_target_minutes;
  add("Waktu tiba", wib(timing.arrivedAt));
  add("Kontak pertama petugas", wib(timing.contactAt));
  if (responseMinutes !== null) add("Waktu tanggap", `${responseMinutes} menit${target !== undefined && responseMinutes > target ? ` (melebihi target ${target} menit)` : ""}`);
  add("Kategori dipilih", timing.levelLabel ?? "");
  if (timing.targetMinutes !== null && timing.targetMinutes !== undefined) add("Target penanganan kategori", timing.targetMinutes === 0 ? "segera" : `≤ ${timing.targetMinutes} menit`);
  add("Kondisi saat tiba", line("alive"));
  add("Kelompok usia", line("age"));
  add("Cara datang", line("arrival"));
  add("Jenis kasus", [line("case"), line("mechanism")].filter(Boolean).join(" — "));
  add("Keluhan utama", line("complaint"));
  add("A (Airway)", line("airway"));
  add("B (Breathing)", line("breathing"));
  add("C (Circulation)", [line("pulse") && `nadi ${line("pulse").toLowerCase()}`, line("skin"), line("crt") && `CRT ${line("crt")}`, line("bleeding") && `perdarahan ${line("bleeding").toLowerCase()}`].filter(Boolean).join("; "));
  add("D (Disability)", [line("avpu") && `AVPU ${line("avpu")}`, gcsTotal ? `GCS E${gcs.E}V${gcs.V}M${gcs.M} = ${gcsTotal}` : "", line("pupil") && `pupil ${line("pupil").toLowerCase()}`, line("seizure") && `kejang: ${line("seizure").toLowerCase()}`].filter(Boolean).join("; "));
  add("E (Exposure)", line("exposure"));
  add("Tanda vital", vitalText.join(", "));
  add("Skala nyeri", line("pain") && `${line("pain")}/10`);
  add("Alergi", line("allergy"));
  add("Obat rutin", line("meds"));
  add("Penyakit penyerta", line("comorbid"));
  const resources = (selection.resources ?? []).filter(item => !item.startsWith("Tidak ada"));
  add("Perkiraan sumber daya", line("resources") && `${line("resources")} (${resources.length} jenis)`);
  add("Kondisi khusus", line("special"));
  add("Tanda bahaya", dangers.join("; "));
  add("Acuan tanda bahaya", danger ? danger.source : "tidak ada ambang dari protokol RS; penanda tidak dihitung");
  add("Catatan tambahan", note.trim());
  if (invalid.length) missing.push(`Tanda vital tidak sah: ${invalid.join(", ")}`);
  return { complete: missing.length === 0, missing, text: rows.join("\n"), vitals: parsed, dangers, responseMinutes };
}
