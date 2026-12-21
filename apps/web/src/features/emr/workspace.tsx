"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { Box, Button, Flex, Grid, HStack, Skeleton, Table, Text, VStack } from "@chakra-ui/react";
import {
  BellRing,
  ClipboardCheck,
  FileSignature,
  FileText,
  FlaskConical,
  HeartPulse,
  History,
  LayoutList,
  Pencil,
  Pill,
  RefreshCw,
  ScanLine,
  Send,
  ShieldAlert,
  Stethoscope
} from "lucide-react";
import { PatientAvatar, PatientHeader } from "@/components/platform/patient-header";
import { usePrivacy } from "@/components/platform/privacy";
import { SectionCard } from "@/components/platform/section-card";
import { UnderlineTabs, type TabItem } from "@/components/platform/underline-tabs";
import { ageLabel } from "@/lib/age";
import { Notice, PageIntro } from "@/components/platform/shell";
import { VisitList } from "./visits";
import { ChiefComplaintPanel } from "@/features/frontdesk/chief-complaint";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import { Documents, DocumentContentView } from "./documents";
import { Consents } from "./consents";
import { DiagnosticResults } from "./diagnostic-results";
import { Orders, TasksAndCritical } from "./orders";
import { SafetyEditor } from "./safety";
import { CareProjection } from "./care";
import { NursingAssessmentSummary } from "./nursing-assessment";
import { ClinicalCompletion } from "@/features/frontdesk/clinical-completion";
import { Datum, EmrGate, errorMessage, Pagination, shortID, Status, timeLabel, useUnsavedChanges } from "./shared";
import {
  documentKindLabels,
  type ClinicalContext,
  type ContextResult,
  type ListResult,
  type TimelineResult,
  type WorklistItem,
  type OrderKind
} from "./types";

function Worklist() {
  const [items, setItems] = useState<WorklistItem[]>([]),
    [offset, setOffset] = useState(0),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const load = useCallback(async () => {
    setBusy(true);
    try {
      const result = await apiRequest<ListResult<WorklistItem>>(`emr/worklist?limit=20&offset=${offset}`);
      setItems(result.items ?? []);
      setError("");
    } catch (error) {
      setItems([]);
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }, [offset]);
  useEffect(() => {
    void Promise.resolve().then(load);
  }, [load]);
  const { display } = usePrivacy();
  return (
    <>
      <PageIntro
        title="Worklist klinis"
        description="Kunjungan yang ditugaskan kepada Anda dan masih memenuhi kewenangan profesi. Akses administratif tidak membuka rekam medis secara otomatis."
        action={
          <Button size="sm" variant="outline" bg="white" loading={busy} onClick={() => void load()}>
            <RefreshCw size={14} />
            Muat ulang
          </Button>
        }
      />
      {error && <Notice error>{error}</Notice>}
      <SectionCard title="Pasien saya hari ini" icon={Stethoscope}>
        <Box overflowX="auto">
          <Table.Root size="sm" interactive>
            <Table.Header>
              <Table.Row bg="bg.page">
                <Table.ColumnHeader>Pasien</Table.ColumnHeader>
                <Table.ColumnHeader>Sesi dan unit</Table.ColumnHeader>
                <Table.ColumnHeader display={{ base: "none", md: "table-cell" }}>Terdaftar</Table.ColumnHeader>
                <Table.ColumnHeader>Status</Table.ColumnHeader>
                <Table.ColumnHeader textAlign="end">Tindakan</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {busy &&
                !items.length &&
                [0, 1, 2].map(i => (
                  <Table.Row key={i}>
                    <Table.Cell colSpan={5}>
                      <Skeleton h="36px" borderRadius="md" />
                    </Table.Cell>
                  </Table.Row>
                ))}
              {items.map(item => {
                const p = item.patient_snapshot.canonical;
                return (
                  <Table.Row key={item.id}>
                    <Table.Cell>
                      <HStack gap="3">
                        <PatientAvatar name={p.name} size={36} />
                        <Box minW="0">
                          <Text fontWeight="600" fontSize="14px">
                            {display(p.name)}
                          </Text>
                          <Text fontSize="12px" color="fg.muted">
                            No. RM {p.mrn} · {ageLabel(p.birth_date, new Date())}
                          </Text>
                          {item.patient_snapshot.original.id !== p.id && (
                            <Text fontSize="11px" color="#B45309">
                              Referensi asal {item.patient_snapshot.original.mrn}
                            </Text>
                          )}
                        </Box>
                      </HStack>
                    </Table.Cell>
                    <Table.Cell>
                      <Text fontSize="13px">{item.schedule_snapshot.name}</Text>
                      <Text fontSize="12px" color="fg.muted">
                        {item.schedule_snapshot.unit_snapshot?.name ?? "Unit kunjungan"}
                      </Text>
                    </Table.Cell>
                    <Table.Cell display={{ base: "none", md: "table-cell" }} fontSize="13px">
                      {timeLabel(item.registered_at)}
                    </Table.Cell>
                    <Table.Cell>
                      <Status value={item.administrative_status} />
                    </Table.Cell>
                    <Table.Cell textAlign="end">
                      <Button asChild size="xs" colorPalette="brand">
                        <Link href={`/emr/encounters/${item.id}`}>Buka rekam medis</Link>
                      </Button>
                    </Table.Cell>
                  </Table.Row>
                );
              })}
            </Table.Body>
          </Table.Root>
        </Box>
        {!busy && !error && !items.length && (
          <Text fontSize="13px" color="fg.muted" mt="5">
            Belum ada kunjungan untuk Anda. Pasien muncul di sini setelah didaftarkan ke jadwal Anda.
          </Text>
        )}
        <Pagination offset={offset} count={items.length} busy={busy} change={setOffset} />
      </SectionCard>
    </>
  );
}

const kindLabels: Record<string, string> = { outpatient: "Rawat jalan", emergency: "IGD", inpatient: "Rawat inap" };
const allergyLabels: Record<string, string> = {
  reviewed_none: "Tidak ada alergi (sudah ditinjau)",
  present: "Ada alergi tercatat",
  unknown: "Belum ditinjau"
};

function PatientBar({ context, allergy }: { context: ClinicalContext; allergy?: string }) {
  const patient = context.patient.canonical,
    original = context.patient.original;
  return (
    <Box position={{ lg: "sticky" }} top="80px" zIndex="10">
      <PatientHeader
        name={patient.name}
        mrn={patient.mrn}
        birthDate={patient.birth_date}
        sex={patient.sex}
        allergy={allergyLabels[allergy ?? "unknown"]}
        badges={[
          { label: kindLabels[context.encounter.encounter_kind] ?? context.encounter.encounter_kind, tone: "primary" },
          {
            label:
              allergy === "present"
                ? "Ada alergi"
                : allergy === "reviewed_none"
                  ? "Alergi sudah ditinjau"
                  : "Alergi belum ditinjau",
            tone: allergy === "present" ? "danger" : allergy === "reviewed_none" ? "success" : "warning"
          }
        ]}
        visit={[
          { label: "No. kunjungan", value: shortID(context.encounter.id) },
          { label: "Terdaftar", value: timeLabel(context.encounter.registered_at) },
          { label: "Dokter", value: context.doctor.name ?? "Dokter penanggung jawab" },
          { label: "Status", value: <Status value={context.encounter.administrative_status} /> },
          { label: "Versi", value: `Identitas v${patient.version} · kunjungan v${context.encounter.version}` }
        ]}
        note={
          original.id !== patient.id && (
            <Notice>
              Kunjungan memakai identitas asal {original.mrn} yang telah menjadi alias. Identitas kanonis ditampilkan
              untuk konfirmasi; catatan historis dipertahankan.
            </Notice>
          )
        }
      />
    </Box>
  );
}

type Tab =
  "timeline" | "safety" | "documents" | "consents" | "orders" | "prescription" | "tasks" | "diagnostics" | "care";
const tabs: TabItem<Tab>[] = [
  { value: "timeline", label: "Ringkasan", icon: LayoutList },
  { value: "documents", label: "SOAP", icon: FileText },
  { value: "safety", label: "Asesmen", icon: ClipboardCheck },
  { value: "orders", label: "Order", icon: Send },
  { value: "prescription", label: "e-Resep", icon: Pill },
  { value: "diagnostics", label: "Hasil penunjang", icon: FlaskConical },
  { value: "consents", label: "Persetujuan", icon: FileSignature },
  { value: "care", label: "Asuhan & eMAR", icon: HeartPulse },
  { value: "tasks", label: "Tugas & hasil kritis", icon: BellRing }
];

type EncounterEntry = { encounterID: string; initialTab: "timeline" | "diagnostics" };
function Workspace({ encounterID, initialTab }: EncounterEntry) {
  const [result, setResult] = useState<ContextResult | null>(null),
    [timeline, setTimeline] = useState<TimelineResult>({ documents: [], consents: [], safety_reviews: [] }),
    [tab, setTab] = useState<Tab>(initialTab),
    [dirty, setDirty] = useState(false),
    [busy, setBusy] = useState(true),
    [error, setError] = useState(""),
    [message, setMessage] = useState(""),
    [documentID, setDocumentID] = useState<string | null>(null),
    [expanded, setExpanded] = useState<string | null>(null),
    [newOrderKind, setNewOrderKind] = useState<OrderKind | undefined>(),
    [createSOAP, setCreateSOAP] = useState(false);
  const request = useRef(0),
    contextVersion = useRef("");
  useUnsavedChanges(dirty);
  const load = useCallback(async () => {
    const sequence = ++request.current;
    setBusy(true);
    try {
      const [context, history] = await Promise.all([
        apiRequest<ContextResult>(`emr/encounters/${encounterID}/context`),
        apiRequest<TimelineResult>(`emr/encounters/${encounterID}/timeline`)
      ]);
      if (sequence !== request.current) return;
      const token = `${context.context.patient.canonical.id}:${context.context.patient.canonical.version}:${context.context.encounter.version}`;
      if (contextVersion.current && contextVersion.current !== token) {
        setDirty(false);
        setDocumentID(null);
        setTab("timeline");
        setMessage(
          "Identitas atau versi kunjungan berubah. Konteks terbaru dimuat; cocokkan pengenal pasien sebelum melanjutkan pencatatan."
        );
      }
      contextVersion.current = token;
      setResult(context);
      setTimeline({
        documents: history.documents ?? [],
        consents: history.consents ?? [],
        safety_reviews: history.safety_reviews ?? []
      });
      setError("");
    } catch (error) {
      if (sequence !== request.current) return;
      setError(errorMessage(error));
      if (error instanceof ApiError && [401, 403, 404].includes(error.status)) {
        setResult(null);
        setTimeline({ documents: [], consents: [], safety_reviews: [] });
        setDirty(false);
      }
    } finally {
      if (sequence === request.current) setBusy(false);
    }
  }, [encounterID]);
  useEffect(() => {
    void Promise.resolve().then(load);
  }, [load]);
  function switchTab(next: Tab) {
    if (dirty && !window.confirm("Ada perubahan yang belum disimpan. Beralih tab dan abaikan perubahan ini?")) return;
    setDirty(false);
    setTab(next);
    setDocumentID(null);
    setNewOrderKind(undefined);
    setCreateSOAP(false);
  }
  async function changed() {
    await load();
  }
  const context = result?.context,
    contextToken = context
      ? `${context.patient.canonical.id}:${context.patient.canonical.version}:${context.encounter.version}`
      : "";
  const ordersFor = (kind?: OrderKind) =>
    result && context ? (
      <Orders
        key={`${contextToken}:${tab}`}
        context={context}
        allergy={result.safety ? { status: result.safety.allergy_status, version: result.safety.version } : null}
        consents={timeline.consents.filter(item => item.encounter_id === context.encounter.id)}
        changed={changed}
        dirty={setDirty}
        initialKind={kind}
      />
    ) : null;
  const activeProblems = result?.safety?.problems.filter(problem => problem.status === "active") ?? [];
  return (
    <>
      <PageIntro
        backHref="/emr"
        title="Rekam medis pasien"
        description="Identitas pasien, kunjungan dan penulis menyertai setiap catatan. Draft, finalisasi dan addendum tetap dapat ditelusuri."
        action={
          <>
            {context?.encounter.encounter_kind === "outpatient" && (
              <Button asChild size="sm" variant="outline" bg="white">
                <Link href={`/frontdesk/encounters/${encounterID}`}>Ringkasan kunjungan</Link>
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              bg="white"
              loading={busy}
              onClick={() => {
                if (dirty && !window.confirm("Muat ulang konteks dan abaikan perubahan yang belum disimpan?")) return;
                setDirty(false);
                void load();
              }}
            >
              <RefreshCw size={14} />
              Periksa ulang konteks
            </Button>
          </>
        }
      />
      {error && <Notice error>{error}</Notice>}
      {message && <Notice>{message}</Notice>}
      {!result || !context ? (
        busy ? (
          <Box role="status" aria-label="Memuat rekam medis">
            <Skeleton h="150px" borderRadius="xl" mb="5" />
            <Skeleton h="44px" borderRadius="lg" mb="5" />
            <Skeleton h="240px" borderRadius="xl" />
          </Box>
        ) : (
          <Notice>Rekam medis belum dapat dibuka. Periksa penugasan, kewenangan dan konteks kunjungan.</Notice>
        )
      ) : (
        <>
          <PatientBar context={context} allergy={result.safety?.allergy_status} />
          <ChiefComplaintPanel encounterId={encounterID} />
          <UnderlineTabs label="Bagian rekam medis" value={tab} items={tabs} onChange={switchTab} />
          {dirty && (
            <Notice>
              Ada perubahan yang belum disimpan. Simpan atau batalkan formulir sebelum beralih pasien atau halaman.
            </Notice>
          )}
          {tab === "timeline" && (
            <Grid templateColumns={{ base: "1fr", xl: "minmax(0,1fr) 380px" }} gap="5" alignItems="start">
              <Box minW="0">
                <NursingAssessmentSummary key={contextToken} encounterID={encounterID} />
                <SectionCard title="Pemeriksaan dan permintaan" icon={Stethoscope}>
                  <HStack gap="2" flexWrap="wrap">
                    <Button
                      size="sm"
                      colorPalette="brand"
                      onClick={() => {
                        switchTab("documents");
                        setCreateSOAP(true);
                      }}
                    >
                      <FileText size={15} />
                      Catat pemeriksaan SOAP
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        switchTab("orders");
                        setNewOrderKind("lab");
                      }}
                    >
                      <FlaskConical size={15} />
                      Pesan laboratorium
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        switchTab("orders");
                        setNewOrderKind("radiology");
                      }}
                    >
                      <ScanLine size={15} />
                      Pesan radiologi
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => switchTab("prescription")}>
                      <Pill size={15} />
                      Buat e-resep
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => switchTab("diagnostics")}>
                      Lihat hasil penunjang
                    </Button>
                  </HStack>
                </SectionCard>
                <SectionCard title="Riwayat catatan klinis" icon={History}>
                  <Text fontSize="12px" color="fg.muted" mb="2">
                    Maksimal 100 catatan terbaru dalam kelompok identitas pasien yang dapat diakses melalui kunjungan
                    ini.
                  </Text>
                  {!timeline.documents.length ? (
                    <Text fontSize="13px" color="fg.muted" py="3">
                      Belum ada catatan. Mulai dengan mencatat pemeriksaan SOAP.
                    </Text>
                  ) : (
                    timeline.documents.map(item => (
                      <Box key={item.id} borderTop="1px solid" borderColor="border.line" py="3.5">
                        <Flex justify="space-between" align="center" gap="3" flexWrap="wrap">
                          <Box minW="0">
                            <Text fontWeight="600" fontSize="14px">
                              {item.title}
                            </Text>
                            <Text fontSize="12px" color="fg.muted">
                              {documentKindLabels[item.kind]} · {timeLabel(item.occurred_at)} · kunjungan{" "}
                              {shortID(item.encounter_id)}
                              {item.addendum_of_id ? " · addendum" : ""}
                            </Text>
                          </Box>
                          <HStack gap="2" flexWrap="wrap">
                            <Status value={item.status} />
                            <Button
                              variant="outline"
                              size="xs"
                              onClick={() => setExpanded(value => (value === item.id ? null : item.id))}
                            >
                              {expanded === item.id ? "Tutup isi" : "Lihat isi"}
                            </Button>
                            {item.encounter_id === context.encounter.id && (
                              <Button
                                variant="ghost"
                                size="xs"
                                colorPalette="brand"
                                onClick={() => {
                                  setDocumentID(item.id);
                                  setTab("documents");
                                }}
                              >
                                Kelola
                              </Button>
                            )}
                          </HStack>
                        </Flex>
                        {expanded === item.id && (
                          <Box mt="4">
                            <DocumentContentView content={item.content} />
                          </Box>
                        )}
                      </Box>
                    ))
                  )}
                </SectionCard>
              </Box>
              <Box minW="0">
                <SectionCard
                  title="Keamanan pasien"
                  icon={ShieldAlert}
                  action={
                    <Button size="xs" variant="ghost" colorPalette="brand" onClick={() => switchTab("safety")}>
                      <Pencil size={13} />
                      Perbarui
                    </Button>
                  }
                >
                  <VStack align="stretch" gap="3">
                    <Datum
                      label="Status alergi kunjungan ini"
                      value={
                        result.safety?.allergy_status === "reviewed_none"
                          ? "Tidak ditemukan setelah ditinjau"
                          : result.safety?.allergy_status === "present"
                            ? "Temuan alergi tercatat"
                            : "Belum diketahui / belum ditinjau"
                      }
                    />
                    <Datum label="Masalah aktif" value={activeProblems.length ? activeProblems.length : "Tidak ada"} />
                    <Datum label="Tinjauan alergi terakhir" value={timeLabel(result.safety?.reviewed_at)} />
                  </VStack>
                  {!!result.previous_safety_reviews?.length && (
                    <Notice>
                      Ada tinjauan alergi/masalah dari kunjungan sebelumnya. Buka Asesmen dan rekonsiliasi sebelum
                      mengandalkan tinjauan kunjungan ini.
                    </Notice>
                  )}
                </SectionCard>
                {context.encounter.encounter_kind === "outpatient" && <ClinicalCompletion encounterID={encounterID} />}
                {context.encounter.encounter_kind === "inpatient" && (
                  <VisitList encounterID={encounterID} revision={timeline.documents.length} />
                )}
              </Box>
            </Grid>
          )}
          {tab === "safety" && (
            <SafetyEditor
              key={`${contextToken}:${result.safety?.version ?? 0}`}
              context={context}
              review={result.safety}
              previous={result.previous_safety_reviews ?? []}
              changed={changed}
              dirty={setDirty}
            />
          )}
          {tab === "documents" && (
            <Documents
              key={contextToken}
              context={context}
              changed={changed}
              dirty={setDirty}
              openDocumentID={documentID}
              createSOAP={createSOAP}
            />
          )}
          {tab === "consents" && (
            <Consents
              key={contextToken}
              context={context}
              items={timeline.consents.filter(item => item.encounter_id === context.encounter.id)}
              changed={changed}
              dirty={setDirty}
            />
          )}
          {tab === "orders" && ordersFor(newOrderKind)}
          {tab === "prescription" && ordersFor("prescription")}
          {tab === "care" && <CareProjection key={contextToken} context={context} dirty={setDirty} />}
          {tab === "diagnostics" && <DiagnosticResults key={contextToken} context={context} />}
          {tab === "tasks" && <TasksAndCritical key={contextToken} context={context} />}
        </>
      )}
    </>
  );
}

export function EmrWorklist() {
  return (
    <EmrGate>
      <Worklist />
    </EmrGate>
  );
}
export function EmrWorkspace(props: EncounterEntry) {
  return (
    <EmrGate>
      <Workspace key={props.encounterID + props.initialTab} {...props} />
    </EmrGate>
  );
}
