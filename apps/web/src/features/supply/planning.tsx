"use client";

import { useEffect, useRef, useState } from "react";
import { Box, Button, Field, Flex, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { ArrowLeft, ArrowRight, Check, Plus, RefreshCw } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import { formatIDR } from "@/features/revenue/decimal";
import {
  compareQuotes, destinations, orderID, procurementAccess, qty, requestActions, requestStatuses,
  type Budget, type Requisition,
} from "./purchase";
import { ActionForm, BudgetForm, RequestForm, type PlanAction } from "./planning-forms";
import { Datum, Feedback, gridColumns, jakartaInput, Pagination, Panel, timeLabel, useList, useMutation } from "./shared";

type Directory = "budgets" | "requests";
type Screen =
  | { kind: Directory | "new-budget" }
  | { kind: "new-request"; budget: Budget }
  | { kind: "detail"; id: string }
  | PlanAction;
type Navigate = (screen: Screen) => void;
type OrderLink = { openOrder: (id: string) => void };
const yearWIB = () => Number(jakartaInput().slice(0, 4));
const center = (row: Budget | Requisition) => row.center_code + " · " + row.center_name + " · " + row.year;

function BudgetRow({ budget, navigate }: { budget: Budget; navigate: Navigate }) {
  const canWrite = procurementAccess(useSession().permissions).write;
  const current = budget.year === yearWIB();
  const available = /[1-9]/.test(budget.available);
  return <Box borderTopWidth="1px" py="5">
    <Flex justify="space-between" align="center" gap="4" flexWrap="wrap">
      <Box>
        <Text fontWeight="600">{center(budget)}</Text>
        <Text color="fg.muted" fontSize="xs" mt="1">Pagu {formatIDR(budget.ceiling)} · {budget.evidence_ref}</Text>
      </Box>
      {!current || !available
        ? <Text fontSize="sm" color="fg.muted">{current ? "Pagu habis" : "Di luar tahun berjalan"}</Text>
        : canWrite && <Button size="sm" variant="outline" colorPalette="brand" onClick={() => navigate({ kind: "new-request", budget })}>
          <Plus /> Buat permintaan
        </Button>}
    </Flex>
    <Grid mt="4" alignItems="center" gap="3" templateColumns={{ base: "repeat(2,minmax(0,1fr))", lg: "repeat(4,minmax(0,1fr))" }}>
      <Datum label="Dicadangkan" value={formatIDR(budget.reserved)} />
      <Datum label="Komitmen PO" value={formatIDR(budget.committed)} />
      <Datum label="Barang diterima" value={formatIDR(budget.received)} />
      <Box py="2" px="3" bg="brand.50" color="brand.700" borderRadius="lg">
        <Text fontSize="xs">Tersedia</Text>
        <Text fontSize="sm" fontWeight="600">{formatIDR(budget.available)}</Text>
      </Box>
    </Grid>
  </Box>;
}

function RequestSummary({ row }: { row: Requisition }) {
  return <Box minW="min(100%, 240px)" flex="1">
    <HStack flexWrap="wrap" mb="2">
      <Text fontWeight="600">{row.request_number}</Text>
      {row.destination_code && <Text color="brand.700" fontSize="xs">Stok minimum · Tujuan {row.destination_code}</Text>}
      <Text fontSize="xs" fontWeight="600" px="3" py="1" borderRadius="full"
        bg={row.status === "submitted" ? "#FEF3E2" : "brand.50"}
        color={row.status === "submitted" ? "#91400B" : "brand.700"}>
        {requestStatuses[row.status] ?? "Periksa status"}
      </Text>
    </HStack>
    <Text fontSize="sm">{row.item_code} · {row.item_name} · {qty(row.quantity)} {row.base_unit}</Text>
    <Text fontSize="xs" color="fg.muted" mt="1">{center(row)} · {timeLabel(row.created_at)}</Text>
  </Box>;
}

function Results({ directory, filter, navigate }: { directory: Directory; filter: string; navigate: Navigate }) {
  const budgets = directory === "budgets";
  const list = useList<Budget | Requisition>(budgets ? "budgets" : "requisitions", "&q=" + encodeURIComponent(filter));
  if (list.loading) return <Text role="status" fontSize="sm">Memuat {budgets ? "anggaran" : "permintaan"}…</Text>;
  if (list.error) return <Feedback error={list.error} />;
  return <>
    {list.items.map(row => "ceiling" in row ? <BudgetRow key={row.id} budget={row} navigate={navigate} /> :
      <Flex key={row.id} borderTopWidth="1px" py="4" align="center" justify="space-between" flexWrap="wrap" gap="4">
        <RequestSummary row={row} />
        <Datum label={"Perkiraan · " + (row.quotes?.length ?? 0) + " penawaran"} value={formatIDR(row.estimated_amount)} />
        <Button size="sm" variant="outline" onClick={() => navigate({ kind: "detail", id: row.id })}>
          Rincian <ArrowRight />
        </Button>
      </Flex>)}
    {!list.items.length && <Text fontSize="sm" py="4" color="fg.muted">
      {filter || list.offset > 0 ? "Tidak ada hasil di halaman ini." : budgets
        ? "Belum ada anggaran. Pemeriksa pengadaan dapat menambahkan pagu untuk pusat biaya."
        : "Belum ada permintaan. Pilih anggaran tahun berjalan untuk membuat permintaan pertama."}
    </Text>}
    {(list.offset > 0 || list.items.length === 20) && <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />}
  </>;
}

function PlanningList({ directory, navigate }: { directory: Directory; navigate: Navigate }) {
  const access = procurementAccess(useSession().permissions);
  const [query, setQuery] = useState("");
  const [revision, setRevision] = useState(0);
  const budgets = directory === "budgets";
  return <Panel>
    <HStack justify="space-between" flexWrap="wrap" mb="5">
      <HStack>
        <Button colorPalette="brand" variant={budgets ? "solid" : "outline"} size="sm" aria-pressed={budgets}
          onClick={() => navigate({ kind: "budgets" })}>Anggaran</Button>
        <Button colorPalette="brand" variant={!budgets ? "solid" : "outline"} size="sm" aria-pressed={!budgets}
          onClick={() => navigate({ kind: "requests" })}>Permintaan</Button>
      </HStack>
      {budgets && access.review && <Button size="sm" variant="outline" onClick={() => navigate({ kind: "new-budget" })}>
        <Plus /> Tambah anggaran
      </Button>}
      {!budgets && access.write && <Button size="sm" variant="outline" onClick={() => navigate({ kind: "budgets" })}>
        Pilih anggaran <ArrowRight />
      </Button>}
    </HStack>
    <Text as="h2" fontWeight="600" fontSize="lg">{budgets ? "Anggaran per pusat biaya" : "Permintaan pembelian"}</Text>
    <Text fontSize="sm" mt="1" color="fg.muted">{budgets
      ? "Permintaan mencadangkan anggaran. Penerimaan barang mengurangi komitmen PO. PO langsung berada di luar anggaran ini."
      : "Bandingkan penawaran dari minimal dua pemasok. Pemeriksa memilih pemasok sebelum PO diajukan."}</Text>
    <Flex gap="4" my="5" align="end" flexWrap="wrap">
      <Field.Root flex="1" minW={{ base: "full", md: "200px" }}>
        <Field.Label>{budgets ? "Cari kode atau nama pusat biaya" : "Cari nomor permintaan, nomor PO, kode pusat biaya atau kode barang"}</Field.Label>
        <Input type="search" maxLength={64} value={query} onChange={event => setQuery(event.target.value)} />
      </Field.Root>
      <Button size="sm" variant="outline" onClick={() => setRevision(revision + 1)}><RefreshCw /> Muat ulang</Button>
    </Flex>
    <Results key={query + ":" + revision} filter={query.trim()} directory={directory} navigate={navigate} />
  </Panel>;
}

function RequestDetail({ id, navigate, openOrder }: { id: string; navigate: Navigate } & OrderLink) {
  const { permissions } = useSession();
  const list = useList<Requisition>("requisitions", "&id=" + encodeURIComponent(id));
  const row = list.items.find(item => item.id === id);
  if (list.loading) return <Text role="status">Memuat rincian permintaan…</Text>;
  if (list.error || !row) return <Notice error>{list.error || "Permintaan tidak ditemukan pada fasilitas ini."}</Notice>;
  const actions = requestActions(row, permissions, yearWIB());
  const quotes = compareQuotes(row);
  const winner = quotes.find(quote => quote.id === row.awarded_quote_id);
  const poID = orderID(row.po_id ?? null);
  return <>
    <Panel>
      <Flex justify="space-between" gap="4" flexWrap="wrap" align="center">
        <RequestSummary row={row} />
        <Datum label="Perkiraan biaya" value={formatIDR(row.estimated_amount)} />
      </Flex>
      <Grid gap="4" templateColumns={gridColumns} mt="5">
        <Datum label="Tujuan" value={destinations[row.kind]} />
        <Datum label="Perkiraan harga satuan" value={formatIDR(row.estimated_price)} />
        <Datum label="Alasan kebutuhan" value={row.reason} />
        {row.decision_reason && <Datum label="Alasan keputusan" value={row.decision_reason} />}
        {winner && row.status !== "declined" && <>
          <Datum label="Pemasok terpilih" value={winner.supplier_name} />
          <Datum label="Nilai terpilih" value={formatIDR(winner.amount)} />
        </>}
      </Grid>
      {row.year !== yearWIB() && !poID && row.status !== "declined" &&
        <Text fontSize="sm" mt="4">Tahun anggaran telah berakhir. Pemeriksa dapat menolak permintaan untuk melepas cadangan.</Text>}
      {(actions.decline || actions.order || poID) && <HStack gap="3" flexWrap="wrap" mt="5">
        {actions.order && winner && <Button size="sm" colorPalette="brand" onClick={() => navigate({ kind: "order", row, quote: winner })}>Ajukan PO</Button>}
        {poID && <Button size="sm" colorPalette="brand" onClick={() => openOrder(poID)}>Buka PO {row.po_number} <ArrowRight /></Button>}
        {actions.decline && <Button size="sm" colorPalette="red" variant="outline" onClick={() => navigate({ kind: "decline", row })}>Tolak permintaan</Button>}
      </HStack>}
    </Panel>
    <Panel>
      <Flex gap="4" justify="space-between" align="center" flexWrap="wrap">
        <Text as="h2" fontSize="lg" fontWeight="600">Perbandingan penawaran · {quotes.length}</Text>
        {actions.quote && <Button size="sm" colorPalette="brand" onClick={() => navigate({ kind: "quotes", row })}><Plus /> Catat penawaran</Button>}
      </Flex>
      {row.status === "submitted" && <Text mt="2" color="fg.muted" fontSize="sm">
        Kumpulkan 2–10 penawaran dari pemasok berbeda. Pengaju permintaan dan pencatat penawaran tidak dapat memilih pemasok.
        {quotes.length >= 2 && quotes.every(q => q.exceeds) && " Semua penawaran melebihi perkiraan biaya."}
      </Text>}
      {quotes.map(quote => <Box key={quote.id} borderTopWidth="1px" pt="4" mt="4">
        <Flex justify="space-between" align="center" flexWrap="wrap" gap="3" mb="3">
          <Box>
            <Text fontWeight="600" fontSize="sm">{quote.supplier_code} · {quote.supplier_name}</Text>
            <Text fontSize="xs" mt="1" color="fg.muted">{timeLabel(quote.created_at)} · {quote.evidence_ref}</Text>
          </Box>
          {winner?.id === quote.id && <HStack fontSize="sm" color="brand.700"><Check size={16} />{row.status === "declined" ? "Pernah dipilih" : "Terpilih"}</HStack>}
          {actions.award && !quote.exceeds && <Button size="sm" variant="outline" colorPalette="brand"
            aria-label={"Pilih pemasok " + quote.supplier_name} onClick={() => navigate({ kind: "award", row, quote })}>Pilih pemasok</Button>}
        </Flex>
        <Grid gap="3" templateColumns={gridColumns}>
          <Datum label="Harga satuan" value={formatIDR(quote.unit_price)} />
          <Datum label="Total penawaran" value={formatIDR(quote.amount)} />
          <Box bg={quote.exceeds ? "#FEF3E2" : "brand.50"} borderRadius="lg" px="3" py="2">
            <Datum label={quote.exceeds ? "Di atas perkiraan, tidak dapat dipilih" : "Sisa dari perkiraan"} value={formatIDR(quote.difference)} />
          </Box>
        </Grid>
      </Box>)}
    </Panel>
  </>;
}

export function Planning({ initialRequest, refresh, openOrder }: { initialRequest: string; refresh: () => void } & OrderLink) {
  const [screen, setScreen] = useState<Screen>(initialRequest ? { kind: "detail", id: initialRequest } : { kind: "budgets" });
  const [revision, setRevision] = useState(0);
  const command = useMutation(refresh);
  const container = useRef<HTMLDivElement>(null);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) { first.current = false; return; }
    container.current?.focus({ preventScroll: true });
    container.current?.scrollIntoView({ block: "start" });
  }, [screen]);
  function navigate(next: Screen) { command.clear(); setScreen(next); }
  return <Box ref={container} tabIndex={-1} scrollMarginTop="24" overflowWrap="anywhere">
    <Feedback error="" message={command.message} />
    {(screen.kind === "budgets" || screen.kind === "requests") &&
      <PlanningList key={screen.kind} directory={screen.kind} navigate={navigate} />}
    {screen.kind === "detail" && <>
      <HStack justify="space-between" flexWrap="wrap" mb="4">
        <Button size="sm" variant="ghost" onClick={() => navigate({ kind: "requests" })}><ArrowLeft /> Daftar permintaan</Button>
        <Button size="sm" variant="outline" onClick={() => setRevision(revision + 1)}><RefreshCw /> Muat ulang</Button>
      </HStack>
      <RequestDetail key={revision} id={screen.id} navigate={navigate} openOrder={openOrder} />
    </>}
    {screen.kind === "new-budget" && <BudgetForm command={command}
      cancel={() => navigate({ kind: "budgets" })} saved={() => setScreen({ kind: "budgets" })} />}
    {screen.kind === "new-request" && <RequestForm command={command} budget={screen.budget}
      cancel={() => navigate({ kind: "budgets" })} saved={id => setScreen({ kind: "detail", id })} />}
    {"row" in screen && <ActionForm command={command} action={screen}
      cancel={() => navigate({ kind: "detail", id: screen.row.id })} saved={() => setScreen({ kind: "detail", id: screen.row.id })} />}
  </Box>;
}
