"use client";

import { useEffect, useState } from "react";
import { Box, Button, Field, Grid, HStack, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Datum, errorMessage, Panel, shortID, timeLabel } from "./shared";
import type { JournalSource } from "./journals";

const issues = {
  journal_source_missing: "Sumber jurnal tidak ditemukan",
  entry_journal_mismatch: "Jurnal tidak sesuai dengan entri",
  entry_source_missing: "Sumber entri tidak ditemukan",
  entry_binding_mismatch: "Ikatan pemilik tidak sesuai",
  entry_period_mismatch: "Periode entri tidak sesuai",
  binding_entry_missing: "Ikatan native tanpa entri",
  reversal_entry_mismatch: "Entri asal pembalikan tidak sesuai",
  reversal_period_mismatch: "Periode pembalikan tidak sesuai",
} as const;
type IssueCode = keyof typeof issues;
const issueEntities: Record<IssueCode, string> = {
  journal_source_missing: "journal", entry_journal_mismatch: "entry", entry_source_missing: "entry", entry_binding_mismatch: "entry", entry_period_mismatch: "entry", binding_entry_missing: "binding", reversal_entry_mismatch: "reversal", reversal_period_mismatch: "reversal",
};
type Row = { code: IssueCode; entity_kind: string; entity_id: string; source_kind?: JournalSource["kind"] | null; source_id?: string | null; journal_id?: string | null; entry_id?: string | null; created_at: string };
type Progress = { sources_total: number; no_journal: number; draft: number; submitted: number; approved_without_entry: number; withdraw_pending: number; with_entry: number; reversed_subset: number };
type Result = { checked_at: string; progress: Progress; exceptions_total: number; exceptions: Row[]; limit: number; offset: number; has_more: boolean };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const isID = (v: unknown): v is string => typeof v === "string" && uuid.test(v);
const count = (v: unknown): v is number => typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
function valid(value: Result | undefined, offset: number, code: string): value is Result {
  if (!value || !Number.isFinite(Date.parse(value.checked_at)) || value.offset !== offset || value.limit !== 20 || typeof value.has_more !== "boolean" || !count(value.exceptions_total) || !Array.isArray(value.exceptions) || value.exceptions.length > 20) return false;
  const p = value.progress;
  if (!p || ![p.sources_total, p.no_journal, p.draft, p.submitted, p.approved_without_entry, p.withdraw_pending, p.with_entry, p.reversed_subset].every(count) || p.reversed_subset > p.with_entry) return false;
  const partition = p.no_journal + p.draft + p.submitted + p.approved_without_entry + p.withdraw_pending + p.with_entry;
  if (!Number.isSafeInteger(partition) || partition !== p.sources_total || (value.has_more && value.exceptions.length !== 20)) return false;
  if (code === "all" && value.has_more !== (offset + value.exceptions.length < value.exceptions_total)) return false;
  return value.exceptions.every(row => !!row && Object.hasOwn(issues, row.code) && issueEntities[row.code] === row.entity_kind && (code === "all" || row.code === code) && isID(row.entity_id) && Number.isFinite(Date.parse(row.created_at)));
}

export function FacilityReconciliation({ onSource, onJournal, onEntry }: { onSource: (source: JournalSource) => void; onJournal: (id: string) => void; onEntry: (id: string) => void }) {
  const [code, setCode] = useState("all"), [offset, setOffset] = useState(0), [revision, setRevision] = useState(0);
  const [result, setResult] = useState<{ key: string; value?: Result; error?: string }>({ key: "" });
  const key = `${code}:${offset}:${revision}`;
  useEffect(() => {
    const controller = new AbortController();
    const params = new URLSearchParams({ code, limit: "20", offset: String(offset) });
    apiRequest<{ item: Result }>(`finance/ledger-reconciliation?${params}`, { signal: controller.signal })
      .then(response => { if (!controller.signal.aborted) { if (!valid(response.item, offset, code)) throw new Error("Hasil rekonsiliasi tidak lengkap atau tidak dapat diverifikasi."); setResult({ key, value: response.item }); } })
      .catch(error => { if (!controller.signal.aborted) setResult({ key, error: errorMessage(error) }); });
    return () => controller.abort();
  }, [code, offset, key]);
  const busy = result.key !== key, data = busy ? undefined : result.value, error = busy ? "" : result.error;
  return <Panel title="Rekonsiliasi fasilitas">
    <Notice>Ini pemeriksaan struktural data Finance yang tersedia, bukan saldo, laporan resmi, bukti posting, rekonsiliasi kas/bank/ERP atau pemeriksaan kelengkapan seluruh transaksi. Untuk menilai rincian, buka entri dan jalankan pemeriksaan per entri.</Notice>
    <Text fontSize="sm" mt="3">Progres mencakup sumber native_pending pada fasilitas. Temuan struktural dapat tumpang tindih; filter dan halaman tidak mengubah jumlah seluruh fasilitas. Data dapat berubah setelah pemeriksaan.</Text>
    {busy && <Text role="status" mt="4" fontSize="sm">Memeriksa data fasilitas…</Text>}{error && <Notice error>{error}</Notice>}
    {data && <><Text fontSize="xs" color="fg.muted" mt="3">Pemeriksaan dimulai {timeLabel(data.checked_at)}</Text><Grid templateColumns={{ base: "1fr 1fr", md: "repeat(4, 1fr)" }} gap="4" my="4">
      <Datum label="Seluruh sumber" value={data.progress.sources_total} /><Datum label="Belum ada jurnal aktif" value={data.progress.no_journal} /><Datum label="Jurnal draft" value={data.progress.draft} /><Datum label="Menunggu review" value={data.progress.submitted} /><Datum label="Disetujui, belum ada entri" value={data.progress.approved_without_entry} /><Datum label="Penarikan menunggu review" value={data.progress.withdraw_pending} /><Datum label="Memiliki entri" value={data.progress.with_entry} /><Datum label="Dari entri, memiliki pembalikan" value={data.progress.reversed_subset} />
    </Grid><Text fontWeight="600" fontSize="sm">Total temuan struktural: {data.exceptions_total}</Text></>}
    <HStack align="end" gap="4" flexWrap="wrap" mt="4"><Field.Root maxW="320px"><Field.Label>Jenis temuan</Field.Label><NativeSelect.Root><NativeSelect.Field value={code} onChange={event => { setOffset(0); setCode(event.target.value); }}><option value="all">Semua temuan</option>{Object.entries(issues).map(([value,label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root><Button size="sm" variant="outline" disabled={busy} onClick={() => setRevision(v => v + 1)}>Perbarui pemeriksaan</Button></HStack>
    <Text fontSize="xs" color="fg.muted" mt="4">Urutan dan hasil antarhalaman dapat bergeser jika data berubah. Jumlah nol hanya berlaku untuk pemeriksaan struktural yang tercakup.</Text>
    {data && (!data.exceptions.length ? <Text fontSize="sm" py="4">Tidak ada temuan pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Temuan</Table.ColumnHeader><Table.ColumnHeader>Waktu / objek</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{data.exceptions.map(row => {
      const source = (row.source_kind === "intent" || row.source_kind === "settlement") && isID(row.source_id) ? {kind: row.source_kind, id: row.source_id} as JournalSource : null;
      const journal = isID(row.journal_id) ? row.journal_id : row.entity_kind === "journal" && isID(row.entity_id) ? row.entity_id : null;
      const entry = isID(row.entry_id) ? row.entry_id : row.entity_kind === "entry" && isID(row.entity_id) ? row.entity_id : null;
      return <Table.Row key={`${row.code}:${row.entity_kind}:${row.entity_id}`}><Table.Cell>{issues[row.code]}</Table.Cell><Table.Cell>{timeLabel(row.created_at)}<Text fontSize="xs" color="fg.muted">{row.entity_kind} · {shortID(row.entity_id)}</Text></Table.Cell><Table.Cell><HStack flexWrap="wrap">{source && <Button size="xs" variant="outline" onClick={() => onSource(source)}>Buka sumber</Button>}{journal && <Button size="xs" variant="outline" onClick={() => onJournal(journal)}>Buka jurnal</Button>}{entry && <Button size="xs" variant="outline" onClick={() => onEntry(entry)}>Buka entri</Button>}</HStack></Table.Cell></Table.Row>;
    })}</Table.Body></Table.Root></Box>)}
    <HStack mt="4"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => setOffset(Math.max(0, offset - 20))}>Sebelumnya</Button><Text fontSize="sm">Halaman {Math.floor(offset / 20) + 1}</Text><Button size="sm" variant="outline" disabled={busy || !data?.has_more} onClick={() => setOffset(offset + 20)}>Berikutnya</Button></HStack>
  </Panel>;
}
