"use client";

import Link from "next/link";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { useDetail, useList } from "@/features/billing/shared";
import { apiRequest } from "@/lib/api/client";
import { CashBankReceipts } from "./cash-bank-receipts";
import { CashBankRefunds } from "./cash-bank-refunds";
import { CashBankActivity } from "./cash-bank-activity";
import { CashBankCutoff } from "./cash-bank-cutoff";
import { CashBankCoverage } from "./cash-bank-coverage";
import { PayerRemittance } from "./payer-remittance";
import { BankStatementLines } from "./bank-statement-lines";
import { BankReconciliationWorklist } from "./bank-reconciliation-worklist";
import { Datum, dayLabel, errorMessage, FinanceGate, Money, Pagination, Panel, RevenueNav, shortID, timeLabel } from "./shared";

type CashAccount = { id: string; code: string; name: string; kind: "cash" | "bank"; coa_account_id: string; bank_name: string; account_last4: string; opening_amount: string; opening_date: string; opening_evidence: string; status: "draft" | "submitted" | "active"; version: number; created_by: string; last_edited_by: string; submitted_by?: string | null; reviewed_by?: string | null; reviewed_at?: string | null };
type Coa = { id: string; code: string; name: string; category: string; normal_balance: string; status: string };
type Event = { id: string; version: number; action: string; actor_id: string; reason?: string | null; created_at: string };
type Mode = { kind: "create" } | { kind: "edit" | "submit" | "approve" | "return"; row: CashAccount };
const statusLabels: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", active: "Disetujui" };
const actionLabels: Record<string, string> = { created: "Draft dibuat", updated: "Draft diperbarui", submit: "Diajukan", approve: "Disetujui", return: "Dikembalikan" };
const validAmount = /^(?:0|[1-9][0-9]{0,13})(?:\.[0-9]{1,4})?$/;

type BankSelection = { initialAccount?: string; initialStatement?: string };
function CashBank({ initialAccount, initialStatement }: BankSelection) {
  const session = useSession();
  const canWrite = session.permissions.includes("finance.write"), canReview = session.permissions.includes("finance.review");
  const [search, setSearch] = useState(""), [query, setQuery] = useState(""), [status, setStatus] = useState("");
  const [selectedID, setSelectedID] = useState(initialAccount ?? ""), [revision, setRevision] = useState(0), [receiptReset, setReceiptReset] = useState(0), [refundReset, setRefundReset] = useState(0), [activityRevision, setActivityRevision] = useState(0), [cutoffReset, setCutoffReset] = useState(0), [statementReset, setStatementReset] = useState(0);
  const [mode, setMode] = useState<Mode | null>(null), [dirty, setDirty] = useState(false), [busy, setBusy] = useState(false), [receiptDirty, setReceiptDirty] = useState(false), [receiptBusy, setReceiptBusy] = useState(false), [refundDirty, setRefundDirty] = useState(false), [refundBusy, setRefundBusy] = useState(false), [cutoffDirty, setCutoffDirty] = useState(false), [cutoffBusy, setCutoffBusy] = useState(false), [statementDirty, setStatementDirty] = useState(false), [statementBusy, setStatementBusy] = useState(false);
  const [transferDirty, setTransferDirty] = useState(false), [transferBusy, setTransferBusy] = useState(false), [transferReset, setTransferReset] = useState(0);
  const [transferRevision, setTransferRevision] = useState(0);
  const [error, setError] = useState(""), [message, setMessage] = useState("");
  const [kind, setKind] = useState<"cash" | "bank">("cash"), [coaID, setCoaID] = useState(""), [coaQuery, setCoaQuery] = useState(""), [coaSearch, setCoaSearch] = useState("");
  const inFlight = useRef(false), pending = useRef<{ signature: string; key: string } | null>(null);
  const list = useList<CashAccount>("finance/cash-bank-accounts", `&q=${encodeURIComponent(query)}${status ? `&status=${encodeURIComponent(status)}` : ""}`);
  const detail = useDetail<{ item: CashAccount }>(`finance/cash-bank-accounts/${selectedID}`, revision, !!selectedID);
  const history = useList<Event>(`finance/cash-bank-accounts/${selectedID}/history`, "", !!selectedID);
  const chooser = useList<Coa>("finance/accounts", `&status=active&q=${encodeURIComponent(coaQuery)}`, !!mode && (mode.kind === "create" || mode.kind === "edit"));
  const chosen = useDetail<{ item: Coa }>(`finance/accounts/${coaID}`, 0, !!coaID && !!mode && (mode.kind === "create" || mode.kind === "edit"));
  const selectedCoa = useDetail<{ item: Coa }>(`finance/accounts/${detail.data?.item.coa_account_id ?? ""}`, 0, !!detail.data?.item.coa_account_id);
  const row = detail.data?.item;
  const selfReview = row && [row.created_by, row.last_edited_by, row.submitted_by].includes(session.user.id);
  useEffect(() => {
    if (!dirty && !busy && !receiptDirty && !receiptBusy && !refundDirty && !refundBusy && !cutoffDirty && !cutoffBusy && !statementDirty && !statementBusy && !transferDirty && !transferBusy) return;
    const unload = (event: BeforeUnloadEvent) => event.preventDefault();
    const click = (event: MouseEvent) => {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const link = event.target instanceof Element ? event.target.closest("a") : null;
      if (!link || link.target === "_blank" || link.hasAttribute("download") || link.href === location.href) return;
      if (busy || receiptBusy || refundBusy || cutoffBusy || statementBusy || transferBusy || ((dirty || receiptDirty || refundDirty || cutoffDirty || statementDirty || transferDirty) && !window.confirm("Ada isian Cash & Bank yang belum disimpan. Tinggalkan halaman?"))) { event.preventDefault(); event.stopPropagation(); }
    };
    window.addEventListener("beforeunload", unload); document.addEventListener("click", click, true);
    return () => { window.removeEventListener("beforeunload", unload); document.removeEventListener("click", click, true); };
  }, [dirty, busy, receiptDirty, receiptBusy, refundDirty, refundBusy, cutoffDirty, cutoffBusy, statementDirty, statementBusy, transferDirty, transferBusy]);
  function discard() {
    if (busy || receiptBusy || refundBusy || cutoffBusy || statementBusy || transferBusy || inFlight.current) return false;
    if ((dirty || receiptDirty || refundDirty || cutoffDirty || statementDirty || transferDirty) && !window.confirm("Ada isian yang belum disimpan. Abaikan perubahan ini?")) return false;
    if (receiptDirty) { setReceiptDirty(false); setReceiptReset(v => v + 1); }
    if (refundDirty) { setRefundDirty(false); setRefundReset(v => v + 1); }
    if (cutoffDirty) { setCutoffDirty(false); setCutoffReset(v => v + 1); }
    if (transferDirty) { setTransferDirty(false); setTransferReset(v => v + 1); }
    if (statementDirty) { setStatementDirty(false); setStatementReset(v => v + 1); }
    setDirty(false); setMode(null); setError(""); return true;
  }
  function begin(next: Mode) {
    if (!discard()) return;
    setMessage(""); setMode(next); setCoaSearch(""); setCoaQuery(""); chooser.setOffset(0);
    if (next.kind === "create") { setSelectedID(""); setKind("cash"); setCoaID(""); pending.current = null; }
    else { setKind(next.row.kind); setCoaID(next.row.coa_account_id); }
  }
  function inspect(id: string) { if (!discard()) return; setMessage(""); setSelectedID(id); setRevision(v => v + 1); history.setOffset(0); }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!mode || inFlight.current) return;
    const data = new FormData(event.currentTarget), value = (name: string) => String(data.get(name) ?? "").trim();
    let path = "finance/cash-bank-accounts", method = "POST", payload: Record<string, string | number>;
    if (mode.kind === "create" || mode.kind === "edit") {
      const code = mode.kind === "create" ? value("code") : mode.row.code;
      const name = value("name"), amount = value("opening_amount"), date = value("opening_date"), evidence = value("opening_evidence");
      const bank = kind === "bank" ? value("bank_name") : "", last4 = kind === "bank" ? value("account_last4") : "";
      if (!/^[A-Za-z0-9_.-]{1,64}$/.test(code) || name.length < 2 || name.length > 200 || !coaID || !validAmount.test(amount) || !/^\d{4}-\d{2}-\d{2}$/.test(date) || evidence.length < 10 || evidence.length > 1000 || (kind === "bank" && (bank.length < 2 || bank.length > 100 || !/^\d{4}$/.test(last4)))) { setError("Periksa kode, nama, akun COA, tanggal, nominal, bukti dan data bank sebelum menyimpan."); return; }
      if (!chosen.data || chosen.data.item.id !== coaID || chosen.data.item.status !== "active" || chosen.data.item.category !== "asset" || chosen.data.item.normal_balance !== "debit") { setError("Pilih akun COA aktif dengan jenis aset dan saldo normal debit. Perbarui daftar jika diperlukan."); return; }
      payload = { name, coa_account_id: coaID, bank_name: bank, account_last4: last4, opening_amount: amount, opening_date: date, opening_evidence: evidence };
      if (mode.kind === "create") {
        payload.code = code; payload.kind = kind;
        const signature = JSON.stringify(payload);
        if (!pending.current || pending.current.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
        payload.request_key = pending.current.key;
      } else { path += `/${mode.row.id}`; method = "PATCH"; payload.version = mode.row.version; }
    } else {
      path += `/${mode.row.id}/${mode.kind}`; payload = { version: mode.row.version };
      if (mode.kind === "return") { const reason = value("reason"); if (reason.length < 10 || reason.length > 1000) { setError("Alasan pengembalian harus 10–1000 karakter."); return; } payload.reason = reason; }
    }
    inFlight.current = true; setBusy(true); setError("");
    try {
      const result = await apiRequest<{ item: CashAccount }>(path, { method, body: JSON.stringify(payload) }, session.csrf_token);
      setDirty(false); setMode(null); setSelectedID(result.item.id); setRevision(v => v + 1); list.reload(); history.setOffset(0); history.reload(); pending.current = null;
      setMessage(mode.kind === "create" ? "Draft kas/rekening tersimpan." : mode.kind === "edit" ? "Draft diperbarui." : mode.kind === "submit" ? "Draft diajukan untuk review independen." : mode.kind === "approve" ? "Kas/rekening dan catatan saldo awal disetujui." : "Draft dikembalikan untuk diperbaiki.");
    } catch (problem) { setError(errorMessage(problem) + " Periksa hasil tersimpan sebelum mencoba lagi; pengulangan tanpa perubahan memakai kunci yang sama."); }
    finally { inFlight.current = false; setBusy(false); }
  }
  return <>
    <PageIntro eyebrow="FINANCE / CASH & BANK" title="Kas dan rekening yang tercatat rapi." description="Kelola identitas kas dan rekening serta catatan saldo awal yang ditinjau Finance." />
    <RevenueNav />
    <Button size="sm" mb="4" variant="outline" asChild><Link href="/revenue/accounting?tab=payroll">Pembayaran gaji</Link></Button>
    <Notice>Saldo awal adalah catatan berdasarkan bukti yang ditelaah. Persetujuan belum membuat jurnal, saldo buku besar, transaksi bank, ataupun rekonsiliasi rekening koran.</Notice>
    <Panel title="Daftar kas dan rekening">
      <HStack gap="3" flexWrap="wrap" mb="4">{canWrite && <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin({ kind: "create" })}>Tambah kas / rekening</Button>}<Button size="sm" variant="outline" disabled={busy} loading={list.loading} onClick={() => { if (discard()) { setSelectedID(""); list.reload(); } }}>Muat ulang</Button></HStack>
      <form data-navigation-safe onSubmit={event => { event.preventDefault(); if (!discard()) return; setSelectedID(""); list.setOffset(0); if (search.trim() === query) list.reload(); else setQuery(search.trim()); }}><HStack gap="3" align="end" flexWrap="wrap"><Field.Root maxW="300px"><Field.Label>Cari kode atau nama</Field.Label><Input value={search} onChange={event => setSearch(event.target.value)} maxLength={100} disabled={busy} /></Field.Root><Field.Root maxW="220px"><Field.Label>Status</Field.Label><NativeSelect.Root disabled={busy}><NativeSelect.Field value={status} onChange={event => { if (discard()) { setSelectedID(""); list.setOffset(0); setStatus(event.target.value); } }}><option value="">Semua status</option>{Object.entries(statusLabels).map(([value, label]) => <option value={value} key={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root><Button type="submit" size="sm" variant="outline" disabled={busy}>Cari</Button></HStack></form>
      {list.error && <Notice error>{list.error}</Notice>}{list.loading ? <Text role="status" py="4">Memuat kas dan rekening…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="4">Belum ada kas atau rekening pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Kode / nama</Table.ColumnHeader><Table.ColumnHeader>Jenis</Table.ColumnHeader><Table.ColumnHeader>Saldo awal tercatat</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{list.items.map(item => <Table.Row key={item.id}><Table.Cell>{item.code} · {item.name}</Table.Cell><Table.Cell>{item.kind === "cash" ? "Kas" : "Bank"}</Table.Cell><Table.Cell><Money value={item.opening_amount} /></Table.Cell><Table.Cell>{statusLabels[item.status] ?? item.status}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={busy} onClick={() => inspect(item.id)}>Lihat rincian</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}
      <Pagination offset={list.offset} count={list.items.length} busy={list.loading || busy} change={next => { if (discard()) { setSelectedID(""); list.setOffset(next); } }} />
    </Panel>
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}{detail.error && <Notice error>{detail.error}</Notice>}{detail.loading && <Text role="status">Memuat rincian…</Text>}
    {row && <><Panel title="Rincian kas / rekening"><Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4"><Datum label="Kode / nama" value={`${row.code} · ${row.name}`} /><Datum label="Jenis" value={row.kind === "cash" ? "Kas" : "Bank"} /><Datum label="Status / versi" value={`${statusLabels[row.status] ?? row.status} · v${row.version}`} /><Datum label="Akun COA" value={selectedCoa.data ? `${selectedCoa.data.item.code} · ${selectedCoa.data.item.name} (${selectedCoa.data.item.status})` : selectedCoa.error ? "Tidak dapat memuat akun COA" : "Memuat akun COA…"} />{row.kind === "bank" && <><Datum label="Bank" value={row.bank_name} /><Datum label="Akhir nomor rekening" value={`•••• ${row.account_last4}`} /></>}<Datum label="Tanggal saldo awal" value={dayLabel(row.opening_date)} /><Box><Text fontSize="10px" color="fg.muted">Saldo awal tercatat</Text><Money value={row.opening_amount} /></Box><Datum label="Referensi bukti saldo awal" value={row.opening_evidence} /><Datum label="Waktu review" value={timeLabel(row.reviewed_at)} /></Grid>{row.status === "submitted" && selfReview && <Notice>Reviewer harus berbeda dari pembuat, editor terakhir dan pengaju.</Notice>}<HStack mt="5" gap="3" flexWrap="wrap">{row.status === "draft" && canWrite && <><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "edit", row })}>Ubah draft</Button><Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin({ kind: "submit", row })}>Ajukan review</Button></>}{row.status === "submitted" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfReview} onClick={() => begin({ kind: "approve", row })}>Tinjau persetujuan</Button><Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin({ kind: "return", row })}>Kembalikan untuk perbaikan</Button></>}<Button size="sm" variant="ghost" disabled={busy} onClick={() => { if (discard()) setSelectedID(""); }}>Tutup rincian</Button></HStack></Panel>
    <Panel title="Riwayat"><Text fontSize="sm" color="fg.muted" mb="3">Perubahan dan keputusan tetap tersimpan.</Text>{history.error && <Notice error>{history.error}</Notice>}{history.loading ? <Text role="status">Memuat riwayat…</Text> : history.items.map(item => <Box key={item.id} borderTopWidth="1px" py="3"><Text fontSize="sm">v{item.version} · {actionLabels[item.action] ?? item.action} · {timeLabel(item.created_at)}</Text><Text fontSize="xs" color="fg.muted">Petugas {shortID(item.actor_id)}</Text>{item.reason && <Text fontSize="sm">{item.reason}</Text>}</Box>)}<Pagination offset={history.offset} count={history.items.length} busy={history.loading || busy} change={next => { if (discard()) history.setOffset(next); }} /></Panel></>}
    {row && row.id === selectedID && row.kind === "bank" && <Notice>Penerimaan tunai invoice ditelaah pada master kas. Bukti rekening koran di bawah diperiksa secara manual dan belum merupakan rekonsiliasi keseluruhan.</Notice>}
    {row && row.id === selectedID && row.kind === "bank" && row.status === "active" && <BankReconciliationWorklist initialStatement={selectedID === initialAccount ? initialStatement : undefined} key={`reconciliation:${row.id}`} accountID={row.id} revision={activityRevision} />}
    {row && row.id === selectedID && row.kind === "bank" && row.status === "active" && <Box id="bank-statement-panel"><BankStatementLines key={`statement:${row.id}:${statementReset}`} accountID={row.id} transferRevision={transferRevision} onDirty={setStatementDirty} onBusy={setStatementBusy} onChanged={() => setActivityRevision(v => v + 1)} /></Box>}
    {row && row.id === selectedID && row.kind === "bank" && row.status === "active" && <Box id="payer-remittance-panel"><PayerRemittance key={row.id + ":" + transferReset} accountID={row.id}
      onDirty={setTransferDirty} onBusy={setTransferBusy} onChanged={() => { setActivityRevision(v => v + 1); setTransferRevision(v => v + 1); }} /></Box>}
    {row && row.id === selectedID && row.status === "active" && <CashBankCutoff key={`cutoff:${row.id}:${cutoffReset}`} accountID={row.id} accountKind={row.kind} openingDate={row.opening_date} onDirty={setCutoffDirty} onBusy={setCutoffBusy} onChanged={() => setActivityRevision(v => v + 1)} />}
    {row && row.id === selectedID && row.status === "active" && <CashBankActivity key={`activity:${row.id}`} accountID={row.id} accountKind={row.kind} revision={activityRevision} />}
    {row && row.id === selectedID && row.status === "active" && <CashBankCoverage key={`coverage:${row.id}`} accountID={row.id} accountKind={row.kind} revision={activityRevision} />}
    {row && row.id === selectedID && row.status === "active" && <CashBankReceipts key={`receipt:${row.id}:${receiptReset}`} accountID={row.id} accountKind={row.kind} active onDirty={setReceiptDirty} onBusy={setReceiptBusy} onChanged={() => setActivityRevision(v => v + 1)} />}
    {row && row.id === selectedID && row.status === "active" && <CashBankRefunds key={`refund:${row.id}:${refundReset}`} accountID={row.id} accountKind={row.kind} active onDirty={setRefundDirty} onBusy={setRefundBusy} onChanged={() => setActivityRevision(v => v + 1)} />}
    {mode && <Panel title={mode.kind === "create" ? "Kas / rekening baru" : mode.kind === "edit" ? "Ubah draft" : mode.kind === "submit" ? "Ajukan review" : mode.kind === "approve" ? "Persetujuan kas / rekening" : "Kembalikan untuk perbaikan"}>
      <form key={`${mode.kind}:${mode.kind === "create" ? "new" : `${mode.row.id}:${mode.row.version}`}`} onSubmit={save} onChange={() => setDirty(true)}><fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
      {(mode.kind === "create" || mode.kind === "edit") ? <><Grid templateColumns={{ base: "1fr", md: "repeat(2,1fr)" }} gap="4"><Field.Root required><Field.Label>Kode kas / rekening</Field.Label><Input name="code" defaultValue={mode.kind === "edit" ? mode.row.code : ""} readOnly={mode.kind === "edit"} required pattern="[A-Za-z0-9_.-]{1,64}" maxLength={64} /></Field.Root><Field.Root required><Field.Label>Nama</Field.Label><Input name="name" defaultValue={mode.kind === "edit" ? mode.row.name : ""} minLength={2} maxLength={200} required /></Field.Root><Field.Root required><Field.Label>Jenis</Field.Label><NativeSelect.Root disabled={mode.kind === "edit"}><NativeSelect.Field value={kind} onChange={event => setKind(event.target.value === "bank" ? "bank" : "cash")}><option value="cash">Kas</option><option value="bank">Bank</option></NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root><Field.HelperText>Jenis tidak dapat diubah setelah draft dibuat.</Field.HelperText></Field.Root>{kind === "bank" && <><Field.Root required><Field.Label>Nama bank</Field.Label><Input name="bank_name" defaultValue={mode.kind === "edit" ? mode.row.bank_name : ""} minLength={2} maxLength={100} required /></Field.Root><Field.Root required><Field.Label>Empat digit terakhir rekening</Field.Label><Input name="account_last4" defaultValue={mode.kind === "edit" ? mode.row.account_last4 : ""} inputMode="numeric" pattern="[0-9]{4}" maxLength={4} required /><Field.HelperText>Jangan masukkan nomor rekening lengkap.</Field.HelperText></Field.Root></>}<Field.Root required><Field.Label>Tanggal saldo awal</Field.Label><Input name="opening_date" type="date" defaultValue={mode.kind === "edit" ? mode.row.opening_date.slice(0, 10) : ""} required /></Field.Root><Field.Root required><Field.Label>Saldo awal (rupiah)</Field.Label><Input name="opening_amount" inputMode="decimal" defaultValue={mode.kind === "edit" ? mode.row.opening_amount : ""} pattern="(?:0|[1-9][0-9]{0,13})(?:\.[0-9]{1,4})?" required /><Field.HelperText>Gunakan titik untuk desimal, maksimal empat angka; contoh 125000.00.</Field.HelperText></Field.Root><Field.Root required><Field.Label>Referensi bukti saldo awal</Field.Label><Textarea name="opening_evidence" defaultValue={mode.kind === "edit" ? mode.row.opening_evidence : ""} minLength={10} maxLength={1000} required /><Field.HelperText>Catat referensi bukti; jangan masukkan kredensial atau nomor rekening lengkap.</Field.HelperText></Field.Root></Grid>
      <Box borderWidth="1px" borderRadius="md" p="4" mt="5"><Text fontWeight="600" fontSize="sm">Pilih akun COA aktif</Text><Text fontSize="xs" mt="1">Akun harus berjenis aset dan bersaldo normal debit. Kondisinya diperiksa ulang saat pengajuan dan persetujuan.</Text><Text fontSize="sm" mt="3">Terpilih: {chosen.loading ? "Memuat…" : chosen.data ? `${chosen.data.item.code} · ${chosen.data.item.name} (${chosen.data.item.status})` : coaID ? "Akun tidak dapat dimuat; pilih ulang." : "Belum dipilih"}</Text>{chosen.error && <Notice error>{chosen.error}</Notice>}<HStack mt="3" flexWrap="wrap"><Input aria-label="Cari akun COA" maxW="300px" maxLength={100} value={coaSearch} onChange={event => setCoaSearch(event.target.value)} /><Button type="button" size="sm" variant="outline" onClick={() => { chooser.setOffset(0); if (coaQuery === coaSearch.trim()) chooser.reload(); else setCoaQuery(coaSearch.trim()); }}>Cari COA</Button></HStack>{chooser.error && <Notice error>{chooser.error}</Notice>}{chooser.loading ? <Text role="status" fontSize="sm">Memuat akun…</Text> : chooser.items.filter(item => item.status === "active" && item.category === "asset" && item.normal_balance === "debit").map(item => <HStack key={item.id} mt="2" justify="space-between" flexWrap="wrap"><Text fontSize="sm">{item.code} · {item.name}</Text><Button size="xs" type="button" variant="outline" onClick={() => { setCoaID(item.id); setDirty(true); }}>Pilih akun</Button></HStack>)}<HStack justify="space-between" mt="4"><Button type="button" size="sm" variant="outline" disabled={chooser.loading || busy || chooser.offset === 0} onClick={() => chooser.setOffset(Math.max(0, chooser.offset - 20))}>Sebelumnya</Button><Text fontSize="xs">Halaman {chooser.offset / 20 + 1}</Text><Button type="button" size="sm" variant="outline" disabled={chooser.loading || busy || chooser.items.length < 20} onClick={() => chooser.setOffset(chooser.offset + 20)}>Berikutnya</Button></HStack></Box></> : <><Text fontSize="sm" mb="4">{mode.row.code} · {mode.row.name} · v{mode.row.version}</Text>{mode.kind === "return" && <Field.Root required><Field.Label>Alasan pengembalian</Field.Label><Textarea name="reason" required minLength={10} maxLength={1000} /></Field.Root>}<Box as="label" display="flex" gap="3" my="5" fontSize="sm"><input type="checkbox" required /><span>Saya telah memeriksa akun COA, identitas, saldo awal, bukti dan kewenangan tindakan ini.</span></Box></>}
      <HStack mt="5" gap="3" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>{mode.kind === "create" || mode.kind === "edit" ? "Simpan draft" : mode.kind === "submit" ? "Konfirmasi pengajuan" : mode.kind === "approve" ? "Konfirmasi persetujuan" : "Konfirmasi pengembalian"}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={discard}>Batal</Button></HStack></fieldset></form>
    </Panel>}
  </>;
}
export function CashBankPage(props: BankSelection) { return <FinanceGate><CashBank {...props} /></FinanceGate>; }
