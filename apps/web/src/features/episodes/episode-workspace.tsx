"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import {
  Confirmation,
  Datum,
  Details,
  Evidence,
  Feedback,
  FormButtons,
  fv,
  jakartaInput,
  Panel,
  TextField,
  timeLabel,
  useDetail,
  useMutation,
  useWorkspaceNavigation,
  utcInput,
  WorkspaceState
} from "@/features/billing/shared";
import type { ContextResult } from "@/features/emr/types";
import { InpatientAdmission, InpatientHandoffPanel } from "./handoff";
import { EpisodeCoveragePanel } from "./coverage";
import { ClinicalEpisodeForm } from "./clinical";
import { NurseTriageForm } from "./nurse-triage";
import { EpisodeJourney } from "./journey";
import { DelegatePanel } from "./doctor-duty";
import { ConsultationPanel } from "./consultations";
import { EpisodeDocumentsPanel } from "./documents";
import { doctorHistoryLabels } from "./doctor-duty-rules";
import { NursingAssessmentSummary } from "@/features/emr/nursing-assessment";
import type { CareDetail } from "@/features/care/types";
import { AcuteLinks, AcuteStatus, episodeBase } from "./shared";
import { patientContext, type EpisodeDetail, type Reference } from "./types";

type Action = "triage" | "outcome" | "physical-exit" | "administrative-completion" | "cancel";
const actionLabels: Record<Action, string> = {
  triage: "Penilaian triase",
  outcome: "Hasil akhir klinis",
  "physical-exit": "Keluar fisik",
  "administrative-completion": "Selesai administratif",
  cancel: "Pembatalan permintaan"
};

function AdministrativeAction({
  action,
  detail,
  busy,
  save,
  cancel
}: {
  action: Action;
  detail: EpisodeDetail;
  busy: boolean;
  save: (input: Record<string, unknown>) => Promise<void>;
  cancel: () => void;
}) {
  const [at] = useState(jakartaInput),
    [error, setError] = useState("");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    try {
      const data = new FormData(event.currentTarget);
      await save({
        ...patientContext(detail),
        reason: fv(data, "reason"),
        evidence_ref: fv(data, "evidence_ref"),
        ...(action === "physical-exit" ? { effective_at: utcInput(fv(data, "effective_at")) } : {})
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Isian belum lengkap.");
    }
  }
  return (
    <Panel title={actionLabels[action]}>
      <Text fontSize="12px" color="fg.muted" mb="4">
        {action === "physical-exit"
          ? "Catat pasien benar-benar meninggalkan layanan setelah hasil klinis terdokumentasi. Penempatan rawat inap yang masih aktif harus diselesaikan melalui bed sumber."
          : action === "cancel"
            ? "Pembatalan hanya untuk permintaan rawat inap yang belum ditempatkan dan memenuhi pemeriksaan server. Riwayat permintaan tetap disimpan."
            : "Penyelesaian administratif dilakukan setelah keluar fisik tercatat. Kewajiban uang tetap ditelaah pada billing; aksi ini tidak menyatakan tagihan lunas."}
      </Text>
      <Feedback error={error} />
      <form onSubmit={submit}>
        <fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
          {action === "physical-exit" && (
            <TextField
              name="effective_at"
              label="Waktu keluar fisik sebenarnya (WIB)"
              type="datetime-local"
              initial={at}
              required
            />
          )}
          <Evidence />
          <Confirmation>
            Saya mencocokkan identitas aktif, episode dan bukti kejadian. Perubahan ini hanya mencatat tahap yang
            ditelaah, terpisah dari hasil klinis atau pembayaran.
          </Confirmation>
          <FormButtons busy={busy} label={`Catat ${actionLabels[action].toLowerCase()}`} cancel={cancel} />
        </fieldset>
      </form>
    </Panel>
  );
}

function Content({ episodeID }: { episodeID: string }) {
  const session = useSession(),
    navigation = useWorkspaceNavigation(),
    [revision, setRevision] = useState(0),
    [tab, setTab] = useState("summary"),
    [action, setAction] = useState<Action | null>(null);
  const detail = useDetail<EpisodeDetail>(`${episodeBase}/${episodeID}`, revision),
    item = detail.data?.item;
  const currentDoctor = item?.doctor_user_id === session.user.id && session.permissions.includes("episodes.clinical");
  const clinical = useDetail<ContextResult>(`emr/encounters/${episodeID}/context`, revision, !!currentDoctor);
  const triageNurse = item?.kind === "emergency" && !currentDoctor && session.permissions.includes("episodes.triage");
  const care = useDetail<CareDetail>(`care/encounters/${episodeID}`, revision, !!triageNurse);
  const units = useDetail<{ items: Reference[] }>(
    "master/organization/units?limit=100",
    0,
    session.permissions.includes("master.read")
  );
  const doctors = useDetail<{ items: Reference[] }>(
    "people/staff?limit=100",
    0,
    session.permissions.includes("people.read")
  );
  const changed = () => {
    setAction(null);
    setRevision(value => value + 1);
  };
  const command = useMutation(changed, true),
    canWrite = session.permissions.includes("episodes.write"),
    canReview = session.permissions.includes("episodes.review");
  const unitName = units.data?.items.find(row => row.id === item?.unit_id)?.name ?? item?.unit_id;
  const doctorName =
    doctors.data?.items.find(row => row.id === item?.doctor_staff_id)?.name ??
    clinical.data?.context.doctor.name ??
    item?.doctor_snapshot?.name ??
    item?.doctor_staff_id;
  const clinicalReferences =
    detail.data?.clinical_references?.map(row => ({ ...row.reference, kind: `${row.kind} · ${row.reference.kind}` })) ??
    [];
  async function save(input: Record<string, unknown>) {
    if (!action) return;
    await command.run(
      `${episodeBase}/${episodeID}/${action}`,
      input,
      "Tahap episode tercatat dari konteks dan bukti yang ditelaah."
    );
  }
  function open(value: Action) {
    if (navigation.canLeave()) {
      navigation.clearDirty();
      command.clear();
      setAction(value);
    }
  }
  return (
    <>
      <PageIntro
        eyebrow="FRONTDESK / EPISODE PELAYANAN"
        title="Lokasi dan keputusan pelayanan tetap terlacak."
        description="Periksa identitas aktif, dokter penanggung jawab dan sumber klinis sebelum melanjutkan. Pulang klinis, keluar fisik, administrasi serta uang dibaca sebagai tahap berbeda."
        action={
          <Button
            size="sm"
            variant="outline"
            disabled={navigation.busy}
            onClick={() => {
              if (navigation.canLeave()) {
                navigation.clearDirty();
                setAction(null);
                setRevision(value => value + 1);
              }
            }}
          >
            Muat ulang konteks episode
          </Button>
        }
      />
      <AcuteLinks />
      <Feedback error={detail.error || command.error || clinical.error} message={command.message} />
      {detail.loading && <Text>Memuat episode dan identitas aktif…</Text>}
      {detail.data && item && (
        <>
          <Box bg="#ECF0F3" border="1px solid #CDD8DF" borderRadius="xl" p={{ base: "4", md: "6" }} mb="6">
            <Details>
              <Datum
                label="Pasien aktif / MRN"
                value={`${detail.data.patient.canonical.name} · ${detail.data.patient.canonical.mrn}`}
              />
              <Datum
                label="Referensi saat registrasi"
                value={`${item.patient_snapshot?.original?.name ?? "—"} · ${item.patient_snapshot?.original?.mrn ?? "—"}`}
              />
              <Datum label="Jenis / status episode">
                <HStack as="span" gap="2" flexWrap="wrap">
                  <AcuteStatus value={item.kind} />
                  <AcuteStatus value={item.status} />
                </HStack>
              </Datum>
              <Datum label="Unit saat ini" value={unitName} />
              <Datum label="Dokter penanggung jawab saat ini" value={doctorName} />
              <Datum label="Waktu registrasi" value={timeLabel(item.registered_at)} />
            </Details>
            <Text fontSize="11px" color="fg.muted">
              Versi episode {item.version} · versi identitas {detail.data.patient.canonical.version}
            </Text>
          </Box>
          <HStack as="nav" aria-label="Rincian episode" gap="3" flexWrap="wrap" mb="6">
            {[
              ["summary", "Keadaan episode"],
              ["clinical", "Sumber klinis"],
              ["history", "Riwayat lokasi & tahap"]
            ].map(([value, label]) => (
              <Button
                key={value}
                size="sm"
                colorPalette="brand"
                variant={tab === value ? "solid" : "outline"}
                disabled={navigation.busy}
                onClick={() => {
                  if (navigation.canLeave()) {
                    navigation.clearDirty();
                    setAction(null);
                    command.clear();
                    setTab(value);
                  }
                }}
              >
                {label}
              </Button>
            ))}
          </HStack>
          {tab === "summary" && (
            <>
              {(currentDoctor || triageNurse) && (
                <NursingAssessmentSummary key={`nursing:${revision}`} encounterID={item.id} />
              )}
              <Panel title="Tahap klinis, fisik dan administrasi">
                <Details>
                  <Datum label="Hasil klinis">
                    <AcuteStatus value={item.clinical_outcome} />
                  </Datum>
                  <Datum label="Waktu hasil klinis" value={timeLabel(item.outcome_at)} />
                  <Datum label="Keluar fisik" value={timeLabel(item.physical_exited_at)} />
                  <Datum label="Status administratif">
                    <AcuteStatus value={item.administrative_status} />
                  </Datum>
                  <Datum label="Rujukan / tujuan" value={item.destination_ref} />
                  <Datum label="Nomor episode" value={item.id} />
                  <Datum label="Kunjungan asal" value={item.parent_encounter_id} />
                </Details>
                <HStack gap="3" flexWrap="wrap">
                  <Button asChild size="sm" variant="outline">
                    <Link href="/beds">Periksa admisi dan penempatan bed</Link>
                  </Button>
                  <Button asChild size="sm" variant="outline">
                    <Link href="/billing">Periksa tagihan secara terpisah</Link>
                  </Button>
                  {session.permissions.includes("emr.read") && currentDoctor && (
                    <Button asChild size="sm" variant="outline">
                      <Link href={`/emr/encounters/${item.id}`}>Buka RME dokter penanggung jawab</Link>
                    </Button>
                  )}
                </HStack>
                <Text fontSize="11px" color="fg.muted" mt="4">
                  Status episode tidak mengubah receipt, invoice atau fakta pemberian obat. Sumber penempatan dan
                  transfer dapat ditelusuri pada workspace bed.
                </Text>
              </Panel>
              <DelegatePanel key={`delegate:${item.version}`} detail={detail.data} changed={changed} />
              {["emergency", "inpatient"].includes(item.kind) && (
                <ConsultationPanel key={`consult:${item.id}`} detail={detail.data} changed={changed} />
              )}
              <EpisodeDocumentsPanel key={`documents:${revision}`} item={item} />
              <EpisodeJourney episodeID={item.id} revision={revision} />
              <EpisodeCoveragePanel key={item.id + item.version} detail={detail.data} changed={changed} />
              {item.kind === "emergency" && <InpatientHandoffPanel detail={detail.data} canWrite={canWrite} />}
              {item.kind === "inpatient" && <InpatientAdmission detail={detail.data} />}
              <Panel title="Tindak lanjut episode">
                <HStack gap="3" flexWrap="wrap">
                  {item.kind === "emergency" && currentDoctor && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={item.status !== "active" || item.clinical_outcome !== "pending" || clinical.loading}
                      onClick={() => open("triage")}
                    >
                      Catat / tautkan triase
                    </Button>
                  )}
                  {triageNurse && (
                    <Button
                      size="sm"
                      colorPalette="brand"
                      disabled={
                        !["active", "waiting"].includes(item.status) ||
                        item.clinical_outcome !== "pending" ||
                        care.loading
                      }
                      onClick={() => open("triage")}
                    >
                      Isi triase (perawat)
                    </Button>
                  )}
                  {triageNurse && (
                    <Button asChild size="sm" variant="outline">
                      <Link href={`/care/encounters/${item.id}`} data-testid="igd-assessment-link">
                        Asesmen awal keperawatan (setelah triase)
                      </Link>
                    </Button>
                  )}
                  {currentDoctor && (
                    <Button
                      size="sm"
                      colorPalette="brand"
                      disabled={
                        !["active", "waiting"].includes(item.status) ||
                        item.clinical_outcome !== "pending" ||
                        clinical.loading
                      }
                      onClick={() => open("outcome")}
                    >
                      Catat hasil klinis
                    </Button>
                  )}
                  {canWrite && (item.kind === "emergency" || item.status === "waiting") && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={
                        item.clinical_outcome === "pending" || !!item.physical_exited_at || item.status === "cancelled"
                      }
                      onClick={() => open("physical-exit")}
                    >
                      Catat keluar fisik
                    </Button>
                  )}
                  {canReview && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={!item.physical_exited_at || item.administrative_status !== "registered"}
                      onClick={() => open("administrative-completion")}
                    >
                      Selesaikan administrasi
                    </Button>
                  )}
                  {canWrite && item.kind === "inpatient" && item.status === "waiting" && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={command.busy || item.clinical_outcome !== "pending"}
                      onClick={() => open("cancel")}
                    >
                      Batalkan permintaan yang belum ditempatkan
                    </Button>
                  )}
                </HStack>
                {!currentDoctor && (
                  <Text fontSize="12px" mt="4" color="fg.muted">
                    Triase dapat dicatat oleh dokter penanggung jawab atau perawat/bidan yang sedang bertugas di unit
                    IGD; hasil akhir klinis tetap oleh dokter penanggung jawab. Petugas administrasi menelaah referensi
                    minimum, tanpa membuka isi RME.
                  </Text>
                )}
              </Panel>
            </>
          )}
          {tab === "clinical" && (
            <Panel title="Referensi klinis final">
              {detail.data.clinical_references?.length ? (
                clinicalReferences.map((row, index) => (
                  <Box
                    key={`${row.document_id}:${index}`}
                    py="4"
                    borderTop="1px solid #DBE1E6"
                    data-record-id={row.document_id}
                  >
                    <Details>
                      <Datum label="Jenis sumber" value={row.kind} />
                      <Datum label="Waktu sumber" value={timeLabel(row.occurred_at)} />
                      <Datum label="Tingkat protokol" value={row.level_code} />
                      <Datum label="Dokumen final" value={row.document_id} />
                      <Datum label="SHA-256 sumber" value={row.sha256} />
                      <Datum label="Protokol" value={row.protocol_document_id} />
                    </Details>
                  </Box>
                ))
              ) : (
                <Text fontSize="12px">Belum ada referensi klinis final yang ditautkan pada episode ini.</Text>
              )}
            </Panel>
          )}
          {tab === "history" && (
            <Panel title="Histori episode dan lokasi">
              {detail.data.history?.map(row => (
                <Box key={row.id} py="4" borderTop="1px solid #DBE1E6">
                  <Details>
                    <Datum
                      label="Tahap / versi"
                      value={`${doctorHistoryLabels[row.action] ?? row.action} · v${row.version}`}
                    />
                    <Datum label="Waktu pencatatan" value={timeLabel(row.occurred_at)} />
                    {row.snapshot && (
                      <>
                        <Datum label="Unit pada versi ini" value={row.snapshot.unit_id} />
                        <Datum
                          label="Dokter pada versi ini"
                          value={row.snapshot.doctor_snapshot?.name ?? row.snapshot.doctor_staff_id}
                        />
                        <Datum label="Status">
                          <AcuteStatus value={row.snapshot.status} />
                        </Datum>
                      </>
                    )}
                  </Details>
                </Box>
              ))}
              {!detail.data.history?.length && <Text fontSize="12px">Belum ada histori yang dapat ditampilkan.</Text>}
            </Panel>
          )}
          {action === "triage" && triageNurse ? (
            care.data ? (
              <NurseTriageForm
                key={`${item.id}:${item.version}:nurse`}
                detail={detail.data}
                context={care.data.context}
                done={changed}
                cancel={() => {
                  navigation.clearDirty();
                  setAction(null);
                }}
              />
            ) : (
              <Notice>
                {care.error
                  ? `Triase perawat memerlukan penugasan shift aktif di unit IGD (menu Keperawatan): ${care.error}`
                  : "Memuat konteks keperawatan…"}
              </Notice>
            )
          ) : (
            action &&
            (action === "triage" || action === "outcome" ? (
              clinical.data ? (
                <ClinicalEpisodeForm
                  key={`${item.id}:${item.version}:${action}`}
                  mode={action}
                  detail={detail.data}
                  context={clinical.data.context}
                  done={changed}
                  cancel={() => {
                    navigation.clearDirty();
                    setAction(null);
                  }}
                />
              ) : (
                <Notice>Menunggu konteks RME dari dokter yang berwenang.</Notice>
              )
            ) : (
              <AdministrativeAction
                key={`${item.id}:${item.version}:${action}`}
                action={action}
                detail={detail.data}
                busy={command.busy}
                save={save}
                cancel={() => {
                  navigation.clearDirty();
                  setAction(null);
                }}
              />
            ))
          )}
        </>
      )}
    </>
  );
}
export function EpisodeWorkspace({ episodeID }: { episodeID: string }) {
  return useSession().permissions.includes("episodes.read") ? (
    <WorkspaceState>{() => <Content episodeID={episodeID} />}</WorkspaceState>
  ) : (
    <Notice>Akses episode belum diberikan untuk akun ini.</Notice>
  );
}
