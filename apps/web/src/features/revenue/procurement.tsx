"use client";

import Link from "next/link";
import { useState } from "react";
import { Badge, Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { ChevronDown, ChevronUp, Search } from "lucide-react";
import { navigationFor, useSession } from "@/components/platform/shell";
import { Feedback, Money, Pagination, Panel, shortID, timeLabel, useDetail } from "@/features/billing/shared";
import { stockQuantity, valuationStatuses } from "./inventory-valuation";
import { paymentMatched, procurementStep, type Delivery } from "./procurement-status";

type Actions = { onSource: (id: string) => void; onEntry: (id: string) => void };
type Page = { items: Delivery[]; has_more: boolean };

function Trace({ row, onSource, onEntry, open }: Actions & { row: Delivery; open: boolean }) {
  const session = useSession();
  const canOpenOrder = session.permissions.includes("supply.procurement.read") &&
    navigationFor(session).some(group => group.items.some(item => item.href === "/supply"));
  const [expanded, setExpanded] = useState(open);
  const asset = row.kind === "asset";
  const step = procurementStep(row);
  const link = (tab: string) => "/revenue/accounting?tab=" + tab + "&receipt=" + row.receipt_id;
  const posting = (source?: string | null, entry?: string | null) => entry
    ? <Button variant="outline" size="xs" onClick={() => onEntry(entry)}>Buku besar · {shortID(entry)}</Button>
    : source && <Button variant="outline" size="xs" onClick={() => onSource(source)}>Buka sumber jurnal</Button>;
  const detailsID = "delivery-" + row.receipt_id;
  return <Box as="article" borderTopWidth="1px" py="4" fontSize="sm" overflowWrap="anywhere">
    <Grid gap="3" alignItems="center" templateColumns={{ base: "minmax(0, 1fr)", md: "minmax(0, 1fr) minmax(0, 1fr) auto" }}>
      <Box>
        <Text fontWeight="semibold">{row.po_number} · {row.receipt_number}</Text>
        <Text>{row.supplier_name} · {row.supplier_code}</Text>
        {row.request_number && <Text color="fg.muted" fontSize="xs">Permintaan {row.request_number} · Pusat biaya {row.center_code}</Text>}
        <Text color="fg.muted" fontSize="xs">{timeLabel(row.occurred_at)} · {row.location_code}</Text>
      </Box>
      <Box>
        <Text fontWeight="medium">{row.item_name} · {row.item_code}</Text>
        <Text>{stockQuantity(row.quantity)} × <Money value={row.unit_price} /> = <Money value={row.amount} /></Text>
        <Text fontSize="xs" color="fg.muted">{asset ? "Aset tetap" : "Persediaan"} · Batch {row.batch_code}{row.serial_number && " · Seri " + row.serial_number}</Text>
      </Box>
      <HStack wrap="wrap" justify={{ base: "start", md: "end" }}>
        <Badge colorPalette={step === "Selesai" ? "green" : "blue"}>{step}</Badge>
        <Button size="xs" variant="outline" aria-expanded={expanded} aria-controls={detailsID} onClick={() => setExpanded(!expanded)}>
          {expanded ? "Tutup" : "Rincian"} {expanded ? <ChevronUp /> : <ChevronDown />}
        </Button>
      </HStack>
    </Grid>
    <Box id={detailsID} hidden={!expanded} bg="bg.subtle" borderRadius="lg" mt="3" p="4">
      <HStack wrap="wrap" justify="space-between">
        <Text fontSize="xs">Penerimaan {row.receipt_id}</Text>
        {canOpenOrder && row.requisition_id && <Button size="xs" variant="outline" asChild>
          <Link prefetch={false} href={"/supply?tab=planning&request=" + row.requisition_id}>Lihat penawaran</Link>
        </Button>}
        {canOpenOrder && <Button size="xs" variant="outline" asChild>
          <Link prefetch={false} href={"/supply?tab=procurement&po=" + row.po_id}>Buka PO</Link>
        </Button>}
      </HStack>
      <Grid gap="4" mt="3" templateColumns={{ base: "minmax(0, 1fr)", lg: "repeat(2, minmax(0, 1fr))" }}>
        <Box>
          <Text fontWeight="semibold">{asset ? "Kartu aset" : "Valuasi persediaan"}</Text>
          <Text>{row.asset_code && row.asset_code + " · "}{valuationStatuses[row.recognition_status]}</Text>
          <HStack mt="2" wrap="wrap">
            <Button size="xs" colorPalette="brand" asChild><Link href={link(asset ? "fixed-assets" : "inventory-valuations")}>
              {asset ? "Buka aset" : "Buka valuasi"}
            </Link></Button>
            {posting(row.receipt_source_id, row.receipt_entry_id)}
          </HStack>
        </Box>
        <Box>
          <Text fontWeight="semibold">Utang pemasok</Text>
          {row.invoice_id ? <>
            <Text>{row.invoice_reference} · <Money value={row.invoice_amount} /> · {row.invoice_status === "approved" ? "Disetujui" : "Menunggu pemeriksaan"}</Text>
            {row.outstanding && <Text>Sisa faktur <Money value={row.outstanding} /></Text>}
          </> : <Text>{row.recognition_status === "approved" ? "Belum ditagihkan" : "Menunggu persetujuan " + (asset ? "aset" : "valuasi")}</Text>}
          {row.recognition_status === "approved" && <HStack mt="2" wrap="wrap">
            <Button size="xs" colorPalette="brand" asChild><Link href={link("supplier-documents")}>
              {row.invoice_id ? "Faktur & pembayaran" : "Buka penerimaan"}
            </Link></Button>
            {posting(row.invoice_source_id, row.invoice_entry_id)}
          </HStack>}
        </Box>
      </Grid>
      {!!row.returns?.length && <Box mt="4" borderTopWidth="1px" pt="3">
        <Text fontWeight="semibold">Retur & nota kredit pada faktur</Text>
        {row.returns.map(r => <HStack key={r.id} mt="3" gap="3" wrap="wrap" justify="space-between">
          <Box>
            <Text>{r.reference} · {stockQuantity(r.quantity)} unit · <Money value={r.amount} /></Text>
            <Text fontSize="xs">{r.status === "submitted" ? "Menunggu pemeriksaan gudang" :
              r.valuation_status !== "approved" ? "Menunggu valuasi retur" :
              !r.credit_reference ? "Menunggu nota kredit" :
              r.credit_reference + (r.credit_status === "approved" ? " · Disetujui" : " · Dalam pemeriksaan")}</Text>
            {r.receipt_id !== row.receipt_id && <Link href={"/revenue/accounting?tab=procurement&receipt=" + r.receipt_id}>
              <Text as="span" textDecoration="underline" fontSize="xs">Dari penerimaan lain pada faktur ini</Text>
            </Link>}
          </Box>
          {r.status === "approved" && <HStack wrap="wrap">
            <Button size="xs" variant="outline" asChild>
              <Link href={"/revenue/accounting?tab=inventory-valuations&receipt=" + r.receipt_id}>Valuasi retur</Link>
            </Button>
            {posting(r.valuation_source_id, r.valuation_entry_id)}
            {r.valuation_status === "approved" && <Button size="xs" colorPalette="brand" asChild>
              <Link href={"/revenue/accounting?tab=supplier-documents&receipt=" + r.receipt_id}>Nota kredit</Link>
            </Button>}
            {posting(r.credit_source_id, r.credit_entry_id)}
          </HStack>}
        </HStack>)}
      </Box>}
      {row.invoice_id && <Box mt="4" borderTopWidth="1px" pt="3">
        <Text fontWeight="semibold">Pembayaran & rekonsiliasi</Text>
        <Text color="fg.muted" fontSize="xs">Nilai faktur dan pembayaran mencakup seluruh penerimaan pada faktur tersebut.</Text>
        {!row.payments.length && <Text mt="2">Belum ada pembayaran aktif.</Text>}
        {row.payments.map(p => <HStack key={p.id} mt="3" gap="3" wrap="wrap" justify="space-between">
          <Box>
            <Text>{p.reference} · {p.account_code} · <Money value={p.amount} /></Text>
            <Text fontSize="xs">{p.status === "submitted" ? "Menunggu pemeriksaan" : !paymentMatched(p) ? "Periksa kembali bukti" :
              p.method === "bank" ? "Cocok dengan mutasi keluar" : "Bukti kas disetujui"}</Text>
          </Box>
          <HStack wrap="wrap">
            <Button size="xs" variant="outline" asChild>
              <Link href={"/revenue/cash-bank?account=" + p.cash_account_id + (p.statement_id ? "&statement=" + p.statement_id : "")}>
                {p.statement_id ? "Periksa mutasi bank" : "Periksa kas"}
              </Link>
            </Button>
            {posting(p.source_id, p.entry_id)}
          </HStack>
        </HStack>)}
      </Box>}
    </Box>
  </Box>;
}

export function Procurement({ receiptID, ...actions }: Actions & { receiptID?: string }) {
  const [query, setQuery] = useState("");
  const [offset, setOffset] = useState(0);
  const [revision, setRevision] = useState(0);
  const params = new URLSearchParams({ q: query, offset: String(offset), limit: "20" });
  if (receiptID) params.set("receipt_id", receiptID);
  const list = useDetail<Page>("finance/procurement?" + params, revision);
  const rows = list.data?.items ?? [];
  return <Panel title="Jejak pengadaan">
    <Text color="fg.muted" mb="4" fontSize="sm">
      Telusuri setiap penerimaan PO sampai buku besar. Pencocokan bank mengikuti bukti mutasi yang telah diperiksa di Aluraya.
    </Text>
    <form onSubmit={event => {
      event.preventDefault();
      setQuery(String(new FormData(event.currentTarget).get("q") ?? "").trim());
      setOffset(0); setRevision(n => n + 1);
    }}>
      <HStack align="end" wrap="wrap" mb="4">
        {receiptID ? <Button variant="outline" size="sm" asChild><Link href="/revenue/accounting?tab=procurement">Semua penerimaan</Link></Button> :
          <Field.Root flex="1" minW="170px">
            <Field.Label>Cari PO, permintaan, pusat biaya, retur, penerimaan, pemasok, barang atau seri</Field.Label>
            <Input name="q" type="search" maxLength={120} size="sm" placeholder="Cari dokumen pengadaan" />
          </Field.Root>}
        <Button type="submit" size="sm" colorPalette="brand" loading={list.loading}><Search />{receiptID ? "Perbarui" : "Cari"}</Button>
      </HStack>
    </form>
    <Feedback error={list.error} />
    {!list.loading && !list.error && !rows.length && <Text fontSize="sm">Tidak ada penerimaan PO yang sesuai di fasilitas ini.</Text>}
    {rows.map(row => <Trace key={row.receipt_id} row={row} open={!!receiptID} {...actions} />)}
    {!receiptID && (offset > 0 || list.data?.has_more) && <Pagination count={rows.length} offset={offset} hasMore={list.data?.has_more} loading={list.loading} change={setOffset} />}
  </Panel>;
}
