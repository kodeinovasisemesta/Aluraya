"use client";

import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { Confirmation, Datum, Details, Evidence, Feedback, FormButtons, fv, jakartaInput, Panel, Select, TextField, timeLabel, useMutation, useWorkspaceNavigation, utcInput, WorkspaceState } from "@/features/billing/shared";
import type { Patient } from "@/features/billing/types";
import { EmergencyPatientPicker } from "./identity";
import { referenceOptions, useEpisodeReferences } from "./references";
import { AcuteLinks, episodeBase, uuid } from "./shared";
import type { Episode, EpisodeDetail } from "./types";
import { CoverageFields, coverageSelection } from "./coverage";
import { EpisodeBoard } from "./board";

function EpisodeList() { return <EpisodeBoard />; }

export function Registration({ cancel, origin }: { cancel: () => void; origin?: EpisodeDetail }) {
  const router = useRouter(), [selectedPatient, setPatient] = useState<Patient | null>(null), [kind, setKind] = useState(origin ? "inpatient" : "emergency");
  const patient = origin?.patient.canonical ?? selectedPatient;
  const [unitID, setUnitID] = useState(""), [doctorID, setDoctorID] = useState(""), [actionCode, setActionCode] = useState("");
  const [registeredAt, setRegisteredAt] = useState(jakartaInput), [error, setError] = useState(""), refs = useEpisodeReferences();
  const command = useMutation(() => {}, true);
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(""); if (!patient) return;
    try {
      const data = new FormData(event.currentTarget), parent = origin?.item.id ?? fv(data, "parent_encounter_id");
      if (parent && !uuid(parent)) throw new Error("Referensi kunjungan asal harus berupa pengenal kunjungan yang sah.");
      const result = await command.run<{ item: Episode }>(episodeBase, { kind, coverage: coverageSelection(data), patient_id: patient.id, patient_version: patient.version, identity_confirmed: true, unit_id: unitID, doctor_staff_id: doctorID, action_code: actionCode, registered_at: utcInput(fv(data, "registered_at")), ...(parent ? { parent_encounter_id: parent } : {}), ...(origin ? { parent_version: origin.item.version } : {}), reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref") }, "Episode dicatat dari identitas dan referensi pelayanan yang ditelaah.");
      if (result) router.push(`/acute/episodes/${result.item.id}`);
    } catch (e) { setError(e instanceof Error ? e.message : "Isian registrasi belum lengkap."); }
  }
  return <>{!origin && <EmergencyPatientPicker patient={patient} change={setPatient} />}<Panel title={origin ? "Ajukan rawat inap dari IGD" : "Registrasi IGD atau permintaan rawat inap"}>{origin ? <Details><Datum label="Pasien / No. RM" value={`${patient?.name} · ${patient?.mrn}`} /><Datum label="Episode IGD asal" value={origin.item.id} /><Datum label="Waktu masuk IGD" value={timeLabel(origin.item.registered_at)} /></Details> : <Text fontSize="12px" color="fg.muted" mb="4">IGD dapat dicatat dengan MPI sementara tanpa NIK atau pembayaran. Rawat inap dimulai sebagai episode menunggu penempatan; bed dikelola melalui admisi. Cocokkan dokter/unit dan waktu kejadian sebenarnya.</Text>}<Feedback error={error || command.error || refs.error} message={command.message} />{refs.loading && <Text fontSize="12px" mb="4">Memuat unit, dokter dan tindakan…</Text>}<form onSubmit={save}><fieldset disabled={command.busy || !patient || refs.loading || !!refs.error} style={{ border: 0, padding: 0, minWidth: 0 }}><Grid templateColumns={{ base: "1fr", md: "repeat(2,minmax(0,1fr))" }} gap="4">{!origin && <Select name="kind" label="Jenis pelayanan" value={kind} onChange={setKind} options={[{ value: "emergency", label: "IGD — registrasi cepat" }, { value: "inpatient", label: "Rawat inap — menunggu admisi" }]} />}<TextField name="registered_at" label="Waktu registrasi / kejadian (WIB)" type="datetime-local" value={registeredAt} onChange={setRegisteredAt} required /><Select name="unit_id" label="Unit pelayanan" value={unitID} onChange={setUnitID} options={referenceOptions(refs.units)} /><Select name="doctor_staff_id" label="Dokter penanggung jawab" value={doctorID} onChange={setDoctorID} options={referenceOptions(refs.doctors)} /><Select name="action_code" label="Tindakan / kewenangan unit" value={actionCode} onChange={setActionCode} options={referenceOptions(refs.actions, true)} />{!origin && <TextField name="parent_encounter_id" label="Kunjungan asal (opsional)" hint="ID rawat jalan/IGD milik pasien yang sama bila episode ini merupakan kelanjutannya." maxLength={36} />}</Grid><CoverageFields key={patient?.id} day={registeredAt.slice(0,10)} origin={origin} /><Evidence /><Confirmation>Saya mencocokkan identitas aktif pasien, waktu kejadian, dokter serta unit. Data administratif yang belum lengkap tidak dinyatakan sudah terverifikasi.</Confirmation><FormButtons busy={command.busy} label={origin ? "Buat episode rawat inap" : "Catat episode pelayanan"} cancel={cancel} disabled={!patient || !unitID || !doctorID || !actionCode} /></fieldset></form>{!patient && <Text fontSize="12px" mt="4" color="fg.muted">Pilih MPI atau catat identitas sementara sebelum registrasi.</Text>}<Text fontSize="11px" color="fg.muted" mt="4">Pilihan referensi memuat paling banyak 100 entri per sumber; kelayakan dokter/unit tetap diperiksa pada waktu pencatatan.</Text></Panel></>;
}

function Content() {
  const session = useSession(), navigation = useWorkspaceNavigation(), [tab, setTab] = useState("list");
  return <><PageIntro eyebrow="FRONTDESK / IGD DAN ADMISI" title="Pelayanan dimulai dari identitas yang jelas." description="Catat episode IGD atau permintaan rawat inap, lalu telusuri sumber klinis dan penempatan. Keputusan klinis, keluar fisik, administrasi dan pembayaran mempunyai jejak masing-masing." /><AcuteLinks /><HStack as="nav" aria-label="Ruang kerja episode" gap="3" flexWrap="wrap" mb="6">{[["list", "Daftar episode"], ["register", "Registrasi episode"]].map(([value, label]) => <Button key={value} size="sm" colorPalette="brand" variant={tab === value ? "solid" : "outline"} disabled={navigation.busy || value === "register" && !session.permissions.includes("episodes.write")} onClick={() => { if (navigation.canLeave()) { navigation.clearDirty(); setTab(value); } }}>{label}</Button>)}</HStack>{tab === "list" ? <EpisodeList /> : <Registration cancel={() => { navigation.clearDirty(); setTab("list"); }} />}<Text fontSize="11px" color="fg.muted" lineHeight="1.8" mt="6">Ruang kerja ini mencatat episode dan sumbernya. Rawat inap operasional memerlukan kesiapan keperawatan/eMAR, dukungan unit serta penerimaan SOP RS sesuai paket pilot.</Text></>;
}
export function AcuteWorkspace() { return useSession().permissions.includes("episodes.read") ? <WorkspaceState>{() => <Content />}</WorkspaceState> : <Notice>Akses episode IGD dan admisi belum diberikan pada akun ini.</Notice>; }
