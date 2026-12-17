"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { Confirmation, Datum, Feedback, FormButtons, Money, Pagination, Panel, Select,
  messageOf, timeLabel, useDetail } from "@/features/billing/shared";
import { DemoVerificationNotice } from "./shared";
import { apiRequest } from "@/lib/api/client";
import { settlementSourceHref } from "./finance-links";
import { journalStatuses } from "./inventory-valuation";
import { SupplierInputs } from "./supplier-inputs";
import { canPay, canReview, evidenceRef, supplierInput, supplierKinds, supplierStatuses,
  type Draft, type Kind, type Receipt, type SupplierDocument } from "./supplier-document";

const endpoint = "finance/supplier-documents";
const columns = { base: "minmax(0, 1fr)", md: "repeat(2, minmax(0, 1fr))" };
const kindOptions = Object.entries(supplierKinds).map(([value, label]) => ({ value, label }));
const filters = Object.entries({ ...supplierStatuses, open: "Faktur belum lunas", overdue: "Lewat jatuh tempo", unposted: "Disetujui · belum dibukukan" })
  .map(([value, label]) => ({ value, label }));
type Summary = {
  outstanding: string; overdue: string; paid: string; credited: string; posted_payable: string; difference: string;
  submitted_count: number; unposted_count: number;
};
type Page = { items: SupplierDocument[]; has_more: boolean; summary: Summary };
type Result = { item: SupplierDocument; replayed: boolean };
type Edit = { action: "approve" | "return"; row: SupplierDocument } |
  { action: "submit"; kind: Kind; invoice?: SupplierDocument; receipt?: Receipt; receiptID?: string };
type Parent = { onDirty: (value: boolean) => void; onBusy: (value: boolean) => void };

function Overview({ summary }: { summary: Summary }) {
  return <Box bg="bg.subtle" borderRadius="lg" p="4" mb="4">
    <Grid templateColumns={{ base: "repeat(2, minmax(0, 1fr))", lg: "repeat(4, minmax(0, 1fr))" }} gap="4">
      <Datum label="Sisa utang"><Money value={summary.outstanding} /></Datum>
      <Datum label="Lewat jatuh tempo"><Money value={summary.overdue} /></Datum>
      <Datum label="Pembayaran disetujui"><Money value={summary.paid} /></Datum>
      <Datum label="Nota kredit disetujui"><Money value={summary.credited} /></Datum>
      <Datum label="Menunggu pemeriksaan" value={summary.submitted_count} />
      <Datum label="Utang di buku besar"><Money value={summary.posted_payable} /></Datum>
      <Datum label="Selisih pembukuan"><Money value={summary.difference} /></Datum>
      <Datum label="Sumber belum dibukukan" value={summary.unposted_count} />
    </Grid>
    <Text fontSize="xs" color="fg.muted" mt="3">
      Ringkasan mencakup seluruh dokumen di fasilitas ini, tanpa mengikuti filter. Sisa utang mengikuti faktur, pembayaran dan nota kredit yang disetujui.
      Selisih membandingkan sisa utang dengan jurnal pemasok yang sudah dibukukan.
    </Text>
  </Box>;
}

function DocumentInfo({ row, details }: { row: SupplierDocument; details: boolean }) {
  const invoice = row.kind === "supplier_invoice";
  const approved = row.status === "approved";
  const journal = journalStatuses[row.journal_status as keyof typeof journalStatuses];
  return <Box fontSize="sm" overflowWrap="anywhere">
    <Grid templateColumns={{ base: "minmax(0, 1fr)", lg: "1.4fr 1fr 1fr" }} gap="3">
      <Box>
        <Text fontWeight="semibold">{supplierKinds[row.kind]} · {row.reference}</Text>
        {row.supplier_code && <Text>{row.supplier_name} · {row.supplier_code}</Text>}
        {invoice && <Text fontSize="xs">Faktur {row.invoice_date} · Jatuh tempo {row.due_date}</Text>}
        {row.kind === "supplier_payment" && <Text fontSize="xs">Faktur {row.invoice_reference} · {row.cash_account_code} · {timeLabel(row.occurred_at)}</Text>}
        {row.kind === "supplier_credit" && <Text fontSize="xs">
          Faktur {row.invoice_reference} · <Link href={"/revenue/accounting?tab=procurement&receipt=" + row.return_receipt_id}>
            <Text as="span" textDecoration="underline">Retur {row.return_reference}</Text>
          </Link> · {timeLabel(row.occurred_at)}
        </Text>}
        {row.kind === "price_correction" && <Text fontSize="xs">
          Dari <Money value={row.previous_amount} /> menjadi <Money value={row.corrected_amount} />
        </Text>}
      </Box>
      <Box>
        <Text fontWeight="medium">{row.kind === "price_correction" && "Selisih "}<Money value={row.amount} /></Text>
        {invoice && approved && <>
          <Text fontSize="xs">Sisa utang · <Money value={row.outstanding} /></Text>
          <Text fontSize="xs">Dapat dibayar · <Money value={row.available} /></Text>
        </>}
      </Box>
      <Box>
        <Text fontWeight="medium">{supplierStatuses[row.status]}</Text>
        {approved && <Text fontSize="xs">{row.settlement_id ? journal || "Belum dibuatkan jurnal" : "Periksa sumber jurnal"}</Text>}
        {row.status === "submitted" && row.mine && <Text fontSize="xs">Perlu pemeriksa lain.</Text>}
        {row.status === "returned" && <Text fontSize="xs">Ajukan dokumen baru setelah diperbaiki.</Text>}
      </Box>
    </Grid>
    {details && <Box borderLeftWidth="2px" pl="3" mt="4">
      <Grid templateColumns={columns} gap="3">
        <Datum label="ID dokumen" value={row.id} />
        <Datum label="Pasangan akun" value={"Debit " + row.debit_account + " · Kredit " + row.credit_account} />
        {row.invoice_id && <Datum label="ID faktur" value={row.invoice_id} />}
        {row.statement_id && <Datum label="Mutasi keluar bank" value={row.statement_id} />}
        {row.cash_account_id && <Datum label="ID kas atau rekening" value={row.cash_account_id} />}
        <Datum label={"Diajukan " + timeLabel(row.created_at)} value={row.evidence_ref} />
        {row.reviewed_at && <Datum label={supplierStatuses[row.status] + " " + timeLabel(row.reviewed_at)} value={row.review_ref} />}
      </Grid>
      {!!row.receipts?.length && <Box mt="3">
        <Text fontWeight="medium">{row.receipts.length} penerimaan terkait</Text>
        {row.receipts.map(receipt => <Box key={receipt.movement_id} borderTopWidth="1px" py="2">
          <Text>{receipt.item_code} · Batch {receipt.batch_code} · <Money value={receipt.amount} /></Text>
          {receipt.po_number ? <Link href={"/revenue/accounting?tab=procurement&receipt=" + receipt.movement_id}>
            <Text as="span" textDecoration="underline">{receipt.po_number} · {receipt.receipt_number} · {receipt.quantity} × <Money value={receipt.unit_price} /></Text>
          </Link> : <Text fontSize="xs" color="fg.muted">Mutasi {receipt.movement_id}</Text>}
        </Box>)}
      </Box>}
    </Box>}
  </Box>;
}

function DocumentForm({ edit, onBusy, onDirty, close, completed }: Parent & {
  edit: Edit; close: () => void; completed: (result: Result) => void;
}) {
  const session = useSession();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const selected = edit.action === "submit" ? edit.receipt : undefined;
  const [draft, setDraft] = useState<Draft>({
    kind: edit.action === "submit" ? edit.kind : edit.row.kind, invoice: edit.action === "submit" ? edit.invoice : undefined,
    supplierName: selected?.supplier_name ?? "", supplierCode: selected?.supplier_code ?? "", reference: "", amount: "", evidence: "", invoiceDate: "", dueDate: "",
    receiptID: edit.action === "submit" ? edit.receiptID : undefined,
    receipts: selected ? [selected] : [], payable: "", paidAt: "",
  });
  const sending = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const previous = useRef<{ signature: string; key: string } | null>(null);
  useEffect(() => { heading.current?.focus(); }, []);
  const allowed = edit.action === "submit"
    ? (session.user.mfa_enabled && !session.local_demo_password_only) && session.permissions.includes("finance.write") && session.permissions.includes("finance.read")
    : canReview(edit.row, session.permissions, (session.user.mfa_enabled && !session.local_demo_password_only));
  const label = edit.action === "submit" ? "Ajukan " + supplierKinds[draft.kind].toLowerCase() :
    edit.action === "approve" ? "Konfirmasi persetujuan" : "Konfirmasi pengembalian";
  function change(patch: Partial<Draft>) {
    setDraft(value => ({ ...value, ...patch }));
    onDirty(true);
    setError("");
  }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (sending.current || !allowed) return;
    sending.current = true;
    setBusy(true);
    onBusy(true);
    setError("");
    try {
      const path = edit.action === "submit" ? endpoint : endpoint + "/" + edit.row.id + "/" + edit.action;
      const body = edit.action === "submit" ? supplierInput(draft) : {
        version: edit.row.version, review_ref: evidenceRef(draft.evidence),
      };
      const signature = JSON.stringify(body);
      if (previous.current?.signature !== signature) previous.current = { signature, key: crypto.randomUUID() };
      const result = await apiRequest<Result>(path,
        { method: "POST", body: JSON.stringify({ ...body, request_key: previous.current.key }) }, session.csrf_token);
      if (!result.item?.id || result.item.kind !== draft.kind || !Object.hasOwn(supplierStatuses, result.item.status) ||
          (edit.action !== "submit" && edit.row.id !== result.item.id)) {
        throw new Error("Status dokumen belum dapat dipastikan. Periksa daftar atau ulangi dengan isian yang sama.");
      }
      completed(result);
    } catch (cause) { setError(messageOf(cause)); }
    finally { sending.current = false; setBusy(false); onBusy(false); }
  }
  return <form onSubmit={save}>
    <fieldset disabled={busy} style={{ border: 0, minWidth: 0, padding: 0 }}>
      <Box as="h3" fontWeight="semibold" mb="3" tabIndex={-1} ref={heading}>{label}</Box>
      {edit.action === "submit" ? <SupplierInputs draft={draft} change={change} /> : <>
        <DocumentInfo row={edit.row} details />
        {edit.action === "approve" && <Text mt="4" fontSize="sm">
          Persetujuan membuat sumber jurnal dan mengunci dokumen. Pembatalan dokumen yang disetujui belum tersedia. Jurnal masih perlu diperiksa dan dibukukan.
        </Text>}
      </>}
      <Field.Root required mt="4">
        <Field.Label>{edit.action === "submit" ? "Referensi bukti" : edit.action === "return" ? "Alasan pengembalian" : "Referensi pemeriksaan"}</Field.Label>
        <Input autoComplete="off" required name={edit.action === "submit" ? "evidence_ref" : "review_ref"} minLength={10} maxLength={200}
          value={draft.evidence} onChange={event => change({ evidence: event.target.value })} />
        <Field.HelperText>10–200 karakter. Hindari data pasien, nomor rekening lengkap dan kredensial.</Field.HelperText>
      </Field.Root>
      <Confirmation key={JSON.stringify(draft)}>Saya telah memeriksa dokumen, nominal, bukti dan akun terkait.</Confirmation>
      <Feedback error={error} />
      <FormButtons busy={busy} disabled={!allowed} label={label} cancel={close} />
    </fieldset>
  </form>;
}

export function SupplierDocuments({ onBusy, onDirty, onSource, initialQuery = "", reviewQueue, receiptID, statementID }: Parent & { statementID?: string; receiptID?: string; reviewQueue?: boolean; initialQuery?: string; onSource: (id: string) => void }) {
  const session = useSession();
  const [edit, setEdit] = useState<Edit | null>(null);
  const [details, setDetails] = useState("");
  const [result, setResult] = useState<Result | null>(null);
  const [kind, setKind] = useState("");
  const [status, setStatus] = useState(reviewQueue ? "submitted" : "");
  const [invoiceFilter, setInvoiceFilter] = useState<SupplierDocument | null>(null);
  const [query, setQuery] = useState(initialQuery);
  const [input, setInput] = useState(initialQuery);
  const [offset, setOffset] = useState(0);
  const [revision, setRevision] = useState(0);
  const list = useDetail<Page>(endpoint + "?kind=" + kind + "&status=" + status + "&q=" + encodeURIComponent(query)
    + (statementID ? "&statement_id=" + statementID : "")
    + (receiptID ? "&receipt_id=" + receiptID : "")
    + (invoiceFilter ? "&invoice_id=" + encodeURIComponent(invoiceFilter.id) : "")
    + "&limit=20&offset=" + offset, revision, !edit);
  const available = useDetail<{ items: Receipt[] }>(endpoint + "/receipts?receipt_id=" + receiptID, revision, !!receiptID && !edit);
  const selected = available.data?.items.find(item => item.movement_id === receiptID);
  const rows = list.data?.items ?? [];
  const canWrite = (session.user.mfa_enabled && !session.local_demo_password_only) && session.permissions.includes("finance.write") && session.permissions.includes("finance.read");
  function reload(next = 0) {
    setOffset(next); setDetails(""); setRevision(value => value + 1); setResult(null);
  }
  function close() { setEdit(null); onDirty(false); }
  function source(row: SupplierDocument) {
    const id = row.settlement_id;
    return row.status === "approved" && id && settlementSourceHref(id, session.permissions) ?
      <Button size="xs" variant="outline" onClick={() => onSource(id)}>Buka sumber jurnal</Button> : null;
  }
  return <Panel title="Utang pemasok">
    {statementID && <HStack mb="4" wrap="wrap">
      <Text fontSize="sm">Pembayaran untuk mutasi bank terpilih</Text>
      <Button size="xs" variant="outline" asChild><Link href="/revenue/accounting?tab=supplier-documents">Semua dokumen</Link></Button>
    </HStack>}
    {receiptID && <HStack mb="4" wrap="wrap">
      <Button size="xs" variant="outline" asChild><Link href={"/revenue/accounting?tab=procurement&receipt=" + receiptID}>Kembali ke jejak pengadaan</Link></Button>
      <Button size="xs" variant="ghost" asChild><Link href="/revenue/accounting?tab=supplier-documents">Semua dokumen</Link></Button>
    </HStack>}
    {edit ? <DocumentForm edit={edit} onBusy={onBusy} onDirty={onDirty} close={close} completed={data => {
      close(); reload(); setResult(data);
    }} /> : <>
      <Text fontSize="sm" mb="4" color="fg.muted">
        Cocokkan faktur dengan penerimaan yang sudah dinilai. Catat pembayaran dari faktur yang disetujui.
        Aluraya tidak mengirim dana. Pembayaran yang sedang diperiksa dan retur yang menunggu nota kredit mengurangi jumlah yang dapat dibayar.
      </Text>
      {result && <Box role="status" mb="4" overflowWrap="anywhere">
        <Text fontSize="sm" mb="1">{result.replayed ? "Hasil sebelumnya" : "Tersimpan"} · {supplierKinds[result.item.kind]} · {result.item.reference} · {supplierStatuses[result.item.status]}</Text>
        {source(result.item)}
      </Box>}
      {list.data?.summary && <Overview summary={list.data.summary} />}
      {receiptID && <Box mb="4">
        <Feedback error={available.error} />
        {available.loading ? <Text role="status">Memeriksa penerimaan…</Text> : selected ? <>
          <Text fontSize="sm" mb="2">{selected.po_number} · {selected.receipt_number} · {selected.supplier_name} · {selected.item_name} · <Money value={selected.amount} /></Text>
          {canWrite && <Button colorPalette="brand" size="sm" onClick={() => setEdit({ action: "submit", kind: "supplier_invoice", receipt: selected })}>Ajukan faktur penerimaan ini</Button>}
        </> : <Text fontSize="sm">Dokumen untuk penerimaan terpilih. Periksa status valuasi atau kartu aset jika faktur belum tersedia.</Text>}
      </Box>}
      {canWrite && !statementID && <HStack mb="5" flexWrap="wrap">
        {!receiptID && <>
        <Button size="sm" colorPalette="brand" onClick={() => setEdit({ action: "submit", kind: "supplier_invoice" })}>Ajukan faktur</Button>
        <Button size="sm" variant="outline" onClick={() => setEdit({ action: "submit", kind: "price_correction" })}>Koreksi harga</Button>
        </>}
        {(!receiptID || rows.some(row => row.kind === "supplier_invoice" && row.status === "approved")) &&
          <Button size="sm" variant="outline" onClick={() => setEdit({ action: "submit", kind: "supplier_credit", receiptID })}>Ajukan nota kredit</Button>}
      </HStack>}
      {session.local_demo_password_only ? <DemoVerificationNotice /> : !session.user.mfa_enabled && <Notice>Aktifkan autentikasi dua langkah untuk mengajukan atau memeriksa dokumen.</Notice>}
      {invoiceFilter && <HStack mb="3" flexWrap="wrap">
        <Text fontSize="sm" overflowWrap="anywhere">Pembayaran faktur {invoiceFilter.reference} · {invoiceFilter.supplier_name}</Text>
        <Button size="xs" variant="outline" onClick={() => { setInvoiceFilter(null); reload(); }}>Lepas filter faktur</Button>
      </HStack>}
      <form onSubmit={event => { event.preventDefault(); setQuery(input.trim()); reload(); }}>
        <HStack mb="4" gap="3" align="end" flexWrap="wrap">
          <Box flex="1" minW="180px">
            <Select name="kind" label="Jenis dokumen" value={kind} options={kindOptions} empty="Semua jenis" required={false}
              onChange={value => { setKind(value); setInvoiceFilter(null); if (["open", "overdue"].includes(status)) setStatus(""); reload(); }} />
          </Box>
          <Box flex="1" minW="180px">
            <Select name="status" label="Status" value={status} options={filters} empty="Semua status" required={false}
              onChange={value => { setStatus(value); if (["open", "overdue"].includes(value)) { setKind("supplier_invoice"); setInvoiceFilter(null); } reload(); }} />
          </Box>
          <Box flex="1" minW="200px"><Field.Root><Field.Label>Pemasok atau nomor bukti</Field.Label>
            <Input type="search" value={input} maxLength={120} onChange={event => setInput(event.target.value)} />
          </Field.Root></Box>
          <Button size="sm" type="submit" colorPalette="brand" loading={list.loading}>Cari</Button>
          <Button size="sm" type="button" variant="outline" onClick={() => { setKind(""); setStatus(""); setInvoiceFilter(null); setInput(""); setQuery(""); reload(); }}>Atur ulang</Button>
        </HStack>
      </form>
      <Feedback error={list.error} />
      {list.loading && <Text role="status">Memuat dokumen pemasok…</Text>}
      {!list.loading && !list.error && !rows.length && <Text fontSize="sm">Tidak ada dokumen yang sesuai di halaman ini.</Text>}
      {rows.map(row => <Box key={row.id} borderTopWidth="1px" py="4">
        <DocumentInfo row={row} details={details === row.id} />
        <HStack gap="2" mt="3" flexWrap="wrap">
          {canReview(row, session.permissions, (session.user.mfa_enabled && !session.local_demo_password_only)) && <>
            <Button size="xs" colorPalette="brand" onClick={() => setEdit({ action: "approve", row })}>Setujui</Button>
            <Button size="xs" variant="outline" onClick={() => setEdit({ action: "return", row })}>Kembalikan</Button>
          </>}
          {canWrite && canPay(row) && <Button size="xs" colorPalette="brand"
            onClick={() => setEdit({ action: "submit", kind: "supplier_payment", invoice: row })}>Catat pembayaran</Button>}
          {row.kind === "supplier_invoice" && row.status === "approved" &&
            <Button size="xs" variant="outline" onClick={() => {
              setKind("supplier_payment"); setInvoiceFilter(row); setStatus(""); setInput(""); setQuery(""); reload();
            }}>Cari pembayaran</Button>}
          {source(row)}
          <Button size="xs" variant="ghost" aria-expanded={details === row.id} onClick={() => setDetails(details === row.id ? "" : row.id)}>
            {details === row.id ? "Tutup rincian" : "Rincian"}
          </Button>
        </HStack>
      </Box>)}
      <Pagination offset={offset} count={rows.length} loading={list.loading} change={reload} hasMore={list.data?.has_more} />
    </>}
  </Panel>;
}
