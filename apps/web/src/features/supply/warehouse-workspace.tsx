"use client";

import { useState, type ReactNode } from "react";
import Link from "next/link";
import { Badge, Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { ArrowRight, Plus, RefreshCw } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import { Datum, Feedback, gridColumns, jakartaInput, Pagination, Panel, shortID, Status, timeLabel, useList } from "./shared";
import type { Balance } from "./types";
import {
  balanceIssue, belowReservation, controlActions, controlStatus, transferActions, transferStatus,
  type Control, type Transfer, type WarehouseKind,
} from "./warehouse";
import { WarehouseForm, type Edit, actionLabel } from "./warehouse-forms";

const config = {
  transfers: {
    title: "Transfer antarunit", add: "Minta transfer", statuses: transferStatus,
    description: "Permintaan belum memindahkan stok. Petugas lain memeriksa dan mengirim. Saldo tujuan bertambah saat penerimaan dikonfirmasi.",
  },
  counts: {
    title: "Stok opname", add: "Mulai stok opname", statuses: controlStatus,
    description: "Simpan saldo awal pemeriksaan, catat jumlah fisik, lalu minta persetujuan petugas lain. Perubahan saldo di tengah proses mengharuskan penghitungan ulang.",
  },
  disposals: {
    title: "Pemusnahan persediaan", add: "Ajukan pemusnahan",
    statuses: { pending: controlStatus.pending, approved: controlStatus.approved, rejected: controlStatus.rejected, cancelled: controlStatus.cancelled },
    description: "Gunakan berita acara dan bukti saksi untuk barang karantina, recall atau kedaluwarsa. Pengurangan stok menunggu pemeriksaan independen. Untuk obat, gunakan alur Farmasi.",
  },
};

const historyLabels: Record<string, string> = {
  count_cutoff: "Saldo acuan disimpan", count_submitted: "Hasil hitung diajukan", count_approved: "Hasil hitung disetujui",
  count_cancelled: "Opname dibatalkan", count_rejected: "Hasil ditolak", disposal_requested: "Pemusnahan diajukan",
  disposal_approved: "Pemusnahan disetujui", disposal_cancelled: "Pemusnahan dibatalkan", disposal_rejected: "Pemusnahan ditolak",
};

type HistoryEntry = { id: string; version: number; action: string; occurred_at: string; actor_id: string; evidence_ref: string; reason: string };
type Row = Control | Transfer;
type Choose = (edit: Edit) => void;

function Entry({ title, actor, at, reason, evidence }: {
  title: string; actor?: string; at?: string | null; reason?: string; evidence?: string;
}) {
  return <Box minW="0" borderLeftWidth="2px" borderColor="brand.200" pl="3" my="3" overflowWrap="anywhere">
    <Text fontSize="sm" fontWeight="semibold">{title}</Text>
    <Text color="fg.muted" fontSize="xs">{timeLabel(at)} · Petugas {shortID(actor)}</Text>
    <Text fontSize="sm" mt="1">{reason}</Text>
    <Text fontSize="xs">Bukti · {evidence}</Text>
  </Box>;
}

function ControlHistory({ resource }: { resource: string }) {
  const list = useList<HistoryEntry>(resource);
  if (list.error) return <Notice error>{list.error}</Notice>;
  if (list.loading) return <Text fontSize="sm" role="status">Memuat riwayat…</Text>;
  return <>
    {list.items.map(entry => <Entry key={entry.id} title={"Versi " + entry.version + " · " + (historyLabels[entry.action] ?? entry.action)}
      actor={entry.actor_id} at={entry.occurred_at} reason={entry.reason} evidence={entry.evidence_ref} />)}
    {list.items.length === 0 && <Text fontSize="sm">Riwayat belum tersedia.</Text>}
  </>;
}

function History({ row, kind }: { row: Row; kind: WarehouseKind }) {
  const [open, setOpen] = useState(false);
  const finance = useSession().permissions.includes("finance.read");
  return <Box mt="3">
    <HStack flexWrap="wrap">
      <Button size="xs" variant="outline" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Tutup riwayat" : "Riwayat & bukti"}</Button>
      <Button size="xs" variant="outline" asChild>
        <Link href={"/supply?tab=ledger&batch=" + row.batch_id}>Ledger batch</Link>
      </Button>
      {"movement_id" in row && row.status === "approved" && row.movement_id && finance &&
        <Button size="xs" variant="outline" asChild>
          <Link href={"/revenue/accounting?tab=inventory-valuations&movement=" + row.movement_id}>Valuasi & jurnal</Link>
        </Button>}
    </HStack>
    {open && ("source_key" in row ? <>
      <Entry title="Permintaan" actor={row.requested_by} at={row.created_at} reason={row.reason} evidence={row.evidence_ref} />
      {row.dispatched_at && <Entry title="Pengiriman" actor={row.dispatched_by} at={row.dispatched_at} reason={row.dispatch_reason} evidence={row.dispatch_evidence_ref} />}
      {row.closed_at && <Entry title={transferStatus[row.status]} actor={row.closed_by} at={row.closed_at} reason={row.close_reason} evidence={row.close_evidence_ref} />}
      <Grid templateColumns={gridColumns} gap="3">
        <Datum label="Mutasi keluar" value={row.out_movement_id} />
        <Datum label="Mutasi masuk" value={row.in_movement_id} />
      </Grid>
    </> : <ControlHistory resource={kind + "/" + row.id + "/history"} />)}
  </Box>;
}

function Actions({ row, kind, choose }: { row: Row; kind: WarehouseKind; choose: Choose }) {
  const { user, permissions } = useSession();
  return <><HStack flexWrap="wrap" gap="2">
    {"source_key" in row
      ? transferActions(row, permissions, user.id).map(action =>
        <Button key={action} size="sm" colorPalette="brand" variant={action === "reject" || action === "return" ? "outline" : "solid"}
          onClick={() => choose({ type: "transfer", row, action })}>{actionLabel[action]}</Button>)
      : controlActions(row, permissions, user.id).map(action =>
        <Button key={action} size="sm" colorPalette="brand" variant={action === "reject" || action === "cancel" ? "outline" : "solid"}
          onClick={() => choose({ type: "control", row, action })}>{actionLabel[action]}</Button>)}
  </HStack><History row={row} kind={kind} /></>;
}

function RowDetails({ row }: { row: Row }) {
  const status = "source_key" in row ? transferStatus[row.status] : controlStatus[row.status];
  return <Box minW="0" fontSize="sm" overflowWrap="anywhere" mb="3">
    <HStack align="start" justify="space-between" flexWrap="wrap" gap="3" mb="3">
      <Box>
        <Text fontWeight="semibold">{row.item_code} · {row.item_name}</Text>
        <Text fontSize="xs" color="fg.muted">Batch {row.batch_code}{row.serial_number && " · Seri " + row.serial_number} · {timeLabel(row.created_at)}</Text>
      </Box>
      <Badge colorPalette={["pending", "in_transit", "cutoff", "requested"].includes(row.status) ? "orange" : "gray"}>{status}</Badge>
    </HStack>
    {"source_key" in row ? <>
      <Grid templateColumns={gridColumns} gap="3" mb="2">
        <Datum label="Nomor permintaan" value={row.source_key} />
        <Box><Text color="fg.muted" fontSize="10px" mb="1">Asal dan tujuan</Text>
          <HStack flexWrap="wrap">{row.from_code} <ArrowRight size={14} /> {row.to_code}</HStack>
        </Box>
        <Datum label="Jumlah" value={row.base_quantity + " " + row.base_unit} />
      </Grid>
      {row.blocked_reason && <Text fontSize="sm" color="orange.800">{row.blocked_reason}</Text>}
      {row.status === "in_transit" && <Text fontSize="xs" color="fg.muted">Dikirim {timeLabel(row.dispatched_at)}. Stok tujuan belum bertambah.</Text>}
    </> : <>
      <Grid templateColumns={gridColumns} gap="3">
        <Datum label="Lokasi / versi saldo" value={row.location_code + " · v" + row.balance_version} />
        <Datum label="Saldo acuan" value={row.expected_quantity + " " + row.base_unit} />
        {row.reserved_quantity != null && <Datum label="Direservasi" value={row.reserved_quantity + " " + row.base_unit} />}
        {"document_number" in row && row.document_number ? <>
          <Datum label="Jumlah pemusnahan" value={row.base_quantity + " " + row.base_unit} />
          <Datum label="Berita acara" value={row.document_number} />
          <Datum label="Bukti saksi" value={row.witness_ref} />
          <Box><Status value={row.batch_status} /></Box>
        </> : <>
          <Datum label="Hitung fisik" value={row.counted_quantity == null ? "Belum dihitung" : row.counted_quantity + " " + row.base_unit} />
          {row.counted_at && <Datum label="Waktu penghitungan" value={timeLabel(row.counted_at)} />}
          {row.delta != null && <Datum label="Selisih" value={row.delta + " " + row.base_unit} />}
        </>}
        <Datum label="Referensi bukti" value={row.evidence_ref} />
      </Grid>
      {row.status === "pending" && belowReservation(row) && <Text color="orange.800" fontSize="sm" mt="2">
        Hitungan lebih kecil dari reservasi aktif. Periksa sumber reservasi sebelum menghitung ulang.
      </Text>}
      {row.status === "approved" && !row.movement_id && row.delta != null && /^0(?:\.0+)?$/.test(row.delta) &&
        <Text color="fg.muted" fontSize="xs" mt="2">Jumlah sesuai. Tidak ada mutasi koreksi.</Text>}
      {row.stale && ["cutoff", "pending"].includes(row.status) && <Text color="orange.800" fontSize="sm" mt="2">
        Saldo atau batch sudah berubah. Batalkan atau tolak dokumen ini sebelum memulai lagi dengan data terbaru.
      </Text>}
    </>}
  </Box>;
}

function PageRows<T extends { id: string }>({ resource, query, render, empty }: {
  resource: string; query: string; render: (row: T) => ReactNode; empty: string;
}) {
  const list = useList<T>(resource, query);
  if (list.error) return <Notice error>{list.error}</Notice>;
  return <>
    {list.loading ? <Text role="status" fontSize="sm">Memuat data…</Text> :
      list.items.length ? list.items.map(row => <Box key={row.id} as="article" py="4" borderTopWidth="1px">{render(row)}</Box>)
        : <Text fontSize="sm" color="fg.muted" py="4">{empty}</Text>}
    {(list.offset > 0 || list.items.length === 20) &&
      <Pagination offset={list.offset} loading={list.loading} count={list.items.length} change={list.setOffset} />}
  </>;
}

type Props = {
  kind: WarehouseKind; initial: Balance | null; initialID?: string; initialFilter?: string;
  initialBatch?: string; refresh: () => void;
};

export function WarehouseWorkspace({ kind, initial, initialID, initialFilter, initialBatch, refresh }: Props) {
  const { title, add, statuses, description } = config[kind];
  const canWrite = useSession().permissions.includes("supply.write");
  const [selected, setSelected] = useState(initialID ?? "");
  const [batch, setBatch] = useState(initialBatch ?? "");
  const [query, setQuery] = useState("");
  const [term, setTerm] = useState("");
  const [status, setStatus] = useState(initialFilter && Object.hasOwn(statuses, initialFilter) ? initialFilter : "");
  const [revision, setRevision] = useState(0);
  const [picking, setPicking] = useState(false);
  const [message, setMessage] = useState("");
  const [edit, setEdit] = useState<Edit | null>(initial && canWrite ? { type: "create", balance: initial } : null);
  const choose = (value: Edit) => { setMessage(""); setEdit(value); };
  const reset = () => { setTerm(""); setQuery(""); setStatus(""); setSelected(""); setMessage(""); };
  function saved(id: string, result: string) {
    setEdit(null); setPicking(false); reset(); setBatch(""); setSelected(id);
    setMessage(result); refresh();
  }
  if (edit) return <WarehouseForm kind={kind} edit={edit} saved={saved} cancel={() => setEdit(null)}>
    {edit.type !== "create" && <RowDetails row={edit.row} />}
  </WarehouseForm>;
  const filters = selected ? "&id=" + selected : (batch ? "&batch_id=" + batch : "") +
    (picking && kind === "disposals" ? "&control=disposal" : "") + (!picking && status ? "&status=" + status : "") +
    (query ? "&q=" + encodeURIComponent(query) : "");
  const key = String(revision) + ":" + filters;
  const togglePicker = () => { reset(); setPicking(!picking); };
  return <>
    <Feedback message={message} error="" />
    <Panel title={picking ? "Pilih saldo untuk " + title.toLowerCase() : title}>
      <HStack justify="space-between" align="start" gap="4" flexWrap="wrap" mb="4">
        <Text color="fg.muted" fontSize="sm" maxW="68ch">{description}</Text>
        {canWrite && <Button size="sm" colorPalette="brand" variant={picking ? "outline" : "solid"} onClick={togglePicker}>
          {!picking && <Plus />}{picking ? "Kembali ke daftar" : add}
        </Button>}
      </HStack>
      {!picking && !selected && <HStack mb="4" flexWrap="wrap">
        {[["", "Semua"], ...Object.entries(statuses)].map(([value, label]) =>
          <Button key={value} size="xs" colorPalette="brand" aria-pressed={status === value}
            variant={status === value ? "solid" : "outline"} onClick={() => setStatus(value)}>{label}</Button>)}
      </HStack>}
      <HStack mb="4" align="end" flexWrap="wrap">
        {selected ? <Button size="sm" variant="outline" onClick={reset}>Semua dokumen</Button> : <>
          <Field.Root flex="1 1 220px" maxW="420px"><Field.Label>Cari {kind === "transfers" && !picking ? "nomor permintaan, item atau batch" : "item, batch atau lokasi"}</Field.Label>
            <Input value={term} maxLength={100} onChange={event => setTerm(event.target.value)}
              onKeyDown={event => { if (event.key === "Enter") setQuery(term.trim()); }} />
          </Field.Root>
          <Button size="sm" variant="outline" onClick={() => setQuery(term.trim())}>Cari</Button>
          {batch && <Button size="sm" variant="outline" onClick={() => setBatch("")}>Lepas filter batch {shortID(batch)}</Button>}
        </>}
        <Button size="sm" variant="ghost" onClick={() => setRevision(revision + 1)}><RefreshCw /> Muat ulang</Button>
      </HStack>
      {picking ? <PageRows<Balance> key={"pick" + key} resource="balances" query={filters}
        empty="Tidak ada saldo yang sesuai. Periksa filter atau gunakan halaman sebelumnya." render={balance => {
          const issue = balanceIssue(kind, balance, jakartaInput().slice(0, 10));
          return <HStack align="start" justify="space-between" flexWrap="wrap" fontSize="sm">
            <Box minW="0" overflowWrap="anywhere">
              <Text fontWeight="semibold">{balance.item_code} · {balance.item_name}</Text>
              <Text>{balance.batch_code} · {balance.location_code} {balance.serial_number && "· " + balance.serial_number}</Text>
              <Text fontSize="xs" color="fg.muted">Fisik {balance.on_hand} · Reservasi {balance.reserved} · Tersedia {balance.available} {balance.base_unit}</Text>
              {issue && <Text fontSize="xs" color="orange.800">{issue}</Text>}
            </Box>
            <Button size="sm" variant="outline" disabled={!!issue} aria-label={"Pilih " + balance.batch_code + " di " + balance.location_code}
              onClick={() => choose({ type: "create", balance })}>Pilih</Button>
          </HStack>;
        }} /> :
        <PageRows<Row> key={key} resource={kind} query={filters} empty={selected ? "Dokumen tidak ditemukan di fasilitas ini." : "Tidak ada dokumen pada halaman atau filter ini."}
          render={row => <><RowDetails row={row} /><Actions row={row} kind={kind} choose={choose} /></>} />}
    </Panel>
  </>;
}
