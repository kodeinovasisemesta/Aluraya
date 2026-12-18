"use client";

import { useMemo, useState } from "react";
import { Box, Button, Field, Grid, HStack, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { Datum, Details, timeLabel, useDetail, useMutation } from "@/features/billing/shared";
import { CareForm, careBase, type CareField } from "./shared";
import { contextInput, type AssessmentScreening, type CareContext, type NursingAssessment, type Reference } from "./types";
import { utcInput } from "@/features/billing/shared";
import { complaintOptions, complaintText, previewScreening, screeningAppliesTo, screeningDomains, screeningInstruments, screeningSettingsInline, settingLabels, type InstrumentRef } from "./screening-rules";

const vitalFields = [
  { code: "systolic", label: "Tekanan darah sistolik (mmHg)", unit: "mmHg" },
  { code: "diastolic", label: "Tekanan darah diastolik (mmHg)", unit: "mmHg" },
  { code: "pulse", label: "Nadi (kali/menit)", unit: "kali/menit" },
  { code: "respiratory_rate", label: "Frekuensi napas (kali/menit)", unit: "kali/menit" },
  { code: "temperature", label: "Suhu (°C)", unit: "°C" },
  { code: "oxygen_saturation", label: "Saturasi oksigen (%)", unit: "%" },
  { code: "weight", label: "Berat badan (kg)", unit: "kg" },
  { code: "height", label: "Tinggi badan (cm)", unit: "cm" },
];

export function AssessmentDetails({ assessment }: { assessment: NursingAssessment }) {
  const allergyLabels = { present: "Ada", denied: "Disangkal", unknown: "Belum diketahui" };
  return <Box mt="4"><Details>
    <Datum label="Keluhan utama" value={assessment.complaint} />
    <Datum label="Riwayat alergi" value={allergyLabels[assessment.allergy.status]} />
    <Datum label="Sumber riwayat alergi" value={assessment.allergy.source} />
    {assessment.allergy.status === "present" && <>
      <Datum label="Zat penyebab" value={assessment.allergy.allergen} />
      <Datum label="Reaksi yang dilaporkan" value={assessment.allergy.reaction} />
    </>}
    <Datum label="Pencatat" value={assessment.recorded_by_name} />
  </Details>
  {assessment.screenings?.map(screening => <ScreeningResultCard key={screening.instrument_document_id} screening={screening} />)}
  <Text fontWeight="600" fontSize="sm" mt="4" mb="2">Tanda vital</Text>
  {assessment.vitals.length ? <Grid templateColumns={{ base: "1fr", md: "repeat(2,minmax(0,1fr))" }} gap="3">
    {assessment.vitals.map(vital => <Datum key={vital.code} label={vitalFields.find(field => field.code === vital.code)?.label ?? vital.code} value={`${vital.value} ${vital.unit} · ${timeLabel(vital.occurred_at)}`} />)}
  </Grid> : <Text fontSize="sm">Tidak ada tanda vital yang dicatat.</Text>}
  </Box>;
}

export function ScreeningResultCard({ screening }: { screening: AssessmentScreening }) {
  if (!screening.result) return null;
  return <Box mt="4" p="3" borderWidth="1px" borderRadius="md" data-testid="screening-result">
    <Text fontWeight="600" fontSize="sm">{screeningDomains[screening.result.domain] ?? screening.result.domain} · {screening.instrument_title}</Text>
    <Text fontSize="13px" mt="1">Skor {screening.result.total} · <b>{screening.result.band_label}</b>{screening.result.follow_up ? ` · Tindak lanjut: ${screening.result.follow_up}` : ""}</Text>
    <Text fontSize="12px" color="fg.muted" mt="1">{screening.result.answers.map(answer => `${answer.item_label}: ${answer.option_label} (${answer.score})`).join("; ")}</Text>
    <Text fontSize="11px" color="fg.muted" mt="1">Acuan: {screening.result.source} · hash {screening.instrument_hash.slice(0, 12)}…</Text>
  </Box>;
}

export function Chip({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return <Button type="button" size="xs" minH="32px" px="3" borderRadius="full" whiteSpace="normal" textAlign="left" variant={active ? "solid" : "outline"} colorPalette="brand" onClick={onClick} aria-pressed={active}>{active ? "✓ " : ""}{label}</Button>;
}

export function ScreeningBlock({ item, answers, setAnswers, remove }: { item: InstrumentRef; answers: Record<string, string>; setAnswers: (next: Record<string, string>) => void; remove: () => void }) {
  const preview = previewScreening(item.instrument, answers);
  return <Box p="3" borderWidth="1px" borderRadius="md" data-testid="screening-block">
    <HStack justify="space-between" align="start" gap="2" flexWrap="wrap"><Box minW="0"><Text fontWeight="600" fontSize="sm">{screeningDomains[item.instrument.domain]} · {item.title}</Text><Text fontSize="11px" color="fg.muted">Acuan: {item.instrument.source} · Layanan: {settingLabels(item.instrument)}{item.instrument.applies_to ? ` · Untuk: ${item.instrument.applies_to}` : ""}</Text></Box><Button type="button" size="xs" variant="ghost" onClick={remove}>Batalkan skrining ini</Button></HStack>
    {item.instrument.items.map(question => <Box key={question.code} mt="3"><Text fontSize="13px" mb="1">{question.label}</Text><HStack gap="2" flexWrap="wrap">{question.options.map(option => <Chip key={option.code} label={`${option.label} (${option.score})`} active={answers[question.code] === option.code} onClick={() => setAnswers({ ...answers, [question.code]: option.code })} />)}</HStack></Box>)}
    <Text fontSize="13px" mt="3" role="status">{preview.complete ? <>Pratinjau skor {preview.total} · <b>{preview.band?.label}</b>{preview.band?.follow_up ? ` · Tindak lanjut: ${preview.band.follow_up}` : ""}</> : `Jawab semua butir (${Object.keys(answers).length}/${item.instrument.items.length}). Skor final dihitung server dari instrumen terbit.`}</Text>
  </Box>;
}

export function AssessmentForm({ context, changed, cancel }: { context: CareContext; changed: () => void; cancel: () => void }) {
  const command = useMutation(() => { cancel(); changed(); });
  const templates = useDetail<{ items: Reference[] }>(`${careBase}/references/template?limit=100&offset=0`);
  const kind = context.encounter.encounter_kind;
  const instruments = useMemo(() => screeningInstruments(templates.data?.items ?? []).filter(row => screeningAppliesTo(row.instrument, kind)), [templates.data, kind]);
  const [complaints, setComplaints] = useState<string[]>([]), [complaintNote, setComplaintNote] = useState("");
  const [chosen, setChosen] = useState<string[]>([]), [answers, setAnswers] = useState<Record<string, Record<string, string>>>({}), [pick, setPick] = useState("");
  const usedDomains = new Set(chosen.map(id => instruments.find(row => row.id === id)?.instrument.domain));
  const available = instruments.filter(row => !chosen.includes(row.id) && !usedDomains.has(row.instrument.domain));
  const fields: CareField[] = [
    { name: "event_at", label: "Waktu asesmen dan pengukuran (WIB)", type: "datetime-local" },
    ...vitalFields.map(field => ({ name: field.code, label: field.label, required: false, maxLength: 7, hint: "Isi angka jika diukur. Gunakan titik untuk desimal." })),
    { name: "allergy_status", label: "Riwayat alergi", type: "select", options: [
      { value: "present", label: "Ada" }, { value: "denied", label: "Disangkal" }, { value: "unknown", label: "Belum diketahui" },
    ] },
    { name: "allergen", label: "Zat penyebab alergi", required: false, maxLength: 500, hint: "Wajib diisi jika riwayat alergi ada." },
    { name: "reaction", label: "Reaksi yang dilaporkan", required: false, maxLength: 1000, hint: "Wajib diisi jika riwayat alergi ada." },
    { name: "allergy_source", label: "Sumber riwayat alergi", maxLength: 500, hint: "Contoh: pasien, keluarga, atau rekam medis." },
    { name: "text", label: "Catatan tambahan", type: "narrative", required: false, maxLength: 12000 },
    { name: "late_reason", label: "Alasan pencatatan terlambat / downtime", type: "narrative", required: false, maxLength: 1000 },
  ];
  async function save(values: Record<string, string>) {
    if (!complaints.length) throw new Error("Pilih minimal satu keluhan utama.");
    const screenings = chosen.map(id => {
      const item = instruments.find(row => row.id === id);
      if (!item || !previewScreening(item.instrument, answers[id] ?? {}).complete) throw new Error(`Lengkapi semua butir ${item ? screeningDomains[item.instrument.domain].toLowerCase() : "skrining"} atau batalkan skrining tersebut.`);
      return { instrument_document_id: item.id, instrument_hash: item.content_hash, answers: item.instrument.items.map(question => ({ item_code: question.code, option_code: answers[id][question.code] })) };
    });
    const complaint = complaintText(complaints, complaintNote);
    const eventAt = utcInput(values.event_at);
    const vitals = vitalFields.filter(field => values[field.code]).map(field => ({
      code: field.code, value: values[field.code].trim(), unit: field.unit, occurred_at: eventAt,
    }));
    await command.run(`${careBase}/encounters/${context.encounter.id}/notes`, {
      ...contextInput(context), reason: values.reason, evidence_ref: values.evidence_ref,
      kind: "assessment", title: "Asesmen awal keperawatan", text: values.text || complaint,
      event_at: eventAt, late_reason: values.late_reason,
      assessment: { complaint, complaint_options: complaints, ...(complaintNote.trim() ? { complaint_note: complaintNote.trim() } : {}), ...(screenings.length ? { screenings } : {}), vitals, allergy: {
        status: values.allergy_status, allergen: values.allergen, reaction: values.reaction, source: values.allergy_source,
      } },
    }, "Draft asesmen tercatat. Periksa isi sebelum finalisasi.");
  }
  const toggle = (value: string) => setComplaints(current => current.includes(value) ? current.filter(row => row !== value) : [...current, value]);
  return <><CareForm title={`Asesmen awal ${screeningSettingsInline[kind] ?? "keperawatan"}`} fields={fields} save={save} cancel={cancel} busy={command.busy} label="Simpan draft asesmen" description={`Catat hasil pengukuran pada waktu yang dipilih. Riwayat alergi ini memerlukan rekonsiliasi dokter.${kind === "emergency" ? " Di IGD, isi setelah triase; triase tetap dicatat lewat formulir triase." : ""}`}>
    <Box mb="5">
      <Text fontWeight="600" fontSize="sm" mb="2">Keluhan utama</Text>
      <HStack gap="2" flexWrap="wrap" data-testid="complaint-options">{complaintOptions.map(option => <Chip key={option} label={option} active={complaints.includes(option)} onClick={() => toggle(option)} />)}</HStack>
      <Field.Root mt="3"><Field.Label fontSize="12px">Catatan keluhan (opsional: lama keluhan, lokasi, hal lain)</Field.Label><Textarea name="complaint_note_input" value={complaintNote} maxLength={1000} rows={2} onChange={event => setComplaintNote(event.target.value)} /></Field.Root>
      {complaints.length > 0 && <Text fontSize="12px" color="fg.muted" mt="2">Tercatat: {complaintText(complaints, complaintNote)}</Text>}
    </Box>
    <Box mb="5">
      <Text fontWeight="600" fontSize="sm" mb="1">Skrining keperawatan</Text>
      {templates.loading ? <Text fontSize="12px">Memuat instrumen skrining…</Text> : templates.error ? <Text fontSize="12px" color="red.700">{templates.error}</Text> : !instruments.length ? <Text fontSize="12px" color="fg.muted" data-testid="screening-empty">Belum ada instrumen skrining terbit dari RS untuk {screeningSettingsInline[kind] ?? "layanan ini"}. Skrining nyeri, risiko jatuh atau gizi dapat dicatat di catatan tambahan sampai instrumen disahkan melalui SOP &amp; template.</Text> : <>
        <Text fontSize="12px" color="fg.muted" mb="2">Butir, skor dan kategori berasal dari instrumen yang disahkan RS. Pilih instrumen yang sesuai untuk pasien ini.</Text>
        <Grid gap="3">{chosen.map(id => { const item = instruments.find(row => row.id === id); return item && <ScreeningBlock key={id} item={item} answers={answers[id] ?? {}} setAnswers={next => setAnswers(current => ({ ...current, [id]: next }))} remove={() => { setChosen(current => current.filter(row => row !== id)); setAnswers(current => { const next = { ...current }; delete next[id]; return next; }); }} />; })}</Grid>
        {available.length > 0 && <HStack mt="3" gap="2" align="end" flexWrap="wrap"><Field.Root maxW="sm"><Field.Label fontSize="12px">Tambah instrumen skrining</Field.Label><NativeSelect.Root size="sm"><NativeSelect.Field name="screening_pick_input" value={pick} onChange={event => setPick(event.target.value)}><option value="">Pilih…</option>{available.map(row => <option key={row.id} value={row.id}>{screeningDomains[row.instrument.domain]} · {row.title}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root><Button type="button" size="sm" variant="outline" disabled={!pick} onClick={() => { setChosen(current => [...current, pick]); setPick(""); }}>Tambahkan</Button></HStack>}
      </>}
    </Box>
  </CareForm>
    {command.error && <Text role="alert" color="red.700">{command.error}</Text>}
  </>;
}
