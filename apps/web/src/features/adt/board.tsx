"use client";

import Link from "next/link";
import { useState } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import {
  Datum,
  Details,
  Feedback,
  Pagination,
  Panel,
  Select,
  timeLabel,
  useDetail,
  useList,
  useMutation,
  useWorkspaceNavigation,
  utcInput
} from "@/features/billing/shared";
import { AcuteStatus, adtBase } from "@/features/episodes/shared";
import { referenceOptions } from "@/features/episodes/references";
import type { Reference } from "@/features/episodes/types";
import { ADTForm, AllocationView, HistoryView } from "./shared";
import { AwaitingPickup } from "./awaiting-pickup";
import {
  bedName,
  unitName,
  type ADTBed,
  type ADTReference,
  type BedDetail,
  type BedSnapshot,
  type BoardRow
} from "./types";

type BedAction = { kind: "register" } | { kind: "status"; bed: ADTBed; status: string };
type Capacity = {
  external_publication_verified?: boolean;
  counts?: Record<string, number>;
  totals?: Record<string, number>;
  [key: string]: unknown;
};
const countLabels: Record<string, string> = {
  total: "Total bed terdaftar",
  total_beds: "Total bed terdaftar",
  ready: "Siap dipakai",
  reserved: "Direservasi",
  occupied: "Terisi",
  blocked: "Diblokir",
  cleaning: "Perlu pembersihan"
};

// ADT's bed references already include their active unit. Staff without
// master.read can filter the board without opening the organization catalog.
function bedUnits(refs: BedSnapshot[], rows: BoardRow[]) {
  const units = new Map<string, Reference>();
  for (const bed of [...refs, ...rows.map(({ item }) => item.bed_snapshot)]) {
    const id = bed?.unit_id ?? bed?.unit?.id;
    if (id && !units.has(id))
      units.set(id, { id, name: bed.unit_name ?? bed.unit?.name, code: bed.unit_code ?? bed.unit?.code });
  }
  return Array.from(units.values());
}

export function BedBoard({ openAllocation }: { openAllocation: (id: string) => void }) {
  const session = useSession(),
    navigation = useWorkspaceNavigation(),
    [unitID, setUnitID] = useState(""),
    [selected, setSelected] = useState(""),
    [revision, setRevision] = useState(0),
    [action, setAction] = useState<BedAction | null>(null);
  const board = useList<BoardRow>(`${adtBase}/board`, unitID ? `&unit_id=${unitID}` : ""),
    detail = useDetail<BedDetail>(`${adtBase}/beds/${selected}`, revision, !!selected);
  const capacity = useDetail<Capacity>(`${adtBase}/capacity${unitID ? `?unit_id=${unitID}` : ""}`, revision);
  const canReadMaster = session.permissions.includes("master.read");
  const units = useDetail<{ items: Reference[] }>("master/organization/units?limit=100", 0, canReadMaster);
  const bedRefs = useDetail<{ items: (ADTReference & BedSnapshot)[] }>(`${adtBase}/references?kind=bed&limit=100`),
    classRefs = useDetail<{ items: ADTReference[] }>(`${adtBase}/references?kind=service_class&limit=100`);
  const command = useMutation(() => {
      setAction(null);
      setRevision(value => value + 1);
      board.reload();
    }, true),
    canWrite = session.permissions.includes("adt.write"),
    canReview = session.permissions.includes("adt.review");
  const counts = capacity.data?.counts ?? capacity.data?.totals ?? capacity.data ?? {};
  function inspect(id: string) {
    if (navigation.canLeave()) {
      navigation.clearDirty();
      setAction(null);
      command.clear();
      setSelected(id);
    }
  }
  async function save(data: Record<string, string>) {
    if (action?.kind === "register")
      await command.run(
        `${adtBase}/beds`,
        {
          bed_id: data.bed_id,
          service_class_id: data.service_class_id,
          reason: data.reason,
          evidence_ref: data.evidence_ref
        },
        "Bed terdaftar dalam keadaan diblokir; pembersihan dan inspeksi kesiapan dicatat terpisah."
      );
    if (action?.kind === "status")
      await command.run(
        `${adtBase}/beds/${action.bed.id}/status`,
        {
          version: action.bed.version,
          status: action.status,
          effective_at: utcInput(data.effective_at),
          reason: data.reason,
          evidence_ref: data.evidence_ref
        },
        "Status bed dicatat dari bukti aktual."
      );
  }
  return (
    <>
      <Panel title="Kapasitas dan kesiapan bed">
        <HStack gap="4" flexWrap="wrap" align="end">
          <Select
            name="board_unit"
            label="Filter unit bed"
            value={unitID}
            onChange={value => {
              board.setOffset(0);
              setUnitID(value);
            }}
            required={false}
            options={referenceOptions(units.data?.items ?? bedUnits(bedRefs.data?.items ?? [], board.items))}
          />
          <Button
            size="sm"
            variant="outline"
            disabled={command.busy}
            onClick={() => {
              if (navigation.canLeave()) {
                navigation.clearDirty();
                setAction(null);
                board.reload();
                setRevision(value => value + 1);
              }
            }}
          >
            Muat ulang bed dan kapasitas
          </Button>
          {canWrite && (
            <Button
              size="sm"
              colorPalette="brand"
              disabled={command.busy}
              onClick={() => {
                if (navigation.canLeave()) {
                  navigation.clearDirty();
                  setSelected("");
                  command.clear();
                  setAction({ kind: "register" });
                }
              }}
            >
              Daftarkan bed dari master
            </Button>
          )}
        </HStack>
        <Feedback
          error={board.error || capacity.error || (canReadMaster ? units.error : bedRefs.error) || command.error}
          message={command.message}
        />
        <Grid templateColumns={{ base: "1fr 1fr", md: "repeat(3,minmax(0,1fr))" }} gap="4" mt="5">
          {Object.entries(counts)
            .filter(([, value]) => typeof value === "number")
            .map(([name, value]) => (
              <Box key={name} bg="#EFF3F5" p="4" borderRadius="lg">
                <Text fontSize="11px" color="fg.muted">
                  {countLabels[name] ?? name}
                </Text>
                <Text fontSize="24px" fontWeight="600">
                  {String(value)}
                </Text>
              </Box>
            ))}
        </Grid>
        <Text fontSize="12px" color="fg.muted" mt="4">
          Kapasitas berasal dari status lokal yang diperiksa server. Reservasi dan pemakaian fisik dibedakan; publikasi
          ke mitra belum terverifikasi.
        </Text>
      </Panel>
      <AwaitingPickup unitID={unitID} />
      <Panel title="Bed board">
        {board.loading ? (
          <Text>Memuat bed…</Text>
        ) : board.items.length ? (
          board.items.map(row => (
            <Box key={row.item.id} borderTop="1px solid #DBE1E6" py="5" data-record-id={row.item.id}>
              <HStack justify="space-between" gap="3" flexWrap="wrap">
                <Text fontSize="15px" fontWeight="600">
                  {bedName(row.item)}
                </Text>
                <HStack gap="2">
                  {row.active_allocation?.status === "reserved" && (
                    <Box
                      as="span"
                      px="2"
                      py="0.5"
                      borderRadius="full"
                      bg="#FFF4E5"
                      color="#8A4B00"
                      fontSize="11px"
                      fontWeight="650"
                    >
                      Menunggu dijemput
                    </Box>
                  )}
                  <AcuteStatus value={row.availability} />
                </HStack>
              </HStack>
              <Details>
                <Datum label="Unit" value={unitName(row.item)} />
                <Datum label="Kelas layanan" value={row.item.class_snapshot?.name ?? row.item.class_snapshot?.code} />
                <Datum label="Inspeksi siap terakhir" value={timeLabel(row.item.ready_at)} />
              </Details>
              {row.active_allocation && (
                <Details>
                  <Datum label="Episode pada sumber" value={row.active_allocation.episode_id} />
                  <Datum label="Mulai reservasi / klaim" value={timeLabel(row.active_allocation.claim_start_at)} />
                  <Datum label="Batas reservasi" value={timeLabel(row.active_allocation.claim_end_at)} />
                </Details>
              )}
              <HStack gap="3" flexWrap="wrap">
                <Button size="sm" variant="outline" disabled={command.busy} onClick={() => inspect(row.item.id)}>
                  Buka bed dan riwayat
                </Button>
                {row.active_allocation && (
                  <Button asChild size="sm" variant="outline">
                    <Link href={`/acute/episodes/${row.active_allocation.episode_id}`}>Buka episode terkait</Link>
                  </Button>
                )}
              </HStack>
            </Box>
          ))
        ) : (
          <Text fontSize="12px">Belum ada bed terdaftar pada halaman/filter ini.</Text>
        )}
        <Pagination
          offset={board.offset}
          count={board.items.length}
          hasMore={board.hasMore}
          loading={board.loading}
          change={board.setOffset}
        />
      </Panel>
      {detail.loading && <Text>Memuat rincian bed…</Text>}
      {detail.data && (
        <>
          <Panel title="Rincian bed dan pengendalian kesiapan">
            <Feedback error={detail.error} />
            <Details>
              <Datum label="Bed / ruang" value={bedName(detail.data.item)} />
              <Datum label="Unit" value={unitName(detail.data.item)} />
              <Datum label="Status kesiapan">
                <AcuteStatus value={detail.data.item.state} />
              </Datum>
              <Datum label="Pengenal pengelolaan bed" value={detail.data.item.id} />
              <Datum label="Pengenal master bed" value={detail.data.item.bed_id} />
              <Datum label="Versi" value={detail.data.item.version} />
            </Details>
            <HStack gap="3" flexWrap="wrap">
              {["blocked", "cleaning", "ready"].map(status => (
                <Button
                  key={status}
                  size="sm"
                  variant="outline"
                  disabled={
                    command.busy ||
                    !canReview ||
                    (status === "ready" && detail.data?.item.last_state_actor === session.user.id) ||
                    detail.data?.item.state === status
                  }
                  onClick={() => {
                    if (navigation.canLeave()) {
                      navigation.clearDirty();
                      command.clear();
                      setAction({ kind: "status", bed: detail.data!.item, status });
                    }
                  }}
                >
                  {status === "blocked"
                    ? "Catat blokir bed"
                    : status === "cleaning"
                      ? "Catat perlu pembersihan"
                      : "Inspeksi dan nyatakan siap"}
                </Button>
              ))}
            </HStack>
            <Text fontSize="12px" color="fg.muted" mt="4">
              Siap memerlukan pemeriksa berbeda dari pencatat status terakhir dan tidak boleh menimpa
              reservasi/pemakaian. Keluar fisik mengembalikan bed ke tahap pembersihan.
            </Text>
          </Panel>
          <Panel title="Interval reservasi dan pemakaian bed">
            {detail.data.allocations?.map(row => (
              <AllocationView key={row.id} item={row}>
                <Button size="xs" variant="outline" onClick={() => openAllocation(row.id)}>
                  Periksa sumber penempatan
                </Button>
              </AllocationView>
            ))}
            {!detail.data.allocations?.length && (
              <Text fontSize="12px">Belum ada interval yang tercatat pada bed ini.</Text>
            )}
          </Panel>
          <HistoryView rows={detail.data.history ?? []} />
        </>
      )}
      {action && (
        <ADTForm
          key={action.kind === "register" ? "new-bed" : `${action.bed.id}:${action.bed.version}:${action.status}`}
          title={
            action.kind === "register"
              ? "Daftarkan bed untuk pengelolaan"
              : `Bukti status bed: ${action.status === "ready" ? "siap" : action.status === "cleaning" ? "perlu pembersihan" : "diblokir"}`
          }
          busy={command.busy}
          save={save}
          cancel={() => {
            navigation.clearDirty();
            setAction(null);
          }}
          disabled={
            action.kind === "register" && (bedRefs.loading || classRefs.loading || !!bedRefs.error || !!classRefs.error)
          }
          fields={
            action.kind === "register"
              ? [
                  {
                    name: "bed_id",
                    label: "Bed dari master aktif",
                    type: "select",
                    options:
                      bedRefs.data?.items.map(row => ({
                        value: row.id,
                        label: `${row.name ?? row.code} · ${row.code ?? row.id}`
                      })) ?? []
                  },
                  {
                    name: "service_class_id",
                    label: "Kelas layanan bed",
                    type: "select",
                    options:
                      classRefs.data?.items.map(row => ({
                        value: row.id,
                        label: `${row.name ?? row.code} · ${row.code ?? row.id}`
                      })) ?? []
                  }
                ]
              : [{ name: "effective_at", label: "Waktu status sebenarnya (WIB)", type: "datetime-local" }]
          }
          description={
            action.kind === "register"
              ? "Pilih sumber Master yang aktif. Bed baru dimulai dalam keadaan diblokir sampai ada bukti kesiapan yang ditelaah."
              : "Pastikan kejadian dan inspeksi benar-benar dilakukan. Catatan ini belum menjalankan seluruh tugas housekeeping unit."
          }
        >
          <Feedback error={bedRefs.error || classRefs.error} />
        </ADTForm>
      )}
    </>
  );
}
