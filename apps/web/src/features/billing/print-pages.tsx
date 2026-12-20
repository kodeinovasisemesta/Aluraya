"use client";

import Link from "next/link";
import { Box, Button, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { PrintDocument, usePrintRecord } from "@/components/print/print-document";
import { terbilang } from "@/components/print/terbilang";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { formatIDR } from "@/features/revenue/decimal";
import { methodLabel } from "./payment-rules";
import { canPrintInvoice, canPrintReceipt, longDate, paymentMethodLabels, paymentPartyLabels, receiptPurpose } from "./print-rules";
import { timeLabel } from "./shared";
import type { InvoiceDetail, PaymentDetail } from "./types";

const base = "revenue/billing";

function Row({ label, value }: { label: string; value: string }) {
  return <><Text fontSize="12px" color="#44525E">{label}</Text><Text fontSize="13px" fontWeight="600" overflowWrap="anywhere">{value || "—"}</Text></>;
}

function Toolbar({ back, label, print, busy, disabled, printed }: { back: string; label: string; print: () => void; busy: boolean; disabled: boolean; printed: boolean }) {
  return <HStack justify="space-between" mb="4" flexWrap="wrap" gap="2">
    <Button asChild size="sm" variant="outline"><Link href={back}>Kembali</Link></Button>
    <Button size="sm" onClick={print} loading={busy} disabled={disabled}>{printed ? "Cetak ulang" : label}</Button>
  </HStack>;
}

function NoAccess() {
  return <Notice error>Cetak dokumen billing membutuhkan izin billing.read.</Notice>;
}

// Invoice terbit (A4): rincian baris, porsi pasien/penjamin, pembayaran dan sisa.
export function InvoicePrint({ invoiceID }: { invoiceID: string }) {
  const session = useSession();
  const allowed = session.permissions.includes("billing.read");
  const detail = useDeskRead<InvoiceDetail>(allowed ? `${base}/invoices/${invoiceID}` : null);
  const printing = usePrintRecord(`${base}/invoices/${invoiceID}/prints`, session.csrf_token);
  if (!allowed) return <NoAccess />;
  const data = detail.data, invoice = data?.item, patient = invoice?.patient_snapshot.canonical;
  const printable = !!invoice && canPrintInvoice(invoice.status, session.permissions);
  return <>
    <PageIntro title="Cetak invoice" description="Invoice terbit dengan kop RS. Draft dan invoice batal tidak dapat dicetak." />
    <Toolbar back={`/billing/invoices/${invoiceID}`} label="Cetak invoice" print={() => printing.print()} busy={printing.busy} disabled={!printable} printed={!!printing.receipt} />
    {detail.error && <Notice error>{detail.error}</Notice>}
    {printing.error && <Notice error>{printing.error}</Notice>}
    {detail.loading && <Text role="status" fontSize="sm">Memuat invoice…</Text>}
    {invoice && !printable && <Notice>Invoice berstatus {invoice.status === "draft" ? "draft" : "batal"} tidak dapat dicetak.</Notice>}
    {data && invoice && printable && <PrintDocument title="Invoice" receipt={printing.receipt}>
      <Grid templateColumns="max-content 1fr max-content 1fr" columnGap="5" rowGap="1.5" mb="5">
        <Row label="Nomor invoice" value={invoice.number} />
        <Row label="Tanggal terbit" value={timeLabel(invoice.issued_at)} />
        <Row label="Nama pasien" value={patient?.name ?? ""} />
        <Row label="Jatuh tempo" value={longDate(invoice.due_date)} />
        <Row label="No. rekam medis" value={patient?.mrn ?? ""} />
        <Row label="Mata uang" value={invoice.currency} />
      </Grid>
      <Table.Root size="sm" variant="line">
        <Table.Header><Table.Row>
          <Table.ColumnHeader fontSize="11px">Uraian</Table.ColumnHeader>
          <Table.ColumnHeader fontSize="11px" textAlign="end">Pasien</Table.ColumnHeader>
          <Table.ColumnHeader fontSize="11px" textAlign="end">Penjamin</Table.ColumnHeader>
          <Table.ColumnHeader fontSize="11px" textAlign="end">Jumlah</Table.ColumnHeader>
        </Table.Row></Table.Header>
        <Table.Body>
          {data.lines.map(line => <Table.Row key={line.id}>
            <Table.Cell fontSize="12px">{line.description}</Table.Cell>
            <Table.Cell fontSize="12px" textAlign="end">{formatIDR(line.patient_amount)}</Table.Cell>
            <Table.Cell fontSize="12px" textAlign="end">{formatIDR(line.payer_amount)}</Table.Cell>
            <Table.Cell fontSize="12px" textAlign="end">{formatIDR(line.net_amount)}</Table.Cell>
          </Table.Row>)}
          <Table.Row fontWeight="700">
            <Table.Cell fontSize="12px">Total</Table.Cell>
            <Table.Cell fontSize="12px" textAlign="end">{formatIDR(invoice.patient_amount)}</Table.Cell>
            <Table.Cell fontSize="12px" textAlign="end">{formatIDR(invoice.payer_amount)}</Table.Cell>
            <Table.Cell fontSize="12px" textAlign="end">{formatIDR(invoice.net_amount)}</Table.Cell>
          </Table.Row>
        </Table.Body>
      </Table.Root>
      <Grid templateColumns="max-content max-content" columnGap="6" rowGap="1" mt="5" ml="auto" w="fit-content">
        <Text fontSize="12px">Sudah dibayar pasien</Text><Text fontSize="12px" textAlign="end">{formatIDR(data.balance.patient_paid)}</Text>
        <Text fontSize="12px" fontWeight="700">Sisa tagihan pasien</Text><Text fontSize="12px" fontWeight="700" textAlign="end">{formatIDR(data.balance.patient_due)}</Text>
        <Text fontSize="12px">Sudah dibayar penjamin</Text><Text fontSize="12px" textAlign="end">{formatIDR(data.balance.payer_paid)}</Text>
        <Text fontSize="12px">Sisa tagihan penjamin</Text><Text fontSize="12px" textAlign="end">{formatIDR(data.balance.payer_due)}</Text>
      </Grid>
      <Text mt="5" fontSize="11px">Potongan dan kredit yang disetujui sudah tercermin pada sisa tagihan. Simpan invoice ini sebagai rincian tagihan.</Text>
    </PrintDocument>}
  </>;
}

// Kuitansi pembayaran (A4): diterima dari, terbilang, keperluan, cara bayar.
export function ReceiptPrint({ paymentID }: { paymentID: string }) {
  const session = useSession();
  const allowed = session.permissions.includes("billing.read");
  const detail = useDeskRead<PaymentDetail>(allowed ? `${base}/payments/${paymentID}` : null);
  const payment = detail.data?.item, receipt = detail.data?.receipt;
  const invoice = useDeskRead<InvoiceDetail>(allowed && payment?.invoice_id ? `${base}/invoices/${payment.invoice_id}` : null);
  const printing = usePrintRecord(`${base}/receipts/${receipt?.id ?? "none"}/prints`, session.csrf_token);
  if (!allowed) return <NoAccess />;
  const printable = canPrintReceipt(receipt, session.permissions);
  const patient = payment?.patient_snapshot.canonical;
  const words = receipt ? terbilang(receipt.amount) : null;
  return <>
    <PageIntro title="Cetak kuitansi" description="Kuitansi pembayaran dengan kop RS dan jumlah terbilang." />
    <Toolbar back="/billing?tab=cashier" label="Cetak kuitansi" print={() => printing.print()} busy={printing.busy} disabled={!printable} printed={!!printing.receipt} />
    {detail.error && <Notice error>{detail.error}</Notice>}
    {printing.error && <Notice error>{printing.error}</Notice>}
    {detail.loading && <Text role="status" fontSize="sm">Memuat pembayaran…</Text>}
    {payment && !printable && <Notice>Pembayaran ini belum memiliki kuitansi. Kuitansi terbit setelah penerimaan dikonfirmasi.</Notice>}
    {payment && receipt && printable && <PrintDocument title="Kuitansi" receipt={printing.receipt}>
      <Grid templateColumns="max-content 1fr" columnGap="6" rowGap="2">
        <Row label="Nomor kuitansi" value={receipt.number} />
        <Row label="Telah terima dari" value={payment.party === "patient" ? `${patient?.name ?? ""} (No. RM ${patient?.mrn ?? "—"})` : `Penjamin pasien ${patient?.name ?? ""}`} />
        <Row label="Uang sejumlah" value={words ? words.charAt(0).toUpperCase() + words.slice(1) : formatIDR(receipt.amount)} />
        <Row label="Untuk pembayaran" value={receiptPurpose(payment.kind, invoice.data?.item.number)} />
        <Row label="Cara bayar" value={`${payment.channel ? methodLabel(receipt.method, payment.channel) : paymentMethodLabels[receipt.method] ?? receipt.method} · ${paymentPartyLabels[receipt.party] ?? receipt.party}${payment.channel && payment.external_reference ? ` · ref. ${payment.external_reference}` : ""}`} />
        <Row label="Waktu diterima" value={timeLabel(payment.received_at ?? receipt.created_at)} />
      </Grid>
      <HStack justify="space-between" align="end" mt="8">
        <Box border="2px solid black" px="4" py="2"><Text fontSize="16px" fontWeight="700">{formatIDR(receipt.amount)}</Text></Box>
        <Box textAlign="center" minW="48mm"><Text fontSize="11px">Petugas kasir</Text><Box h="16mm" /><Text fontSize="11px" borderTop="1px solid black" pt="1">Nama dan tanda tangan</Text></Box>
      </HStack>
    </PrintDocument>}
  </>;
}
