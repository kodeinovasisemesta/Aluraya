"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, HStack, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, Money, Panel, shortID, timeLabel } from "./shared";
import { settlementInvoiceHref } from "./finance-links";

type Receipt = { settlement_id: string; payment_id: string; invoice_id: string | null; kind: string; payment_kind: "invoice" | "deposit"; amount: string; occurred_at: string; journal_id: string | null; journal_status: string | null; binding_id: string | null; binding_status: string | null; binding_account_id: string | null; binding_version: number | null; binding_created_by: string | null; refund_exists: boolean };
type Binding = { id: string; account_id: string; settlement_id: string; status: string; version: number; evidence_ref: string; created_by: string; created_at: string; cancelled_by: string | null; cancelled_at: string | null; cancel_reason: string | null };
type Page<T> = { items: T[]; limit: number; offset: number };
type Action = { kind: "bind" | "cancel"; row: Receipt };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const journalLabels: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", approved: "Disetujui untuk penelaahan", withdraw_pending: "Penarikan menunggu review" };

function PageButtons({ offset, count, loading, onChange }: { offset: number; count: number; loading: boolean; onChange: (offset: number) => void }) {
  return <HStack mt="4"><Button size="sm" variant="outline" disabled={loading || offset === 0} onClick={() => onChange(Math.max(0, offset - 20))}>Sebelumnya</Button><Text fontSize="sm">Halaman {Math.floor(offset / 20) + 1}</Text><Button size="sm" variant="outline" disabled={loading || count < 20} onClick={() => onChange(offset + 20)}>Berikutnya</Button></HStack>;
}

export function CashBankReceipts({ accountID, accountKind, active, onDirty, onBusy, onChanged }: { accountID: string; accountKind: "cash" | "bank"; active: boolean; onDirty: (dirty: boolean) => void; onBusy: (busy: boolean) => void; onChanged: () => void }) {
  const session = useSession();
  const bank = accountKind === "bank";
  const [offset, setOffset] = useState(0), [historyOffset, setHistoryOffset] = useState(0), [revision, setRevision] = useState(0);
  const [result, setResult] = useState<{ key: string; data?: Page<Receipt>; error?: string }>({ key: "" });
  const [history, setHistory] = useState<{ key: string; data?: Page<Binding>; error?: string }>({ key: "" });
  const [action, setAction] = useState<Action | null>(null), [text, setText] = useState(""), [busy, setBusy] = useState(false), [message, setMessage] = useState(""), [error, setError] = useState("");
  const pending = useRef<{ signature: string; key: string } | null>(null), flight = useRef(false);
  const key = `${accountID}:${offset}:${revision}`, historyKey = `${accountID}:${historyOffset}:${revision}`;
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<Page<Receipt>>(`finance/cash-bank-accounts/${accountID}/receipts?limit=20&offset=${offset}`, { signal: controller.signal })
      .then(data => { if (!controller.signal.aborted) setResult({ key, data }); })
      .catch(problem => { if (!controller.signal.aborted) setResult({ key, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [accountID, offset, key]);
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<Page<Binding>>(`finance/cash-bank-accounts/${accountID}/bindings?limit=20&offset=${historyOffset}`, { signal: controller.signal })
      .then(data => { if (!controller.signal.aborted) setHistory({ key: historyKey, data }); })
      .catch(problem => { if (!controller.signal.aborted) setHistory({ key: historyKey, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [accountID, historyOffset, historyKey]);
  const loading = result.key !== key, rows = loading ? [] : result.data?.items ?? [];
  const historyLoading = history.key !== historyKey, entries = historyLoading ? [] : history.data?.items ?? [];
  function closeAction() {
    if (busy || flight.current) return false;
    if (action && text.trim() && !window.confirm("Ada isian yang belum disimpan. Abaikan perubahan ini?")) return false;
    setAction(null); setText(""); setError(""); return true;
  }
  useEffect(() => { onDirty(!!action && !!text.trim()); return () => onDirty(false); }, [action, text, onDirty]);
  useEffect(() => { onBusy(busy); return () => onBusy(false); }, [busy, onBusy]);
  function open(next: Action) { if (closeAction()) { setMessage(""); setAction(next); } }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action || flight.current) return;
    const reason = text.trim();
    if (reason.length < 10 || reason.length > 1000) { setError("Isi referensi atau alasan sebanyak 10–1000 karakter."); return; }
    let path: string, body: Record<string, string | number>;
    if (action.kind === "bind") {
      const signature = JSON.stringify([accountID, action.row.settlement_id, reason]);
      if (!pending.current || pending.current.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
      path = `finance/cash-bank-accounts/${accountID}/receipts/${action.row.settlement_id}/bind`;
      body = { request_key: pending.current.key, evidence_ref: reason };
    } else {
      if (!action.row.binding_id || !action.row.binding_version) { setError("Versi ikatan tidak tersedia. Perbarui daftar."); return; }
      path = `finance/cash-bank-accounts/${accountID}/bindings/${action.row.binding_id}/cancel`;
      body = { version: action.row.binding_version, reason };
    }
    flight.current = true; setBusy(true); setError("");
    try {
      await apiRequest(path, { method: "POST", body: JSON.stringify(body) }, session.csrf_token);
      pending.current = null; setAction(null); setText(""); setMessage(action.kind === "bind" ? "Kaitan penerimaan tercatat. Periksa riwayat dan sumber Finance." : "Kaitan dibatalkan dengan alasan; histori tetap tersimpan."); setRevision(v => v + 1); onChanged();
    } catch (problem) { setError(`${errorMessage(problem)} Periksa daftar dan riwayat sebelum mencoba lagi.${action.kind === "bind" ? " Permintaan dengan isi yang sama memakai kunci yang sama." : ""}`); }
    finally { flight.current = false; setBusy(false); }
  }
  return <>
    <Panel title={bank ? "Penerimaan digital untuk ditelaah" : "Penerimaan tunai untuk ditelaah"}>
      <Notice>{bank ? "Daftar ini memuat penerimaan digital terkonfirmasi dari provider yang sesuai kode COA. Periksa bukti dan pilih rekening tujuan secara eksplisit; kesamaan COA tidak menentukan rekening. Kaitan administratif belum membuktikan dana masuk rekening koran, settlement bank, saldo, rekonsiliasi atau posting buku besar." : "Daftar ini memuat kandidat penerimaan invoice dan deposit tunai dengan kode COA yang sesuai. Kesesuaian kode belum membuktikan kas tujuan: petugas harus memeriksa bukti dan mencatat kaitannya. Kaitan bukan mutasi kas, saldo berjalan, setoran bank, rekonsiliasi atau posting buku besar."} Refund ditelaah terpisah.</Notice>
      {!active && <Text fontSize="sm" mt="3">Kas/rekening harus disetujui sebelum penerimaan dapat dikaitkan.</Text>}
      <HStack mt="4"><Button size="sm" variant="outline" disabled={busy || loading} onClick={() => { if (closeAction()) { setMessage(""); setRevision(v => v + 1); } }}>Perbarui daftar</Button></HStack>
      {message && <Notice>{message}</Notice>}{error && <Notice error>{error}</Notice>}
      {loading ? <Text role="status" py="4">Memeriksa penerimaan…</Text> : result.error ? <Notice error>{result.error}</Notice> : !rows.length ? <Text fontSize="sm" py="4">Tidak ada kandidat pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Penerimaan / waktu</Table.ColumnHeader><Table.ColumnHeader>Nominal</Table.ColumnHeader><Table.ColumnHeader>Status kaitan</Table.ColumnHeader><Table.ColumnHeader>Jurnal</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{rows.map(row => {
        const supported = ((bank ? row.kind === "digital_receipt" : row.kind === "cash_receipt") && row.payment_kind === "invoice" && !!row.invoice_id && uuid.test(row.invoice_id)) || (row.kind === "deposit_receipt" && row.payment_kind === "deposit" && row.invoice_id === null);
        const unbound = supported && row.binding_id === null && row.binding_status === null && row.binding_account_id === null && row.binding_version === null && row.binding_created_by === null;
        const bound = supported && !!row.binding_id && uuid.test(row.binding_id) && row.binding_status === "active" && !!row.binding_account_id && uuid.test(row.binding_account_id) && !!row.binding_created_by && uuid.test(row.binding_created_by) && Number.isSafeInteger(row.binding_version) && (row.binding_version ?? 0) > 0;
        const current = bound && row.binding_account_id === accountID, elsewhere = bound && !current;
        const href = settlementInvoiceHref(row.invoice_id, session.permissions);
        const journalHref = uuid.test(row.settlement_id) ? `/revenue/accounting?source_kind=settlement&source_id=${encodeURIComponent(row.settlement_id)}${row.journal_id && uuid.test(row.journal_id) ? `&journal_id=${encodeURIComponent(row.journal_id)}` : ""}` : null;
        return <Table.Row key={row.settlement_id}><Table.Cell>{row.kind === "deposit_receipt" ? (bank ? "Deposit digital" : "Deposit tunai") : row.kind === "digital_receipt" ? "Penerimaan invoice digital" : row.kind === "cash_receipt" ? "Penerimaan invoice tunai" : "Jenis tidak dikenal"} {shortID(row.payment_id)}<Text fontSize="xs" color="fg.muted">{timeLabel(row.occurred_at)}</Text></Table.Cell><Table.Cell><Money value={row.amount} /><Text fontSize="xs" color="fg.muted">Penerimaan bruto{row.refund_exists ? " · Ada refund, periksa sumber" : ""}</Text></Table.Cell><Table.Cell>{current ? (bank ? "Terkait dengan rekening ini" : "Terkait dengan kas ini") : elsewhere ? (bank ? "Sudah terkait dengan rekening lain" : "Sudah terkait dengan kas lain") : unbound ? "Belum dikaitkan" : "Status kaitan tidak dapat dipastikan; perbarui daftar"}</Table.Cell><Table.Cell>{row.journal_id ? journalLabels[row.journal_status ?? ""] ?? row.journal_status ?? "Status tidak tersedia" : "Belum ada jurnal aktif"}</Table.Cell><Table.Cell><HStack flexWrap="wrap">{href && <Button asChild size="xs" variant="outline"><Link href={href}>Buka invoice</Link></Button>}{journalHref && <Button asChild size="xs" variant="outline"><Link href={journalHref}>Buka sumber jurnal</Link></Button>}{unbound && active && session.permissions.includes("finance.write") && <Button size="xs" variant="outline" disabled={busy} onClick={() => open({ kind: "bind", row })}>Kaitkan</Button>}{current && session.permissions.includes("finance.review") && <Button size="xs" variant="outline" disabled={busy || row.binding_created_by === session.user.id || !row.binding_version} onClick={() => open({ kind: "cancel", row })}>Batalkan kaitan</Button>}</HStack>{current && row.binding_created_by === session.user.id && <Text fontSize="xs" mt="1">Pembatalan memerlukan reviewer berbeda.</Text>}</Table.Cell></Table.Row>;
      })}</Table.Body></Table.Root></Box>}
      <PageButtons offset={offset} count={rows.length} loading={loading || busy} onChange={next => { if (closeAction()) setOffset(next); }} />
    </Panel>
    {action && <Panel title={action.kind === "bind" ? (bank ? "Kaitkan penerimaan ke rekening ini" : "Kaitkan penerimaan ke kas ini") : "Batalkan kaitan penerimaan"}>
      <Text fontSize="sm">{action.row.kind === "deposit_receipt" ? (bank ? "Deposit digital" : "Deposit tunai") : bank ? "Penerimaan invoice digital" : "Penerimaan invoice tunai"} {shortID(action.row.payment_id)} · <Money value={action.row.amount} /> · {timeLabel(action.row.occurred_at)}</Text><Text fontSize="sm" mt="2">{action.kind === "bind" ? (bank ? "Cocokkan bukti provider dan rekening tujuan sebelum menyimpan. Kaitan tidak membuktikan dana masuk bank atau membuat jurnal." : "Cocokkan penerimaan dan bukti kas tujuan sebelum menyimpan. Pencatatan ini tidak memindahkan uang atau membuat jurnal.") : "Pembatalan hanya mengubah kaitan dan tidak membalik penerimaan atau jurnal."}</Text>{action.row.refund_exists && <Notice>Refund terkait sudah tercatat. Nominal di atas adalah penerimaan bruto; periksa sumber dan koreksinya.</Notice>}
      <form onSubmit={submit}><Field.Root required mt="4"><Field.Label>{action.kind === "bind" ? (bank ? "Referensi bukti penetapan rekening" : "Referensi bukti penetapan kas") : "Alasan pembatalan kaitan"}</Field.Label><Textarea value={text} onChange={event => setText(event.target.value)} minLength={10} maxLength={1000} required disabled={busy} /><Field.HelperText>Jangan masukkan data pasien, nomor rekening lengkap, atau kredensial.</Field.HelperText></Field.Root><Box as="label" display="flex" gap="3" my="4" fontSize="sm"><input type="checkbox" required disabled={busy} /><span>Saya telah memeriksa sumber dan bukti sebelum mencatat tindakan ini.</span></Box><HStack><Button type="submit" size="sm" colorPalette="brand" loading={busy}>{action.kind === "bind" ? "Simpan kaitan" : "Konfirmasi pembatalan"}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={closeAction}>Tutup</Button></HStack></form>
    </Panel>}
    <Panel title="Riwayat kaitan penerimaan">
      <Text fontSize="sm">Riwayat mencatat kaitan aktif dan yang dibatalkan. Pencatatan ini belum menyatakan kas atau bank telah direkonsiliasi.</Text>
      {historyLoading ? <Text role="status" py="4">Memuat riwayat…</Text> : history.error ? <Notice error>{history.error}</Notice> : !entries.length ? <Text fontSize="sm" py="4">Belum ada riwayat pada halaman ini.</Text> : entries.map(item => <Box key={item.id} borderTopWidth="1px" py="3"><Text fontSize="sm">Sumber {shortID(item.settlement_id)} · {item.status === "active" ? "Aktif" : item.status === "cancelled" ? "Dibatalkan" : item.status} · v{item.version}</Text><Text fontSize="xs" color="fg.muted">Dicatat {timeLabel(item.created_at)} · petugas {shortID(item.created_by)}</Text><Text fontSize="sm">Bukti: {item.evidence_ref}</Text>{item.cancelled_at && <Text fontSize="sm">Dibatalkan {timeLabel(item.cancelled_at)} oleh {shortID(item.cancelled_by)} · {item.cancel_reason}</Text>}</Box>)}
      <PageButtons offset={historyOffset} count={entries.length} loading={historyLoading || busy} onChange={next => { if (closeAction()) setHistoryOffset(next); }} />
    </Panel>
  </>;
}
