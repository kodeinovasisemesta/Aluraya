"use client";
import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { AmountField, Confirmation, Datum, Details, Evidence, Feedback, FormButtons, fv, jakartaInput, money, Money, Pagination, Panel, Select, shortID, Status, subtractMoney, sumMoney, TextField, timeLabel, useDetail, useList, useMutation, utcInput } from "./shared";
import { hasPositiveAmount, identityContext, type Allocation, type InvoiceContext, type Deposit, type Patient, type Payment, type PaymentDetail, type Shift, type ShiftDetail } from "./types";
import { PatientLookup } from "./patient";
import { useDetailPatient } from "./sources";
import { DepositRefundForm } from "./oversight";
import { activeMethods, methodLabel, type PaymentMethod } from "./payment-rules";
import { SplitPayment } from "./split-payment";
import { serviceLabels, sortedRecap } from "./service-rules";

type ShiftHistory = { id: string; action: string; version: number; actor_id?: string | null; occurred_at?: string; snapshot: Shift };
const shiftHistoryLabels: Record<string, string> = { shift_opened: "Shift dibuka", shift_close: "Penghitungan diajukan", shift_return_close: "Dikembalikan untuk hitung ulang", shift_recount: "Hitung ulang diajukan", shift_approve_close: "Penutupan disetujui" };
type ShiftAction = "open" | "close" | "approve-close" | "return-close" | "recount";

export function Shifts() {
  const session = useSession(), list = useList<Shift>("revenue/billing/shifts");
  const [selectedID, setSelectedID] = useState(""), [revision, setRevision] = useState(0), [action, setAction] = useState<ShiftAction | "">("");
  const detail = useDetail<ShiftDetail>(`revenue/billing/shifts/${selectedID}`, revision, !!selectedID);
  const history = useList<ShiftHistory>(`revenue/billing/shifts/${selectedID}/history`, "", !!selectedID);
  const changed = () => { list.reload(); history.reload(); setRevision(value => value + 1); };
  const command = useMutation(changed), canWrite = session.permissions.includes("billing.write") || session.permissions.includes("billing.cashier.write"), canReview = session.permissions.includes("billing.review") || session.permissions.includes("billing.shift.review");
  const current = detail.data?.item;
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action) return;
    const data = new FormData(event.currentTarget);
    try {
      let path = session.permissions.includes("billing.write") || session.permissions.includes("billing.review") ? "revenue/billing/shifts" : "revenue/billing/cashier/shifts";
      const input: Record<string, unknown> = { reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref") };
      if (action === "open") input.opening_cash = money(fv(data, "opening_cash"), true);
      else {
        if (!current) return;
        path += `/${current.id}/${action}`;
        input.version = current.version;
        if (action === "close" || action === "recount") input.counted_cash = money(fv(data, "counted_cash"), true);
      }
      const message = action === "approve-close" ? "Shift ditutup dengan hasil hitung dan selisih yang tersimpan." : action === "return-close" ? "Shift dikembalikan untuk hitung ulang; pergerakan tunai tetap dibekukan." : action === "recount" ? "Hasil hitung ulang diajukan untuk review." : "Tahap shift kas tercatat.";
      const result = await command.run<{ item: Shift }>(path, input, message);
      if (result) { setAction(""); setSelectedID(result.item.id); history.setOffset(0); }
    } catch (error) { command.setError(error instanceof Error ? error.message : "Jumlah belum sah."); }
  }
  return <>
    <Feedback error={command.error || list.error || detail.error} message={command.message} />
    <Panel title="Shift kas dan penutupan">
      <HStack gap="3" flexWrap="wrap"><Button size="sm" colorPalette="brand" disabled={!canWrite || !!action || command.busy} onClick={() => { command.clear(); setAction("open"); }}>Buka shift kas</Button><Button size="sm" variant="outline" disabled={!!action || command.busy} onClick={changed}>Muat ulang shift</Button></HStack>
      {list.loading ? <Text mt="4">Memuat shift…</Text> : !list.items.length ? <Text fontSize="12px" mt="4">Belum ada shift. Penerimaan dan pengeluaran tunai memerlukan shift sendiri yang terbuka.</Text> : list.items.map(row => <Box key={row.id} data-shift-id={row.id} py="4" mt="4" borderTop="1px solid #DBE1E6"><HStack justify="space-between" flexWrap="wrap"><Text fontWeight="600">Shift {shortID(row.id)}</Text><Status value={row.status} /></HStack><Details><Datum label="Petugas pembuka" value={row.opened_by === session.user.id ? "Saya" : shortID(row.opened_by)} /><Datum label="Kas awal"><Money value={row.opening_cash} /></Datum><Datum label="Dibuka" value={timeLabel(row.opened_at ?? row.created_at)} /></Details><Button size="sm" variant="outline" disabled={!!action || command.busy} onClick={() => { history.setOffset(0); setSelectedID(row.id); }}>Periksa rekonsiliasi shift</Button></Box>)}
      <Pagination offset={list.offset} count={list.items.length} hasMore={list.hasMore} loading={list.loading || !!action} change={list.setOffset} />
    </Panel>
    {detail.loading && <Text role="status" fontSize="sm">Memuat rincian shift…</Text>}
    {current && <Panel title="Rincian dan hitung kas">
      <Details><Datum label="Shift / versi" value={`${shortID(current.id)} · v${current.version}`} /><Datum label="Status"><Status value={current.status} /></Datum><Datum label="Kas awal"><Money value={current.opening_cash} /></Datum><Datum label="Kas diharapkan"><Money value={current.expected_cash ?? detail.data?.totals?.expected_cash} /></Datum><Datum label="Kas dihitung"><Money value={current.counted_cash} /></Datum><Datum label="Selisih hitung"><Money value={current.difference} /></Datum></Details>
      {current.status === "recount_pending" && <Box p="4" mb="4" bg="#FEF3E2" borderRadius="md"><Text fontSize="sm" fontWeight="600">Reviewer meminta hitung ulang; pergerakan tunai tetap dibekukan.</Text><Text fontSize="sm" mt="2">Alasan: {current.reason}</Text><Text fontSize="sm">Bukti: {current.evidence_ref}</Text></Box>}
      {!!detail.data?.totals?.by_service?.length && <Box border="1px solid #DAE1E7" borderRadius="md" my="3" fontSize="12px">
        <HStack bg="#F1F4F6" px="3" py="1.5" fontWeight="700"><Text flex="2">Rekap per layanan</Text><Text flex="1" textAlign="right">Tunai</Text><Text flex="1" textAlign="right">Non-tunai</Text></HStack>
        {sortedRecap(detail.data.totals.by_service).map(row => <HStack key={row.service} px="3" py="1.5" borderTop="1px solid #EEF1F4"><Text flex="2">{serviceLabels[row.service] ?? row.service}</Text><Text flex="1" textAlign="right"><Money value={row.cash} /></Text><Text flex="1" textAlign="right"><Money value={row.noncash} /></Text></HStack>)}
      </Box>}
      {hasPositiveAmount(detail.data?.totals?.noncash_receipts ?? "0") && <Text fontSize="12px" my="2">Penerimaan non-tunai di shift ini (tidak masuk laci kas): <Money value={detail.data?.totals?.noncash_receipts} /></Text>}
      {(detail.data?.payments ?? []).map(row => <Text key={row.id} fontSize="12px" my="2">Penerimaan {shortID(row.id)} · {methodLabel(row.method, row.channel)} · <Money value={row.amount} /> · {row.status}</Text>)}
      {(detail.data?.refunds ?? []).map(row => <Text key={row.id} fontSize="12px" my="2">Refund {shortID(row.id)} · <Money value={row.amount} /> · {row.status}</Text>)}
      <HStack gap="3" flexWrap="wrap" mt="4">
        {current.status === "open" && current.opened_by === session.user.id && <Button size="sm" colorPalette="brand" disabled={!canWrite || command.busy || !!action} onClick={() => setAction("close")}>Ajukan tutup dan hitung kas</Button>}
        {current.status === "recount_pending" && current.opened_by === session.user.id && <Button size="sm" colorPalette="brand" disabled={!canWrite || command.busy || !!action} onClick={() => setAction("recount")}>Ajukan hasil hitung ulang</Button>}
        {current.status === "closing" && current.opened_by !== session.user.id && <><Button size="sm" colorPalette="brand" disabled={!canReview || command.busy || !!action} onClick={() => setAction("approve-close")}>Review penutupan shift</Button><Button size="sm" variant="outline" disabled={!canReview || command.busy || !!action} onClick={() => setAction("return-close")}>Kembalikan untuk hitung ulang</Button></>}
        <Button size="sm" variant="ghost" disabled={!!action || command.busy} onClick={() => { setSelectedID(""); history.setOffset(0); }}>Tutup rincian shift</Button>
      </HStack>
      <Text fontSize="11px" color="fg.muted" mt="4">Shift menunggu penutupan atau hitung ulang membekukan pergerakan tunai baru. Selisih kas tetap tersimpan dan tidak dihapus otomatis.</Text>
      <Text as="h3" fontSize="sm" fontWeight="600" mt="6">Riwayat penutupan shift</Text>
      {history.loading ? <Text role="status" fontSize="sm">Memuat riwayat…</Text> : history.error ? <Feedback error={history.error} /> : !history.items.length ? <Text fontSize="sm">Belum ada riwayat.</Text> : history.items.map(event => <Box key={event.id} borderTopWidth="1px" py="3"><Text fontSize="sm" fontWeight="600">{shiftHistoryLabels[event.action] ?? event.action} · v{event.version}</Text><Text fontSize="xs" color="fg.muted">{timeLabel(event.occurred_at)} · petugas {shortID(event.actor_id)}</Text>{event.snapshot && <><Text fontSize="sm" mt="2">Kas diharapkan <Money value={event.snapshot.expected_cash} /> · dihitung <Money value={event.snapshot.counted_cash} /> · selisih <Money value={event.snapshot.difference} /></Text>{event.snapshot.reason && <Text fontSize="sm">Alasan: {event.snapshot.reason}</Text>}{event.snapshot.evidence_ref && <Text fontSize="sm">Bukti: {event.snapshot.evidence_ref}</Text>}</>}</Box>)}
      <Pagination offset={history.offset} count={history.items.length} hasMore={history.hasMore} loading={history.loading || !!action} change={history.setOffset} />
    </Panel>}
    {action && <Panel title={action === "open" ? "Kas awal shift" : action === "close" ? "Hasil hitung kas aktual" : action === "recount" ? "Hasil hitung ulang kas" : action === "return-close" ? "Kembalikan penutupan untuk hitung ulang" : "Persetujuan reviewer shift"}><form onSubmit={save}><fieldset disabled={command.busy || action !== "open" && !current} style={{ border: 0, padding: 0, minWidth: 0 }}>{action === "open" && <AmountField name="opening_cash" label="Kas awal aktual (IDR)" zero />}{(action === "close" || action === "recount") && <AmountField name="counted_cash" label="Kas fisik yang dihitung (IDR)" zero />}<Evidence /><Confirmation>{action === "return-close" ? "Saya telah meninjau hasil hitung dan mencatat alasan permintaan hitung ulang. Kas tetap dibekukan." : action === "approve-close" ? "Saya meninjau hitungan dan bukti sebagai reviewer berbeda." : "Saya mencatat kas fisik dan bukti aktual. Penutupan memerlukan reviewer berbeda dan menjaga selisih hitung tetap terlihat."}</Confirmation><FormButtons busy={command.busy} cancel={() => setAction("")} label={action === "approve-close" ? "Setujui penutupan shift" : action === "return-close" ? "Kembalikan untuk hitung ulang" : action === "recount" ? "Kirim hitung ulang" : "Catat tahap shift"} /></fieldset></form></Panel>}
  </>;
}
type Capabilities = { provider?: string; configured?: boolean; digital_payment?: boolean; digital_refund?: boolean };
export function useCapabilities() { return useDetail<Capabilities>("revenue/billing/capabilities"); }
export function collectible(due: string, payments: Payment[], party: "patient" | "payer") {
  const reservations = payments.filter(row => row.party === party && ["pending", "dispatching", "unknown"].includes(row.status));
  return subtractMoney(due, sumMoney(reservations.map(row => row.amount)));
}

type InvoiceCollection = { context: InvoiceContext; allocations: Allocation[]; patientAvailable: string; payerAvailable: string };

export function PaymentForm({ patient, invoice, changed, cancel }: {
  patient: Patient; invoice?: InvoiceCollection; changed: () => void; cancel: () => void;
}) {
  const session = useSession(), shifts = useList<Shift>("revenue/billing/shifts", "&status=open&mine=true"), capability = useCapabilities();
  const methodList = useDetail<{ items: PaymentMethod[] }>("revenue/billing/payment-methods");
  const [method, setMethod] = useState("cash"), [occurredAt] = useState(jakartaInput), [amount, setAmount] = useState(""), [split, setSplit] = useState(false);
  const noncash = activeMethods(methodList.data?.items ?? []).filter(m => m.settlement === "noncash");
  const channel = method.startsWith("ch:") ? noncash.find(m => `ch:${m.code}` === method) : undefined;
  const myShifts = shifts.items.filter(row => row.opened_by === session.user.id && row.status === "open");
  const command = useMutation(changed, true);
  const limitedCashier = session.permissions.includes("billing.cashier.write") && !session.permissions.includes("billing.write");
  const parties = [
    ...(!invoice || hasPositiveAmount(invoice.patientAvailable) ? [{ value: "patient", label: "Pasien" }] : []),
    ...(!limitedCashier && invoice && hasPositiveAmount(invoice.payerAvailable) ? [{ value: "payer", label: "Penjamin" }] : []),
  ];
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      const party = limitedCashier ? "patient" : invoice ? fv(data, "party") : "patient";
      if (limitedCashier && (!invoice || (method !== "cash" && !channel))) throw new Error("Kasir ini hanya dapat menerima pembayaran tunai atau non-tunai pasien pada invoice.");
      if (channel?.requires_reference && fv(data, "external_reference").trim().length < 3) throw new Error(`Nomor referensi ${channel.name} wajib diisi.`);
      const nominal = money(fv(data, "amount"));
      if (invoice && (!parties.some(row => row.value === party) || subtractMoney(party === "patient" ? invoice.patientAvailable : invoice.payerAvailable, nominal).startsWith("-"))) {
        command.setError("Jumlah melebihi sisa yang dapat diterima untuk bagian pembayar ini.");
        return;
      }
      const result = await command.run<{ item: Payment }>(limitedCashier ? "revenue/billing/cashier/payments" : "revenue/billing/payments", {
        ...identityContext(patient), ...(invoice ? { invoice_id: invoice.context.item.id } : {}),
        kind: invoice ? "invoice" : "deposit", party, method: channel ? "digital" : method, ...(channel ? { channel: channel.code } : {}), amount: nominal,
        ...(method === "cash" || (channel && fv(data, "shift_id")) ? { shift_id: fv(data, "shift_id") } : {}), received_at: utcInput(fv(data, "received_at")),
        external_reference: fv(data, "external_reference"), reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref"),
      }, method === "cash" ? "Penerimaan tunai dan kuitansi tercatat." : channel ? `Penerimaan ${channel.name} dan kuitansi tercatat.` : "Intent digital tersimpan.");
      if (result) cancel();
    } catch (error) { command.setError(error instanceof Error ? error.message : "Jumlah atau waktu belum sah."); }
  }
  return <Panel title={invoice ? undefined : "Terima deposit pasien"}>
    <Feedback error={command.error || shifts.error || capability.error || methodList.error} />
    {invoice && hasPositiveAmount(invoice.patientAvailable) && <HStack mb="3"><Button size="sm" variant={split ? "solid" : "outline"} onClick={() => setSplit(v => !v)}>{split ? "Kembali ke satu cara bayar" : "Bayar gabungan beberapa cara"}</Button></HStack>}
    {split && invoice ? <SplitPayment patient={patient} invoiceID={invoice.context.item.id} available={invoice.patientAvailable} methods={methodList.data?.items ?? []} shifts={myShifts} limitedCashier={limitedCashier} changed={changed} cancel={cancel} /> :
    <form onSubmit={submit}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
      <Details>
        <Datum label="Pasien / MRN" value={`${patient.name} · ${patient.mrn}`} />
        {invoice && <>
          <Datum label="Nomor invoice" value={invoice.context.item.number} />
          <Datum label="Total invoice"><Money value={invoice.context.item.net_amount} /></Datum>
          <Datum label="Bagian awal pasien"><Money value={invoice.context.item.patient_amount} /></Datum>
          <Datum label="Bagian awal penjamin"><Money value={invoice.context.item.payer_amount} /></Datum>
          <Datum label="Deposit terpakai"><Money value={sumMoney(invoice.allocations.filter(row => row.kind === "deposit").map(row => row.amount))} /></Datum>
          <Datum label="Sisa yang dapat diterima dari pasien"><Money value={invoice.patientAvailable} /></Datum>
          <Datum label="Sisa yang dapat diterima dari penjamin"><Money value={invoice.payerAvailable} /></Datum>
          <Select name="party" label="Bagian kewajiban yang dibayar" initial={parties[0]?.value} options={parties} />
        </>}
        <AmountField value={amount} onChange={setAmount} />
        <Select name="method" label="Metode penerimaan" value={method} onChange={setMethod}
          options={[{ value: "cash", label: "Tunai aktual" }, ...(invoice ? noncash.map(m => ({ value: `ch:${m.code}`, label: `${m.name} (catat manual)` })) : []), ...(!limitedCashier && capability.data?.digital_payment ? [{ value: "digital", label: `Provider digital ${capability.data.provider ?? ""}` }] : [])]} />
        {(method === "cash" || channel) && <Select name="shift_id" key={channel ? "noncash" : "cash"} label={method === "cash" || limitedCashier ? "Shift kas milik saya yang terbuka" : "Shift kas untuk rekap (opsional)"} required={method === "cash" || limitedCashier}
          options={myShifts.map(row => ({ value: row.id, label: `${shortID(row.id)} · ${timeLabel(row.opened_at)}` }))} />}
        <TextField name="received_at" label={method === "digital" ? "Waktu permintaan digital (WIB)" : "Waktu penerimaan aktual (WIB)"} type="datetime-local" initial={occurredAt} required />
        <TextField name="external_reference" key={channel?.code ?? "ref"} label={channel ? `Nomor referensi ${channel.name}${channel.requires_reference ? " (wajib)" : ""}` : "Referensi penerimaan / sumber (opsional)"} required={!!channel?.requires_reference} maxLength={200} />
      </Details>
      <Evidence />
      <Confirmation>{method === "cash" ? "Saya telah mencocokkan identitas dan uang tunai yang diterima" : channel ? `Saya telah mencocokkan identitas dan bukti ${channel.name} (struk EDC, bukti transfer atau QRIS)` : "Saya mengonfirmasi jumlah permintaan digital yang menunggu bukti provider"}{amount ? <> sebesar <Money value={amount} /></> : ""}.</Confirmation>
      <FormButtons busy={command.busy} cancel={cancel} label={method === "cash" ? "Catat uang diterima dan receipt" : channel ? `Catat penerimaan ${channel.name}` : "Buat intent pembayaran digital"} />
    </fieldset></form>}
  </Panel>;
}
export function PaymentRows({ rows, busy, inspect }: { rows: Payment[]; busy: boolean; inspect: (row: Payment) => void }) { return <>{rows.map(row => <Box key={row.id} borderTop="1px solid #DBE1E6" py="4" mt="3"><HStack justify="space-between" flexWrap="wrap"><Text fontWeight="600">{row.patient_snapshot?.canonical?.name ?? shortID(row.id)}</Text><Status value={row.status} /></HStack><Details><Datum label="Jumlah"><Money value={row.amount} /></Datum><Datum label="Jenis / bagian / metode" value={`${row.kind} / ${row.party} / ${row.method === "bank_transfer" ? "Transfer bank penjamin" : row.method}`} /><Datum label="Waktu dicatat" value={timeLabel(row.created_at)} /></Details><Button size="sm" variant="outline" disabled={busy} onClick={() => inspect(row)}>Periksa receipt dan status</Button></Box>)}</>; }
function safeCheckout(value?: string) {
  try {
    const url = new URL(value ?? "");
    return url.protocol === "https:" || (url.protocol === "http:" && ["localhost", "127.0.0.1"].includes(url.hostname))
      ? url.toString() : null;
  } catch { return null; }
}
export function PaymentInspector({ paymentID, close, changed }: { paymentID: string; close: () => void; changed: () => void }) { const session = useSession(), [revision, setRevision] = useState(0), [action, setAction] = useState(""), detail = useDetail<PaymentDetail>(`revenue/billing/payments/${paymentID}`, revision), patient = useDetailPatient(action ? detail.data?.item.canonical_patient_id : undefined, revision), capability = useCapabilities(), command = useMutation(() => { setRevision(v => v + 1); changed(); }); async function submit(event: FormEvent<HTMLFormElement>) { event.preventDefault(); if (!detail.data || !patient.value) return; const data = new FormData(event.currentTarget), result = await command.run(`revenue/billing/payments/${paymentID}/${action}`, { ...identityContext(patient.value), version: detail.data.item.version, reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref") }, "Status provider dimuat dari kontrak server; receipt hanya dibuat dari konfirmasi sah."); if (result) setAction(""); } const row = detail.data?.item, checkout = safeCheckout(row?.checkout_url); return <Panel title="Receipt dan bukti pembayaran"><Feedback error={detail.error || patient.error || command.error || capability.error} message={command.message} />{detail.loading ? <Text>Memuat pembayaran…</Text> : row && <><Details><Datum label="ID / versi" value={`${row.id} · v${row.version}`} /><Datum label="Status"><Status value={row.status} /></Datum><Datum label="Jumlah / bagian"><><Money value={row.amount} /> · {row.party}</></Datum>{row.method === "bank_transfer" ? <Datum label="Metode" value="Transfer bank penjamin" /> : <Datum label="Provider / external ID" value={`${row.provider || "Belum dikonfigurasi"} / ${row.external_id || "—"}`} />}<Datum label="Receipt" value={detail.data?.receipt?.number ?? "Belum ada receipt penerimaan"} /><Datum label="Diterima aktual" value={timeLabel(row.received_at)} /></Details>{row.invoice_id && <Button asChild size="sm" variant="outline"><Link href={`/billing/invoices/${row.invoice_id}`}>Buka invoice sumber</Link></Button>}{detail.data?.receipt && <Button asChild size="sm" ml="3"><Link href={`/billing/payments/${paymentID}/kuitansi`}>Cetak kuitansi</Link></Button>}{detail.data?.receipt && <Button asChild size="sm" variant="outline" ml="3"><a href={`/api/backend/revenue/billing/receipts/${detail.data.receipt.id}`} target="_blank" rel="noopener noreferrer">Buka kwitansi terlindungi</a></Button>}{checkout && <Button asChild size="sm" variant="outline" ml="3"><a href={checkout} target="_blank" rel="noopener noreferrer">Buka tautan provider terverifikasi</a></Button>}{["pending", "dispatching", "unknown"].includes(row.status) && <Text fontSize="12px" color="#B45309" my="4">Jumlah intent tetap diperhitungkan sebagai reservasi. Periksa hasil ke provider; halaman kembali atau timeout belum membuktikan gagal maupun diterima.</Text>}<HStack gap="3" flexWrap="wrap" my="4">{row.method === "digital" && row.status === "pending" && !row.external_id && <Button size="sm" colorPalette="brand" disabled={command.busy || !!action || !capability.data?.digital_payment || !session.permissions.includes("billing.write")} onClick={() => setAction("dispatch")}>Kirim intent ke provider</Button>}{row.method === "digital" && ["pending", "dispatching", "unknown"].includes(row.status) && <Button size="sm" variant="outline" disabled={command.busy || !!action || !capability.data?.digital_payment || !session.permissions.includes("billing.write")} onClick={() => setAction("reconcile")}>Rekonsiliasi status provider</Button>}{row.status === "pending" && !row.external_id && <Button size="sm" variant="outline" disabled={command.busy || !!action || !session.permissions.includes("billing.write")} onClick={() => setAction("cancel")}>Batalkan intent yang belum dikirim</Button>}<Button size="sm" variant="ghost" disabled={command.busy || !!action} onClick={close}>Tutup rincian pembayaran</Button></HStack>{action && <form onSubmit={submit}><fieldset disabled={command.busy || !patient.value} style={{ border: 0, padding: 0, minWidth: 0 }}><Evidence /><Confirmation>Saya memeriksa identitas dan sumber pembayaran. Status hanya mengikuti bukti server/provider, dengan key retry yang tetap.</Confirmation><FormButtons busy={command.busy} cancel={() => setAction("")} label="Jalankan dan periksa status" /></fieldset></form>}{(detail.data?.events ?? []).map(event => <Text key={event.id} fontSize="11px" color="fg.muted" my="2">{event.status ?? event.action ?? "Perubahan pembayaran tercatat"} · {timeLabel(event.occurred_at ?? event.created_at)}</Text>)}</>}</Panel>; }
export function Payments() { const list = useList<Payment>("revenue/billing/payments"), [selected, setSelected] = useState<Payment | null>(null); return <><Panel title="Penerimaan, intent dan unknown outcome"><Button size="sm" variant="outline" disabled={!!selected} onClick={list.reload}>Muat ulang pembayaran</Button><Feedback error={list.error} />{list.loading ? <Text mt="4">Memuat pembayaran…</Text> : !list.items.length ? <Text fontSize="12px" mt="4">Belum ada pembayaran pada halaman ini.</Text> : <PaymentRows rows={list.items} busy={!!selected} inspect={setSelected} />}<Pagination offset={list.offset} count={list.items.length} hasMore={list.hasMore} loading={list.loading || !!selected} change={list.setOffset} /></Panel>{selected && <PaymentInspector paymentID={selected.id} close={() => setSelected(null)} changed={list.reload} />}</>; }
export function Deposits() { const session = useSession(), [patient, setPatient] = useState<Patient | null>(null), [creating, setCreating] = useState(false), [refund, setRefund] = useState<Deposit | null>(null), list = useList<Deposit>("revenue/billing/deposits", patient ? `&patient_id=${patient.id}` : "", !!patient); return <><Panel title="Deposit pasien"><PatientLookup selected={patient} change={value => { setPatient(value); list.setOffset(0); }} disabled={creating || !!refund} />{patient && <Button size="sm" colorPalette="brand" disabled={creating || !!refund || !session.permissions.includes("billing.write")} onClick={() => setCreating(true)}>Terima deposit pasien</Button>}<Feedback error={list.error} />{patient && (list.loading ? <Text mt="4">Memuat deposit…</Text> : list.items.map(row => <Box key={row.payment_id} borderTop="1px solid #DBE1E6" py="4" mt="4"><Details><Datum label="Receipt sumber" value={shortID(row.payment_id)} /><Datum label="Deposit diterima"><Money value={row.original_amount} /></Datum><Datum label="Tersedia untuk aplikasi/refund"><Money value={row.available_amount} /></Datum><Datum label="Sudah dialokasikan"><Money value={row.applied_amount} /></Datum><Datum label="Sudah direfund"><Money value={row.refunded_amount} /></Datum></Details><Button size="sm" variant="outline" disabled={creating || !!refund || row.available_amount === "0.0000" || !session.permissions.includes("billing.write")} onClick={() => setRefund(row)}>Ajukan refund saldo deposit</Button></Box>))}{patient && <Pagination offset={list.offset} count={list.items.length} hasMore={list.hasMore} loading={list.loading || creating || !!refund} change={list.setOffset} />}<Text fontSize="11px" color="fg.muted" mt="4">Alokasi deposit dilakukan dari invoice pasien yang sama. Aplikasi deposit mengurangi kewajiban pasien tanpa menciptakan receipt penerimaan uang kedua.</Text></Panel>{patient && creating && <PaymentForm patient={patient} changed={list.reload} cancel={() => setCreating(false)} />}{patient && refund && <DepositRefundForm patient={patient} paymentID={refund.payment_id} available={refund.available_amount} changed={list.reload} cancel={() => setRefund(null)} />}</>; }
