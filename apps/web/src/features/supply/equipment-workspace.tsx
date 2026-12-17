"use client";

import Link from "next/link";
import { useContext, useEffect, useRef, useState } from "react";
import { Badge, Box, Button, Field, Flex, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { ArrowLeft, ArrowRight, CalendarClock, Plus, RefreshCw, Search, ShieldCheck, TriangleAlert, Wrench } from "lucide-react";
import { navigationFor, Notice, useSession } from "@/components/platform/shell";
import {
  actionLabels, allowedActions, equipmentAccess, equipmentStatuses, statusFilters, workLabels,
  type Candidate, type Equipment, type EquipmentEvent,
} from "./equipment";
import { EquipmentForm, type Edit } from "./equipment-forms";
import {
  dateLabel, Datum, Feedback, gridColumns, Pagination, Panel, Select, shortID, SupplyDirty, timeLabel, useList, useMutation,
} from "./shared";

const events = {
  register: "Alat didaftarkan", damage: "Kerusakan dilaporkan", reassign: "Penempatan diubah",
  plan: "Perintah kerja dibuat", reschedule: "Jadwal kerja diubah", start: "Pekerjaan dimulai",
  complete: "Hasil pengujian dicatat", review: "Kelayakan diperiksa",
};

type Directory = "register" | "assets";
type Screen = { kind: Directory } | { kind: "detail"; id?: string; assetID?: string } | { kind: "edit"; edit: Edit };
type Navigate = (screen: Screen) => void;
type OnPage = { navigate: Navigate };

function State({ row }: { row: Equipment }) {
  const restricted = row.status === "available" && !row.available;
  const blocked = restricted || row.status === "damaged" || row.status === "overdue";
  return <HStack wrap="wrap" gap="2">
    <Badge colorPalette={blocked ? "red" : row.status === "available" ? "green" : "orange"}>
      {restricted ? "Layanan diblokir" : equipmentStatuses[row.status] ?? "Periksa kondisi"}
    </Badge>
    {(row.blocked_schedules > 0 || row.blocked_studies > 0) &&
      <Badge colorPalette="red"><TriangleAlert /> Jadwal terdampak</Badge>}
    {row.due_soon && row.status !== "overdue" && <Badge colorPalette="orange"><CalendarClock />Jatuh tempo ≤ 30 hari</Badge>}
  </HStack>;
}

function Summary({ row }: { row: Equipment }) {
  return <Box minW="0">
    <State row={row} />
    <Text mt="2" fontWeight="semibold">{row.code} · {row.name}</Text>
    <Text color="fg.muted" fontSize="xs">Nomor seri {row.serial_number}{row.modality && " · " + row.modality}</Text>
    <Text fontSize="xs" mt="1">{row.available ? "Tersedia saat ini" : "Tidak tersedia untuk layanan"}</Text>
  </Box>;
}

function Row({ row, navigate }: OnPage & { row: Equipment }) {
  return <Grid as="article" alignItems="center" borderTopWidth="1px" gap="4" py="4" fontSize="sm"
    templateColumns={{ base: "minmax(0, 1fr)", md: "minmax(0, 1.3fr) minmax(0, 1fr)", xl: "minmax(0, 1.4fr) minmax(0, 1fr) minmax(0, 1fr) auto" }}>
    <Summary row={row} />
    <Box>
      <Text fontWeight="medium">{row.location_code} · {row.responsible}</Text>
      {row.ticket_number && <Text fontSize="xs">Tiket {row.ticket_number}</Text>}
      {row.work_number && <Text fontSize="xs">{row.work_kind && workLabels[row.work_kind]} · {row.work_number}</Text>}
    </Box>
    <Box fontSize="xs">
      <Text>Pemeliharaan · {dateLabel(row.maintenance_due)}</Text>
      <Text>Kalibrasi · {dateLabel(row.calibration_due)}</Text>
    </Box>
    <Button size="sm" variant="outline" justifySelf={{ base: "start", md: "end" }}
      aria-label={"Rincian alat " + row.code} onClick={() => navigate({ kind: "detail", id: row.id })}>
      Rincian <ArrowRight />
    </Button>
  </Grid>;
}

function Empty({ text }: { text: string }) {
  return <Text fontSize="sm" borderTopWidth="1px" pt="4" color="fg.muted">{text}</Text>;
}

function useRegister(filters: string) {
  const list = useList<Equipment>("equipment", filters);
  const { items, reload } = list;
  // Availability can change when a planned outage starts or a WIB deadline arrives.
  useEffect(() => {
    const now = Date.now();
    const day = 86400000, utcOffset = 7 * 3600000;
    let next = now + day - ((now + utcOffset) % day);
    for (const row of items) {
      if (row.status !== "planned" || !row.starts_at) continue;
      const start = Date.parse(row.starts_at);
      if (start > now && start < next) next = start;
    }
    const timer = window.setTimeout(reload, next - now + 1000);
    return () => window.clearTimeout(timer);
  }, [items, reload]);
  return list;
}

function RegistryRows({ filters, navigate }: OnPage & { filters: string }) {
  const list = useRegister(filters);
  if (list.loading) return <Text fontSize="sm" role="status">Memuat register alat…</Text>;
  if (list.error) return <Notice error>{list.error}</Notice>;
  return <>
    {list.items.map(row => <Row key={row.id} row={row} navigate={navigate} />)}
    {!list.items.length && <Empty text="Tidak ada alat yang sesuai. Periksa pencarian dan filter atau daftarkan alat dari kartu aset tetap." />}
    {(list.offset > 0 || list.items.length === 20) &&
      <Pagination count={list.items.length} offset={list.offset} loading={list.loading} change={list.setOffset} />}
  </>;
}

function AssetRows({ filters, navigate }: OnPage & { filters: string }) {
  const list = useList<Candidate>("equipment-assets", filters);
  if (list.loading) return <Text fontSize="sm" role="status">Memuat kartu aset…</Text>;
  if (list.error) return <Notice error>{list.error}</Notice>;
  return <>
    {list.items.map(asset => <Flex key={asset.asset_id} wrap="wrap" align="center" justify="space-between" gap="3"
      py="4" borderTopWidth="1px" fontSize="sm">
      <Box minW="0">
        <Text fontWeight="semibold">{asset.code} · {asset.name}</Text>
        <Text fontSize="xs">{asset.po_number
          ? asset.po_number + " · " + asset.receipt_number + " · Seri " + asset.serial_number
          : "Saldo awal aset · Lengkapi nomor seri saat pendaftaran"}</Text>
      </Box>
      <Button size="sm" variant="outline" aria-label={"Pilih aset " + asset.code}
        onClick={() => navigate({ kind: "edit", edit: { action: "register", asset } })}>Pilih <ArrowRight /></Button>
    </Flex>)}
    {!list.items.length && <Empty text="Tidak ada kartu yang dapat dipilih. Pastikan kartu aset disetujui Finance dan belum masuk register." />}
    {(list.offset > 0 || list.items.length === 20) &&
      <Pagination count={list.items.length} offset={list.offset} loading={list.loading} change={list.setOffset} />}
  </>;
}

function DirectoryList({ directory, filter, setFilter, query, setQuery, navigate }: OnPage & {
  directory: Directory; filter: string; setFilter: (value: string) => void;
  query: string; setQuery: (value: string) => void;
}) {
  const canRegister = equipmentAccess(useSession().permissions).write;
  const register = directory === "register";
  const [term, setTerm] = useState(register ? query : "");
  const [assetQuery, setAssetQuery] = useState("");
  const [refresh, setRefresh] = useState(0);
  const filters = "&q=" + encodeURIComponent(register ? query : assetQuery) + (register && filter ? "&status=" + filter : "");
  function search() {
    if (register) setQuery(term.trim()); else setAssetQuery(term.trim());
    setRefresh(n => n + 1);
  }
  return <Panel>
    <Flex justify="space-between" align="center" wrap="wrap" gap="3">
      <Text as="h2" fontWeight="semibold" fontSize="lg">{register ? "Register alat" : "Pilih kartu aset tetap"}</Text>
      {register && canRegister && <Button colorPalette="brand" size="sm" onClick={() => navigate({ kind: "assets" })}>
        <Plus /> Daftarkan alat
      </Button>}
    </Flex>
    {register ? <HStack wrap="wrap" mt="4" gap="2">
      {[["", "Semua alat"], ["due", "Jatuh tempo ≤ 30 hari"], ["damaged", "Rusak"], ["review", "Perlu pemeriksaan"]].map(([value, label]) =>
        <Button key={value} size="xs" variant={filter === value ? "solid" : "outline"} colorPalette="brand"
          aria-pressed={filter === value} onClick={() => setFilter(value)}>{label}</Button>)}
    </HStack> : <Text fontSize="sm" mt="2" color="fg.muted">Pilih kartu yang telah disetujui Finance. Satu kartu hanya dapat didaftarkan satu kali.</Text>}
    <Flex wrap="wrap" gap="3" align="end" my="5">
      <Field.Root minW={{ base: "100%", md: "220px" }} flex="1">
        <Field.Label>{register ? "Cari kode, nama alat atau nomor seri" : "Cari kode atau nama aset"}</Field.Label>
        <Input type="search" size="sm" value={term} maxLength={120}
          onChange={e => setTerm(e.target.value)} onKeyDown={e => { if (e.key === "Enter") search(); }} />
      </Field.Root>
      {register && <Box minW="195px" flex="1">
        <Select name="status" label="Status alat" required={false} value={filter} onChange={setFilter}
          options={Object.entries(statusFilters).map(([value, label]) => ({ value, label }))} />
      </Box>}
      <Button size="sm" variant="outline" onClick={search}><Search /> Cari</Button>
      <Button size="sm" variant="ghost" aria-label="Muat ulang daftar" onClick={() => setRefresh(n => n + 1)}><RefreshCw /></Button>
    </Flex>
    {register ? <RegistryRows key={filters + ":" + refresh} filters={filters} navigate={navigate} />
      : <AssetRows key={filters + ":" + refresh} filters={filters} navigate={navigate} />}
  </Panel>;
}

function Details({ row }: { row: Equipment }) {
  return <Panel>
    <Summary row={row} />
    {row.status === "available" && !row.available && <Text mt="2" color="red.700" fontSize="sm">
      Periksa lokasi alat, status batch dan masa berlaku barang sebelum menjadwalkan layanan.
    </Text>}
    {(row.schedule_count > 0 || row.study_count > 0) &&
      <Box mt="4" p="3" borderWidth="1px" rounded="md" fontSize="sm">
        <Text fontWeight="semibold">Layanan berjalan dan mendatang</Text>
        {row.schedule_count > 0 && <Text>Jadwal poli terblokir · {row.blocked_schedules} dari {row.schedule_count}</Text>}
        {row.study_count > 0 && <Text>Pemeriksaan radiologi terblokir · {row.blocked_studies} dari {row.study_count}</Text>}
        {(row.blocked_schedules > 0 || row.blocked_studies > 0) &&
          <Text mt="1" color="red.700">Hubungi unit terkait untuk mengganti alat atau menjadwalkan ulang layanan yang terblokir.</Text>}
      </Box>}
    <Grid mt="5" gap="4" templateColumns={gridColumns}>
      <Datum label="Lokasi" value={row.location_code} />
      <Datum label="Penanggung jawab" value={row.responsible} />
      <Datum label="Terakhir diubah" value={timeLabel(row.updated_at) + " · Versi " + row.version} />
      <Datum label="Jatuh tempo pemeliharaan" value={dateLabel(row.maintenance_due)} />
      <Datum label="Jatuh tempo kalibrasi" value={dateLabel(row.calibration_due)} />
      {row.ticket_number && <Datum label="Tiket kerusakan" value={row.ticket_number} />}
      {row.work_number && <>
        <Datum label={row.work_kind ? workLabels[row.work_kind] : "Perintah kerja"} value={row.work_number} />
        <Datum label="Teknisi" value={row.technician} />
        <Datum label="Jadwal pekerjaan" value={timeLabel(row.starts_at) + " – " + timeLabel(row.ends_at)} />
        {row.started_at && <Datum label="Pekerjaan dimulai" value={timeLabel(row.started_at)} />}
        {row.completed_at && <Datum label="Pekerjaan selesai" value={timeLabel(row.completed_at)} />}
      </>}
      {row.reason && <Datum label="Catatan terakhir" value={row.reason} />}
      <Datum label="Referensi bukti" value={row.evidence_ref} />
      {row.next_due && <Datum label="Usulan jatuh tempo berikutnya" value={dateLabel(row.next_due)} />}
    </Grid>
  </Panel>;
}

function Event({ entry }: { entry: EquipmentEvent }) {
  const outcome = entry.action === "complete" ? (entry.passed ? "Lulus uji" : "Gagal uji")
    : entry.action === "review" ? (entry.approved ? "Disetujui" : "Tidak laik") : "";
  return <Box as="li" py="4" borderTopWidth="1px" fontSize="sm">
    <Flex gap="2" justify="space-between" wrap="wrap" align="center">
      <Text fontWeight="semibold">{events[entry.action] ?? "Perubahan alat"}{outcome && " · " + outcome}</Text>
      <Text color="fg.muted" fontSize="xs">Versi {entry.version} · {timeLabel(entry.created_at)} · Petugas {shortID(entry.actor_id)}</Text>
    </Flex>
    <Text mt="1" fontSize="xs">{entry.location_code} · {entry.responsible}</Text>
    {entry.ticket_number && <Text fontSize="xs">Tiket {entry.ticket_number}</Text>}
    {entry.work_number && <Text fontSize="xs">{entry.work_kind && workLabels[entry.work_kind]} · {entry.work_number} · {entry.technician}</Text>}
    {entry.starts_at && <Text fontSize="xs">Jadwal {timeLabel(entry.starts_at)} – {timeLabel(entry.ends_at)}</Text>}
    {entry.started_at && <Text fontSize="xs">Pengerjaan {timeLabel(entry.started_at)}{entry.completed_at && " – " + timeLabel(entry.completed_at)}</Text>}
    {(entry.action === "register" || entry.action === "review") && <Text fontSize="xs">
      Tenggat pemeliharaan {dateLabel(entry.maintenance_due)} · Kalibrasi {dateLabel(entry.calibration_due)}
    </Text>}
    {entry.reason && <Text mt="2">{entry.reason}</Text>}
    {entry.next_due && entry.action === "complete" && <Text fontSize="xs">Usulan jatuh tempo berikutnya · {dateLabel(entry.next_due)}</Text>}
    <Text color="fg.muted" fontSize="xs">Bukti · {entry.evidence_ref}</Text>
  </Box>;
}

function History({ id }: { id: string }) {
  const list = useList<EquipmentEvent>("equipment/" + id + "/history");
  return <Panel title="Riwayat alat">
    {list.loading ? <Text role="status" fontSize="sm">Memuat riwayat…</Text> : list.error ? <Notice error>{list.error}</Notice> :
      <Box as="ol" listStyleType="none">{list.items.map(entry => <Event key={entry.version} entry={entry} />)}</Box>}
    {(list.offset > 0 || list.items.length === 20) &&
      <Pagination count={list.items.length} offset={list.offset} loading={list.loading} change={list.setOffset} />}
  </Panel>;
}

function Detail({ id, assetID, navigate }: OnPage & { id?: string; assetID?: string }) {
  const session = useSession();
  const list = useRegister(id ? "&id=" + id : "&asset_id=" + assetID);
  const row = list.items.find(item => id ? item.id === id : item.asset_id === assetID);
  if (list.loading) return <Text role="status">Memuat rincian alat…</Text>;
  if (list.error) return <Notice error>{list.error}</Notice>;
  if (!row) {
    if (!id && assetID && equipmentAccess(session.permissions).write) {
      return <Panel title="Kartu aset belum terdaftar"><AssetRows filters={"&asset_id=" + assetID} navigate={navigate} /></Panel>;
    }
    return <Notice>Alat tidak ditemukan di register fasilitas ini.</Notice>;
  }
  const actions = allowedActions(row, session.permissions);
  const menu = navigationFor(session);
  const canOpen = (href: string) => menu.some(section => section.items.some(item => item.href === href));
  return <>
    <Details row={row} />
    {row.status === "review" && !actions.includes("review") &&
      <Text fontSize="sm" color="fg.muted" mb="4">Menunggu pemeriksaan petugas lain yang berwenang.</Text>}
    {row.status === "planned" && equipmentAccess(session.permissions).write && !actions.includes("start") && row.starts_at &&
      <Text fontSize="sm" color="fg.muted" mb="4">Teknisi dapat memulai pekerjaan pada {timeLabel(row.starts_at)}.</Text>}
    <HStack wrap="wrap" gap="3" mb="5">
      {actions.map(action => <Button key={action} size="sm"
        colorPalette={action === "damage" ? "red" : "brand"}
        variant={["damage", "reassign", "reschedule"].includes(action) ? "outline" : "solid"}
        onClick={() => navigate({ kind: "edit", edit: { action, row } })}>
        {action === "damage" ? <TriangleAlert /> : action === "review" ? <ShieldCheck /> : action === "plan" ? <Wrench /> : null}
        {actionLabels[action]}
      </Button>)}
      {row.blocked_schedules > 0 && session.permissions.includes("frontdesk.schedule.write") && canOpen("/frontdesk") &&
        <Button asChild size="sm" variant="outline"><Link prefetch={false} href="/frontdesk/schedules?equipment=blocked">
          Semua jadwal poli terkendala alat <ArrowRight />
        </Link></Button>}
      {row.blocked_studies > 0 && canOpen("/diagnostics?kind=radiology") &&
        <Button asChild size="sm" variant="outline"><Link prefetch={false} href="/diagnostics?kind=radiology">
          Daftar kerja radiologi <ArrowRight />
        </Link></Button>}
      {canOpen("/revenue/accounting") && <Button asChild size="sm" variant="outline"><Link prefetch={false}
        href={"/revenue/accounting?tab=fixed-assets&asset=" + row.asset_id}>Kartu aset & penyusutan <ArrowRight /></Link></Button>}
    </HStack>
    <History key={row.version} id={row.id} />
  </>;
}

export function EquipmentWorkspace({ initialID, assetID, initialFilter, refresh }: {
  initialID: string; assetID?: string; initialFilter?: string; refresh: () => void;
}) {
  const [screen, setScreen] = useState<Screen>(initialID || assetID
    ? { kind: "detail", id: initialID, assetID } : { kind: "register" });
  const [filter, setFilter] = useState(initialFilter && Object.hasOwn(statusFilters, initialFilter) ? initialFilter : "");
  const [query, setQuery] = useState("");
  const [version, setVersion] = useState(0);
  const dirty = useContext(SupplyDirty);
  const command = useMutation(refresh);
  const container = useRef<HTMLDivElement>(null);
  const started = useRef(false);
  useEffect(() => {
    if (!started.current) { started.current = true; return; }
    container.current?.focus({ preventScroll: true });
    container.current?.scrollIntoView({ block: "start" });
  }, [screen]);
  function navigate(next: Screen) { command.clear(); dirty(false); setScreen(next); }
  return <Box ref={container} tabIndex={-1} scrollMarginTop="24" overflowWrap="anywhere">
    <Feedback error="" message={command.message} />
    {(screen.kind === "detail" || screen.kind === "assets") && <Flex mb="4" justify="space-between" wrap="wrap" gap="2">
      <Button variant="ghost" size="sm" onClick={() => navigate({ kind: "register" })}><ArrowLeft /> Register alat</Button>
      {screen.kind === "detail" && <Button variant="outline" size="sm" onClick={() => setVersion(n => n + 1)}><RefreshCw /> Muat ulang rincian</Button>}
    </Flex>}
    {screen.kind === "detail" && <Detail key={version} id={screen.id} assetID={screen.assetID} navigate={navigate} />}
    {(screen.kind === "assets" || screen.kind === "register") &&
      <DirectoryList key={screen.kind} directory={screen.kind} filter={filter} setFilter={setFilter}
        query={query} setQuery={setQuery} navigate={navigate} />}
    {screen.kind === "edit" && <>
      {screen.edit.action !== "register" && <Details row={screen.edit.row} />}
      <EquipmentForm edit={screen.edit} command={command} saved={id => setScreen({ kind: "detail", id })}
        cancel={() => navigate(screen.edit.action === "register" ? { kind: "assets" } : { kind: "detail", id: screen.edit.row.id })} />
    </>}
  </Box>;
}
