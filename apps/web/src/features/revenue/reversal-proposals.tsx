"use client";

import { LedgerCommand } from "./ledger-command";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { useDetail, useList } from "@/features/billing/shared";
import { Datum, errorMessage, Money, Panel, shortID, timeLabel } from "./shared";
import { validPeriodDate } from "./period-date";

type Ledger = { id: string; accounting_date: string; source_kind: string; source_id: string; total_dr: string; total_cr: string; currency: string };
type Period = { id: string; code: string; name: string; start_date: string; end_date: string; status: string };
type Proposal = { id: string; entry_id: string; period_id: string; accounting_date: string; status: "draft" | "submitted" | "approved" | "cancelled"; version: number; reason: string; evidence_ref: string; created_by: string; last_edited_by: string; submitted_by?: string | null; reviewed_by?: string | null; reviewed_at?: string | null; created_at: string };
type History = { id: string; version: number; action: string; actor_id: string; reason?: string | null; created_at: string; snapshot?: { accounting_date?: string; period_id?: string; reason?: string; evidence_ref?: string } };
type Execution = { proposal_id: string; reversal_id: string; executed_by: string; executed_at: string };
type Reversal = { id: string; original_entry_id: string };
type Mode = { kind: "create" } | { kind: "edit" | "submit" | "return" | "approve" | "reopen" | "cancel"; proposal: Proposal };
const labels: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", approved: "Disetujui · periksa pelaksanaan", cancelled: "Dibatalkan" };
const actions: Record<string, string> = { created: "Draft dibuat", updated: "Draft diubah", submit: "Diajukan", return: "Dikembalikan", approve: "Disetujui", reopen: "Dibuka kembali", cancel: "Dibatalkan" };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const length = (value: string) => Array.from(value).length;
function executionItem(value: unknown, proposalID: string): Execution | null | undefined {
  if (!value || typeof value !== "object" || !("item" in value)) return undefined;
  const item = (value as { item: unknown }).item;
  if (item === null) return null;
  if (!item || typeof item !== "object") return undefined;
  const e = item as Partial<Execution>;
  return e.proposal_id === proposalID && typeof e.reversal_id === "string" && uuid.test(e.reversal_id) && typeof e.executed_by === "string" && uuid.test(e.executed_by) && typeof e.executed_at === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/.test(e.executed_at) && !Number.isNaN(Date.parse(e.executed_at)) ? e as Execution : undefined;
}
function reversalItem(value: unknown, entryID: string): Reversal | null | undefined {
  if (!value || typeof value !== "object" || !("item" in value)) return undefined;
  const item = (value as { item: unknown }).item;
  if (item === null) return null;
  if (!item || typeof item !== "object") return undefined;
  const r = item as Partial<Reversal>;
  return typeof r.id === "string" && uuid.test(r.id) && r.original_entry_id === entryID ? r as Reversal : undefined;
}
function isPeriod(value: unknown): value is Period {
  if (!value || typeof value !== "object") return false;
  const p = value as Partial<Period>;
  return typeof p.id === "string" && uuid.test(p.id) && typeof p.code === "string" && typeof p.name === "string" && typeof p.status === "string" && typeof p.start_date === "string" && typeof p.end_date === "string" && validPeriodDate(p.start_date) && validPeriodDate(p.end_date) && p.start_date <= p.end_date;
}
function isLedger(value: unknown): value is Ledger {
  if (!value || typeof value !== "object") return false;
  const e = value as Partial<Ledger>;
  return typeof e.id === "string" && uuid.test(e.id) && typeof e.accounting_date === "string" && validPeriodDate(e.accounting_date) && (e.source_kind === "intent" || e.source_kind === "settlement") && typeof e.source_id === "string" && uuid.test(e.source_id) && e.currency === "IDR" && typeof e.total_dr === "string" && /^\d+(?:\.\d{1,4})?$/.test(e.total_dr) && typeof e.total_cr === "string" && /^\d+(?:\.\d{1,4})?$/.test(e.total_cr);
}
const activeStatuses = ["draft", "submitted", "approved"] as const;
type EntryAvailability = { active: Proposal | null; reversed: boolean };
async function readEntryAvailability(entryID: string, signal?: AbortSignal): Promise<EntryAvailability> {
  const [results, reversedResult] = await Promise.all([
    Promise.all(activeStatuses.map(status => apiRequest<{ items: Proposal[]; has_more?: boolean }>(`finance/reversal-proposals?entry_id=${encodeURIComponent(entryID)}&status=${status}&limit=1&offset=0`, { signal }))),
    apiRequest<{ item: { id: string; original_entry_id: string } | null }>(`finance/native-ledger/${entryID}/reversal`, { signal }),
  ]);
  if (results.some((result, index) => !Array.isArray(result.items) || typeof result.has_more !== "boolean" || result.has_more || result.items.length > 1 || result.items.some(item => item.entry_id !== entryID || item.status !== activeStatuses[index] || !uuid.test(item.id)))) throw new Error("Status usulan aktif tidak dapat diverifikasi.");
  if (!reversedResult || reversedResult.item === undefined || (reversedResult.item !== null && (!uuid.test(reversedResult.item.id) || reversedResult.item.original_entry_id !== entryID))) throw new Error("Status pembalikan tidak dapat diverifikasi.");
  const active = results.flatMap(result => result.items);
  if (active.length > 1) throw new Error("Terdapat lebih dari satu usulan aktif; hubungi administrator Finance.");
  return { active: active[0] ?? null, reversed: reversedResult.item !== null };
}

function PickerPager({ offset, hasMore, busy, change }: { offset: number; hasMore?: boolean; busy: boolean; change: (value: number) => void }) {
  return <HStack mt="3"><Button type="button" size="xs" variant="outline" disabled={busy || offset === 0} onClick={() => change(Math.max(0, offset - 20))}>Sebelumnya</Button><Text fontSize="xs">Halaman {Math.floor(offset / 20) + 1}</Text><Button type="button" size="xs" variant="outline" disabled={busy || !hasMore} onClick={() => change(offset + 20)}>Berikutnya</Button></HStack>;
}
function EntryPicker({ selected, choose, disabled }: { selected: string; choose: (id: string) => void; disabled: boolean }) {
  const list = useList<Ledger>("finance/native-ledger");
  return <Box as="section" aria-label="Pilih entri asal" borderWidth="1px" borderRadius="lg" p="4"><Text fontSize="sm" fontWeight="600">Pilih entri asal</Text><Text fontSize="xs" color="fg.muted">Pilih catatan ledger yang memerlukan usulan; status akan diperiksa kembali oleh server.</Text>{list.error && <Notice error>{list.error}</Notice>}{list.loading ? <Text role="status" fontSize="sm">Memuat entri…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="3">Tidak ada entri pada halaman ini.</Text> : list.items.map(item => <HStack key={item.id} py="2" justify="space-between" flexWrap="wrap"><Text fontSize="sm">{shortID(item.id)} · {item.accounting_date} · <Money value={item.total_dr} /></Text><Button type="button" size="xs" variant={selected === item.id ? "solid" : "outline"} disabled={disabled} onClick={() => choose(item.id)}>{selected === item.id ? "Dipilih" : "Pilih entri"}</Button></HStack>)}<PickerPager offset={list.offset} hasMore={list.hasMore} busy={list.loading || disabled} change={list.setOffset} /></Box>;
}
function PeriodPicker({ selected, choose, disabled }: { selected: string; choose: (id: string) => void; disabled: boolean }) {
  const list = useList<Period>("finance/periods", "&status=open");
  return <Box as="section" aria-label="Pilih periode pembalikan" borderWidth="1px" borderRadius="lg" p="4"><Text fontSize="sm" fontWeight="600">Pilih periode pembalikan</Text><Text fontSize="xs" color="fg.muted">Hari awal dan akhir termasuk; kondisi periode diperiksa kembali saat tindakan dilakukan.</Text>{list.error && <Notice error>{list.error}</Notice>}{list.loading ? <Text role="status" fontSize="sm">Memuat periode…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="3">Tidak ada periode terbuka pada halaman ini.</Text> : list.items.map(item => <HStack key={item.id} py="2" justify="space-between" flexWrap="wrap"><Text fontSize="sm">{item.code} · {item.name} · {item.start_date}–{item.end_date}</Text><Button type="button" size="xs" variant={selected === item.id ? "solid" : "outline"} disabled={disabled} onClick={() => choose(item.id)}>{selected === item.id ? "Dipilih" : "Pilih periode"}</Button></HStack>)}<PickerPager offset={list.offset} hasMore={list.hasMore ?? list.items.length === 20} busy={list.loading || disabled} change={list.setOffset} /></Box>;
}

export function ReversalProposals({ initialEntryID, onEntry, onDirty, onBusy }: { initialEntryID?: string | null; onEntry: (id: string) => void; onDirty: (dirty: boolean) => void; onBusy: (busy: boolean) => void }) {
  const session = useSession(), canWrite = session.permissions.includes("finance.write"), canReview = session.permissions.includes("finance.review");
  const [status, setStatus] = useState(""), [selectedID, setSelectedID] = useState(""), [revision, setRevision] = useState(0);
  const [executionRevision, setExecutionRevision] = useState(0);
  const [mode, setMode] = useState<Mode | null>(initialEntryID && canWrite ? { kind: "create" } : null);
  const [entryID, setEntryID] = useState(initialEntryID ?? ""), [periodID, setPeriodID] = useState("");
  const [dirty, setDirtyState] = useState(false), [busy, setBusyState] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState("");
  const inFlight = useRef(false), pending = useRef<{ signature: string; key: string } | null>(null);
  const [activeLookup, setActiveLookup] = useState<{ entryID: string; active?: Proposal | null; reversed?: boolean; error?: string }>({ entryID: "" });
  useEffect(() => {
    if (mode?.kind !== "create" || !uuid.test(entryID)) return;
    const controller = new AbortController();
    readEntryAvailability(entryID, controller.signal).then(result => { if (!controller.signal.aborted) setActiveLookup({ entryID, ...result }); }).catch(problem => { if (!controller.signal.aborted) setActiveLookup({ entryID, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [mode?.kind, entryID, revision]);
  const list = useList<Proposal>("finance/reversal-proposals", status ? `&status=${encodeURIComponent(status)}` : "");
  const detail = useDetail<{ item: Proposal }>(`finance/reversal-proposals/${selectedID}`, revision, !!selectedID);
  const history = useList<History>(`finance/reversal-proposals/${selectedID}/history`, "", !!selectedID);
  const row = detail.data?.item?.id === selectedID ? detail.data.item : null;
  const mismatch = !!detail.data?.item && !row;
  const rowPeriod = useDetail<{ item: Period }>(`finance/periods/${row?.period_id ?? ""}`, revision, !!row?.period_id);
  const execution = useDetail<unknown>(`finance/reversal-proposals/${row?.id ?? ""}/execution`, revision + executionRevision, row?.status === "approved");
  const reversal = useDetail<unknown>(`finance/native-ledger/${row?.entry_id ?? ""}/reversal`, revision + executionRevision, row?.status === "approved");
  const receipt = row ? executionItem(execution.data, row.id) : undefined;
  const actual = row ? reversalItem(reversal.data, row.entry_id) : undefined;
  const checkingExecution = execution.loading || reversal.loading;
  const executionError = !!execution.error || !!reversal.error || (!checkingExecution && (receipt === undefined || actual === undefined));
  const noExecution = !checkingExecution && !executionError && receipt === null && actual === null;
  const matchingExecution = !checkingExecution && !executionError && receipt && actual && receipt.reversal_id === actual.id;
  const currentPeriod = row && rowPeriod.data && isPeriod(rowPeriod.data.item) && rowPeriod.data.item.id === row.period_id ? rowPeriod.data.item : null;
  const entry = useDetail<{ item: Ledger }>(`finance/native-ledger/${entryID}`, 0, !!mode && (mode.kind === "create" || mode.kind === "edit") && !!entryID);
  const period = useDetail<{ item: Period }>(`finance/periods/${periodID}`, 0, !!mode && (mode.kind === "create" || mode.kind === "edit") && !!periodID);
  const selectedEntry = entry.data && isLedger(entry.data.item) && entry.data.item.id === entryID ? entry.data.item : null;
  const selectedPeriod = period.data && isPeriod(period.data.item) && period.data.item.id === periodID ? period.data.item : null;
  const selfReview = row && [row.created_by, row.last_edited_by, row.submitted_by].includes(session.user.id);
  function markDirty(value: boolean) { setDirtyState(value); onDirty(value); }
  function markBusy(value: boolean) { setBusyState(value); onBusy(value); }
  function discard(): boolean { if (busy || inFlight.current) return false; if (dirty && !window.confirm("Ada isian usulan pembalikan yang belum disimpan. Abaikan perubahan ini?")) return false; markDirty(false); setMode(null); setError(""); pending.current = null; return true; }
  function inspect(id: string) { if (!discard()) return; setMessage(""); setSelectedID(id); setRevision(v => v + 1); history.setOffset(0); }
  function begin(next: Mode) { if (!discard()) return; setMessage(""); if (next.kind === "create") { setEntryID(""); setPeriodID(""); } else if (next.kind === "edit") { setEntryID(next.proposal.entry_id); setPeriodID(next.proposal.period_id); } setMode(next); }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!mode || inFlight.current) return;
    const form = new FormData(event.currentTarget), text = (key: string) => String(form.get(key) ?? "").trim();
    let path = "finance/reversal-proposals", method = "POST", payload: Record<string, string | number>;
    if (mode.kind === "create" || mode.kind === "edit") {
      const date = text("accounting_date"), reason = text("reason"), evidence = text("evidence_ref");
      if (mode.kind === "create" && (activeLookup.entryID !== entryID || activeLookup.error || activeLookup.active !== null || activeLookup.reversed !== false)) { setError("Periksa kembali status usulan aktif untuk entri sebelum menyimpan."); return; }
      if (!uuid.test(entryID) || !uuid.test(periodID) || !selectedEntry || !selectedPeriod || selectedPeriod.status !== "open" || !validPeriodDate(date) || date < selectedEntry.accounting_date || date < selectedPeriod.start_date || date > selectedPeriod.end_date || length(reason) < 10 || length(reason) > 1000 || length(evidence) < 3 || length(evidence) > 500) { setError("Periksa entri, periode terbuka, tanggal, alasan 10–1000 dan referensi bukti 3–500 karakter."); return; }
      payload = { period_id: periodID, accounting_date: date, reason, evidence_ref: evidence };
      if (mode.kind === "create") {
        payload.entry_id = entryID;
        const signature = JSON.stringify(payload); if (!pending.current || pending.current.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
        payload.idempotency_key = pending.current.key;
      } else { path += `/${mode.proposal.id}`; method = "PATCH"; payload.version = mode.proposal.version; }
    } else {
      path += `/${mode.proposal.id}/${mode.kind}`; payload = { version: mode.proposal.version };
      if (mode.kind === "return" || mode.kind === "reopen" || mode.kind === "cancel") { const reason = text("action_reason"); if (length(reason) < 10 || length(reason) > 1000) { setError("Alasan tindakan harus 10–1000 karakter."); return; } payload.reason = reason; }
    }
    inFlight.current = true; markBusy(true); setError("");
    try {
      if (mode.kind === "create") {
        const latest = await readEntryAvailability(entryID);
        setActiveLookup({ entryID, ...latest });
        if (latest.reversed || latest.active) throw new Error(latest.reversed ? "Entri sudah memiliki pembalikan." : "Entri sudah memiliki usulan aktif.");
      }
      if (mode.kind === "reopen") {
        const [latestReceipt, latestReversal] = await Promise.all([
          apiRequest<unknown>(`finance/reversal-proposals/${mode.proposal.id}/execution`),
          apiRequest<unknown>(`finance/native-ledger/${mode.proposal.entry_id}/reversal`),
        ]);
        if (executionItem(latestReceipt, mode.proposal.id) !== null || reversalItem(latestReversal, mode.proposal.entry_id) !== null) {
          setExecutionRevision(v => v + 1);
          throw new Error("Status pelaksanaan berubah atau tidak dapat diverifikasi. Muat ulang dan tinjau entri.");
        }
      }
      const result = await apiRequest<{ item: Proposal }>(path, { method, body: JSON.stringify(payload) }, session.csrf_token);
      if (!result.item || !uuid.test(result.item.id)) throw new Error("Respons usulan tidak dapat diverifikasi.");
      markDirty(false); setMode(null); pending.current = null; setSelectedID(result.item.id); setRevision(v => v + 1); list.reload(); history.setOffset(0); history.reload();
      setMessage(mode.kind === "create" ? "Draft usulan tersimpan." : mode.kind === "edit" ? "Draft usulan diperbarui." : mode.kind === "submit" ? "Usulan diajukan untuk review independen." : mode.kind === "approve" ? "Usulan disetujui. Periksa status pelaksanaan pada rincian usulan." : mode.kind === "return" ? "Usulan dikembalikan untuk perbaikan." : mode.kind === "reopen" ? "Usulan dibuka kembali sebagai draft; review harus diulang." : "Draft usulan dibatalkan.");
    } catch (problem) { if (mode.kind === "reopen") setExecutionRevision(v => v + 1); setError(errorMessage(problem) + " Periksa kondisi dan versi terkini sebelum mencoba lagi."); }
    finally { inFlight.current = false; markBusy(false); }
  }
  return <>
    <Panel title="Usulan pembalikan ledger"><Notice>Persetujuan tidak dengan sendirinya melaksanakan pembalikan. Buka rincian untuk memeriksa catatan pelaksanaan dan kondisi entri saat ini.</Notice>
      <HStack mt="4" gap="3" flexWrap="wrap">{canWrite && <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => { if (discard()) { setSelectedID(""); setEntryID(""); setPeriodID(""); setMessage(""); setMode({ kind: "create" }); } }}>Buat draft usulan</Button>}<Button size="sm" variant="outline" loading={list.loading} disabled={busy} onClick={() => { if (discard()) { setSelectedID(""); list.reload(); } }}>Muat ulang usulan</Button></HStack>
      <Field.Root maxW="240px" mt="4"><Field.Label>Status usulan</Field.Label><NativeSelect.Root disabled={busy}><NativeSelect.Field value={status} onChange={event => { if (!discard()) return; setSelectedID(""); list.setOffset(0); setStatus(event.target.value); }}><option value="">Semua status</option>{Object.entries(labels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      {list.error && <Notice error>{list.error}</Notice>}{list.loading ? <Text role="status" fontSize="sm" py="4">Memuat usulan…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="4">Belum ada usulan pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Entri / tanggal</Table.ColumnHeader><Table.ColumnHeader>Status / versi</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{list.items.map(item => <Table.Row key={item.id}><Table.Cell>{shortID(item.entry_id)} · {item.accounting_date}<Text fontSize="xs" color="fg.muted">Usulan {shortID(item.id)} · dibuat {timeLabel(item.created_at)}</Text></Table.Cell><Table.Cell>{labels[item.status] ?? item.status} · v{item.version}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={busy} onClick={() => inspect(item.id)}>Lihat usulan</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}
      <PickerPager offset={list.offset} hasMore={list.hasMore} busy={list.loading || busy} change={next => { if (discard()) { setSelectedID(""); list.setOffset(next); } }} />
    </Panel>
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}{detail.error && <Notice error>{detail.error}</Notice>}{mismatch && <Notice error>Usulan tidak cocok dengan pilihan. Muat ulang.</Notice>}{detail.loading && <Text role="status" fontSize="sm">Memuat rincian usulan…</Text>}
    {row && <Panel title="Rincian usulan pembalikan"><Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4"><Datum label="Entri asal" value={shortID(row.entry_id)} /><Datum label="Periode pembalikan" value={shortID(row.period_id)} /><Datum label="Tanggal pembalikan" value={row.accounting_date} /><Datum label="Status / versi" value={`${labels[row.status] ?? row.status} · v${row.version}`} /><Datum label="Alasan" value={row.reason} /><Datum label="Referensi bukti" value={row.evidence_ref} /><Datum label="Waktu review" value={timeLabel(row.reviewed_at)} /></Grid>
      {rowPeriod.loading && <Text role="status" fontSize="sm" mt="4">Memeriksa status periode saat ini…</Text>}{rowPeriod.error && <Notice error>Tidak dapat memeriksa status periode saat ini: {rowPeriod.error}</Notice>}{rowPeriod.data && !currentPeriod && <Notice error>Status periode tidak cocok dengan usulan; muat ulang.</Notice>}{currentPeriod && <Text fontSize="sm" mt="4">Periode saat ini: {currentPeriod.code} · {currentPeriod.status === "open" ? "terbuka" : currentPeriod.status === "cancelled" ? "penetapan dibatalkan" : currentPeriod.status} · {currentPeriod.start_date}–{currentPeriod.end_date}. Kondisi dapat berubah.</Text>}{currentPeriod && currentPeriod.status !== "open" && <Notice>Periode saat ini tidak terbuka. Persetujuan tidak menjamin pelaksanaan; tinjau dan perbaiki usulan sesuai kewenangan.</Notice>}
      {row.status === "submitted" && selfReview && <Notice>Reviewer harus berbeda dari pembuat, editor terakhir dan pengaju.</Notice>}
      {row.status === "approved" && <Box as="section" mt="4" aria-label="Status pelaksanaan usulan">
        {checkingExecution ? <Text role="status" fontSize="sm">Memeriksa status pelaksanaan dan pembalikan…</Text> : executionError ? <Notice error>Status pelaksanaan tidak dapat diverifikasi. Muat ulang dan tinjau entri sebelum bertindak.</Notice> : matchingExecution ? <Notice>Sudah ada catatan pelaksanaan untuk usulan ini: pembalikan {shortID(receipt.reversal_id)} · petugas {shortID(receipt.executed_by)} · {timeLabel(receipt.executed_at)}. Kondisi dapat berubah.</Notice> : noExecution ? <Notice>Disetujui; belum ada catatan pelaksanaan atau pembalikan untuk entri ini saat diperiksa. Kondisi dapat berubah dan server memeriksa ulang saat tindakan dilakukan.</Notice> : <Notice error>Catatan pelaksanaan dan pembalikan pada entri tidak cocok atau tidak lengkap. Tinjau entri sebelum bertindak.</Notice>}
        <Button type="button" size="xs" variant="outline" mt="3" disabled={busy || checkingExecution} onClick={() => setExecutionRevision(v => v + 1)}>Perbarui status pelaksanaan</Button>
        {noExecution && currentPeriod?.status === "open" && <LedgerCommand key={row.id + ":" + row.version} doc={row} reversal busy={busy} onBusy={markBusy}
          completed={() => { setExecutionRevision(v => v + 1); setMessage("Pembalikan tercatat di buku besar."); }} />}
      </Box>}
      <HStack mt="5" gap="3" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy} onClick={() => { if (discard()) onEntry(row.entry_id); }}>{matchingExecution ? "Buka entri dan pembalikan" : "Buka entri asal"}</Button>{row.status === "draft" && canWrite && <><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "edit", proposal: row })}>Ubah draft</Button><Button size="sm" colorPalette="brand" disabled={busy || currentPeriod?.status !== "open"} onClick={() => begin({ kind: "submit", proposal: row })}>Ajukan review</Button><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "cancel", proposal: row })}>Batalkan draft</Button></>}{row.status === "submitted" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfReview || currentPeriod?.status !== "open"} onClick={() => begin({ kind: "approve", proposal: row })}>Tinjau persetujuan</Button><Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin({ kind: "return", proposal: row })}>Kembalikan untuk perbaikan</Button></>}{row.status === "approved" && canWrite && <Button size="sm" variant="outline" disabled={busy || !noExecution} onClick={() => begin({ kind: "reopen", proposal: row })}>Buka kembali usulan</Button>}<Button size="sm" variant="ghost" disabled={busy} onClick={() => { if (discard()) setSelectedID(""); }}>Tutup rincian</Button></HStack>
    </Panel>}
    {row && <Panel title="Riwayat usulan"><Text fontSize="sm" color="fg.muted" mb="4">Perubahan dan keputusan tersimpan per versi.</Text>{history.error && <Notice error>{history.error}</Notice>}{history.loading ? <Text role="status" fontSize="sm">Memuat riwayat…</Text> : !history.items.length ? <Text fontSize="sm">Belum ada riwayat pada halaman ini.</Text> : history.items.map(item => <Box key={item.id} borderTopWidth="1px" py="3"><Text fontSize="sm">v{item.version} · {actions[item.action] ?? item.action} · {timeLabel(item.created_at)}</Text><Text fontSize="xs" color="fg.muted">Petugas {shortID(item.actor_id)}</Text>{item.snapshot && <Text fontSize="sm">Periode {shortID(item.snapshot.period_id)} · {item.snapshot.accounting_date} · Bukti {item.snapshot.evidence_ref}</Text>}{item.reason && <Text fontSize="sm">Alasan tindakan: {item.reason}</Text>}</Box>)}<PickerPager offset={history.offset} hasMore={history.hasMore ?? history.items.length === 20} busy={history.loading || busy} change={next => { if (discard()) history.setOffset(next); }} /></Panel>}
    {mode && <Panel title={mode.kind === "create" ? "Buat draft usulan pembalikan" : mode.kind === "edit" ? "Ubah draft usulan" : mode.kind === "submit" ? "Ajukan usulan untuk review" : mode.kind === "approve" ? "Review usulan pembalikan" : mode.kind === "return" ? "Kembalikan usulan" : mode.kind === "reopen" ? "Buka kembali usulan" : "Batalkan draft usulan"}>
      <form key={`${mode.kind}:${mode.kind === "create" ? "new" : `${mode.proposal.id}:${mode.proposal.version}`}`} onSubmit={save} onChange={() => markDirty(true)}><fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        {(mode.kind === "create" || mode.kind === "edit") ? <><Text fontSize="sm" mb="4">Usulan ini belum melakukan pembalikan. Pilih tanggal dan periode sesuai kebijakan Finance.</Text>{mode.kind === "create" && <EntryPicker selected={entryID} disabled={busy} choose={id => { setEntryID(id); markDirty(true); }} />}{entry.error && <Notice error>{entry.error}</Notice>}{entry.loading && <Text role="status" fontSize="sm">Memeriksa entri…</Text>}{entry.data && !selectedEntry && <Notice error>Data entri tidak sesuai atau belum dapat diverifikasi.</Notice>}{selectedEntry && <Text fontSize="sm" mt="3">Entri {shortID(selectedEntry.id)} · tanggal {selectedEntry.accounting_date} · debit <Money value={selectedEntry.total_dr} /> · kredit <Money value={selectedEntry.total_cr} /></Text>}{mode.kind === "create" && entryID && (activeLookup.entryID !== entryID ? <Text role="status" fontSize="sm" mt="3">Memeriksa usulan aktif…</Text> : activeLookup.error ? <Notice error>{activeLookup.error}</Notice> : activeLookup.reversed ? <Notice error>Entri ini sudah memiliki pembalikan dan tidak dapat diajukan kembali.</Notice> : activeLookup.active ? <Box mt="3"><Notice>Entri ini sudah memiliki usulan aktif ({labels[activeLookup.active.status] ?? activeLookup.active.status}).</Notice><Button type="button" size="sm" variant="outline" mt="2" onClick={() => inspect(activeLookup.active!.id)}>Buka usulan aktif</Button></Box> : <Text fontSize="xs" color="fg.muted" mt="3">Belum ada usulan aktif pada saat diperiksa. Kondisi dapat berubah.</Text>)}<Box mt="4"><PeriodPicker selected={periodID} disabled={busy} choose={id => { setPeriodID(id); markDirty(true); }} /></Box>{period.error && <Notice error>{period.error}</Notice>}{period.loading && <Text role="status" fontSize="sm">Memeriksa periode…</Text>}{period.data && !selectedPeriod && <Notice error>Data periode tidak sesuai atau belum dapat diverifikasi.</Notice>}{selectedPeriod && <Text fontSize="sm" mt="3">Periode {selectedPeriod.code} · {selectedPeriod.start_date}–{selectedPeriod.end_date} · {selectedPeriod.status === "open" ? "terbuka" : "tidak terbuka"}</Text>}<Grid mt="4" gap="4" templateColumns={{ base: "1fr", md: "repeat(2,1fr)" }}><Field.Root required><Field.Label>Tanggal pembalikan</Field.Label><Input name="accounting_date" type="date" min="1900-01-01" max="9998-12-31" defaultValue={mode.kind === "edit" ? mode.proposal.accounting_date : ""} required /></Field.Root><Field.Root required><Field.Label>Referensi bukti</Field.Label><Input name="evidence_ref" defaultValue={mode.kind === "edit" ? mode.proposal.evidence_ref : ""} required minLength={3} maxLength={500} autoComplete="off" /><Field.HelperText>Jangan masukkan kata sandi, token atau kredensial.</Field.HelperText></Field.Root><Field.Root required gridColumn={{ base: "auto", md: "span 2" }}><Field.Label>Alasan pembalikan</Field.Label><Textarea name="reason" defaultValue={mode.kind === "edit" ? mode.proposal.reason : ""} required minLength={10} maxLength={1000} /></Field.Root></Grid></> : <><Notice>Persetujuan usulan tidak melaksanakan pembalikan atau posting. Kondisi akan diperiksa lagi sebelum pelaksanaan diaktifkan.</Notice><Text fontSize="sm" mt="4">Entri {shortID(mode.proposal.entry_id)} · periode {shortID(mode.proposal.period_id)} · tanggal {mode.proposal.accounting_date} · versi {mode.proposal.version}</Text><Text fontSize="sm" mt="2">Alasan: {mode.proposal.reason} · bukti: {mode.proposal.evidence_ref}</Text>{(mode.kind === "return" || mode.kind === "reopen" || mode.kind === "cancel") && <Field.Root required mt="4"><Field.Label>Alasan tindakan</Field.Label><Textarea name="action_reason" required minLength={10} maxLength={1000} /><Field.HelperText>Isi 10–1000 karakter.</Field.HelperText></Field.Root>}<Box as="label" display="flex" gap="3" alignItems="start" my="5" fontSize="sm"><input type="checkbox" required /><span>Saya telah memeriksa entri, periode, alasan, bukti, versi dan kewenangan.</span></Box></>}
        <HStack mt="5" gap="3" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>{mode.kind === "create" || mode.kind === "edit" ? "Simpan draft usulan" : mode.kind === "submit" ? "Konfirmasi pengajuan" : mode.kind === "approve" ? "Konfirmasi persetujuan" : mode.kind === "return" ? "Konfirmasi pengembalian" : mode.kind === "reopen" ? "Konfirmasi buka kembali" : "Konfirmasi pembatalan"}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={discard}>Batal</Button></HStack>
      </fieldset></form>
    </Panel>}
  </>;
}
