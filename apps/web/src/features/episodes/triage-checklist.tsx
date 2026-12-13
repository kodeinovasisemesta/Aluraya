"use client";

import { useEffect, useMemo, useState } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { jakartaInput, utcInput } from "@/features/billing/shared";

// Formulir triase IGD berbasis pilihan (checklist). Semua pilihan disusun menjadi
// teks asesmen RME yang konsisten dan tanda vital terstruktur. Sistem hanya
// menyorot tanda bahaya; tingkat triase tetap dipilih dokter dari protokol RS.

type Option = { value: string; label: string; danger?: boolean };
type Group = { key: string; title: string; options: Option[]; multi?: boolean; required?: boolean; when?: (state: Selection) => boolean };
type Selection = Record<string, string[]>;

export type TriageVital = { code: string; value: string; unit: string };
export type TriageChecklistResult = { complete: boolean; missing: string[]; text: string; vitals: TriageVital[]; dangers: string[]; responseMinutes: number | null };
export type TriageTiming = { arrivedAt?: string; contactAt: string; targetMinutes?: number | null; levelLabel?: string };

const opt = (label: string, danger = false): Option => ({ value: label, label, danger });

// Ambang peringatan bawaan per kelompok usia (hanya penanda, bukan penentu level).
// Sesuaikan dengan SOP/protokol IGD RS sebelum dipakai nyata.
export const ageGroups = [
  { label: "Bayi < 1 tahun", hr: [100, 180], rr: [25, 60], sbp: 70 },
  { label: "Balita 1–4 tahun", hr: [80, 160], rr: [20, 40], sbp: 75 },
  { label: "Anak 5–12 tahun", hr: [70, 140], rr: [15, 30], sbp: 80 },
  { label: "Remaja / dewasa ≥ 13 tahun", hr: [40, 130], rr: [8, 30], sbp: 90 },
];

export const triageGroups: { section: string; groups: Group[] }[] = [
  { section: "Kedatangan", groups: [
    { key: "round", title: "Jenis penilaian", required: true, options: [opt("Triase awal"), opt("Triase ulang (kondisi berubah)")] },
    { key: "alive", title: "Kondisi saat tiba", required: true, options: [opt("Ada tanda kehidupan"), opt("Meninggal saat tiba (DOA)", true)] },
    { key: "age", title: "Kelompok usia", required: true, options: ageGroups.map(group => opt(group.label)) },
    { key: "arrival", title: "Cara datang", required: true, options: ["Datang sendiri", "Diantar keluarga/warga", "Ambulans / 118", "Rujukan faskes lain", "Diantar polisi"].map(v => opt(v)) },
    { key: "case", title: "Jenis kasus", required: true, options: [opt("Trauma"), opt("Non-trauma")] },
    { key: "mechanism", title: "Mekanisme cedera", multi: true, when: s => s.case?.includes("Trauma") ?? false, options: ["Kecelakaan lalu lintas", "Jatuh dari ketinggian", "Kekerasan / luka tusuk", "Luka bakar", "Kecelakaan kerja", "Gigitan hewan"].map(v => opt(v)) },
    { key: "complaint", title: "Keluhan utama", multi: true, required: true, options: [opt("Nyeri dada", true), opt("Sesak napas"), opt("Penurunan kesadaran", true), opt("Kejang", true), opt("Lemah separuh badan / bicara pelo", true), opt("Nyeri kepala hebat"), opt("Perdarahan"), opt("Luka / cedera"), opt("Nyeri perut"), opt("Muntah / diare"), opt("Demam"), opt("Nyeri anggota gerak"), opt("Keracunan / overdosis", true), opt("Gangguan perilaku")] },
  ] },
  { section: "A — Airway", groups: [
    { key: "airway", title: "Jalan napas", required: true, options: [opt("Paten"), opt("Sumbatan parsial (snoring/gurgling/stridor)", true), opt("Sumbatan total", true)] },
  ] },
  { section: "B — Breathing", groups: [
    { key: "breathing", title: "Pernapasan", required: true, options: [opt("Spontan, normal"), opt("Takipnea / sesak"), opt("Retraksi / otot bantu napas", true), opt("Dangkal / tidak teratur", true), opt("Apnea", true)] },
  ] },
  { section: "C — Circulation", groups: [
    { key: "pulse", title: "Nadi", required: true, options: [opt("Kuat, teratur"), opt("Lemah / cepat", true), opt("Tidak teraba", true)] },
    { key: "skin", title: "Akral & kulit", multi: true, options: [opt("Akral hangat"), opt("Akral dingin / basah", true), opt("Pucat"), opt("Sianosis", true)] },
    { key: "crt", title: "CRT", options: [opt("< 2 detik"), opt("> 2 detik", true)] },
    { key: "bleeding", title: "Perdarahan", options: [opt("Tidak ada"), opt("Terkontrol"), opt("Aktif, tidak terkontrol", true)] },
  ] },
  { section: "D — Disability", groups: [
    { key: "avpu", title: "Kesadaran (AVPU)", required: true, options: [opt("Alert"), opt("Verbal"), opt("Pain", true), opt("Unresponsive", true)] },
    { key: "pupil", title: "Pupil", options: [opt("Isokor"), opt("Anisokor", true), opt("Tidak diperiksa")] },
    { key: "seizure", title: "Kejang saat diperiksa", options: [opt("Tidak"), opt("Ya", true)] },
  ] },
  { section: "E — Exposure", groups: [
    { key: "exposure", title: "Temuan tubuh", multi: true, options: ["Tidak ada jejas", "Luka terbuka", "Jejas / memar", "Deformitas / curiga fraktur", "Luka bakar", "Ruam / reaksi alergi kulit"].map(v => opt(v)) },
  ] },
  { section: "Riwayat singkat", groups: [
    { key: "allergy", title: "Alergi", required: true, options: [opt("Tidak ada"), opt("Alergi obat"), opt("Alergi makanan"), opt("Tidak diketahui")], multi: true },
    { key: "meds", title: "Obat rutin", multi: true, options: ["Tidak ada", "Antikoagulan / antiplatelet", "Insulin / obat diabetes", "Obat hipertensi / jantung", "Obat kejang", "Tidak diketahui"].map(v => opt(v)) },
    { key: "comorbid", title: "Penyakit penyerta", multi: true, options: ["Tidak ada", "Diabetes", "Hipertensi", "Penyakit jantung", "Asma / PPOK", "Riwayat stroke", "Penyakit ginjal", "Hamil"].map(v => opt(v)) },
  ] },
  { section: "Perkiraan kebutuhan sumber daya", groups: [
    { key: "resources", title: "Pemeriksaan / tindakan yang diperkirakan", multi: true, options: ["Tidak ada (cukup pemeriksaan fisik)", "Laboratorium", "EKG", "Rontgen", "CT scan / USG", "Cairan infus", "Obat IV / IM / nebulisasi", "Konsul spesialis", "Tindakan sederhana (jahit/bidai)", "Tindakan kompleks / sedasi"].map(v => opt(v)) },
  ] },
  { section: "Lainnya", groups: [
    { key: "pain", title: "Skala nyeri (0–10)", options: Array.from({ length: 11 }, (_, i) => opt(String(i), i >= 8)) },
    { key: "special", title: "Kondisi khusus", multi: true, options: ["Lansia ≥ 65 tahun", "Disabilitas", "Risiko jatuh", "Curiga infeksi menular / isolasi", "Gangguan jiwa / risiko kekerasan"].map(v => opt(v)) },
  ] },
];

const vitalFields: { code: string; label: string; unit: string; display: string; min: number; max: number }[] = [
  { code: "systolic_bp", label: "TD sistolik", unit: "mmHg", display: "mmHg", min: 0, max: 300 },
  { code: "diastolic_bp", label: "TD diastolik", unit: "mmHg", display: "mmHg", min: 0, max: 200 },
  { code: "heart_rate", label: "Nadi", unit: "beats/min", display: "x/mnt", min: 0, max: 300 },
  { code: "respiratory_rate", label: "Napas", unit: "breaths/min", display: "x/mnt", min: 0, max: 100 },
  { code: "temperature", label: "Suhu", unit: "C", display: "°C", min: 25, max: 45 },
  { code: "spo2", label: "SpO₂", unit: "%", display: "%", min: 0, max: 100 },
  { code: "weight", label: "Berat badan", unit: "kg", display: "kg", min: 0, max: 400 },
];

const gcsParts = [{ key: "E", label: "GCS Eye (1–4)", max: 4 }, { key: "V", label: "GCS Verbal (1–5)", max: 5 }, { key: "M", label: "GCS Motor (1–6)", max: 6 }];

function numeric(raw: string) { const value = raw.trim().replace(",", "."); return /^\d{1,3}(\.\d{1,2})?$/.test(value) ? value : ""; }

function wib(value?: string) { if (!value) return ""; const date = new Date(value); return Number.isNaN(date.getTime()) ? "" : date.toLocaleString("id-ID", { timeZone: "Asia/Jakarta", day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }) + " WIB"; }

export function composeTriage(selection: Selection, vitals: Record<string, string>, gcs: Record<string, string>, note: string, timing: TriageTiming = { contactAt: "" }): TriageChecklistResult {
  const doa = selection.alive?.includes("Meninggal saat tiba (DOA)") ?? false;
  const all = triageGroups.flatMap(section => section.groups.map(group => ({ ...group, section: section.section })));
  const visible = all.filter(group => !group.when || group.when(selection));
  const essential = new Set(["round", "alive", "arrival"]);
  const missing = visible.filter(group => group.required && (!doa || essential.has(group.key)) && !(selection[group.key]?.length)).map(group => group.title);
  const age = ageGroups.find(group => selection.age?.includes(group.label)) ?? ageGroups[3];
  const arrived = timing.arrivedAt ? new Date(timing.arrivedAt).getTime() : NaN, contact = timing.contactAt ? new Date(timing.contactAt).getTime() : NaN;
  const responseMinutes = Number.isFinite(arrived) && Number.isFinite(contact) ? Math.max(0, Math.round((contact - arrived) / 60000)) : null;
  if (!timing.contactAt) missing.push("Waktu kontak pertama petugas");
  const dangers: string[] = [];
  for (const group of visible) for (const value of selection[group.key] ?? []) if (group.options.find(o => o.value === value)?.danger) dangers.push(`${group.title}: ${value}`);
  const gcsValues = gcsParts.map(part => Number(gcs[part.key] || 0));
  const gcsTotal = gcsValues.every(v => v > 0) ? gcsValues.reduce((a, b) => a + b, 0) : 0;
  if (gcsTotal && gcsTotal <= 8) dangers.push(`GCS ${gcsTotal} (≤ 8)`);
  const parsed: TriageVital[] = [], vitalText: string[] = [], invalid: string[] = [];
  for (const field of vitalFields) {
    const raw = vitals[field.code] ?? ""; if (!raw.trim()) continue;
    const value = numeric(raw), n = Number(value);
    if (!value || n < field.min || n > field.max) { invalid.push(field.label); continue; }
    parsed.push({ code: field.code, value, unit: field.unit });
  }
  const v = Object.fromEntries(parsed.map(item => [item.code, item.value]));
  if (v.systolic_bp && Number(v.systolic_bp) < age.sbp) dangers.push(`TD sistolik ${v.systolic_bp} mmHg (< ${age.sbp}, ${age.label})`);
  if (v.spo2 && Number(v.spo2) < 92) dangers.push(`SpO₂ ${v.spo2}% (< 92)`);
  if (v.respiratory_rate && (Number(v.respiratory_rate) > age.rr[1] || Number(v.respiratory_rate) < age.rr[0])) dangers.push(`Napas ${v.respiratory_rate} x/mnt (batas ${age.rr[0]}–${age.rr[1]}, ${age.label})`);
  if (v.heart_rate && (Number(v.heart_rate) > age.hr[1] || Number(v.heart_rate) < age.hr[0])) dangers.push(`Nadi ${v.heart_rate} x/mnt (batas ${age.hr[0]}–${age.hr[1]}, ${age.label})`);
  if (v.temperature && (Number(v.temperature) >= 40 || Number(v.temperature) < 35)) dangers.push(`Suhu ${v.temperature} °C`);
  if (v.systolic_bp || v.diastolic_bp) vitalText.push(`TD ${v.systolic_bp ?? "-"}/${v.diastolic_bp ?? "-"} mmHg`);
  if (v.heart_rate) vitalText.push(`nadi ${v.heart_rate} x/mnt`);
  if (v.respiratory_rate) vitalText.push(`napas ${v.respiratory_rate} x/mnt`);
  if (v.temperature) vitalText.push(`suhu ${v.temperature} °C`);
  if (v.spo2) vitalText.push(`SpO₂ ${v.spo2}%`);
  if (v.weight) vitalText.push(`BB ${v.weight} kg`);
  const line = (key: string) => (selection[key] ?? []).join(", ");
  const rows: string[] = [`${line("round") || "Triase"} IGD (formulir checklist)`];
  const add = (label: string, value: string) => { if (value) rows.push(`${label}: ${value}`); };
  add("Waktu tiba", wib(timing.arrivedAt));
  add("Kontak pertama petugas", wib(timing.contactAt));
  if (responseMinutes !== null) add("Waktu tanggap", `${responseMinutes} menit${responseMinutes > 5 ? " (melebihi 5 menit)" : ""}`);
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
  add("Catatan tambahan", note.trim());
  if (invalid.length) missing.push(`Tanda vital tidak sah: ${invalid.join(", ")}`);
  if (doa) dangers.unshift("Meninggal saat tiba (DOA) — pilih kategori sesuai protokol RS");
  return { complete: missing.length === 0, missing, text: rows.join("\n"), vitals: parsed, dangers, responseMinutes };
}

function Choice({ option, active, onClick }: { option: Option; active: boolean; onClick: () => void }) {
  return <Button type="button" size="xs" minH="32px" px="3" borderRadius="full" whiteSpace="normal" textAlign="left" variant={active ? "solid" : "outline"} colorPalette={option.danger ? "red" : "brand"} onClick={onClick} aria-pressed={active}>{active ? "✓ " : ""}{option.label}</Button>;
}


export function TriageChecklist({ onChange, arrivedAt, targetMinutes, levelLabel }: { onChange: (result: TriageChecklistResult) => void; arrivedAt?: string; targetMinutes?: number | null; levelLabel?: string }) {
  const [selection, setSelection] = useState<Selection>({ round: ["Triase awal"], alive: ["Ada tanda kehidupan"] }), [vitals, setVitals] = useState<Record<string, string>>({}), [gcs, setGcs] = useState<Record<string, string>>({}), [note, setNote] = useState(""), [contact, setContact] = useState(() => jakartaInput().slice(0, 16));
  let contactAt = ""; try { contactAt = contact ? utcInput(contact.length === 16 ? `${contact}:00.000` : contact) : ""; } catch { contactAt = ""; }
  const result = useMemo(() => composeTriage(selection, vitals, gcs, note, { arrivedAt, contactAt, targetMinutes, levelLabel }), [selection, vitals, gcs, note, arrivedAt, contactAt, targetMinutes, levelLabel]);
  useEffect(() => { onChange(result); }, [result, onChange]);
  function toggle(group: Group, value: string) {
    setSelection(current => {
      const now = current[group.key] ?? [];
      const next = group.multi ? (now.includes(value) ? now.filter(v => v !== value) : [...now, value]) : (now.includes(value) ? [] : [value]);
      const updated = { ...current, [group.key]: next };
      if (group.key === "case" && !next.includes("Trauma")) delete updated.mechanism;
      return updated;
    });
  }
  return <Box mt="4">
    <Box borderWidth="1px" borderColor="border.muted" borderRadius="md" p="3" mb="3">
      <Text fontSize="13px" fontWeight="semibold" mb="2">Waktu</Text>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="2" alignItems="end">
        <Box fontSize="12px"><Text color="fg.muted">Waktu tiba (registrasi)</Text><Text>{wib(arrivedAt) || "—"}</Text></Box>
        <Field.Root><Field.Label fontSize="12px">Kontak pertama petugas/dokter (WIB)</Field.Label><Input size="sm" type="datetime-local" value={contact} onChange={event => setContact(event.target.value)} /></Field.Root>
      </Grid>
      {result.responseMinutes !== null && <Text fontSize="12px" mt="2" color={result.responseMinutes > 5 ? "red.fg" : "fg.muted"}>Waktu tanggap: {result.responseMinutes} menit{result.responseMinutes > 5 ? " — melebihi standar pelayanan minimal (< 5 menit)" : " (sesuai standar < 5 menit)"}</Text>}
      {targetMinutes !== null && targetMinutes !== undefined && <Text fontSize="12px" mt="1">Target penanganan kategori terpilih: {targetMinutes === 0 ? "segera" : `≤ ${targetMinutes} menit`}</Text>}
    </Box>
    {triageGroups.map(section => <Box key={section.section} borderWidth="1px" borderColor="border.muted" borderRadius="md" p="3" mb="3">
      <Text fontSize="13px" fontWeight="semibold" mb="2">{section.section}</Text>
      {section.groups.filter(group => !group.when || group.when(selection)).map(group => <Box key={group.key} mb="3">
        <Text fontSize="12px" color="fg.muted" mb="1">{group.title}{group.required ? " *" : ""}{group.multi ? " · boleh lebih dari satu" : ""}</Text>
        <HStack gap="2" flexWrap="wrap">{group.options.map(option => <Choice key={option.value} option={option} active={(selection[group.key] ?? []).includes(option.value)} onClick={() => toggle(group, option.value)} />)}</HStack>
      </Box>)}
      {section.section === "D — Disability" && <Grid templateColumns="repeat(3, minmax(0,1fr))" gap="2" mb="2">{gcsParts.map(part => <Field.Root key={part.key}><Field.Label fontSize="12px">{part.label}</Field.Label><NativeSelect.Root size="sm"><NativeSelect.Field value={gcs[part.key] ?? ""} onChange={event => setGcs(current => ({ ...current, [part.key]: event.target.value }))}><option value="">–</option>{Array.from({ length: part.max }, (_, i) => <option key={i + 1} value={String(i + 1)}>{i + 1}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>)}</Grid>}
      {section.section === "C — Circulation" && <Text fontSize="11px" color="fg.muted">Isi angka tanda vital di bagian Tanda vital.</Text>}
    </Box>)}
    <Box borderWidth="1px" borderColor="border.muted" borderRadius="md" p="3" mb="3">
      <Text fontSize="13px" fontWeight="semibold" mb="2">Tanda vital (angka)</Text>
      <Grid templateColumns={{ base: "repeat(2, minmax(0,1fr))", md: "repeat(3, minmax(0,1fr))" }} gap="2">{vitalFields.map(field => <Field.Root key={field.code}><Field.Label fontSize="12px">{field.label} ({field.display})</Field.Label><Input size="sm" inputMode="decimal" value={vitals[field.code] ?? ""} onChange={event => setVitals(current => ({ ...current, [field.code]: event.target.value }))} maxLength={6} autoComplete="off" /></Field.Root>)}</Grid>
    </Box>
    <Field.Root mb="3"><Field.Label fontSize="12px">Catatan tambahan (opsional)</Field.Label><Textarea size="sm" value={note} onChange={event => setNote(event.target.value)} maxLength={500} minH="56px" /></Field.Root>
    {result.dangers.length > 0 && <Box borderRadius="md" p="3" mb="3" bg="red.subtle" color="red.fg" fontSize="12px"><Text fontWeight="semibold">Tanda bahaya ditemukan — pertimbangkan prioritas tertinggi sesuai protokol RS</Text>{result.dangers.map(item => <Text key={item}>• {item}</Text>)}</Box>}
    {!result.complete && <Text fontSize="11px" color="fg.muted" mb="2">Belum lengkap: {result.missing.join(", ")}</Text>}
    <Box borderRadius="md" p="3" bg="bg.muted" fontSize="12px" whiteSpace="pre-wrap"><Text fontWeight="semibold" mb="1">Pratinjau isi RME</Text>{result.text}</Box>
  </Box>;
}
