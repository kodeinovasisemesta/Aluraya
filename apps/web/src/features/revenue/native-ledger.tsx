"use client";

import { useState } from "react";
import { Box, Button, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { useDetail, useList } from "@/features/billing/shared";
import { Datum, dayLabel, Money, Panel, shortID, timeLabel } from "./shared";
import type { JournalSource } from "./journals";
import { NativeLedgerReconciliation } from "./native-ledger-reconciliation";

type LedgerLine = { account_id: string; account_code: string; account_name: string; dimension: string; dr: string; cr: string };
type LedgerRecord = { id: string; journal_id: string; source_kind: JournalSource["kind"]; source_id: string; accounting_date: string; currency: string; total_dr: string; total_cr: string; created_at: string };
type LedgerDetail = LedgerRecord & { lines: LedgerLine[] };
type Reversal = { id: string; original_entry_id: string; period_id: string; accounting_date: string; currency: string; total_dr: string; total_cr: string; lines: LedgerLine[]; reason: string; evidence_ref: string; created_at: string; actor_id: string };

function NativeReversal({ originalID, onPropose }: { originalID: string; onPropose?: (id: string) => void }) {
  const session = useSession();
  const [revision, setRevision] = useState(0);
  const result = useDetail<{ item: Reversal | null }>(`finance/native-ledger/${originalID}/reversal`, revision);
  const reversal = result.data?.item;
  const malformed = !!result.data && (result.data.item === undefined || (!!reversal && (!Array.isArray(reversal.lines) || typeof reversal.id !== "string" || typeof reversal.original_entry_id !== "string" || typeof reversal.accounting_date !== "string" || typeof reversal.total_dr !== "string" || typeof reversal.total_cr !== "string")));
  const mismatch = !!reversal && reversal.original_entry_id !== originalID;
  return <Panel title="Pembalikan terkait">
    <Notice>Bagian ini menampilkan catatan yang tersimpan. Pembuatan pembalikan belum tersedia untuk pengguna; tampilan ini bukan saldo atau laporan buku besar resmi.</Notice>
    <Button size="sm" variant="outline" mt="4" disabled={result.loading} onClick={() => setRevision(value => value + 1)}>Perbarui pembalikan</Button>
    {result.loading && <Text role="status" fontSize="sm" mt="4">Memuat pembalikan…</Text>}
    {result.error && <Notice error>{result.error}</Notice>}
    {(malformed || mismatch) && <Notice error>Catatan pembalikan tidak sesuai atau belum dapat diverifikasi. Muat ulang dan coba lagi.</Notice>}
    {result.data && result.data.item === null && <><Text fontSize="sm" mt="4">Belum ada catatan pembalikan terkait saat diperiksa.</Text>{onPropose && session.permissions.includes("finance.write") && <Button size="sm" variant="outline" mt="3" onClick={() => onPropose(originalID)}>Siapkan usulan pembalikan</Button>}</>}
    {reversal && !malformed && !mismatch && <>
      <Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4" mt="4"><Datum label="Tanggal akuntansi" value={dayLabel(reversal.accounting_date)} /><Datum label="Periode" value={shortID(reversal.period_id)} /><Datum label="Mata uang" value={reversal.currency} /><Datum label="Petugas" value={shortID(reversal.actor_id)} /><Datum label="Waktu tersimpan" value={timeLabel(reversal.created_at)} /><Datum label="Referensi bukti" value={reversal.evidence_ref} /><Datum label="Alasan pembalikan" value={reversal.reason} /></Grid>
      <Box mt="5" overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Akun</Table.ColumnHeader><Table.ColumnHeader>Dimensi</Table.ColumnHeader><Table.ColumnHeader>Debit</Table.ColumnHeader><Table.ColumnHeader>Kredit</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{reversal.lines.map((line, index) => <Table.Row key={`${line.account_id}:${index}`}><Table.Cell>{line.account_code} · {line.account_name}</Table.Cell><Table.Cell>{line.dimension}</Table.Cell><Table.Cell><Money value={line.dr} /></Table.Cell><Table.Cell><Money value={line.cr} /></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>
      <Text fontSize="sm" mt="4" fontWeight="600">Total debit <Money value={reversal.total_dr} /> · kredit <Money value={reversal.total_cr} /></Text>
    </>}
  </Panel>;
}

export function NativeLedger({ initialID, onSource, onJournal, onPropose }: { initialID?: string | null; onSource: (source: JournalSource) => void; onJournal: (source: JournalSource, journalID: string) => void; onPropose?: (id: string) => void }) {
  const list = useList<LedgerRecord>("finance/native-ledger");
  const [selectedID, setSelectedID] = useState(initialID ?? "");
  const detail = useDetail<{ item: LedgerDetail }>(`finance/native-ledger/${selectedID}`, 0, !!selectedID);
  const row = detail.data?.item?.id === selectedID ? detail.data.item : null;
  const mismatch = !!detail.data?.item && !row;
  return <>
    <Panel title="Buku besar native">
      <Notice>Fondasi ini hanya menampilkan catatan ledger yang tersimpan. Pembuatan posting dan aktivasi operasional belum tersedia; persetujuan jurnal draft tidak berarti terposting.</Notice>
      <HStack mt="4" mb="4" gap="3" flexWrap="wrap"><Button size="sm" variant="outline" loading={list.loading} onClick={() => { setSelectedID(""); list.reload(); }}>Muat ulang</Button></HStack>
      {list.error && <Notice error>{list.error}</Notice>}
      {list.loading ? <Text role="status" fontSize="sm" py="4">Memuat catatan buku besar…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="4">Belum ada catatan ledger pada halaman ini.</Text> : <Box overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Tanggal / sumber</Table.ColumnHeader><Table.ColumnHeader>Debit / kredit</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{list.items.map(item => <Table.Row key={item.id}><Table.Cell>{dayLabel(item.accounting_date)}<Text fontSize="xs" color="fg.muted">{item.source_kind === "intent" ? "Charge / pembalikan" : "Penerimaan / koreksi"} · {shortID(item.source_id)}</Text></Table.Cell><Table.Cell><Money value={item.total_dr} /> / <Money value={item.total_cr} /></Table.Cell><Table.Cell><Button size="xs" variant="outline" onClick={() => setSelectedID(item.id)}>Lihat catatan</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}
      <HStack mt="4"><Button size="sm" variant="outline" disabled={list.loading || list.offset === 0} onClick={() => { setSelectedID(""); list.setOffset(Math.max(0, list.offset - 20)); }}>Sebelumnya</Button><Text fontSize="sm">Halaman {Math.floor(list.offset / 20) + 1}</Text><Button size="sm" variant="outline" disabled={list.loading || !list.hasMore} onClick={() => { setSelectedID(""); list.setOffset(list.offset + 20); }}>Berikutnya</Button></HStack>
    </Panel>
    {detail.error && <Notice error>{detail.error}</Notice>}{mismatch && <Notice error>Catatan yang diterima tidak cocok dengan pilihan. Muat ulang dan coba lagi.</Notice>}{detail.loading && <Text role="status" fontSize="sm">Memuat rincian catatan…</Text>}
    {row && <Panel title="Rincian catatan buku besar"><Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4"><Datum label="Tanggal akuntansi" value={dayLabel(row.accounting_date)} /><Datum label="Sumber" value={`${row.source_kind === "intent" ? "Charge / pembalikan" : "Penerimaan / koreksi"} · ${shortID(row.source_id)}`} /><Datum label="Jurnal" value={shortID(row.journal_id)} /><Datum label="Waktu tersimpan" value={timeLabel(row.created_at)} /><Datum label="Mata uang" value={row.currency} /></Grid><Box mt="5" overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Akun</Table.ColumnHeader><Table.ColumnHeader>Dimensi</Table.ColumnHeader><Table.ColumnHeader>Debit</Table.ColumnHeader><Table.ColumnHeader>Kredit</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{row.lines.map((line, index) => <Table.Row key={`${line.account_id}:${index}`}><Table.Cell>{line.account_code} · {line.account_name}</Table.Cell><Table.Cell>{line.dimension}</Table.Cell><Table.Cell><Money value={line.dr} /></Table.Cell><Table.Cell><Money value={line.cr} /></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box><Text fontSize="sm" mt="4" fontWeight="600">Total debit <Money value={row.total_dr} /> · kredit <Money value={row.total_cr} /></Text><HStack mt="4" gap="3" flexWrap="wrap"><Button size="sm" variant="outline" onClick={() => onSource({ kind: row.source_kind, id: row.source_id })}>Buka sumber</Button><Button size="sm" variant="outline" onClick={() => onJournal({ kind: row.source_kind, id: row.source_id }, row.journal_id)}>Buka jurnal</Button><Button size="sm" variant="ghost" onClick={() => setSelectedID("")}>Tutup rincian</Button></HStack></Panel>}
    {row && <NativeLedgerReconciliation key={`reconcile:${row.id}`} entryID={row.id} />}
    {row && <NativeReversal key={row.id} originalID={row.id} onPropose={onPropose} />}
  </>;
}
