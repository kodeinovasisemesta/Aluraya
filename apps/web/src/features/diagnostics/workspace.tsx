"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { tariffReferences } from "@/features/revenue/base-tariff";
import { apiRequest } from "@/lib/api/client";
import { diagnosticHref, type DiagnosticFilters, type DiagnosticKind, type DiagnosticTab } from "./navigation";
import { Profiles } from "./profiles";
import { StageTabs } from "@/features/platform/stage-tabs";
import { diagnosticStages, stageFilter } from "@/features/platform/stage-tabs-rules";
import {
  Confirmation,
  Datum,
  Details,
  DiagnosticsActivity,
  DiagnosticsDirty,
  Feedback,
  FormButtons,
  fv,
  type ListResult,
  messageOf,
  Panel,
  Pagination,
  Select,
  shortID,
  Status,
  timeLabel,
  useList,
  useMutation,
  useUnsaved
} from "./shared";
import {
  emptyReferences,
  orderContext,
  orderPatient,
  type Case,
  type Order,
  type Profile,
  type Reference,
  type References
} from "./types";
import { canDiagnostics } from "@/lib/diagnostic-access";

export function useReferences(revision = 0) {
  const [refs, setRefs] = useState<References>(emptyReferences),
    [loaded, setLoaded] = useState(-1),
    [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    const kinds = Object.keys(emptyReferences) as (keyof References)[];
    Promise.all(
      kinds.map(async kind => {
        const result = await apiRequest<ListResult<Reference>>(
          `diagnostics/references?kind=${kind}&limit=100&offset=0`,
          { signal: controller.signal }
        );
        return [kind, kind === "tariff" ? tariffReferences(result) : (result.items ?? [])] as const;
      })
    )
      .then(rows => {
        if (!controller.signal.aborted) {
          setRefs(Object.fromEntries(rows) as References);
          setLoaded(revision);
          setError("");
        }
      })
      .catch(error => {
        if (!controller.signal.aborted) {
          setRefs(emptyReferences);
          setLoaded(revision);
          setError(messageOf(error));
        }
      });
    return () => controller.abort();
  }, [revision]);
  return { refs: loaded === revision ? refs : emptyReferences, loading: loaded !== revision, error };
}

function PatientSummary({ order }: { order: Order }) {
  const patient = orderPatient(order);
  return (
    <Details>
      <Datum
        label="Pasien / MRN"
        value={
          patient
            ? `${patient.canonical.name} · ${patient.canonical.mrn}`
            : "Identitas belum tersedia; muat ulang sebelum menerima"
        }
      />
      <Datum label="Pemeriksaan / jumlah" value={`${order.code} · ${order.quantity}`} />
      <Datum label="Kunjungan / versi" value={`${shortID(order.encounter_id)} · v${order.encounter_version}`} />
      <Datum
        label="Identitas asal"
        value={
          patient
            ? `${patient.original.mrn} · v${order.patient_version ?? patient.resolution.version}`
            : shortID(order.original_patient_id)
        }
      />
      <Datum label="Order / task" value={`${shortID(order.id)} · v${order.version} / ${order.task?.status ?? "—"}`} />
      <Datum label="Waktu order" value={timeLabel(order.requested_at)} />
    </Details>
  );
}

type ServiceFilter = { kind: DiagnosticKind };

function Worklist({ changed, kind }: ServiceFilter & { changed: () => void }) {
  const router = useRouter(),
    session = useSession(),
    list = useList<Order>("worklist", `&kind=${kind}`),
    profiles = useList<Profile>("profiles", `&kind=${kind}`, 100),
    [selection, setSelection] = useState<Order | null>(null),
    command = useMutation(() => {
      list.reload();
      changed();
    });
  async function accept(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selection) return;
    try {
      const data = new FormData(event.currentTarget),
        profileID = fv(data, "profile_id"),
        profile = profiles.items.find(
          v =>
            v.id === profileID &&
            v.status === "active" &&
            v.kind === selection.kind &&
            v.examination_code.toLowerCase() === selection.code.toLowerCase()
        );
      if (!profile) throw new Error("Pilih profil aktif yang sesuai jenis dan kode pemeriksaan order.");
      const result = await command.run<{ item: Case }>(
        "cases",
        { order_id: selection.id, profile_id: profileID, ...orderContext(selection) },
        "Order diterima sebagai kasus penunjang."
      );
      if (result) {
        setSelection(null);
        router.push(`/diagnostics/cases/${result.item.id}?tab=worklist&kind=${kind}`);
      }
    } catch (error) {
      command.setError(messageOf(error));
    }
  }
  return (
    <>
      <Feedback error={command.error} message={command.message} />
      <Panel title="Order menunggu penunjang">
        <HStack gap="4" flexWrap="wrap" mb="5">
          <Button variant="outline" size="sm" disabled={command.busy} onClick={list.reload}>
            Muat ulang worklist
          </Button>
        </HStack>
        <Feedback error={list.error || profiles.error} />
        {list.loading ? (
          <Text fontSize="12px">Memuat order…</Text>
        ) : !list.items.length ? (
          <Text fontSize="12px" color="fg.muted">
            Tidak ada order menunggu pada halaman ini. Order klinis harus diajukan dokter terlebih dahulu.
          </Text>
        ) : (
          list.items.map(row => (
            <Box key={row.id} borderTop="1px solid #DBE1E6" py="5">
              <HStack justify="space-between" flexWrap="wrap" gap="3">
                <Text fontWeight="600" fontSize="14px">
                  {row.source_snapshot?.name ?? row.code}
                </Text>
                <Status value={row.kind} />
              </HStack>
              <PatientSummary order={row} />
              {row.instructions && (
                <Text fontSize="12px" whiteSpace="pre-wrap" my="3">
                  {row.instructions}
                </Text>
              )}
              {canDiagnostics(session.permissions, "write", kind) && (
                <Button
                  size="sm"
                  colorPalette="brand"
                  disabled={command.busy || !!selection || !orderPatient(row)}
                  onClick={() => {
                    command.clear();
                    setSelection(row);
                  }}
                >
                  Terima order
                </Button>
              )}
            </Box>
          ))
        )}
        <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />
      </Panel>
      {selection && (
        <Panel title="Verifikasi dan terima order">
          <PatientSummary order={selection} />
          <form onSubmit={accept}>
            <Select
              name="profile_id"
              label="Profil pemeriksaan aktif yang sesuai"
              options={profiles.items
                .filter(
                  row =>
                    row.status === "active" &&
                    row.kind === selection.kind &&
                    row.examination_code.toLowerCase() === selection.code.toLowerCase()
                )
                .map(v => ({ value: v.id, label: `${v.code} · ${v.name}` }))}
              disabled={profiles.loading || command.busy}
            />
            <Text fontSize="11px" color="fg.muted" mt="3">
              Profil disetujui melalui penelaahan berbeda. Bila belum tersedia, siapkan pada tab Profil pemeriksaan.
            </Text>
            <Confirmation>
              Saya telah mencocokkan pasien/MRN, kunjungan, order dan profil pemeriksaan ini. Penerimaan belum berarti
              pemeriksaan dilakukan atau hasil dirilis.
            </Confirmation>
            <FormButtons
              busy={command.busy}
              disabled={profiles.loading || !orderPatient(selection)}
              label="Konfirmasi penerimaan"
              cancel={() => setSelection(null)}
            />
          </form>
        </Panel>
      )}
    </>
  );
}

function Cases({ kind }: ServiceFilter) {
  const [stage, setStage] = useState("all"),
    [revision, setRevision] = useState(0),
    list = useList<Case>("cases", `&kind=${kind}${stageFilter(stage)}`);
  return (
    <Panel title="Kasus penunjang">
      <StageTabs
        label="Tahap kerja penunjang"
        countsPath={`diagnostics/case-counts${kind ? `?kind=${kind}` : ""}`}
        tabs={diagnosticStages}
        value={stage}
        onChange={key => {
          list.setOffset(0);
          setStage(key);
        }}
        revision={revision}
      />
      <HStack gap="4" mb="5" flexWrap="wrap">
        <Button
          variant="outline"
          size="sm"
          onClick={() => {
            list.reload();
            setRevision(v => v + 1);
          }}
        >
          Muat ulang kasus
        </Button>
      </HStack>
      <Feedback error={list.error} />
      {list.loading ? (
        <Text fontSize="12px">Memuat kasus…</Text>
      ) : !list.items.length ? (
        <Text fontSize="12px" color="fg.muted">
          Belum ada kasus pada halaman ini.
        </Text>
      ) : (
        list.items.map(row => (
          <Box key={row.id} py="5" borderTop="1px solid #DBE1E6">
            <HStack justify="space-between" flexWrap="wrap">
              <Box>
                <Text fontSize="14px" fontWeight="600">
                  {row.accession}
                </Text>
                <Text fontSize="12px">
                  {row.patient_snapshot?.canonical?.name ?? "Identitas pada workspace"} ·{" "}
                  {row.patient_snapshot?.canonical?.mrn ?? shortID(row.original_patient_id)}
                </Text>
              </Box>
              <Status value={row.status} />
              {row.blocked && <Status value="blocked" />}
            </HStack>
            <Details>
              <Datum label="Pemeriksaan" value={row.profile_snapshot?.name ?? row.order_snapshot?.code} />
              <Datum label="Diterima" value={timeLabel(row.created_at)} />
              <Datum label="Versi kasus" value={row.version} />
            </Details>
            <Button asChild size="sm" variant="outline">
              <Link href={`/diagnostics/cases/${row.id}?kind=${kind}&tab=cases`}>Buka kasus penunjang</Link>
            </Button>
          </Box>
        ))
      )}
      <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />
    </Panel>
  );
}

function Workspace({ kind, tab }: DiagnosticFilters) {
  const { permissions } = useSession(),
    router = useRouter(),
    [dirty, setDirty] = useState(false),
    [busy, setBusy] = useState(false),
    [revision, setRevision] = useState(0),
    refs = useReferences(revision),
    changed = () => {
      setDirty(false);
      setRevision(v => v + 1);
    };
  useUnsaved(dirty);
  function navigate(nextKind: DiagnosticKind, nextTab: DiagnosticTab) {
    if (busy || (nextKind === kind && nextTab === tab)) return;
    if (dirty && !window.confirm("Ada isian penunjang yang belum disimpan. Pindah dan abaikan isian ini?")) return;
    setDirty(false);
    router.push(diagnosticHref(nextKind, nextTab), { scroll: false });
  }
  return (
    <DiagnosticsActivity.Provider value={setBusy}>
      <DiagnosticsDirty.Provider value={setDirty}>
        <PageIntro
          eyebrow="DIAGNOSTICS / LABORATORIUM & RADIOLOGI"
          title={tab === "profiles" ? "Profil pemeriksaan" : kind === "lab" ? "Laboratorium" : "Radiologi"}
          description="Identitas pasien, spesimen atau studi, pelaksanaan dan versi hasil mengikuti satu alur penunjang dengan pemeriksaan kewenangan."
          action={
            <Button variant="outline" size="sm" disabled={busy || dirty} onClick={changed}>
              Muat ulang referensi
            </Button>
          }
        />
        <HStack as="nav" aria-label="Layanan diagnostik" mb="4" gap="3" flexWrap="wrap">
          {(
            [
              ["lab", "Laboratorium"],
              ["radiology", "Radiologi"]
            ] as const
          ).map(([service, name]) => {
            if (!canDiagnostics(permissions, "read", service)) return null;
            const active = tab !== "profiles" && service === kind;
            return (
              <Button asChild size="sm" variant={active ? "solid" : "outline"} colorPalette="brand" key={service}>
                <Link
                  href={diagnosticHref(service, tab === "cases" ? "cases" : "worklist")}
                  scroll={false}
                  aria-current={active ? "page" : undefined}
                  aria-disabled={busy}
                  onClick={event => {
                    if (busy) event.preventDefault();
                  }}
                >
                  {name}
                </Link>
              </Button>
            );
          })}
        </HStack>
        <HStack as="nav" aria-label="Modul penunjang" gap="3" flexWrap="wrap" mb="6">
          {(
            [
              ["worklist", "Order menunggu"],
              ["cases", "Kasus penunjang"],
              ["profiles", "Profil pemeriksaan"]
            ] as const
          ).map(([value, label]) => (
            <Button
              key={value}
              size="sm"
              colorPalette="brand"
              variant={tab === value ? "solid" : "outline"}
              disabled={busy}
              onClick={() => navigate(kind, value)}
            >
              {label}
            </Button>
          ))}
        </HStack>
        {refs.error && <Notice error>{refs.error}</Notice>}
        <Box
          onChangeCapture={event => {
            if (event.target instanceof HTMLElement && event.target.closest("form")) setDirty(true);
          }}
        >
          {tab === "worklist" && <Worklist kind={kind} changed={changed} />}
          {tab === "cases" && <Cases kind={kind} />}
          {tab === "profiles" && <Profiles refs={refs.refs} loading={refs.loading} changed={changed} />}
        </Box>
        <Text fontSize="11px" color="fg.muted" mt="6" lineHeight="1.8">
          Input manual mempunyai sumber eksplisit. Adapter alat dan PACS belum dikonfigurasi; tidak ada hasil alat,
          citra, pengiriman eksternal atau TTE tersertifikasi yang dibuat otomatis. Pilihan referensi memuat maksimal
          100 entri per pemuatan.
        </Text>
      </DiagnosticsDirty.Provider>
    </DiagnosticsActivity.Provider>
  );
}
export function DiagnosticsWorkspace(filters: DiagnosticFilters) {
  const session = useSession();
  return canDiagnostics(session.permissions, "read", filters.kind) ? (
    <Workspace key={diagnosticHref(filters.kind, filters.tab)} {...filters} />
  ) : (
    <Notice>
      Akses penunjang belum diberikan untuk akun ini. Dokter pengorder membaca hasil yang dirilis melalui RME sesuai
      hubungan pelayanan.
    </Notice>
  );
}
