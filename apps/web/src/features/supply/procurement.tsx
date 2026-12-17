"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Box, Button, Field, Flex, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { ArrowLeft, ArrowRight, Plus, RefreshCw } from "lucide-react";
import { navigationFor, Notice, useSession } from "@/components/platform/shell";
import { formatIDR } from "@/features/revenue/decimal";
import { destinations, qty, orderActions, orderID, orderStatuses, procurementAccess, type PurchaseLine, type PurchaseOrder, type Supplier } from "./purchase";
import { PurchaseReturns } from "./purchase-returns";
import { DecisionForm, OrderForm, ReceiptForm, SupplierForm } from "./purchase-forms";
import { Datum, Feedback, gridColumns, Pagination, Panel, Select, timeLabel, useList, useMutation } from "./shared";

type Screen =
  | { kind: "orders" | "suppliers" | "new-supplier" }
  | { kind: "new-order"; supplier: Supplier }
  | { kind: "detail"; id: string }
  | { kind: "approve" | "cancel"; order: PurchaseOrder }
  | { kind: "receive"; order: PurchaseOrder; line: PurchaseLine };
type Navigate = (screen: Screen) => void;
const summaryCols = { base: "1fr", md: "repeat(2,minmax(0,1fr))", xl: "repeat(4,minmax(0,1fr))" };
type RequestLink = { openRequest: (id: string) => void };

function OrderStatus({ order }: { order: PurchaseOrder }) {
  const status = order.status;
  return <Text fontSize="xs" fontWeight="600" borderRadius="full" px="3" py="1"
    bg={status === "submitted" ? "#FEF3E2" : status === "received" ? "#E8F5EC" : status === "cancelled" ? "bg.muted" : "brand.50"}
    color={status === "submitted" ? "#B45309" : status === "received" ? "#157A3A" : status === "cancelled" ? "fg.muted" : "brand.700"}>
    {status === "cancelled" && order.receipts?.length ? "Sisa dibatalkan" : orderStatuses[status] ?? "Periksa status"}
  </Text>;
}

function PurchaseSummary({ order }: { order: PurchaseOrder }) {
  return <Box minW="0" flex="1">
    <HStack flexWrap="wrap" mb="2">
      <Text fontWeight="600">{order.po_number}</Text><OrderStatus order={order} />
      {!!order.pending_returns && <Text fontSize="xs" fontWeight="600" color="#92400E">{order.pending_returns} retur perlu diperiksa</Text>}
    </HStack>
    <Text fontSize="sm">{order.supplier_code} · {order.supplier_name}</Text>
    {order.request_number && <Text fontSize="xs" mt="1" color="brand.700">Permintaan {order.request_number} · {order.center_code}{order.destination_code && " · Tujuan " + order.destination_code}</Text>}
    <Text fontSize="xs" color="fg.muted" mt="1">
      {timeLabel(order.created_at)} · {order.lines.length} barang · {order.receipts?.length ?? 0} penerimaan
    </Text>
  </Box>;
}

function OrderLines({ order, receive }: { order: PurchaseOrder; receive?: (line: PurchaseLine) => void }) {
  return <>
    <Flex justify="space-between" align="start" gap="3" flexWrap="wrap">
      <PurchaseSummary order={order} />
      <Datum label="Nilai pesanan awal" value={formatIDR(order.total)} />
    </Flex>
    <Grid mt="4" templateColumns={gridColumns} gap="4">
      <Datum label="Bukti PO" value={order.evidence_ref} />
      {order.approved_at && <Datum label={"Disetujui · " + timeLabel(order.approved_at)} value={order.approval_reason} />}
      {order.cancelled_at && <Datum label={"Dibatalkan · " + timeLabel(order.cancelled_at)} value={order.cancellation_reason} />}
    </Grid>
    {order.lines.map(line => <Box key={line.id} borderTopWidth="1px" mt="4" pt="4">
      <Flex justify="space-between" gap="3" align="center" flexWrap="wrap" mb="2">
        <Text fontWeight="600" fontSize="sm">{line.item_code} · {line.item_name} · {destinations[line.kind]}</Text>
        {receive && /[1-9]/.test(line.remaining) && <Button size="sm" variant="outline" colorPalette="brand"
          aria-label={"Terima barang " + line.item_code} onClick={() => receive(line)}>Terima barang</Button>}
      </Flex>
      <Grid templateColumns={summaryCols} gap="3">
        <Datum label="Dipesan × harga satuan" value={qty(line.quantity) + " " + line.base_unit + " × " + formatIDR(line.unit_price)} />
        <Datum label="Jumlah diterima" value={qty(line.received) + " " + line.base_unit} />
        <Datum label={order.status === "cancelled" ? "Dibatalkan" : "Sisa pesanan"} value={qty(order.status === "cancelled" ? line.cancelled : line.remaining) + " " + line.base_unit} />
        <Datum label="Nilai pesanan" value={formatIDR(line.amount)} />
      </Grid>
    </Box>)}
  </>;
}

function Receipts({ order }: { order: PurchaseOrder }) {
  const finance = navigationFor(useSession()).some(section => section.items.some(item => item.href === "/revenue/accounting"));
  if (!order.receipts?.length) return null;
  return <Panel title="Riwayat penerimaan">
    {order.receipts.map(row => <Box key={row.receipt_id} py="4" borderTopWidth="1px">
      <HStack justify="space-between" flexWrap="wrap" gap="2" mb="4">
        <Box>
          <Text fontWeight="600" fontSize="sm">{row.receipt_number} · {row.item_code} · {destinations[row.kind]}</Text>
          <Text color="fg.muted" fontSize="xs">{timeLabel(row.occurred_at)}</Text>
        </Box>
        {finance && orderID(row.receipt_id) && <Button asChild variant="outline" colorPalette="brand" size="sm">
          <Link prefetch={false} href={"/revenue/accounting?tab=procurement&receipt=" + row.receipt_id}>Lacak di Akuntansi <ArrowRight /></Link>
        </Button>}
      </HStack>
      <Grid gap="3" templateColumns={summaryCols}>
        <Datum label="Batch / serial" value={row.batch_code + (row.serial_number ? " · " + row.serial_number : "")} />
        <Datum label="Lokasi" value={row.location_code} />
        <Datum label="Jumlah diterima" value={qty(row.quantity) + " " + (order.lines.find(line => line.id === row.line_id)?.base_unit ?? "")} />
        <Datum label="Nilai penerimaan" value={formatIDR(row.amount)} />
        <Datum label="Bukti penerimaan" value={row.evidence_ref} />
        <Box gridColumn={{ xl: "span 2" }}><Datum label={row.kind === "inventory" ? "ID mutasi stok" : "ID penerimaan aset"} value={row.receipt_id} /></Box>
      </Grid>
    </Box>)}
  </Panel>;
}

function OrderDetail({ id, navigate, openRequest }: { id: string; navigate: Navigate } & RequestLink) {
  const { permissions } = useSession();
  const list = useList<PurchaseOrder>("purchase-orders", "&id=" + encodeURIComponent(id));
  const order = list.items.find(row => row.id === id);
  if (list.loading) return <Text role="status">Memuat rincian PO…</Text>;
  if (list.error || !order) return <Notice error>{list.error || "Pesanan tidak ditemukan pada fasilitas ini."}</Notice>;
  const actions = orderActions(order, permissions);
  const requestID = orderID(order.requisition_id ?? null);
  return <>
    <Panel>
      <OrderLines order={order} receive={actions.receive ? line => navigate({ kind: "receive", order, line }) : undefined} />
      {requestID && <Button size="sm" mt="4" variant="outline" onClick={() => openRequest(requestID)}>Lihat permintaan &amp; penawaran <ArrowRight /></Button>}
      {order.mine && order.status === "submitted" && <Text mt="4" fontSize="sm" color="fg.muted">Menunggu persetujuan petugas lain.</Text>}
      {(actions.approve || actions.cancel) && <HStack flexWrap="wrap" mt="5">
        {actions.approve && <Button size="sm" colorPalette="brand" onClick={() => navigate({ kind: "approve", order })}>Setujui PO</Button>}
        {actions.cancel && <Button size="sm" colorPalette="red" variant="outline" onClick={() => navigate({ kind: "cancel", order })}>{order.status === "partial" ? "Batalkan sisa PO" : "Batalkan PO"}</Button>}
      </HStack>}
    </Panel>
    <Receipts order={order} />
    {order.receipts.some(row => row.kind === "inventory") && <PurchaseReturns order={order} refresh={list.reload} />}
  </>;
}

function Results({ suppliers, filters, navigate, canWrite }: { suppliers: boolean; filters: string; navigate: Navigate; canWrite: boolean }) {
  const list = useList<Supplier | PurchaseOrder>(suppliers ? "suppliers" : "purchase-orders", filters);
  if (list.loading) return <Text role="status" fontSize="sm">Memuat {suppliers ? "pemasok" : "pesanan"}…</Text>;
  if (list.error) return <Feedback error={list.error} />;
  return <>
    {list.items.map(row => <Flex align="center" justify="space-between" flexWrap="wrap" gap="4" borderTopWidth="1px" key={row.id} py="4">
      {"po_number" in row ? <>
        <PurchaseSummary order={row} />
        <Text fontSize="sm" fontWeight="600">{formatIDR(row.total)}</Text>
        <Button size="sm" variant="outline" onClick={() => navigate({ kind: "detail", id: row.id })}>Rincian PO <ArrowRight /></Button>
      </> : <>
        <Box minW="0" flex="1">
          <Text fontWeight="600" fontSize="sm">{row.code} · {row.name}</Text>
          <Text fontSize="xs" color="fg.muted" mt="1">{timeLabel(row.created_at)} · {row.evidence_ref}</Text>
        </Box>
        {canWrite && <Button size="sm" colorPalette="brand" variant="outline" onClick={() => navigate({ kind: "new-order", supplier: row })}>Buat PO <ArrowRight /></Button>}
      </>}
    </Flex>)}
    {!list.items.length && <Text color="fg.muted" fontSize="sm" py="5">{suppliers ? "Tidak ada pemasok pada daftar ini." : "Tidak ada pesanan pada daftar ini."}</Text>}
    {(list.offset > 0 || list.items.length === 20) && <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />}
  </>;
}

function Directory({ suppliers, navigate }: { suppliers: boolean; navigate: Navigate }) {
  const canWrite = procurementAccess(useSession().permissions).write;
  const [query, setQuery] = useState(""), [status, setStatus] = useState("");
  const [revision, setRevision] = useState(0);
  const filters = "&q=" + encodeURIComponent(query.trim()) + (status ? "&status=" + status : "");
  return <Panel>
    <Flex gap="4" align="center" justify="space-between" flexWrap="wrap" mb="5">
      <Box>
        <Text as="h2" fontSize="lg" fontWeight="600">{suppliers ? "Pemasok" : "Pesanan pembelian"}</Text>
        <Text color="fg.muted" fontSize="sm" mt="1">{suppliers ? canWrite ? "Pilih pemasok untuk membuat PO." : "Daftar pemasok fasilitas." : "Tinjau PO dan catat barang yang diterima dari pemasok."}</Text>
      </Box>
      <HStack flexWrap="wrap">
        <Button variant="outline" size="sm" onClick={() => navigate({ kind: suppliers ? "orders" : "suppliers" })}>{suppliers ? "Daftar PO" : "Pemasok"}</Button>
        {canWrite && <Button colorPalette="brand" size="sm" onClick={() => navigate({ kind: suppliers ? "new-supplier" : "suppliers" })}>
          <Plus /> {suppliers ? "Tambah pemasok" : "Buat PO"}
        </Button>}
      </HStack>
    </Flex>
    <Flex gap="4" align="end" flexWrap="wrap" mb="5">
      <Field.Root flex="2" minW={{ base: "full", md: "200px" }}>
        <Field.Label>{suppliers ? "Cari kode atau nama pemasok" : "Cari nomor PO atau pemasok"}</Field.Label>
        <Input type="search" maxLength={64} value={query} onChange={event => setQuery(event.target.value)} />
      </Field.Root>
      {!suppliers && <Box flex="1" minW="175px">
        <Select label="Status PO" name="po_status" required={false} value={status} onChange={setStatus}
          options={Object.entries({ ...orderStatuses, pending_returns: "Retur perlu diperiksa" }).map(([value, label]) => ({ value, label }))} />
      </Box>}
      <Button variant="outline" size="sm" onClick={() => setRevision(revision + 1)}><RefreshCw /> Muat ulang</Button>
    </Flex>
    <Results key={filters + ":" + revision} filters={filters} suppliers={suppliers} navigate={navigate} canWrite={canWrite} />
  </Panel>;
}

export function Procurement({ initialOrder, refresh, openRequest }: { initialOrder: string; refresh: () => void } & RequestLink) {
  const [screen, setScreen] = useState<Screen>(initialOrder ? { kind: "detail", id: initialOrder } : { kind: "orders" });
  const [revision, setRevision] = useState(0);
  const command = useMutation(refresh);
  const container = useRef<HTMLDivElement>(null);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) { first.current = false; return; }
    const current = container.current;
    current?.focus({ preventScroll: true });
    current?.scrollIntoView({ block: "start" });
  }, [screen]);
  function navigate(next: Screen) {
    command.clear();
    setScreen(next);
  }
  function saved(row: PurchaseOrder) { setScreen({ kind: "detail", id: row.id }); }
  return <Box ref={container} tabIndex={-1} scrollMarginTop="24" overflowWrap="anywhere">
    <Feedback error="" message={command.message} />
    {(screen.kind === "orders" || screen.kind === "suppliers") && <Directory key={screen.kind} suppliers={screen.kind === "suppliers"} navigate={navigate} />}
    {screen.kind === "detail" && <>
      <HStack mb="4" justify="space-between" flexWrap="wrap">
        <Button size="sm" variant="ghost" onClick={() => navigate({ kind: "orders" })}><ArrowLeft /> Daftar PO</Button>
        <Button size="sm" variant="outline" onClick={() => setRevision(revision + 1)}><RefreshCw /> Muat ulang PO</Button>
      </HStack>
      <OrderDetail id={screen.id} key={revision} navigate={navigate} openRequest={openRequest} />
    </>}
    {screen.kind === "new-supplier" && <SupplierForm command={command} cancel={() => navigate({ kind: "suppliers" })} saved={() => setScreen({ kind: "suppliers" })} />}
    {screen.kind === "new-order" && <OrderForm supplier={screen.supplier} command={command} saved={saved} cancel={() => navigate({ kind: "suppliers" })} />}
    {(screen.kind === "approve" || screen.kind === "cancel") && <>
      <Panel><OrderLines order={screen.order} /></Panel>
      <DecisionForm action={screen.kind} order={screen.order} command={command} saved={saved} cancel={() => navigate({ kind: "detail", id: screen.order.id })} />
    </>}
    {screen.kind === "receive" && <ReceiptForm order={screen.order} line={screen.line} command={command} saved={saved} cancel={() => navigate({ kind: "detail", id: screen.order.id })} />}
  </Box>;
}
