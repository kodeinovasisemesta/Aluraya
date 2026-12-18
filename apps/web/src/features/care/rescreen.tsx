"use client";

import { useMemo, useState } from "react";
import { Box, Field, NativeSelect, Text } from "@chakra-ui/react";
import { useDetail, useMutation, utcInput } from "@/features/billing/shared";
import { CareForm, careBase, type CareField } from "./shared";
import { contextInput, type CareContext, type Reference } from "./types";
import { ScreeningBlock } from "./assessment";
import { previewScreening, screeningAppliesTo, screeningDomains, screeningInstruments, screeningSettingsInline } from "./screening-rules";

// Skrining ulang selama kunjungan: satu instrumen per catatan observasi. Skor final dihitung server.
export function RescreenForm({ context, changed, cancel }: { context: CareContext; changed: () => void; cancel: () => void }) {
  const command = useMutation(() => { cancel(); changed(); });
  const templates = useDetail<{ items: Reference[] }>(`${careBase}/references/template?limit=100&offset=0`);
  const kind = context.encounter.encounter_kind;
  const instruments = useMemo(() => screeningInstruments(templates.data?.items ?? []).filter(row => screeningAppliesTo(row.instrument, kind)), [templates.data, kind]);
  const [chosen, setChosen] = useState(""), [answers, setAnswers] = useState<Record<string, string>>({});
  const item = instruments.find(row => row.id === chosen);
  const fields: CareField[] = [
    { name: "event_at", label: "Waktu skrining (WIB)", type: "datetime-local" },
    { name: "text", label: "Catatan tambahan", type: "narrative", required: false, maxLength: 4000 },
    { name: "late_reason", label: "Alasan pencatatan terlambat / downtime", type: "narrative", required: false, maxLength: 1000 },
  ];
  async function save(values: Record<string, string>) {
    if (!item) throw new Error("Pilih instrumen skrining.");
    if (!previewScreening(item.instrument, answers).complete) throw new Error("Jawab semua butir skrining.");
    const domain = screeningDomains[item.instrument.domain] ?? item.instrument.domain;
    await command.run(`${careBase}/encounters/${context.encounter.id}/notes`, {
      ...contextInput(context), reason: values.reason, evidence_ref: values.evidence_ref,
      kind: "observation", title: `Skrining ulang · ${domain}`, text: values.text || `Skrining ulang ${domain.toLowerCase()} memakai ${item.title}.`,
      event_at: utcInput(values.event_at), late_reason: values.late_reason,
      screening: { instrument_document_id: item.id, instrument_hash: item.content_hash, answers: item.instrument.items.map(question => ({ item_code: question.code, option_code: answers[question.code] })) },
    }, "Draft skrining ulang tercatat. Periksa isi sebelum finalisasi.");
  }
  return <><CareForm title="Skrining ulang" fields={fields} save={save} cancel={cancel} busy={command.busy} label="Simpan draft skrining" description="Ulangi skrining dengan instrumen yang disahkan RS. Hasil tampil di riwayat skrining bersama asesmen awal.">
    <Box mb="5">
      {templates.loading ? <Text fontSize="12px">Memuat instrumen skrining…</Text> : templates.error ? <Text fontSize="12px" color="red.700">{templates.error}</Text> : !instruments.length ? <Text fontSize="12px" color="fg.muted" data-testid="screening-empty">Belum ada instrumen skrining terbit dari RS untuk {screeningSettingsInline[kind] ?? "layanan ini"}.</Text> : item
        ? <ScreeningBlock item={item} answers={answers} setAnswers={setAnswers} remove={() => { setChosen(""); setAnswers({}); }} />
        : <Field.Root maxW="sm"><Field.Label fontSize="12px">Instrumen skrining</Field.Label><NativeSelect.Root size="sm"><NativeSelect.Field name="rescreen_pick_input" value={chosen} onChange={event => { setChosen(event.target.value); setAnswers({}); }}><option value="">Pilih…</option>{instruments.map(row => <option key={row.id} value={row.id}>{screeningDomains[row.instrument.domain]} · {row.title}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>}
    </Box>
  </CareForm>
    {command.error && <Text role="alert" color="red.700">{command.error}</Text>}
  </>;
}
