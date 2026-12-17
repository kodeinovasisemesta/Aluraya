"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Box, Button, HStack, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { settlementSourceHref } from "./finance-links";
import { dayLabel, errorMessage, Money, Panel, shortID, timeLabel } from "./shared";

type Status = "binding_unmatched" | "statement_unmatched_draft" | "statement_unmatched_submitted" | "statement_unmatched_approved" | "matched_draft" | "matched_submitted" | "matched_approved" | "group_draft" | "group_submitted" | "group_approved" | "transfer_submitted" | "transfer_confirmed" | "supplier_submitted" | "supplier_approved" | "payroll_submitted" | "payroll_approved" | "cancelled" | "voided";
type Summary = Record<Status | "total" | "source_inconsistent", number>;
type Item = { item_type: "binding" | "statement"; status: Status; statement_id: string | null; binding_id: string | null; group_id: string | null; settlement_id: string | null; reference: string | null; booked_date: string | null; direction: "in" | "out"; amount: string | null; recorded_at: string; source_valid: boolean | null };
type Worklist = { checked_at: string; summary: Summary; items: Item[]; limit: number; offset: number; has_more: boolean };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const labels: Record<Status, string> = {
  binding_unmatched: "Transaksi belum punya bukti mutasi",
  statement_unmatched_draft: "Bukti belum dicocokkan · draft",
  statement_unmatched_submitted: "Bukti belum dicocokkan · menunggu review",
  statement_unmatched_approved: "Bukti belum dicocokkan · disetujui internal",
  matched_draft: "Bukti dengan kaitan · draft",
  matched_submitted: "Bukti dengan kaitan · menunggu review",
  matched_approved: "Bukti dengan kaitan · disetujui internal",
  group_draft: "Grup beberapa transaksi · draft",
  group_submitted: "Grup beberapa transaksi · menunggu review",
  group_approved: "Grup beberapa transaksi · disetujui internal",
  transfer_submitted: "Transfer penjamin · menunggu pemeriksaan",
  transfer_confirmed: "Transfer penjamin · penerimaan dikonfirmasi",
  supplier_submitted: "Pembayaran pemasok · menunggu pemeriksaan",
  supplier_approved: "Pembayaran pemasok · disetujui",
  payroll_submitted: "Pembayaran gaji · menunggu pemeriksaan",
  payroll_approved: "Pembayaran gaji · disetujui",
  cancelled: "Draft bukti dibatalkan",
  voided: "Bukti dicabut setelah persetujuan",
};
const statuses = Object.keys(labels) as Status[];
const isUUID = (value: string | null) => value === null || typeof value === "string" && uuid.test(value);
function validWorklist(value: Worklist, offset: number, filter: string): boolean {
  if (!value || !value.summary || !Array.isArray(value.items) || value.limit !== 20 || value.offset !== offset || value.items.length > 20 || typeof value.has_more !== "boolean" || !Number.isFinite(Date.parse(value.checked_at))) return false;
  const summary = value.summary;
  if (!["total", "source_inconsistent", ...statuses].every(key => Number.isSafeInteger(summary[key as keyof Summary]) && summary[key as keyof Summary] >= 0) || summary.source_inconsistent > summary.total) return false;
  if (summary.total !== statuses.reduce((sum, key) => sum + summary[key], 0)) return false;
  return value.items.every(row => {
    if (!row || !Object.hasOwn(labels, row.status) || (filter === "source_inconsistent" ? row.source_valid !== false : !!filter && row.status !== filter) || !["statement", "binding"].includes(row.item_type) || !["in", "out"].includes(row.direction) || !isUUID(row.statement_id) || !isUUID(row.binding_id) || !isUUID(row.group_id) || !isUUID(row.settlement_id) || !Number.isFinite(Date.parse(row.recorded_at)) || !(row.source_valid === null || typeof row.source_valid === "boolean")) return false;
    if (row.amount !== null && (typeof row.amount !== "string" || !/^(?:0|[1-9]\d*)(?:\.\d{1,4})?$/.test(row.amount))) return false;
    if (row.item_type === "statement") {
      if (!row.statement_id || typeof row.reference !== "string" || typeof row.booked_date !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(row.booked_date) || row.amount === null || row.status === "binding_unmatched") return false;
      if ((row.status.startsWith("supplier_") || row.status.startsWith("payroll_"))) {
        return row.direction === "out" && row.binding_id === null && row.group_id === null &&
          (row.status.endsWith("_submitted") ? row.settlement_id === null && row.source_valid === null :
            row.source_valid === false || (row.source_valid === true && !!row.settlement_id));
      }
      if (row.status.startsWith("transfer_")) return row.direction === "in" && row.binding_id === null && row.group_id === null && row.settlement_id === null;
      if (row.status.startsWith("group_")) return !!row.group_id && row.binding_id === null && row.source_valid !== null;
      if (row.status.startsWith("matched_")) return !!row.binding_id && row.source_valid !== null;
      if (row.status.startsWith("statement_unmatched_")) return row.binding_id === null && row.source_valid === null;
      return row.source_valid === null;
    }
    return row.status === "binding_unmatched" && !!row.binding_id && row.statement_id === null && row.source_valid !== null;
  });
}

export function BankReconciliationWorklist({ accountID, revision, initialStatement }: { accountID: string; revision: number; initialStatement?: string }) {
  const session = useSession();
  const [status, setStatus] = useState(""), [offset, setOffset] = useState(0), [refresh, setRefresh] = useState(0);
  const [statement, setStatement] = useState(initialStatement ?? "");
  const key = `${statement}:${accountID}:${revision}:${status}:${offset}:${refresh}`;
  const [result, setResult] = useState<{ key: string; data?: Worklist; error?: string }>({ key: "" });
  useEffect(() => {
    const controller = new AbortController();
    const query = new URLSearchParams({ limit: "20", offset: String(offset) });
    if (statement) query.set("statement_id", statement);
    if (status) query.set("status", status);
    apiRequest<Worklist>(`finance/cash-bank-accounts/${accountID}/reconciliation-worklist?${query}` , { signal: controller.signal })
      .then(data => { if (!controller.signal.aborted) setResult(validWorklist(data, offset, status) ? { key, data } : { key, error: "Hasil pemeriksaan tidak lengkap atau tidak sesuai. Perbarui sebelum menindaklanjuti." }); })
      .catch(problem => { if (!controller.signal.aborted) setResult({ key, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [accountID, key, offset, status, statement]);
  const loading = result.key !== key, data = loading ? undefined : result.data, rows = data?.items ?? [];
  function jump(id: string) { document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" }); }
  function paymentAction(row: Item) {
    const payroll = row.status.startsWith("payroll_");
    const href = row.source_valid && settlementSourceHref(row.settlement_id, session.permissions);
    return <HStack flexWrap="wrap">
      {row.statement_id && <Button asChild size="xs" variant="outline"><Link href={"/revenue/accounting?tab=" + (payroll ? "payroll" : "supplier-documents") + "&statement=" + row.statement_id}>Buka pembayaran {payroll ? "gaji" : "pemasok"}</Link></Button>}
      {href && <Button asChild size="xs" variant="outline"><Link href={href}>Buka sumber jurnal</Link></Button>}
    </HStack>;
  }
  return <Panel title="Antrean pemeriksaan rekening">
    {statement && <HStack mb="3" wrap="wrap">
      <Text fontSize="sm">Mutasi bank {shortID(statement)} · Ringkasan untuk seluruh rekening ini</Text>
      <Button size="xs" variant="outline" onClick={() => { setStatement(""); setOffset(0); setStatus(""); }}>Lihat semua mutasi</Button>
    </HStack>}
    <Notice>Daftar membandingkan transaksi digital aktif, transfer penjamin, pembayaran pemasok, pembayaran gaji dan bukti mutasi pada rekening ini. Pemeriksaan internal hanya mencakup sumber yang tercatat. Verifikasi bank dan rekonsiliasi seluruh rekening tetap diperlukan. Setiap halaman adalah pemeriksaan baru dan keadaan dapat berubah.</Notice>
    {loading ? <Text role="status" py="4">Memeriksa antrean rekening…</Text> : result.error ? <Notice error>{result.error}</Notice> : data && <><Text fontSize="sm" mt="4">Diperiksa {timeLabel(data.checked_at)}. Jumlah mencakup seluruh status dan tidak dipengaruhi filter atau halaman.</Text><HStack gap="4" flexWrap="wrap" mt="3">{statuses.map(value => <Text key={value} fontSize="sm">{labels[value]}: <strong>{data.summary[value]}</strong></Text>)}</HStack><Text fontSize="sm" mt="2">Total: <strong>{data.summary.total}</strong>. Sumber tidak cocok atau tidak tersedia: <strong>{data.summary.source_inconsistent}</strong> (termasuk dalam status di atas).</Text></>}
    <HStack gap="3" flexWrap="wrap" mt="4"><Box minW="240px"><Text fontSize="xs">Status antrean</Text><NativeSelect.Root size="sm"><NativeSelect.Field aria-label="Filter antrean rekening" value={status} onChange={event => { setOffset(0); setStatus(event.target.value); }}><option value="">Semua status</option>{statuses.map(value => <option key={value} value={value}>{labels[value]}</option>)}<option value="source_inconsistent">Sumber tidak cocok atau tidak tersedia</option></NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Box><Button type="button" size="sm" variant="outline" disabled={loading} alignSelf="end" onClick={() => setRefresh(v => v + 1)}>Perbarui antrean</Button></HStack>
    {!loading && data && (rows.length === 0 ? <Text fontSize="sm" py="4">Tidak ada item untuk filter pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Item / tanggal</Table.ColumnHeader><Table.ColumnHeader>Arah / nominal</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Tindak lanjut</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{rows.map(row => <Table.Row key={`${row.item_type}:${row.statement_id ?? row.binding_id}`}><Table.Cell>{row.item_type === "statement" ? <>Bukti {row.reference}<Text fontSize="xs" color="fg.muted">Tanggal buku {row.booked_date ? dayLabel(row.booked_date) : "—"}</Text></> : <>Kaitan {shortID(row.binding_id)}<Text fontSize="xs" color="fg.muted">Dicatat {timeLabel(row.recorded_at)}</Text></>}</Table.Cell><Table.Cell>{row.direction === "in" ? "Masuk" : "Keluar"} · {row.amount === null ? "Nominal tidak tersedia" : <Money value={row.amount} />}</Table.Cell><Table.Cell>{labels[row.status]}{row.source_valid === false && <Text color="red.700" fontSize="xs" mt="1">Sumber tidak cocok atau tidak tersedia; periksa sebelum bertindak.</Text>}</Table.Cell><Table.Cell>{(row.status.startsWith("supplier_") || row.status.startsWith("payroll_")) ? paymentAction(row) : row.status.startsWith("transfer_") ? <>
        <Button type="button" size="xs" variant="outline" onClick={() => jump("payer-remittance-panel")}>Buka transfer penjamin</Button>
        <Text fontSize="xs" mt="1">Cari referensi {row.reference} di Riwayat transfer.</Text>
      </> : row.item_type === "statement" ? <><Button type="button" size="xs" variant="outline" onClick={() => jump("bank-statement-panel")}>Buka panel bukti</Button><Text fontSize="xs" mt="1">Cari referensi {row.reference} pada daftar bukti{row.group_id ? ` dan buka grup ${shortID(row.group_id)}` : ""}.</Text></> : <><Button type="button" size="xs" variant="outline" onClick={() => jump("bank-statement-panel")}>Buka panel bukti</Button><Text fontSize="xs" mt="1">Periksa kaitan {shortID(row.binding_id)} dan bukti rekening, lalu pilih tambah bukti untuk mencocokkan.</Text></>}</Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>)}
    <HStack mt="4"><Button type="button" size="sm" variant="outline" disabled={loading || offset === 0} onClick={() => setOffset(Math.max(0, offset - 20))}>Sebelumnya</Button><Text fontSize="sm">Halaman {Math.floor(offset / 20) + 1}</Text><Button type="button" size="sm" variant="outline" disabled={loading || !data?.has_more} onClick={() => setOffset(offset + 20)}>Berikutnya</Button></HStack>
  </Panel>;
}
