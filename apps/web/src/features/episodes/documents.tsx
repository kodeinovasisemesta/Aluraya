"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, HStack, Input, Table, Text } from "@chakra-ui/react";
import { Download, Upload } from "lucide-react";
import { useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Feedback, fv, Narrative, Panel, Select, Status, TextField, timeLabel, useDetail } from "@/features/billing/shared";
import { episodeBase } from "./shared";
import { canAttachDocuments, documentAccept, documentKindLabels, fileProblem, fileSize } from "./documents-rules";
import type { Episode } from "./types";

type EpisodeDocument = {
  id: string; file_id: string; kind: string; title: string; note: string; status: string;
  attached_by_name: string; attached_at: string; withdrawn_by_name: string; withdrawn_at?: string | null; withdraw_reason: string;
  file_name: string; mime_type: string; byte_size: number; can_withdraw: boolean;
};
type UploadedFile = { id: string; status: string };

const kindOptions = Object.entries(documentKindLabels).map(([value, label]) => ({ value, label }));
const message = (error: unknown, fallback: string) => error instanceof Error ? error.message : fallback;

/** Dokumen pendukung episode: diunggah, dipindai virus, lalu ditautkan (G7). */
export function EpisodeDocumentsPanel({ item }: { item: Episode }) {
  const session = useSession();
  const [revision, setRevision] = useState(0), [busy, setBusy] = useState(false), [error, setError] = useState(""), [notice, setNotice] = useState("");
  const [adding, setAdding] = useState(false), [withdrawing, setWithdrawing] = useState<EpisodeDocument | null>(null);
  const list = useDetail<{ items: EpisodeDocument[] | null }>(`${episodeBase}/${item.id}/documents`, revision);
  const canAttach = canAttachDocuments(item, session.permissions);
  const items = list.data?.items ?? [];
  const active = items.filter(row => row.status === "active").length;

  async function attach(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget, data = new FormData(form), file = data.get("file");
    const problem = fileProblem(file instanceof File ? file : null);
    if (problem) { setError(problem); return; }
    setBusy(true); setError(""); setNotice("");
    try {
      const upload = new FormData();
      upload.set("file", file as File);
      const stored = await apiRequest<UploadedFile>("files", { method: "POST", body: upload }, session.csrf_token);
      if (stored.status !== "clean") throw new Error("Berkas belum lolos pemindaian virus.");
      await apiRequest(`${episodeBase}/${item.id}/documents`, { method: "POST", body: JSON.stringify({ file_id: stored.id, kind: fv(data, "kind"), title: fv(data, "title"), note: fv(data, "note") }) }, session.csrf_token);
      form.reset(); setAdding(false); setNotice("Dokumen lolos pemindaian virus dan tertaut ke episode."); setRevision(value => value + 1);
    } catch (e) { setError(message(e, "Unggahan belum berhasil.")); }
    finally { setBusy(false); }
  }

  async function withdraw(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!withdrawing) return;
    const data = new FormData(event.currentTarget);
    setBusy(true); setError(""); setNotice("");
    try {
      await apiRequest(`${episodeBase}/${item.id}/documents/${withdrawing.id}/withdraw`, { method: "POST", body: JSON.stringify({ reason: fv(data, "reason") }) }, session.csrf_token);
      setWithdrawing(null); setNotice("Dokumen ditarik; jejaknya tetap tersimpan."); setRevision(value => value + 1);
    } catch (e) { setError(message(e, "Penarikan belum berhasil.")); }
    finally { setBusy(false); }
  }

  return <Panel title={`Dokumen pendukung${active ? ` (${active})` : ""}`}>
    <Feedback error={error || list.error} message={notice} />
    <HStack justify="space-between" flexWrap="wrap" mb="4" gap="3">
      <Text fontSize="12px" color="fg.muted">Surat rujukan, hasil penunjang dari luar, berkas penjamin atau persetujuan. Setiap berkas dipindai virus sebelum bisa dibuka.</Text>
      {canAttach && !adding && <Button size="sm" variant="outline" onClick={() => { setAdding(true); setError(""); setNotice(""); }}><Upload size={14} />Unggah dokumen</Button>}
    </HStack>
    {adding && <Box bg="#F6F8FA" border="1px solid #DBE1E6" borderRadius="lg" p="4" mb="5"><form onSubmit={attach} data-navigation-safe="">
      <fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        <Field.Root required mb="3"><Field.Label>Berkas</Field.Label><Input name="file" type="file" accept={documentAccept} p="2" h="auto" required /><Field.HelperText>PDF, JPEG, PNG atau teks biasa · maksimal 10 MB</Field.HelperText></Field.Root>
        <Select name="kind" label="Jenis dokumen" options={kindOptions} initial="referral" />
        <TextField name="title" label="Judul" required maxLength={120} initial="" />
        <Narrative name="note" label="Catatan (opsional)" maxLength={500} />
        <HStack gap="3" mt="4"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>Unggah, pindai & tautkan</Button><Button type="button" size="sm" variant="ghost" onClick={() => setAdding(false)}>Batal</Button></HStack>
      </fieldset></form>
    </Box>}
    {withdrawing && <Box bg="#FEF6EC" border="1px solid #F3D9B1" borderRadius="lg" p="4" mb="5"><form onSubmit={withdraw} data-navigation-safe="">
      <fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        <Text fontSize="13px" fontWeight="600" mb="3">Tarik “{withdrawing.title}”</Text>
        <Narrative name="reason" label="Alasan penarikan" required minLength={10} maxLength={500} />
        <HStack gap="3" mt="4"><Button type="submit" size="sm" colorPalette="red" loading={busy}>Tarik dokumen</Button><Button type="button" size="sm" variant="ghost" onClick={() => setWithdrawing(null)}>Batal</Button></HStack>
      </fieldset></form>
    </Box>}
    {list.loading && <Text fontSize="12px">Memuat dokumen…</Text>}
    {!list.loading && !items.length && !list.error && <Text fontSize="12px" color="fg.muted">Belum ada dokumen pendukung pada episode ini.</Text>}
    {!!items.length && <Box overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Dokumen</Table.ColumnHeader><Table.ColumnHeader>Diunggah</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>
      {items.map(row => <Table.Row key={row.id} data-record-id={row.id} opacity={row.status === "active" ? 1 : 0.7}>
        <Table.Cell><Text fontWeight="600">{row.title}</Text><Text fontSize="11px" color="fg.muted">{documentKindLabels[row.kind] ?? row.kind} · {row.file_name} · {fileSize(row.byte_size)}</Text>{row.note && <Text fontSize="11px" mt="1">{row.note}</Text>}</Table.Cell>
        <Table.Cell><Text fontSize="12px">{row.attached_by_name}</Text><Text fontSize="11px" color="fg.muted">{timeLabel(row.attached_at)}</Text></Table.Cell>
        <Table.Cell>{row.status === "active" ? <Status value="active" /> : <><Text fontSize="12px" color="#B45309">Ditarik</Text><Text fontSize="11px" color="fg.muted">{row.withdrawn_by_name} · {timeLabel(row.withdrawn_at)}</Text><Text fontSize="11px">{row.withdraw_reason}</Text></>}</Table.Cell>
        <Table.Cell><HStack gap="2" flexWrap="wrap">{row.status === "active" && <Button asChild size="xs" variant="outline"><a href={`/api/backend/${episodeBase}/${item.id}/documents/${row.id}/download`}><Download size={13} />Unduh</a></Button>}{row.can_withdraw && <Button size="xs" variant="ghost" onClick={() => { setWithdrawing(row); setAdding(false); }}>Tarik</Button>}</HStack></Table.Cell>
      </Table.Row>)}
    </Table.Body></Table.Root></Box>}
  </Panel>;
}
