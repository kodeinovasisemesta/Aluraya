"use client";

import { useState, type ReactNode } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Datum, Feedback, Money, Pagination, TextField, shortID, timeLabel, useList } from "@/features/billing/shared";
import { AccountPicker } from "./finance-account-picker";
import { stockQuantity } from "./inventory-valuation";
import { difference, receiptTotal, sameSupplier, type CreditCandidate, type Draft, type Fund, type Receipt } from "./supplier-document";

const columns = { base: "minmax(0, 1fr)", md: "repeat(2, minmax(0, 1fr))" };
type Inputs = { draft: Draft; change: (patch: Partial<Draft>) => void };

function Lookup<T>({ list, label, empty, render, receiptID }: {
  list: "receipts" | "funds" | "returns"; receiptID?: string; label: string; empty: string; render: (row: T) => ReactNode;
}) {
  const [input, setInput] = useState("");
  const [query, setQuery] = useState("");
  const results = useList<T>("finance/supplier-documents/" + list, "&q=" + encodeURIComponent(query) + (receiptID ? "&receipt_id=" + encodeURIComponent(receiptID) : ""));
  function search() {
    results.setOffset(0);
    if (input.trim() === query) results.reload();
    setQuery(input.trim());
  }
  return <Box borderWidth="1px" borderRadius="lg" p="3">
    <HStack gap="2" align="end">
      <Field.Root flex="1" minW="0">
        <Field.Label>{label}</Field.Label>
        <Input size="sm" type="search" maxLength={64} value={input}
          onKeyDown={event => { if (event.key === "Enter") { event.preventDefault(); search(); } }}
          onChange={event => setInput(event.target.value)} />
      </Field.Root>
      <Button type="button" size="sm" variant="outline" onClick={search} loading={results.loading}>Cari</Button>
    </HStack>
    <Feedback error={results.error} />
    {!results.error && !results.loading && !results.items.length && <Text mt="3" fontSize="sm">{empty}</Text>}
    <Box maxH="295px" overflowY="auto" mt="3">{results.items.map(render)}</Box>
    {(results.offset > 0 || results.hasMore) && <Pagination offset={results.offset} count={results.items.length}
      loading={results.loading} change={results.setOffset} hasMore={results.hasMore} />}
  </Box>;
}

function ReceiptInfo({ row }: { row: Receipt }) {
  return <Box flex="1" minW="135px" fontSize="sm" overflowWrap="anywhere">
    <Text fontWeight="medium">{row.item_name} · {row.item_code}</Text>
    {row.po_number && <Text color="brand.700">{row.po_number} · {row.receipt_number} · {row.supplier_name}</Text>}
    <Text>Batch {row.batch_code} · {stockQuantity(row.delta)} unit · <Money value={row.amount} /></Text>
    <Text color="fg.muted" fontSize="xs">{row.location_code} · {timeLabel(row.occurred_at)} · {shortID(row.movement_id)}</Text>
    <Text fontSize="xs">{row.purchase_kind === "asset" ? "Aset" : "Persediaan"} {row.inventory_account} · Penampung {row.clearing_account}</Text>
  </Box>;
}

function ReceiptPicker({ draft, change }: Inputs) {
  const { receipts } = draft;
  const correction = draft.kind === "price_correction";
  function choose(row: Receipt) {
    const next = correction ? [row] : [...receipts, row];
    change({ receipts: next, amount: "",
      ...(row.po_number && { supplierName: row.supplier_name, supplierCode: row.supplier_code }) });
  }
  return <>
    <Text fontSize="sm" color="fg.muted" mb="3">
      {correction ? "Pilih satu penerimaan terbaru yang belum digunakan pada faktur. Koreksi menyesuaikan nilai tanpa mengubah jumlah barang."
        : "Pilih hingga 50 penerimaan dari pemasok yang sama dengan akun penampung yang sama. Cocokkan bukti untuk setiap penerimaan."}
    </Text>
    {(!correction || !receipts.length) && <Lookup<Receipt> list="receipts" label="Cari PO, penerimaan, pemasok, barang atau batch"
      empty="Tidak ada penerimaan yang sesuai. Periksa valuasi, faktur dan usulan koreksi."
      render={row => {
        const selected = receipts.some(item => item.movement_id === row.movement_id);
        const reason = selected ? "Terpilih" : correction && !row.can_correct ? "Tidak dapat dikoreksi" :
          !correction && receipts.length && !sameSupplier(receipts[0], row) ? (receipts[0].po_number && row.po_number ? "Pemasok berbeda" : "Pisahkan non-PO") :
          !correction && receipts.length && receipts[0].clearing_account !== row.clearing_account ? "Akun berbeda" :
          receipts.length >= 50 ? "Batas 50" : "";
        return <HStack key={row.movement_id} flexWrap="wrap" justify="space-between" borderTopWidth="1px" py="2" gap="2">
          <ReceiptInfo row={row} />
          <Button type="button" size="xs" disabled={!!reason} colorPalette="brand" variant="outline"
            aria-label={(reason || "Pilih") + " " + row.item_code + " " + row.batch_code} onClick={() => choose(row)}>{reason || "Pilih"}</Button>
        </HStack>;
      }} />}
    {!!receipts.length && <Box bg="bg.subtle" p="3" borderRadius="lg" mt="3">
      <Text fontWeight="medium" fontSize="sm">{receipts.length} penerimaan terpilih · <Money value={receiptTotal(receipts)} /></Text>
      <Box maxH="235px" overflowY="auto">{receipts.map(row => <HStack key={row.movement_id} gap="2" py="2" flexWrap="wrap">
        <ReceiptInfo row={row} />
        <Button type="button" size="xs" variant="outline" aria-label={"Lepas " + row.item_code + " " + row.batch_code}
          onClick={() => {
            const next = receipts.filter(r => r.movement_id !== row.movement_id);
            change({ receipts: next, amount: "",
              ...(!next.length && row.po_number && { supplierCode: "", supplierName: "" }) });
          }}>Lepas</Button>
      </HStack>)}</Box>
    </Box>}
  </>;
}

function FundPicker({ draft, change }: Inputs) {
  const { invoice, fund } = draft;
  return <>
    <Text fontSize="sm" color="fg.muted" mb="3">
      Catat pembayaran yang sudah terjadi. Persetujuan menyiapkan jurnal tanpa mengirim uang ke pemasok.
    </Text>
    <Grid templateColumns={columns} gap="3" p="3" borderRadius="lg" bg="bg.subtle" mb="4">
      <Datum label="Faktur" value={invoice?.reference} />
      <Datum label="Pemasok" value={invoice?.supplier_name} />
      <Datum label="Sisa utang"><Money value={invoice?.outstanding} /></Datum>
      <Datum label="Dapat dibayar"><Money value={invoice?.available} /></Datum>
    </Grid>
    {!fund ? <Lookup<Fund> list="funds" label="Cari kode kas, rekening atau referensi bank"
      empty="Belum ada sumber yang sesuai. Periksa saldo awal dan cutoff Kas & Bank. Untuk bank, siapkan mutasi keluar yang sudah disetujui dan belum digunakan."
      render={row => {
        const over = row.kind === "bank" && difference(invoice!.available, row.amount ?? "").startsWith("-");
        return <HStack key={row.statement_id || row.cash_account_id} py="3" borderTopWidth="1px" gap="2" flexWrap="wrap">
          <Box flex="1" minW="150px" fontSize="sm" overflowWrap="anywhere">
            <Text fontWeight="medium">{row.code} · {row.name}</Text>
            {row.kind === "bank" && <Text>{row.reference} · {row.booked_date} · <Money value={row.amount} /></Text>}
            <Text fontSize="xs" color="fg.muted">{row.kind === "bank" ? "Bank" : "Kas"} · Akun {row.coa_code} · Berlaku sejak {timeLabel(row.cutoff_at)}</Text>
          </Box>
          <Button type="button" variant="outline" size="xs" disabled={over} aria-label={"Pilih " + row.code + " " + (row.reference ?? "")}
            onClick={() => change({ fund: row, paidAt: "", reference: row.reference ?? "", amount: row.amount ?? "" })}>
            {over ? "Melebihi sisa" : "Pilih"}
          </Button>
        </HStack>;
      }} /> :
      <HStack flexWrap="wrap" gap="3" borderRadius="lg" p="3" borderWidth="1px">
        <Box flex="1" minW="140px" fontSize="sm" overflowWrap="anywhere">
          <Text fontWeight="medium">{fund.code} · {fund.name} · Akun {fund.coa_code}</Text>
          <Text>Berlaku sejak {timeLabel(fund.cutoff_at)}</Text>
          {fund.kind === "bank" && <Text>Mutasi keluar {fund.reference} · {fund.booked_date}</Text>}
        </Box>
        <Button type="button" size="xs" variant="outline" onClick={() => change({ fund: undefined, reference: "", amount: "", paidAt: "" })}>Ganti sumber</Button>
      </HStack>}
  </>;
}

function CreditDetails({ row }: { row: CreditCandidate }) {
  return <Box flex="1" fontSize="sm" minW="160px" overflowWrap="anywhere">
    <Text fontWeight="semibold">{row.reference} · Faktur {row.invoice_reference} · {row.supplier_name}</Text>
    <Text>{row.po_number} · {row.receipt_number} · {row.item_name} · Batch {row.batch_code}</Text>
    <Text>{stockQuantity(row.quantity)} unit · <Money value={row.amount} /> · {timeLabel(row.occurred_at)}</Text>
  </Box>;
}

function CreditInputs({ draft, change }: Inputs) {
  const { credit } = draft;
  if (!credit) return <Lookup<CreditCandidate> list="returns" receiptID={draft.receiptID}
    label="Cari nomor retur, PO, penerimaan, faktur atau pemasok"
    empty="Belum ada retur yang siap dikreditkan. Periksa persetujuan gudang, valuasi dan nota kredit yang sudah diajukan."
    render={row => <HStack wrap="wrap" key={row.return_id} borderTopWidth="1px" py="2">
      <CreditDetails row={row} />
      <Button type="button" size="xs" variant="outline" aria-label={"Pilih retur " + row.reference}
        onClick={() => change({ credit: row })}>Pilih</Button>
    </HStack>} />;
  return <>
    <HStack wrap="wrap" gap="3" borderWidth="1px" borderRadius="lg" p="3">
      <CreditDetails row={credit} />
      <Button type="button" size="xs" variant="outline" onClick={() => change({ credit: undefined,
        creditedAt: "", amount: "", reference: "", evidence: "" })}>Ganti retur</Button>
    </HStack>
    <Grid templateColumns={columns} gap="3" my="4">
      <TextField label="Nomor nota kredit" name="reference" required maxLength={64} value={draft.reference}
        onChange={reference => change({ reference })} />
      <TextField label="Waktu nota kredit (WIB)" name="credited_at" type="datetime-local" required
        value={draft.creditedAt ?? ""} onChange={creditedAt => change({ creditedAt })} />
      <Field.Root required>
        <Field.Label>Nilai nota kredit (Rp)</Field.Label>
        <Input name="amount" autoComplete="off" inputMode="decimal" required maxLength={21} value={draft.amount}
          onChange={event => change({ amount: event.target.value })} />
        <Field.HelperText>Masukkan nilai pada bukti pemasok tanpa pemisah ribuan.</Field.HelperText>
      </Field.Root>
    </Grid>
    <Box bg="bg.subtle" borderRadius="md" p="3" fontSize="sm">
      <Text>Debit utang {credit.payable_account} · Kredit penampung {credit.clearing_account} · <Money value={credit.amount} /></Text>
      <Text>Persetujuan mengurangi utang tanpa mengubah saldo kas atau bank.</Text>
      {draft.amount && difference(draft.amount, credit.amount) !== "0.0000" &&
        <Text role="alert" color="fg.error">Nilai nota kredit harus sesuai dengan retur.</Text>}
    </Box>
  </>;
}

export function SupplierInputs({ draft, change }: Inputs) {
  if (draft.kind === "supplier_credit") return <CreditInputs draft={draft} change={change} />;
  const invoice = draft.kind === "supplier_invoice", payment = draft.kind === "supplier_payment";
  const bank = payment && draft.fund?.kind === "bank";
  const first = draft.receipts[0];
  const total = receiptTotal(draft.receipts);
  const diff = payment ? difference(draft.invoice!.available, draft.amount) :
    difference(draft.amount, total);
  const increase = !diff.startsWith("-");
  const debit = payment ? draft.invoice?.credit_account : invoice || !increase ? first?.clearing_account : first?.inventory_account;
  const credit = payment ? draft.fund?.coa_code : invoice ? draft.payable : increase ? first?.clearing_account : first?.inventory_account;
  const amount = payment || invoice ? draft.amount : diff.replace(/^-/, "");
  const matched = invoice ? diff === "0.0000" : payment ? increase : diff !== "0.0000";
  return <>
    {payment ? <FundPicker draft={draft} change={change} /> : <ReceiptPicker draft={draft} change={change} />}
    {invoice && <Grid templateColumns={columns} gap="3" mt="4">
      <TextField label="Kode pemasok" name="supplier_code" value={draft.supplierCode} disabled={!!first?.po_number} required maxLength={64}
        onChange={supplierCode => change({ supplierCode })} />
      <TextField label="Nama pemasok" name="supplier_name" value={draft.supplierName} disabled={!!first?.po_number} required maxLength={120}
        onChange={supplierName => change({ supplierName })} />
      <TextField label="Tanggal faktur" name="invoice_date" type="date" value={draft.invoiceDate} required
        onChange={invoiceDate => change({ invoiceDate })} />
      <TextField label="Jatuh tempo" name="due_date" type="date" value={draft.dueDate} required
        onChange={dueDate => change({ dueDate })} />
    </Grid>}
    <Grid templateColumns={columns} gap="3" my="4">
      <TextField label={invoice ? "Nomor faktur" : bank ? "Referensi mutasi bank" : payment ? "Nomor bukti kas keluar" : "Nomor nota koreksi"}
        name="reference" required maxLength={64} value={draft.reference} disabled={bank}
        onChange={reference => change({ reference })} />
      <Field.Root required disabled={bank}>
        <Field.Label>{invoice ? "Total faktur (Rp)" : payment ? "Jumlah pembayaran (Rp)" : "Total perolehan baru (Rp)"}</Field.Label>
        <Input name="amount" autoComplete="off" inputMode="decimal" required maxLength={21} value={draft.amount} disabled={bank}
          onChange={event => change({ amount: event.target.value })} />
        <Field.HelperText>{bank ? "Nilai dan referensi mengikuti mutasi keluar." : invoice && first?.po_number ? "Masukkan nilai dari faktur pemasok untuk dicocokkan dengan penerimaan." : "Tanpa pemisah ribuan. Gunakan titik untuk maksimal empat angka desimal."}</Field.HelperText>
      </Field.Root>
      {payment && <TextField label="Waktu pembayaran (WIB)" name="paid_at" type="datetime-local" required value={draft.paidAt}
        onChange={paidAt => change({ paidAt })} hint={bank ? "Tanggal harus sesuai mutasi keluar bank." : "Gunakan waktu pada bukti pembayaran."} />}
    </Grid>
    {invoice && <AccountPicker label="akun utang" rule={{ label: "Utang pemasok", category: "liability", normal: "credit" }}
      value={{ code: draft.payable }} choose={account => change({ payable: account.code })} />}
    {diff && (payment || first) && <Box mt="4" bg="bg.subtle" borderRadius="md" p="3" fontSize="sm" overflowWrap="anywhere">
      <Text>{payment ? "Sisa yang dapat dibayar" : invoice ? "Selisih faktur dan penerimaan" : "Perubahan nilai persediaan"} · <Money value={diff} /></Text>
      {!matched && <Text role="alert">{payment ? "Nominal melebihi sisa." : invoice ? "Samakan nilai faktur dengan total penerimaan." : "Nilai perolehan belum berubah."}</Text>}
      {matched && debit && credit && debit !== credit && /[1-9]/.test(amount) &&
        <Text>Debit {debit} · Kredit {credit} · <Money value={amount} /></Text>}
    </Box>}
  </>;
}
