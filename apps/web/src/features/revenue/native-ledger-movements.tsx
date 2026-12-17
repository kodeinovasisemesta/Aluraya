"use client";

import { useEffect, useState } from "react";
import { Box, Button, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { useList } from "@/features/billing/shared";
import { apiRequest } from "@/lib/api/client";
import { Datum, dayLabel, errorMessage, Money, Pagination, Panel, shortID, timeLabel } from "./shared";

type Period = { id: string; code: string; name: string; status: string; start_date: string; end_date: string };
type Amounts = { original_dr: string; original_cr: string; reversal_dr: string; reversal_cr: string; total_dr: string; total_cr: string };
type Account = Amounts & { account_id: string; account_code: string; account_name: string; account_status: string };
type Summary = { period: Period; checked_at: string; counts: { entries: number; reversals: number }; totals: Amounts; accounts: Account[]; limit: number; offset: number; has_more: boolean };
type Movement = { kind: "entry" | "reversal"; entry_id: string; reversal_id?: string | null; accounting_date: string; line_number: number; dimension: string; dr: string; cr: string };
type Detail = { period_id: string; account_id: string; checked_at: string; movements: Movement[]; limit: number; offset: number; has_more: boolean };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const isID = (value: unknown): value is string => typeof value === "string" && uuid.test(value);
const count = (value: unknown): value is number => typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
const day = (value: unknown): value is string => typeof value === "string" && /^\d{4}-\d{2}-\d{2}$/.test(value);
const timestamp = (value: unknown): value is string => typeof value === "string" && Number.isFinite(Date.parse(value));
const statuses: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", open: "Terbuka", closed: "Tertutup", cancelled: "Penetapan dibatalkan" };
const accountStatuses: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", active: "Aktif", retired: "Dinonaktifkan" };
const units = (value: unknown): bigint | null => {
  if (typeof value !== "string" || value.length > 200 || !/^\d+(?:\.\d{1,4})?$/.test(value)) return null;
  const [integer, fraction = ""] = value.split(".");
  try { return BigInt(integer) * 10000n + BigInt(fraction.padEnd(4, "0")); } catch { return null; }
};
function validAmounts(value: Amounts | undefined): boolean {
  if (!value) return false;
  const originalDR = units(value.original_dr), originalCR = units(value.original_cr), reversalDR = units(value.reversal_dr), reversalCR = units(value.reversal_cr), totalDR = units(value.total_dr), totalCR = units(value.total_cr);
  return originalDR !== null && originalCR !== null && reversalDR !== null && reversalCR !== null && totalDR !== null && totalCR !== null && originalDR + reversalDR === totalDR && originalCR + reversalCR === totalCR;
}
function validPeriod(value: Period | undefined): value is Period { return !!value && isID(value.id) && typeof value.code === "string" && typeof value.name === "string" && typeof value.status === "string" && day(value.start_date) && day(value.end_date); }
function validSummary(value: Summary | undefined, periodID: string, offset: number): value is Summary {
  if (!value || !validPeriod(value.period) || value.period.id !== periodID || !timestamp(value.checked_at) || !count(value.counts?.entries) || !count(value.counts?.reversals) || !validAmounts(value.totals) || !Array.isArray(value.accounts) || value.accounts.length > 20 || value.limit !== 20 || value.offset !== offset || typeof value.has_more !== "boolean" || (value.has_more && value.accounts.length !== 20)) return false;
  if (units(value.totals.original_dr) !== units(value.totals.original_cr) || units(value.totals.reversal_dr) !== units(value.totals.reversal_cr)) return false;
  const ids = new Set<string>();
  return value.accounts.every(row => !!row && isID(row.account_id) && !ids.has(row.account_id) && !!ids.add(row.account_id) && typeof row.account_code === "string" && typeof row.account_name === "string" && typeof row.account_status === "string" && validAmounts(row));
}
function validDetail(value: Detail | undefined, periodID: string, accountID: string, offset: number): value is Detail {
  return !!value && value.period_id === periodID && value.account_id === accountID && timestamp(value.checked_at) && Array.isArray(value.movements) && value.movements.length <= 20 && value.limit === 20 && value.offset === offset && typeof value.has_more === "boolean" && (!value.has_more || value.movements.length === 20) && value.movements.every(row => {
    if (!row || (row.kind !== "entry" && row.kind !== "reversal") || !isID(row.entry_id) || (row.kind === "reversal" ? !isID(row.reversal_id) : row.reversal_id != null) || !day(row.accounting_date) || !count(row.line_number) || row.line_number < 1 || typeof row.dimension !== "string") return false;
    const dr = units(row.dr), cr = units(row.cr); return dr !== null && cr !== null && ((dr > 0n && cr === 0n) || (cr > 0n && dr === 0n));
  });
}

function MovementDetail({ periodID, account, onEntry }: { periodID: string; account: Account; onEntry: (id: string) => void }) {
  const [offset, setOffset] = useState(0), [revision, setRevision] = useState(0), [result, setResult] = useState<{ key: string; data?: Detail; error?: string }>({ key: "" });
  const key = `${periodID}:${account.account_id}:${offset}:${revision}`;
  useEffect(() => {
    const controller = new AbortController(), query = new URLSearchParams({ period_id: periodID, limit: "20", offset: String(offset) });
    apiRequest<{ item: Detail }>(`finance/native-ledger-movements/${account.account_id}?${query}`, { signal: controller.signal }).then(response => {
      if (!controller.signal.aborted) { if (!validDetail(response.item, periodID, account.account_id, offset)) throw new Error("Rincian mutasi tidak lengkap atau tidak dapat diverifikasi."); setResult({ key, data: response.item }); }
    }).catch(problem => { if (!controller.signal.aborted) setResult({ key, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [periodID, account.account_id, offset, key]);
  const busy = result.key !== key, data = busy ? undefined : result.data, error = busy ? "" : result.error;
  return <Panel title={`Rincian mutasi ${account.account_code}`}>
    <Text fontSize="sm">{account.account_name} · data akun saat ini. Setiap pemeriksaan memiliki waktu dan halaman sendiri.</Text>
    <Button size="sm" variant="outline" mt="3" disabled={busy} onClick={() => setRevision(v => v + 1)}>Perbarui rincian</Button>
    {busy && <Text role="status" fontSize="sm" mt="3">Memuat mutasi akun…</Text>}{error && <Notice error>{error}</Notice>}
    {data && <><Text fontSize="xs" color="fg.muted" mt="3">Pemeriksaan dimulai {timeLabel(data.checked_at)}</Text>{!data.movements.length ? <Text fontSize="sm" py="4">Tidak ada mutasi pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Tanggal / jenis</Table.ColumnHeader><Table.ColumnHeader>Dimensi</Table.ColumnHeader><Table.ColumnHeader>Debit</Table.ColumnHeader><Table.ColumnHeader>Kredit</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{data.movements.map(row => <Table.Row key={`${row.kind}:${row.reversal_id ?? row.entry_id}:${row.line_number}`}><Table.Cell>{dayLabel(row.accounting_date)}<Text fontSize="xs" color="fg.muted">{row.kind === "reversal" ? "Pembalikan" : "Entri asal"} · {shortID(row.reversal_id ?? row.entry_id)} · baris {row.line_number}</Text></Table.Cell><Table.Cell>{row.dimension}</Table.Cell><Table.Cell><Money value={row.dr} /></Table.Cell><Table.Cell><Money value={row.cr} /></Table.Cell><Table.Cell><Button size="xs" variant="outline" onClick={() => onEntry(row.entry_id)}>Buka entri asal</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}</>}
    <HStack mt="4"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => setOffset(v => Math.max(0, v - 20))}>Sebelumnya</Button><Text fontSize="sm">Halaman {Math.floor(offset / 20) + 1}</Text><Button size="sm" variant="outline" disabled={busy || !data?.has_more} onClick={() => setOffset(v => v + 20)}>Berikutnya</Button></HStack>
  </Panel>;
}

function MovementSummary({ period, onEntry }: { period: Period; onEntry: (id: string) => void }) {
  const [offset, setOffset] = useState(0), [revision, setRevision] = useState(0), [account, setAccount] = useState<Account | null>(null), [result, setResult] = useState<{ key: string; data?: Summary; error?: string }>({ key: "" });
  const key = `${period.id}:${offset}:${revision}`;
  useEffect(() => {
    const controller = new AbortController(), query = new URLSearchParams({ period_id: period.id, limit: "20", offset: String(offset) });
    apiRequest<{ item: Summary }>(`finance/native-ledger-movements?${query}`, { signal: controller.signal }).then(response => {
      if (!controller.signal.aborted) { if (!validSummary(response.item, period.id, offset)) throw new Error("Ringkasan mutasi tidak lengkap atau tidak dapat diverifikasi."); setResult({ key, data: response.item }); }
    }).catch(problem => { if (!controller.signal.aborted) setResult({ key, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [period.id, offset, key]);
  const busy = result.key !== key, data = busy ? undefined : result.data, error = busy ? "" : result.error;
  function refresh() { setAccount(null); setRevision(v => v + 1); }
  return <><Panel title="Mutasi akun per periode">
    <Notice>Hanya mutasi dari entri dan pembalikan native pada periode yang dipilih. Ini bukan saldo awal/akhir, laporan resmi, pemeriksaan kelengkapan atau rekonsiliasi kas/bank/ERP. Posting operasional belum diaktifkan.</Notice>
    <Text fontSize="sm" mt="3">Pembalikan dihitung pada periodenya sendiri. Nama, kode, dan status akun adalah data katalog saat ini; akun nonaktif tetap disertakan. Data dapat berubah; halaman dan rincian diperiksa pada waktu berbeda.</Text>
    <Button size="sm" variant="outline" mt="3" disabled={busy} onClick={refresh}>Perbarui mutasi</Button>
    {busy && <Text role="status" fontSize="sm" mt="3">Memuat mutasi periode…</Text>}{error && <Notice error>{error}</Notice>}
    {data && <><Text fontSize="xs" color="fg.muted" mt="3">Pemeriksaan dimulai {timeLabel(data.checked_at)} · jumlah mencakup seluruh periode, bukan hanya halaman ini.</Text><Grid templateColumns={{base:"1fr",md:"repeat(3, 1fr)"}} gap="4" mt="3"><Datum label="Periode" value={`${data.period.code} · ${data.period.name}`} /><Datum label="Tanggal" value={`${dayLabel(data.period.start_date)} – ${dayLabel(data.period.end_date)}`} /><Datum label="Status saat ini" value={statuses[data.period.status] ?? data.period.status} /><Datum label="Entri asal / pembalikan" value={`${data.counts.entries} / ${data.counts.reversals}`} /></Grid><Box mt="4" overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Jenis mutasi</Table.ColumnHeader><Table.ColumnHeader>Debit seluruh akun</Table.ColumnHeader><Table.ColumnHeader>Kredit seluruh akun</Table.ColumnHeader></Table.Row></Table.Header><Table.Body><Table.Row><Table.Cell>Entri asal</Table.Cell><Table.Cell><Money value={data.totals.original_dr} /></Table.Cell><Table.Cell><Money value={data.totals.original_cr} /></Table.Cell></Table.Row><Table.Row><Table.Cell>Pembalikan</Table.Cell><Table.Cell><Money value={data.totals.reversal_dr} /></Table.Cell><Table.Cell><Money value={data.totals.reversal_cr} /></Table.Cell></Table.Row><Table.Row><Table.Cell>Jumlah mutasi</Table.Cell><Table.Cell><Money value={data.totals.total_dr} /></Table.Cell><Table.Cell><Money value={data.totals.total_cr} /></Table.Cell></Table.Row></Table.Body></Table.Root></Box>
      {!data.accounts.length ? <Text fontSize="sm" py="4">Tidak ada akun dengan mutasi pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Akun saat ini</Table.ColumnHeader><Table.ColumnHeader>Entri debit / kredit</Table.ColumnHeader><Table.ColumnHeader>Pembalikan debit / kredit</Table.ColumnHeader><Table.ColumnHeader>Jumlah debit / kredit</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{data.accounts.map(row => <Table.Row key={row.account_id}><Table.Cell>{row.account_code} · {row.account_name}<Text fontSize="xs" color="fg.muted">{accountStatuses[row.account_status] ?? row.account_status}</Text></Table.Cell><Table.Cell><Money value={row.original_dr} /> / <Money value={row.original_cr} /></Table.Cell><Table.Cell><Money value={row.reversal_dr} /> / <Money value={row.reversal_cr} /></Table.Cell><Table.Cell><Money value={row.total_dr} /> / <Money value={row.total_cr} /></Table.Cell><Table.Cell><Button size="xs" variant="outline" onClick={() => setAccount(row)}>Lihat mutasi</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}</>}
    <HStack mt="4"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => { setAccount(null); setOffset(v => Math.max(0, v - 20)); }}>Sebelumnya</Button><Text fontSize="sm">Halaman {Math.floor(offset / 20) + 1}</Text><Button size="sm" variant="outline" disabled={busy || !data?.has_more} onClick={() => { setAccount(null); setOffset(v => v + 20); }}>Berikutnya</Button></HStack>
  </Panel>{account && <MovementDetail key={`${period.id}:${account.account_id}`} periodID={period.id} account={account} onEntry={onEntry} />}</>;
}

export function NativeLedgerMovements({ onEntry }: { onEntry: (id: string) => void }) {
  const list = useList<Period>("finance/periods"), [period, setPeriod] = useState<Period | null>(null);
  return <><Panel title="Pilih periode akuntansi">
    <Text fontSize="sm">Pilih periode yang ingin ditinjau. Tidak ada periode yang dipilih otomatis; status yang ditampilkan adalah status saat ini.</Text>
    <Button size="sm" variant="outline" mt="4" loading={list.loading} onClick={() => { setPeriod(null); list.reload(); }}>Muat ulang periode</Button>
    {list.error && <Notice error>{list.error}</Notice>}{list.loading ? <Text role="status" fontSize="sm" py="4">Memuat periode…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="4">Tidak ada periode pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Periode</Table.ColumnHeader><Table.ColumnHeader>Rentang</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{list.items.map(item => <Table.Row key={item.id}><Table.Cell>{item.code} · {item.name}</Table.Cell><Table.Cell>{dayLabel(item.start_date)} – {dayLabel(item.end_date)}</Table.Cell><Table.Cell>{statuses[item.status] ?? item.status}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={!validPeriod(item)} onClick={() => setPeriod(item)}>Pilih periode</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}
    <Pagination offset={list.offset} count={list.items.length} busy={list.loading} change={next => { setPeriod(null); list.setOffset(next); }} />
  </Panel>{period && <MovementSummary key={period.id} period={period} onEntry={onEntry} />}</>;
}
