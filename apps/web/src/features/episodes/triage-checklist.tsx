"use client";

import { useEffect, useMemo, useState } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { jakartaInput, utcInput } from "@/features/billing/shared";
import { composeTriage, gcsParts, wib, optionIsDanger, triageGroups, vitalFields, type DangerThresholds, type Group, type Option, type Selection, type TriageChecklistResult } from "./triage-rules";

// Formulir triase IGD berbasis pilihan (checklist). Semua pilihan disusun menjadi
// teks asesmen RME yang konsisten dan tanda vital terstruktur. Penanda tanda bahaya
// hanya berasal dari ambang pada protokol triase yang diterbitkan RS (triage-rules.ts);
// tingkat triase tetap dipilih petugas dari protokol RS.

export type { TriageChecklistResult, TriageVital, DangerThresholds } from "./triage-rules";

function Choice({ option, active, danger, onClick }: { option: Option; active: boolean; danger: boolean; onClick: () => void }) {
  return <Button type="button" size="xs" minH="32px" px="3" borderRadius="full" whiteSpace="normal" textAlign="left" variant={active ? "solid" : "outline"} colorPalette={danger ? "red" : "brand"} onClick={onClick} aria-pressed={active}>{active ? "✓ " : ""}{option.label}</Button>;
}


export function TriageChecklist({ onChange, arrivedAt, targetMinutes, levelLabel, danger = null, dangerError = "", protocolChosen = false }: { onChange: (result: TriageChecklistResult) => void; arrivedAt?: string; targetMinutes?: number | null; levelLabel?: string; danger?: DangerThresholds | null; dangerError?: string; protocolChosen?: boolean }) {
  const [selection, setSelection] = useState<Selection>({ round: ["Triase awal"], alive: ["Ada tanda kehidupan"] }), [vitals, setVitals] = useState<Record<string, string>>({}), [gcs, setGcs] = useState<Record<string, string>>({}), [note, setNote] = useState(""), [contact, setContact] = useState(() => jakartaInput().slice(0, 16));
  let contactAt = ""; try { contactAt = contact ? utcInput(contact.length === 16 ? `${contact}:00.000` : contact) : ""; } catch { contactAt = ""; }
  const ageLabels = useMemo(() => danger?.age_groups.length ? danger.age_groups.map(group => group.label) : undefined, [danger]);
  const sections = useMemo(() => triageGroups(ageLabels), [ageLabels]);
  // Kelompok usia mengikuti protokol terpilih; pilihan lama yang tidak ada di protokol baru dikosongkan.
  const ageOptions = sections[0].groups.find(group => group.key === "age")?.options.map(option => option.value) ?? [];
  const ageKey = ageOptions.join("\u0000");
  const current = useMemo(() => { const allowed = ageKey.split("\u0000"); return (selection.age ?? []).every(value => allowed.includes(value)) ? selection : { ...selection, age: [] }; }, [selection, ageKey]);
  const result = useMemo(() => composeTriage(current, vitals, gcs, note, { arrivedAt, contactAt, targetMinutes, levelLabel }, danger), [current, vitals, gcs, note, arrivedAt, contactAt, targetMinutes, levelLabel, danger]);
  const responseTarget = danger?.response_target_minutes;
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
      {result.responseMinutes !== null && <Text fontSize="12px" mt="2" color={responseTarget !== undefined && result.responseMinutes > responseTarget ? "red.fg" : "fg.muted"}>Waktu tanggap: {result.responseMinutes} menit{responseTarget === undefined ? "" : result.responseMinutes > responseTarget ? ` — melebihi target protokol RS (${responseTarget} menit)` : ` (dalam target protokol RS ${responseTarget} menit)`}</Text>}
      {targetMinutes !== null && targetMinutes !== undefined && <Text fontSize="12px" mt="1">Target penanganan kategori terpilih: {targetMinutes === 0 ? "segera" : `≤ ${targetMinutes} menit`}</Text>}
    </Box>
    <Box data-testid="triage-danger-source" borderRadius="md" p="3" mb="3" fontSize="12px" bg={danger ? "bg.muted" : "orange.subtle"} color={danger ? "fg" : "orange.fg"}>{danger ? <><Text fontWeight="semibold">Penanda tanda bahaya aktif</Text><Text>Acuan: {danger.source}. Penanda hanya membantu; tingkat tetap dipilih sesuai protokol RS.</Text></> : <><Text fontWeight="semibold">Penanda tanda bahaya tidak aktif</Text><Text>{dangerError || (protocolChosen ? "Protokol terpilih belum memuat ambang tanda bahaya yang disahkan RS." : "Pilih protokol triase efektif untuk memakai ambang tanda bahaya RS.")} Formulir tetap dapat diisi tanpa penanda.</Text></>}</Box>
    {sections.map(section => <Box key={section.section} borderWidth="1px" borderColor="border.muted" borderRadius="md" p="3" mb="3">
      <Text fontSize="13px" fontWeight="semibold" mb="2">{section.section}</Text>
      {section.groups.filter(group => !group.when || group.when(current)).map(group => <Box key={group.key} mb="3">
        <Text fontSize="12px" color="fg.muted" mb="1">{group.title}{group.required ? " *" : ""}{group.multi ? " · boleh lebih dari satu" : ""}</Text>
        <HStack gap="2" flexWrap="wrap">{group.options.map(option => <Choice key={option.value} option={option} danger={optionIsDanger(group.key, option.value, danger)} active={(current[group.key] ?? []).includes(option.value)} onClick={() => toggle(group, option.value)} />)}</HStack>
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
