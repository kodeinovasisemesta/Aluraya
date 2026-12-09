"use client";

import Link from "next/link";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Feedback, Pagination, Panel, timeLabel, useList } from "./shared";

type InvoiceCandidate = { id: string; number: string; status: string };
type PharmacyReturn = {
  return_id: string;
  patient_mrn: string;
  returned_at: string;
  review_state: "unreviewed" | "credit_pending";
  invoices: InvoiceCandidate[];
};

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const invoiceLabels: Record<string, string> = { draft: "Draft", issued: "Diterbitkan", void: "Dibatalkan" };

/** Billing-only operational queue; opening an invoice never creates a credit. */
export function PharmacyReturns({ onReview }: { onReview: () => void }) {
  const list = useList<PharmacyReturn>("revenue/billing/pharmacy-returns");
  return <Panel title="Retur farmasi menunggu keputusan finansial">
    <HStack justify="space-between" gap="3" flexWrap="wrap" mb="4">
      <Text fontSize="sm">Periksa retur dan invoice terkait. Status dapat berubah; cocokkan identitas dan periksa valuasi terbaru sebelum mengajukan kredit.</Text>
      <Button size="sm" variant="outline" loading={list.loading} onClick={list.reload}>Muat ulang retur</Button>
    </HStack>
    <Text fontSize="xs" color="fg.muted" mb="4">Daftar dapat berubah ketika keputusan dicatat, sehingga isi halaman dapat bergeser. Muat ulang untuk melihat kondisi terbaru. Pencarian ini tidak membuat kredit atau refund; pengeluaran uang memerlukan proses tersendiri.</Text>
    <Feedback error={list.error} />
    {list.loading && <Text role="status" fontSize="sm">Memuat retur farmasi…</Text>}
    {!list.loading && !list.error && !list.items.length && <Text fontSize="sm" color="fg.muted">Tidak ada retur yang menunggu pada halaman ini.</Text>}
    {list.items.map(row => <Box key={row.return_id} borderTopWidth="1px" py="4">
      <HStack justify="space-between" gap="3" flexWrap="wrap" align="start">
        <Box minW="0"><Text fontSize="sm" fontWeight="600">No. RM {row.patient_mrn || "Tidak tersedia"}</Text><Text fontSize="xs" color="fg.muted" mt="1">Retur {row.return_id} · {timeLabel(row.returned_at)}</Text></Box>
        <Text fontSize="sm" fontWeight="600">{row.review_state === "credit_pending" ? "Kredit menunggu review" : row.review_state === "unreviewed" ? "Menunggu keputusan finansial" : "Status perlu diperiksa"}</Text>
      </HStack>
      {row.review_state === "credit_pending" && <Box mt="3"><Text fontSize="sm">Pengajuan kredit sedang menunggu keputusan. Periksa review koreksi sebelum tindak lanjut.</Text><Button type="button" size="sm" variant="outline" mt="2" onClick={onReview}>Buka review koreksi</Button></Box>}
      {!row.invoices?.length ? <Text fontSize="sm" color="fg.muted" mt="3">Belum ada invoice terkait. Periksa sumber biaya atau kelompok paket di Billing.</Text> : row.invoices.map(invoice => <Box key={invoice.id} mt="3" p="3" borderWidth="1px" borderRadius="md">
        <Text fontSize="sm" fontWeight="600">{invoice.number || invoice.id}</Text>
        <Text fontSize="xs" color="fg.muted">Status invoice: {invoiceLabels[invoice.status] ?? invoice.status}</Text>
        {invoice.status !== "issued" && <Text fontSize="xs" mt="2">Invoice belum dapat digunakan untuk pengajuan kredit dalam status ini.</Text>}
        {uuid.test(invoice.id) && uuid.test(row.return_id) && <Button asChild size="sm" variant="outline" mt="2"><Link prefetch={false} href={row.review_state === "unreviewed" ? `/billing/invoices/${invoice.id}?return_id=${row.return_id}` : `/billing/invoices/${invoice.id}`}>Buka invoice terkait</Link></Button>}
      </Box>)}
    </Box>)}
    <Pagination offset={list.offset} count={list.items.length} hasMore={list.hasMore} loading={list.loading} change={list.setOffset} />
  </Panel>;
}
