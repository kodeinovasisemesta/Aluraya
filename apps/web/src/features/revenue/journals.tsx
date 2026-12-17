"use client";

import { assetSourceLabel } from "./fixed-asset";

import { LedgerCommand } from "./ledger-command";

import { useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { useDetail, useList } from "@/features/billing/shared";
import { apiRequest } from "@/lib/api/client";
import { validPeriodDate } from "./period-date";
import { Datum, errorMessage, Money, Pagination, Panel, shortID, timeLabel } from "./shared";

type SourceKind = "intent" | "settlement";
export type JournalSource = { kind: SourceKind; id: string };
type SourceLine = { account_code: string; dimension: string; dr: string; cr: string };
type Source = { id: string; mapping_snapshot?: { accounting_date?: string }; source_type?: string; kind?: string; source_key: string; status: string; total_dr: string; total_cr: string; lines: SourceLine[]; created_at: string; occurred_at?: string | null };
type Period = { id: string; code: string; name: string; start_date: string; end_date: string; status: string; version: number };
type JournalLine = SourceLine & { account_id: string; account_name: string; account_category: string; normal_balance: string; account_version: number };
type Journal = { id: string; ledger_entry_id?: string; reversal_id?: string; source_kind: SourceKind; source_id: string; period_id: string; accounting_date: string; source_recorded_at: string; source_occurred_at?: string | null; total_dr: string; total_cr: string; currency: string; status: "draft" | "submitted" | "approved" | "cancelled" | "withdraw_pending" | "withdrawn"; version: number; reason: string; evidence_ref: string; lines: JournalLine[]; created_by: string; last_edited_by: string; submitted_by?: string | null; reviewed_by?: string | null; reviewed_at?: string | null; cancelled_by?: string | null; cancelled_at?: string | null; cancel_reason?: string | null; withdrawal_requested_by?: string | null; withdrawal_requested_at?: string | null; withdrawal_reason?: string | null; withdrawal_reviewed_by?: string | null; withdrawal_reviewed_at?: string | null; withdrawal_review_reason?: string | null; created_at: string; updated_at: string };
type JournalPrecheck = { journal_id: string; journal_version: number; checked_at: string; eligible_for_preparation: boolean; checks: { code: string; label: string; status: "pass" | "fail"; detail: string }[]; limitations: string[] };
type PrecheckState = { journalID: string; version: number; loading: boolean; error: string; result: JournalPrecheck | null };
type JournalEvent = { id: string; version: number; action: string; actor_id: string; reason?: string | null; created_at: string };
type Mode = { kind: "create" } | { kind: "edit" | "submit" | "return" | "approve" | "cancel" | "withdraw-request" | "withdraw-approve" | "withdraw-reject"; journal: Journal };
const statuses: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", approved: "Disetujui untuk penelaahan", cancelled: "Draft dibatalkan", withdraw_pending: "Penarikan menunggu review", withdrawn: "Persetujuan ditarik" };
const actions: Record<string, string> = { created: "Draft dibuat", updated: "Draft diperbarui", submit: "Diajukan untuk review", return: "Dikembalikan untuk perbaikan", approve: "Disetujui", cancel: "Draft dibatalkan", withdraw_request: "Penarikan diajukan", withdraw_approve: "Penarikan disetujui", withdraw_reject: "Penarikan ditolak" };
const categories: Record<string, string> = { asset: "Aset", liability: "Liabilitas", equity: "Ekuitas", revenue: "Pendapatan", expense: "Beban" };
const balances: Record<string, string> = { debit: "Debit", credit: "Kredit" };
function wib(date?: string | null): string { return date ? new Date(date).toLocaleString("id-ID", { timeZone: "Asia/Jakarta" }) + " WIB" : "—"; }

/** Draft/review only. Server validates source, COA, period, balances and actor. */
function journalState(item: Journal) {
  return item.reversal_id ? "Dibalik" : item.ledger_entry_id ? "Dibukukan" : statuses[item.status] ?? item.status;
}

export function Journals({ onEntry, initialSource, initialJournalID, onReturnSource, onDirty, onBusy }: { onEntry: (id: string) => void; initialSource?: JournalSource | null; initialJournalID?: string | null; onReturnSource?: (source: JournalSource) => void; onDirty: (dirty: boolean) => void; onBusy: (busy: boolean) => void }) {
  const session = useSession(), canWrite = session.permissions.includes("finance.write"), canReview = session.permissions.includes("finance.review");
  const [status, setStatus] = useState(""), [selectedID, setSelectedID] = useState(initialJournalID ?? ""), [revision, setRevision] = useState(0);
  const [mode, setMode] = useState<Mode | null>(initialSource && !initialJournalID && canWrite ? { kind: "create" } : null);
  const [sourceKind, setSourceKind] = useState<SourceKind>(initialSource?.kind ?? "intent"), [sourceID, setSourceID] = useState(initialSource?.id ?? "");
  const [periodID, setPeriodID] = useState(""), [date, setDate] = useState("");
  const [dirty, setDirtyState] = useState(false), [busy, setBusyState] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState("");
  const pending = useRef<{ signature: string; key: string } | null>(null), inFlight = useRef(false);
  const [precheck, setPrecheck] = useState<PrecheckState | null>(null);
  const precheckRequest = useRef(0);
  const list = useList<Journal>("finance/journals", status ? `&status=${status}` : "");
  const detail = useDetail<{ item: Journal }>(`finance/journals/${selectedID}`, revision, !!selectedID);
  const history = useList<JournalEvent>(`finance/journals/${selectedID}/history`, "", !!selectedID);
  const creating = mode?.kind === "create";
  const sources = useList<Source>(sourceKind === "intent" ? "finance/intents" : "finance/settlements", "", creating);
  const source = useDetail<{ item: Source }>(`finance/${sourceKind === "intent" ? "intents" : "settlements"}/${sourceID}`, 0, creating && !!sourceID);
  const asset = creating && sourceKind === "settlement" && source.data?.item.id === sourceID &&
    ["asset_opening", "asset_depreciation"].includes(source.data.item.kind ?? "") ? source.data.item : undefined;
  const assetDate = asset?.occurred_at ? new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta" }).format(new Date(asset.occurred_at)) : "";
  const payroll = creating && sourceKind === "settlement" && source.data?.item.id === sourceID &&
    ["payroll_accrual", "payroll_payment"].includes(source.data.item.kind ?? "") ? source.data.item : undefined;
  const payrollDate = payroll?.mapping_snapshot?.accounting_date ?? "";
  const periods = useList<Period>("finance/periods", "&status=open", creating);
  const selectedPeriod = periods.items.find(item => item.id === periodID);
  const initialMismatch = !!initialJournalID && selectedID === initialJournalID && !!detail.data?.item && (detail.data.item.id !== initialJournalID || (!!initialSource && (detail.data.item.source_kind !== initialSource.kind || detail.data.item.source_id !== initialSource.id)));
  const row = initialMismatch ? undefined : detail.data?.item;
  const selfReview = row && [row.created_by, row.last_edited_by, row.submitted_by].includes(session.user.id);
  const selfWithdrawalReview = row && row.withdrawal_requested_by === session.user.id;

  const visiblePrecheck = row && precheck && precheck.journalID === row.id && precheck.version === row.version ? precheck : null;
  function clearPrecheck() { precheckRequest.current++; setPrecheck(null); }
  async function runPrecheck(journal: Journal) {
    const request = ++precheckRequest.current;
    setPrecheck({ journalID: journal.id, version: journal.version, loading: true, error: "", result: null });
    try {
      const response = await apiRequest<{ item: JournalPrecheck }>(`finance/journals/${journal.id}/precheck`);
      if (request !== precheckRequest.current) return;
      if (response.item.journal_id !== journal.id || response.item.journal_version !== journal.version) {
        setPrecheck({ journalID: journal.id, version: journal.version, loading: false, error: "Versi jurnal berubah saat pemeriksaan. Muat ulang jurnal dan periksa kembali.", result: null });
        return;
      }
      setPrecheck({ journalID: journal.id, version: journal.version, loading: false, error: "", result: response.item });
    } catch (problem) {
      if (request === precheckRequest.current) setPrecheck({ journalID: journal.id, version: journal.version, loading: false, error: errorMessage(problem), result: null });
    }
  }

  function setDirty(value: boolean) { setDirtyState(value); onDirty(value); }
  function setBusy(value: boolean) { setBusyState(value); onBusy(value); }
  function discard(): boolean {
    if (busy || inFlight.current) return false;
    if (dirty && !window.confirm("Ada isian jurnal yang belum disimpan. Abaikan perubahan ini?")) return false;
    clearPrecheck(); setDirty(false); setMode(null); setError(""); return true;
  }
  function create() { if (!discard()) return; pending.current = null; setSourceID(""); setPeriodID(""); setDate(""); setSelectedID(""); setMessage(""); setMode({ kind: "create" }); }
  function inspect(id: string) { if (!discard()) return; setMessage(""); setSelectedID(id); setRevision(value => value + 1); history.setOffset(0); }
  function begin(next: Mode) { if (!discard()) return; setMessage(""); setMode(next); }
  function chooseSource(kind: SourceKind, id: string) {
    if (kind === sourceKind && id === sourceID) return;
    if (dirty && !window.confirm("Ganti sumber jurnal? Periksa kembali tanggal, akun dan bukti sebelum menyimpan.")) return;
    if (kind !== sourceKind) sources.setOffset(0);
    pending.current = null; setSourceKind(kind); setSourceID(id); setDirty(true);
  }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!mode || inFlight.current) return;
    const data = new FormData(event.currentTarget), text = (key: string) => String(data.get(key) ?? "").trim();
    let path = "finance/journals", method = "POST", payload: Record<string, string | number>;
    if (mode.kind === "create" || mode.kind === "edit") {
      const accountingDate = text("accounting_date"), reason = text("reason"), evidence = text("evidence_ref");
      if (!validPeriodDate(accountingDate) || reason.length < 10 || reason.length > 1000 || evidence.length < 3 || evidence.length > 500) { setError("Periksa tanggal akuntansi, alasan (10–1000 karakter) dan referensi bukti (3–500 karakter)."); return; }
      if (mode.kind === "create") {
        if (!sourceID || !source.data || source.data.item.id !== sourceID || !periodID || !selectedPeriod || accountingDate < selectedPeriod.start_date || accountingDate > selectedPeriod.end_date) { setError("Pilih sumber dan periode terbuka yang memuat tanggal akuntansi. Muat ulang bila pilihan berubah."); return; }
        const input = { source_kind: sourceKind, source_id: sourceID, period_id: periodID, accounting_date: accountingDate, reason, evidence_ref: evidence };
        const signature = JSON.stringify(input);
        if (!pending.current || pending.current.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
        payload = { ...input, idempotency_key: pending.current.key };
      } else { path += `/${mode.journal.id}`; method = "PATCH"; payload = { version: mode.journal.version, accounting_date: accountingDate, reason, evidence_ref: evidence }; }
    } else {
      path += `/${mode.journal.id}/${mode.kind}`; payload = { version: mode.journal.version };
      if (["return", "cancel", "withdraw-request", "withdraw-approve", "withdraw-reject"].includes(mode.kind)) { const reason = text("reason"); if (reason.length < 10 || reason.length > 1000) { setError("Alasan harus 10–1000 karakter."); return; } payload.reason = reason; }
    }
    inFlight.current = true; setBusy(true); setError("");
    try {
      const result = await apiRequest<{ item: Journal }>(path, { method, body: JSON.stringify(payload) }, session.csrf_token);
      clearPrecheck(); setDirty(false); setMode(null); setSelectedID(result.item.id); setRevision(value => value + 1); list.reload(); history.setOffset(0); history.reload();
      setMessage(mode.kind === "create" ? "Draft jurnal tersimpan; belum diposting ke buku besar." : mode.kind === "edit" ? "Draft jurnal diperbarui." : mode.kind === "submit" ? "Draft diajukan untuk review independen." : mode.kind === "return" ? "Jurnal dikembalikan ke draft." : mode.kind === "approve" ? "Draft disetujui; belum diposting ke buku besar." : mode.kind === "withdraw-request" ? "Penarikan diajukan dan menunggu reviewer berbeda." : mode.kind === "withdraw-approve" ? "Penarikan disetujui; ini bukan pembalikan jurnal terposting." : mode.kind === "withdraw-reject" ? "Penarikan ditolak; persetujuan jurnal tetap berlaku." : "Draft dibatalkan; ini bukan pembalikan buku besar.");
    } catch (problem) { setError(errorMessage(problem) + " Periksa sumber, versi, akun dan hasil tersimpan sebelum mencoba lagi."); }
    finally { inFlight.current = false; setBusy(false); }
  }

  return <>
    <Panel title="Jurnal draft dari intent Finance">
      <Text fontSize="sm" color="fg.muted" mb="4">Satu sumber Finance membentuk draft dengan snapshot akun dan jumlah. Persetujuan draft belum membukukan jurnal atau mengirim ERP.</Text>
      <HStack gap="3" flexWrap="wrap" mb="4">{canWrite && <Button size="sm" colorPalette="brand" disabled={busy} onClick={create}>Siapkan jurnal dari intent</Button>}<Button size="sm" variant="outline" loading={list.loading} disabled={busy} onClick={() => { if (discard()) { setSelectedID(""); list.reload(); } }}>Muat ulang jurnal</Button></HStack>
      <Field.Root maxW="240px"><Field.Label>Status jurnal</Field.Label><NativeSelect.Root disabled={busy}><NativeSelect.Field name="journal_status" value={status} onChange={event => { if (!discard()) return; setSelectedID(""); list.setOffset(0); setStatus(event.target.value); }}><option value="">Semua status</option>{Object.entries(statuses).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      {list.error && <Notice error>{list.error}</Notice>}
      {list.loading ? <Text role="status" fontSize="sm" py="4">Memuat jurnal…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="4">Belum ada jurnal pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Tanggal / sumber</Table.ColumnHeader><Table.ColumnHeader>Debit / kredit</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{list.items.map(item => <Table.Row key={item.id} data-journal-id={item.id}><Table.Cell>{item.accounting_date}<Text fontSize="xs" color="fg.muted">{item.source_kind === "intent" ? "Charge / pembalikan" : "Penerimaan / koreksi"} · {shortID(item.source_id)}</Text></Table.Cell><Table.Cell><Money value={item.total_dr} /> / <Money value={item.total_cr} /></Table.Cell><Table.Cell>{journalState(item)}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={busy} onClick={() => inspect(item.id)}>Lihat jurnal</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}
      <Pagination offset={list.offset} count={list.items.length} busy={list.loading || busy} change={next => { if (discard()) { setSelectedID(""); list.setOffset(next); } }} />
    </Panel>
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}{detail.error && <Notice error>{detail.error}</Notice>}{initialMismatch && <Notice error>Jurnal tidak cocok dengan sumber yang dipilih. Kembali ke sumber dan periksa ulang.</Notice>}{detail.loading && <Text role="status" fontSize="sm">Memuat rincian jurnal…</Text>}
    {initialSource && onReturnSource && <Button size="sm" variant="outline" disabled={busy} mb="4" onClick={() => onReturnSource(initialSource)}>Kembali ke sumber intent</Button>}
    {row && <Panel title="Rincian jurnal draft"><Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4">
      <Datum label="Tanggal akuntansi (WIB)" value={row.accounting_date} /><Datum label="Status / versi" value={`${journalState(row)} · v${row.version}`} /><Datum label="Periode" value={shortID(row.period_id)} />
      <Datum label="Sumber" value={`${row.source_kind === "intent" ? "Charge / pembalikan" : "Penerimaan / koreksi"} · ${shortID(row.source_id)}`} /><Datum label="Sumber tercatat" value={wib(row.source_recorded_at)} /><Datum label="Kejadian sumber (jika tersedia)" value={wib(row.source_occurred_at)} />
      <Datum label="Alasan" value={row.reason} /><Datum label="Referensi bukti" value={row.evidence_ref} /><Datum label="Waktu review" value={timeLabel(row.reviewed_at)} />
      {row.cancel_reason && <Datum label="Alasan pembatalan draft" value={row.cancel_reason} />}
      {row.withdrawal_requested_by && <Datum label="Pengusul penarikan" value={shortID(row.withdrawal_requested_by)} />}
      {row.withdrawal_requested_at && <Datum label="Waktu usulan penarikan" value={wib(row.withdrawal_requested_at)} />}
      {row.withdrawal_reason && <Datum label="Alasan penarikan" value={row.withdrawal_reason} />}
      {row.withdrawal_reviewed_by && <Datum label="Reviewer penarikan" value={shortID(row.withdrawal_reviewed_by)} />}
      {row.withdrawal_reviewed_at && <Datum label="Waktu review penarikan" value={wib(row.withdrawal_reviewed_at)} />}
      {row.withdrawal_review_reason && <Datum label="Alasan keputusan penarikan" value={row.withdrawal_review_reason} />}
    </Grid><Box overflowX="auto" mt="5"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Akun / dimensi</Table.ColumnHeader><Table.ColumnHeader>Debit</Table.ColumnHeader><Table.ColumnHeader>Kredit</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{row.lines.map((line, index) => <Table.Row key={`${line.account_id}:${index}`}><Table.Cell><Text>{line.account_code} · {line.account_name}</Text><Text fontSize="xs" color="fg.muted">{categories[line.account_category] ?? line.account_category} · saldo {balances[line.normal_balance] ?? line.normal_balance} · akun v{line.account_version} · {line.dimension}</Text></Table.Cell><Table.Cell><Money value={line.dr} /></Table.Cell><Table.Cell><Money value={line.cr} /></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box><Text fontSize="sm" fontWeight="600" mt="4">Total debit <Money value={row.total_dr} /> · kredit <Money value={row.total_cr} /></Text><Text fontSize="xs" color="fg.muted" mt="2">Snapshot ini belum merupakan posting buku besar. Akun dan periode diperiksa ulang oleh server saat pengajuan dan review.</Text>
      <Box mt="5" p="4" borderWidth="1px" borderRadius="lg">
        <Text as="h3" fontSize="sm" fontWeight="600">Pemeriksaan awal jurnal</Text>
        <Text fontSize="sm" color="fg.muted" mt="2">Pemeriksaan baca saja pada kondisi saat diminta. Hasil bukan otorisasi posting, pengesahan akun atau kebijakan Finance rumah sakit, dan tidak membukukan jurnal.</Text>
        <Button type="button" size="sm" variant="outline" mt="3" disabled={busy} loading={visiblePrecheck?.loading} onClick={() => runPrecheck(row)}>Periksa kondisi saat ini</Button>
        {visiblePrecheck?.error && <Notice error>{visiblePrecheck.error}</Notice>}
        {visiblePrecheck?.result && <Box mt="4" aria-live="polite">
          <Text fontSize="sm" fontWeight="600">{visiblePrecheck.result.eligible_for_preparation ? "Pemeriksaan awal lulus" : "Pemeriksaan awal perlu ditindaklanjuti"}</Text>
          <Text fontSize="xs" color="fg.muted" mt="1">Diperiksa {wib(visiblePrecheck.result.checked_at)} · jurnal v{visiblePrecheck.result.journal_version}. Kondisi dapat berubah setelah pemeriksaan.</Text>
          {visiblePrecheck.result.checks.map(check => <Box key={check.code} borderTopWidth="1px" py="2"><Text fontSize="sm" fontWeight="600">{check.status === "pass" ? "Lulus" : "Perlu tindak lanjut"} · {check.label}</Text><Text fontSize="sm">{check.detail}</Text></Box>)}
          {visiblePrecheck.result.limitations.map((limitation, index) => <Text key={index} fontSize="xs" color="fg.muted" mt="2">{limitation}</Text>)}
        </Box>}
      </Box>
      {row.ledger_entry_id ? <Box mt="4">
        <Notice>Entri {shortID(row.ledger_entry_id)} sudah dibukukan.{row.reversal_id && " Pembalikan " + shortID(row.reversal_id) + " juga sudah tercatat."}</Notice>
        <Button type="button" mt="3" size="sm" variant="outline" disabled={busy} onClick={() => onEntry(row.ledger_entry_id!)}>Buka entri buku besar</Button>
      </Box> : row.status === "approved" && <>
        <Notice>Jurnal ini belum dibukukan. Periksa kesiapan dan bukti sebelum melanjutkan.</Notice>
        <LedgerCommand key={row.id + ":" + row.version} doc={row} busy={busy} onBusy={setBusy}
          completed={() => { setRevision(v => v + 1); list.reload(); setPrecheck(null); setMessage("Jurnal tercatat di buku besar."); }} />
      </>}
      {row.status === "withdraw_pending" && <Notice>Penarikan menunggu review. Sumber dan periode tetap terikat sampai penarikan disetujui. Jurnal ini belum diposting.</Notice>}
      {row.status === "withdrawn" && <Notice>Persetujuan jurnal telah ditarik; jurnal ini tidak diposting. Sumber dapat digunakan untuk menyiapkan jurnal baru.</Notice>}
      {row.status === "withdraw_pending" && selfWithdrawalReview && <Notice>Review penarikan memerlukan pengguna berbeda dari pengusul penarikan.</Notice>}
      {row.status === "withdraw_pending" && !row.withdrawal_requested_by && <Notice error>Identitas pengusul penarikan tidak tersedia. Muat ulang jurnal sebelum melakukan review.</Notice>}
      {row.status === "submitted" && selfReview && <Notice>Review memerlukan pengguna berbeda dari pembuat, editor dan pengaju.</Notice>}
      <HStack mt="5" gap="3" flexWrap="wrap">{row.status === "draft" && canWrite && <><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "edit", journal: row })}>Ubah draft</Button><Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin({ kind: "submit", journal: row })}>Ajukan review</Button><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "cancel", journal: row })}>Batalkan draft</Button></>}{row.status === "submitted" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfReview} onClick={() => begin({ kind: "approve", journal: row })}>Tinjau persetujuan</Button><Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin({ kind: "return", journal: row })}>Kembalikan untuk perbaikan</Button></>}{row.status === "approved" && !row.ledger_entry_id && canWrite && <Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "withdraw-request", journal: row })}>Ajukan penarikan</Button>}{row.status === "withdraw_pending" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfWithdrawalReview || !row.withdrawal_requested_by} onClick={() => begin({ kind: "withdraw-approve", journal: row })}>Tinjau penarikan</Button><Button size="sm" variant="outline" disabled={busy || !!selfWithdrawalReview || !row.withdrawal_requested_by} onClick={() => begin({ kind: "withdraw-reject", journal: row })}>Tolak penarikan</Button></>}<Button size="sm" variant="ghost" disabled={busy} onClick={() => { if (discard()) setSelectedID(""); }}>Tutup rincian</Button></HStack>
      <Text as="h3" fontSize="sm" fontWeight="600" mt="6">Riwayat jurnal</Text>{history.loading ? <Text fontSize="xs">Memuat riwayat…</Text> : history.error ? <Notice error>{history.error}</Notice> : history.items.map(event => <Box key={event.id} borderTopWidth="1px" py="3"><Text fontSize="sm">{actions[event.action] ?? event.action} · v{event.version}</Text><Text fontSize="xs" color="fg.muted">{timeLabel(event.created_at)} · petugas {shortID(event.actor_id)}</Text>{event.reason && <Text fontSize="xs" mt="1">{event.reason}</Text>}</Box>)}<Pagination offset={history.offset} count={history.items.length} busy={history.loading || busy} change={history.setOffset} />
    </Panel>}
    {mode && <Panel title={mode.kind === "create" ? "Siapkan draft jurnal" : mode.kind === "edit" ? "Ubah draft jurnal" : mode.kind === "submit" ? "Ajukan jurnal untuk review" : mode.kind === "approve" ? "Persetujuan jurnal draft" : mode.kind === "return" ? "Kembalikan jurnal untuk perbaikan" : mode.kind === "withdraw-request" ? "Ajukan penarikan jurnal disetujui" : mode.kind === "withdraw-approve" ? "Setujui penarikan jurnal" : mode.kind === "withdraw-reject" ? "Tolak penarikan jurnal" : "Batalkan jurnal draft"}>
      {mode.kind === "create" && <>
        <Text fontSize="sm" color="fg.muted" mb="4">Pilih sumber Finance yang sudah tercatat. Tidak ada pemilihan atau pengubahan nilai secara manual. Pilih periode terbuka dan tanggal akuntansi setelah sumber diperiksa.</Text>
        <HStack gap="3" flexWrap="wrap" mb="4"><Button type="button" size="sm" variant={sourceKind === "intent" ? "solid" : "outline"} colorPalette="brand" disabled={busy} onClick={() => { if (sourceKind !== "intent") chooseSource("intent", ""); }}>Charge & pembalikan</Button><Button type="button" size="sm" variant={sourceKind === "settlement" ? "solid" : "outline"} colorPalette="brand" disabled={busy} onClick={() => { if (sourceKind !== "settlement") chooseSource("settlement", ""); }}>Penerimaan & koreksi</Button></HStack>
        {sources.error && <Notice error>{sources.error}</Notice>}{sources.loading ? <Text role="status" fontSize="sm">Memuat sumber…</Text> : !sources.items.length ? <Text fontSize="sm">Belum ada sumber pada halaman ini.</Text> : sources.items.map(item => <Box key={item.id} data-source-id={item.id} borderTopWidth="1px" py="3"><HStack justify="space-between" flexWrap="wrap" gap="3"><Box><Text fontSize="sm" fontWeight="600">{item.source_type ?? item.kind} · {shortID(item.id)}</Text><Text fontSize="xs" color="fg.muted">Tercatat {wib(item.created_at)}{item.occurred_at ? ` · Kejadian ${wib(item.occurred_at)}` : ""} · {item.status}</Text><Text fontSize="xs">Debit <Money value={item.total_dr} /> · kredit <Money value={item.total_cr} /></Text></Box><Button type="button" size="xs" variant={sourceID === item.id ? "solid" : "outline"} colorPalette="brand" disabled={busy} onClick={() => chooseSource(sourceKind, item.id)}>Pilih sumber</Button></HStack></Box>)}<Pagination offset={sources.offset} count={sources.items.length} busy={sources.loading || busy} change={next => { sources.setOffset(next); }} />
        {source.error && <Notice error>{source.error}</Notice>}{source.loading && <Text role="status" fontSize="sm">Memeriksa sumber terpilih…</Text>}{source.data && source.data.item.id === sourceID && <Box bg="#F3F5F7" p="4" my="4" borderRadius="lg"><Text fontSize="sm" fontWeight="600">{asset ? assetSourceLabel(asset.kind, asset.lines) : payroll ? (payroll.kind === "payroll_payment" ? "Pembayaran gaji" : "Beban dan utang gaji") : "Sumber terpilih"} · {shortID(sourceID)}</Text><Text fontSize="xs" mt="1">Tercatat {wib(source.data.item.created_at)}{source.data.item.occurred_at ? ` · Kejadian ${wib(source.data.item.occurred_at)}` : ""}</Text>{source.data.item.lines.map((line, index) => <Text key={`${line.account_code}:${index}`} fontSize="xs" mt="2">{line.account_code} · {line.dimension} · debit <Money value={line.dr} /> · kredit <Money value={line.cr} /></Text>)}<Text fontSize="xs" color="fg.muted" mt="2">Akun COA aktif untuk setiap kode, sumber, periode, versi dan keseimbangan diperiksa server ketika draft disiapkan.</Text></Box>}
      </>}
      <form key={`${mode.kind}:${mode.kind === "create" ? "new" : `${mode.journal.id}:${mode.journal.version}`}`} onSubmit={save} onChange={() => setDirty(true)}><fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        {(mode.kind === "create" || mode.kind === "edit") ? <><Grid templateColumns={{ base: "1fr", md: "repeat(2,1fr)" }} gap="4">
          {mode.kind === "create" && <Field.Root required><Field.Label>Periode terbuka</Field.Label><NativeSelect.Root><NativeSelect.Field name="period_id" value={periodID} onChange={event => setPeriodID(event.target.value)} aria-required="true"><option value="">Pilih periode terbuka</option>{periods.items.map(period => <option key={period.id} value={period.id}>{period.code} · {period.name} · {period.start_date} s.d. {period.end_date}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root><Field.HelperText>Pilihan berdasarkan halaman ini. Tanggal awal dan akhir termasuk.</Field.HelperText></Field.Root>}
          {payrollDate && <Text fontSize="sm">Tanggal mengikuti dokumen penggajian. Pilih periode yang mencakup {payrollDate}.</Text>}
          {assetDate && <Text fontSize="sm">Tanggal mengikuti dokumen aset tetap. Pilih periode yang mencakup {assetDate}.</Text>}
          <Field.Root required><Field.Label>Tanggal akuntansi (WIB)</Field.Label><Input name="accounting_date" type="date" min="1900-01-01" max="9998-12-31" readOnly={!!assetDate || !!payrollDate} value={mode.kind === "create" ? payrollDate || assetDate || date : undefined} defaultValue={mode.kind === "edit" ? mode.journal.accounting_date : undefined} onChange={mode.kind === "create" ? event => setDate(event.target.value) : undefined} required /></Field.Root>
          <Field.Root required><Field.Label>Referensi bukti</Field.Label><Input name="evidence_ref" defaultValue={mode.kind === "edit" ? mode.journal.evidence_ref : ""} required minLength={3} maxLength={500} autoComplete="off" /></Field.Root>
        </Grid>{mode.kind === "create" && <>{periods.error && <Notice error>{periods.error}</Notice>}{periods.loading && <Text role="status" fontSize="xs">Memuat periode…</Text>}<Pagination offset={periods.offset} count={periods.items.length} busy={periods.loading || busy} change={next => { setPeriodID(""); periods.setOffset(next); }} /></>}
          <Field.Root required mt="4"><Field.Label>Alasan dan hasil pemeriksaan sumber</Field.Label><Textarea name="reason" defaultValue={mode.kind === "edit" ? mode.journal.reason : ""} required minLength={10} maxLength={1000} /></Field.Root></> : <>
          <Text fontSize="sm" mb="4">Jurnal {shortID(mode.journal.id)} · versi {mode.journal.version}</Text>
          {mode.kind === "approve" && <Notice>Jurnal disetujui belum diposting. Jika perlu dikoreksi, penarikan persetujuan memerlukan usulan dan review terpisah. Periksa sumber, akun, tanggal dan bukti.</Notice>}
          {mode.kind.startsWith("withdraw-") && <Notice>Jurnal ini tidak diposting ke buku besar. Penarikan persetujuan bukan pembalikan jurnal terposting.</Notice>}
          {(mode.kind === "withdraw-approve" || mode.kind === "withdraw-reject") && <Box bg="#F3F5F7" p="4" my="4" borderRadius="lg"><Text fontSize="sm" fontWeight="600">Usulan penarikan</Text><Text fontSize="sm">Pengusul {shortID(mode.journal.withdrawal_requested_by ?? "")} · {wib(mode.journal.withdrawal_requested_at)}</Text><Text fontSize="sm" mt="2">{mode.journal.withdrawal_reason}</Text><Text fontSize="xs" mt="2">Sumber {shortID(mode.journal.source_id)} · periode {shortID(mode.journal.period_id)} · debit <Money value={mode.journal.total_dr} /> · kredit <Money value={mode.journal.total_cr} /></Text></Box>}
          {(mode.kind === "return" || mode.kind === "cancel" || mode.kind === "withdraw-request" || mode.kind === "withdraw-approve" || mode.kind === "withdraw-reject") && <Field.Root required><Field.Label>Alasan {mode.kind === "return" ? "pengembalian" : mode.kind === "cancel" ? "pembatalan draft" : mode.kind === "withdraw-request" ? "penarikan" : mode.kind === "withdraw-approve" ? "persetujuan penarikan" : "penolakan penarikan"}</Field.Label><Textarea name="reason" required minLength={10} maxLength={1000} /><Field.HelperText>Isi 10–1000 karakter.</Field.HelperText></Field.Root>}
          <Box as="label" display="flex" gap="3" alignItems="start" my="5" fontSize="sm"><input type="checkbox" required /><span>Saya telah memeriksa sumber, periode, akun, status dan kewenangan tindakan ini.</span></Box>
        </>}
        <HStack mt="5" gap="3" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy} disabled={mode.kind === "create" && (source.loading || periods.loading || !sourceID || !periodID)}>{mode.kind === "create" ? "Simpan draft jurnal" : mode.kind === "edit" ? "Simpan perubahan draft" : mode.kind === "submit" ? "Konfirmasi pengajuan" : mode.kind === "approve" ? "Konfirmasi persetujuan" : mode.kind === "return" ? "Konfirmasi pengembalian" : mode.kind === "withdraw-request" ? "Konfirmasi usulan penarikan" : mode.kind === "withdraw-approve" ? "Konfirmasi persetujuan penarikan" : mode.kind === "withdraw-reject" ? "Konfirmasi penolakan penarikan" : "Konfirmasi pembatalan draft"}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => { if (discard()) setMode(null); }}>Batal</Button></HStack>
      </fieldset></form>
    </Panel>}
  </>;
}
