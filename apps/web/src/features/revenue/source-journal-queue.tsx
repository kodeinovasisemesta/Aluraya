"use client";

import { useEffect, useState } from "react";
import { Box, Button, Field, Grid, HStack, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import type { JournalSource } from "./journals";
import { Datum, errorMessage, Panel, shortID, timeLabel } from "./shared";

type Kind = "all" | JournalSource["kind"];
type Status = "all" | "none" | "draft" | "submitted" | "approved" | "withdraw_pending" | "posted" | "reversed";
type Journal = { id: string; status: string; version: number; accounting_date: string; period_id: string };
type Row = { source_kind: JournalSource["kind"]; source_id: string; source_created_at: string; journal: Journal | null };
type Queue = { checked_at: string; counts: Record<Exclude<Status, "all">, number>; items: Row[]; limit: number; offset: number; has_more: boolean };
const labels: Record<Exclude<Status, "all">, string> = { none: "Belum ada jurnal aktif", draft: "Draft", submitted: "Menunggu review", approved: "Menunggu pembukuan", posted: "Dibukukan", reversed: "Dibalik", withdraw_pending: "Penarikan menunggu review" };

export function SourceJournalQueue({ initialStatus, onSource, onJournal }: { initialStatus?: Status; onSource: (source: JournalSource) => void; onJournal: (source: JournalSource, journalID: string) => void }) {
  const [kind, setKind] = useState<Kind>("all"), [status, setStatus] = useState<Status>(initialStatus ?? "all"), [offset, setOffset] = useState(0), [refresh, setRefresh] = useState(0);
  const [result, setResult] = useState<{ key: string; value?: Queue; error?: string }>({ key: "" });
  const key = `${kind}:${status}:${offset}:${refresh}`;
  useEffect(() => {
    const controller = new AbortController();
    const params = new URLSearchParams({ kind, status, limit: "20", offset: String(offset) });
    apiRequest<{ item: Queue }>(`finance/source-journal-queue?${params}`, { signal: controller.signal })
      .then(response => { if (!controller.signal.aborted) setResult({ key, value: response.item }); })
      .catch(error => { if (!controller.signal.aborted) setResult({ key, error: errorMessage(error) }); });
    return () => controller.abort();
  }, [kind, status, offset, key]);
  const busy = result.key !== key, queue = busy ? undefined : result.value, error = busy ? "" : result.error;
  return <Panel title="Rekonsiliasi sumber dan jurnal">
    <Notice>Setiap sumber dihitung sekali. Buka jurnal untuk melihat bukti pembukuan atau pembalikan.</Notice>
    <Text fontSize="sm" mt="3">Jumlah mencakup seluruh jenis sumber pada fasilitas ini, tanpa mengikuti filter daftar. Kondisi berlaku pada waktu diperiksa dan dapat berubah.</Text>
    {busy && <Text role="status" mt="4" fontSize="sm">Memeriksa antrean…</Text>}
    {error && <Notice error>{error}</Notice>}
    {queue && <><Text fontSize="xs" color="fg.muted" mt="3">Diperiksa {timeLabel(queue.checked_at)}</Text><Grid templateColumns={{ base: "1fr 1fr", md: "repeat(4, 1fr)" }} gap="4" my="4">{(Object.entries(labels) as [Exclude<Status, "all">, string][]).map(([value, label]) => <Datum key={value} label={label} value={String(queue.counts[value])} />)}</Grid></>}
    <HStack gap="4" flexWrap="wrap" mt="4" align="end"><Field.Root maxW="240px"><Field.Label>Jenis sumber</Field.Label><NativeSelect.Root><NativeSelect.Field value={kind} onChange={event => { setOffset(0); setKind(event.target.value as Kind); }}><option value="all">Semua sumber</option><option value="intent">Charge / pembalikan</option><option value="settlement">Penerimaan / koreksi</option></NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root><Field.Root maxW="240px"><Field.Label>Status jurnal</Field.Label><NativeSelect.Root><NativeSelect.Field value={status} onChange={event => { setOffset(0); setStatus(event.target.value as Status); }}><option value="all">Semua status</option>{(Object.entries(labels) as [Exclude<Status, "all">, string][]).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root><Button size="sm" variant="outline" disabled={busy} onClick={() => setRefresh(value => value + 1)}>Perbarui antrean</Button></HStack>
    <Text fontSize="xs" color="fg.muted" mt="4">Daftar dapat bergeser antarhalaman ketika data berubah. Buka sumber untuk memeriksa kembali jurnal aktif.</Text>
    {queue && (!queue.items.length ? <Text fontSize="sm" py="4">Tidak ada sumber pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Sumber / waktu</Table.ColumnHeader><Table.ColumnHeader>Status saat diperiksa</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{queue.items.map(row => { const source: JournalSource = { kind: row.source_kind, id: row.source_id }; return <Table.Row key={`${row.source_kind}:${row.source_id}`}><Table.Cell>{row.source_kind === "intent" ? "Charge / pembalikan" : "Penerimaan / koreksi"} · {shortID(row.source_id)}<Text fontSize="xs" color="fg.muted">{timeLabel(row.source_created_at)}</Text></Table.Cell><Table.Cell>{row.journal ? `${labels[row.journal.status as Exclude<Status, "all">] ?? row.journal.status} · ${shortID(row.journal.id)} · v${row.journal.version}` : labels.none}</Table.Cell><Table.Cell><HStack flexWrap="wrap"><Button size="xs" variant="outline" onClick={() => onSource(source)}>Buka sumber</Button>{row.journal && <Button size="xs" variant="outline" onClick={() => onJournal(source, row.journal!.id)}>Buka jurnal</Button>}</HStack></Table.Cell></Table.Row>; })}</Table.Body></Table.Root></Box>)}
    <HStack mt="4"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => setOffset(Math.max(0, offset - 20))}>Sebelumnya</Button><Text fontSize="sm">Halaman {Math.floor(offset / 20) + 1}</Text><Button size="sm" variant="outline" disabled={busy || !queue?.has_more} onClick={() => setOffset(offset + 20)}>Berikutnya</Button></HStack>
  </Panel>;
}
