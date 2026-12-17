"use client";

import { useState, type FormEvent } from "react";
import { Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { Confirmation, Datum, Details, Evidence, Feedback, FormButtons, fv, Panel, Select, TextField, useDetail, useMutation } from "@/features/billing/shared";
import { careBase } from "@/features/care/shared";
import { contextInput, type CareContext } from "@/features/care/types";
import { episodeBase } from "./shared";
import { triageProtocols } from "./references";
import { patientContext, type EpisodeDetail, type Reference } from "./types";
import { TriageChecklist, type TriageChecklistResult } from "./triage-checklist";

type Note = { id: string; version: number; status: string; sha256?: string };

/**
 * Triase IGD oleh perawat/bidan: checklist yang sama dengan dokter, disimpan sebagai
 * asesmen keperawatan final (modul Keperawatan), lalu ditautkan ke episode IGD.
 * Server memeriksa ulang penugasan shift aktif perawat di unit IGD.
 */
export function NurseTriageForm({ detail, context, done, cancel }: { detail: EpisodeDetail; context: CareContext; done: () => void; cancel: () => void }) {
  const [protocolID, setProtocolID] = useState(""), [level, setLevel] = useState(""), [error, setError] = useState(""), [note, setNote] = useState<Note | null>(null);
  const [checklist, setChecklist] = useState<TriageChecklistResult | null>(null);
  const command = useMutation(() => {}, true);
  const templates = useDetail<{ items: Reference[] }>(`${careBase}/references/template?limit=100&offset=0`);
  const protocols = triageProtocols(templates.data?.items ?? []), protocol = protocols.find(row => row.id === protocolID), chosen = protocol?.levels.find(row => row.code === level);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(""); const data = new FormData(event.currentTarget);
    const evidence = { reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref") };
    try {
      if (!protocol || !level) throw new Error("Pilih protokol triase dan tingkat menurut protokol RS.");
      if (!checklist?.complete) throw new Error(`Lengkapi formulir triase: ${checklist?.missing.join(", ") ?? "isian wajib"}.`);
      let current = note;
      if (!current) {
        const created = await command.run<{ item: Note }>(`${careBase}/encounters/${detail.item.id}/notes`, { ...contextInput(context), ...evidence, kind: "assessment", title: fv(data, "title"), text: checklist.text, event_at: new Date().toISOString(), late_reason: "", triage: { protocol_document_id: protocolID, protocol_hash: protocol.content_hash, level_code: level } }, "Draft triase tersimpan.");
        if (!created) return; current = created.item; setNote(current);
      }
      if (current.status !== "final") {
        const finalized = await command.run<{ item: Note }>(`${careBase}/notes/${current.id}/finalize`, { ...contextInput(context), ...evidence, version: current.version }, "Triase difinalisasi.");
        if (!finalized) return; current = finalized.item; setNote(current);
      }
      const linked = await command.run(`${episodeBase}/${detail.item.id}/triage`, { ...patientContext(detail), ...evidence, final_document_id: current.id }, "Triase perawat ditautkan pada episode IGD.");
      if (linked) done();
    } catch (e) { setError(e instanceof Error ? e.message : "Triase belum dapat disimpan."); }
  }
  return <Panel title="Triase IGD oleh perawat">
    <Text fontSize="12px" color="fg.muted" mb="4">Isi checklist, pilih tingkat menurut protokol RS, lalu simpan. Sistem menyimpannya sebagai asesmen keperawatan final atas nama Anda dan menautkannya ke episode. Dokter penanggung jawab tetap dapat melakukan triase ulang.</Text>
    <Feedback error={error || command.error || templates.error} message={command.message} />
    {note && <Details><Datum label="Catatan triase" value={note.id} /><Datum label="Status" value={note.status === "final" ? "Final — tinggal ditautkan" : "Draft"} /></Details>}
    <form onSubmit={submit}><fieldset disabled={command.busy || templates.loading} style={{ border: 0, padding: 0, minWidth: 0 }}>
      <TextField name="title" label="Judul catatan" initial="Triase IGD (perawat)" required />
      <Select name="protocol_document_id" label="Protokol triase efektif" value={protocolID} onChange={value => { setProtocolID(value); setLevel(""); }} options={protocols.map(row => ({ value: row.id, label: row.title }))} />
      <Select name="level_code" label="Tingkat menurut protokol RS" value={level} onChange={setLevel} disabled={!protocol} options={protocol?.levels.map(row => ({ value: row.code, label: row.label })) ?? []} />
      {!templates.loading && !protocols.length && <Notice>Belum ada protokol triase terbit yang dapat dibaca. Hubungi komite medik/superadmin.</Notice>}
      <TriageChecklist onChange={setChecklist} arrivedAt={detail.item.registered_at} targetMinutes={chosen?.max_wait_minutes ?? null} levelLabel={chosen?.label} danger={protocol?.danger ?? null} dangerError={protocol?.dangerError ?? ""} protocolChosen={!!protocol} />
      <Evidence />
      <Confirmation>Saya perawat/bidan yang bertugas di IGD, telah mencocokkan identitas pasien dan menilai sesuai protokol RS. Catatan final tidak dapat diubah, hanya ditambah addendum.</Confirmation>
      <FormButtons busy={command.busy} label={note ? "Lanjutkan penyimpanan triase" : "Simpan & tautkan triase"} cancel={cancel} disabled={!protocolID || !level} />
    </fieldset></form>
  </Panel>;
}
