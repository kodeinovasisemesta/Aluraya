"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { CorrectionReview } from "./corrections";
import { IHSPatientPanel } from "./ihs-panel";
import { PatientMergeHistory } from "./history";
import { PatientFields, readPatientInput } from "./patient-form";
import { PatientSearch } from "./search";
import { PatientHeader } from "@/components/platform/patient-header";
import { Datum, errorMessage, identityLabels, kindLabels, MpiGate, MpiNav, Panel, PatientIdentity, shortID, sourceLabels, stateLabels, timeLabel } from "./shared";
import type { Correction, ListResult, Patient, PatientInput, PatientResult, Snapshot } from "./types";
import { PatientVisits } from "@/features/frontdesk/encounters";

function CorrectionEditor({ patient, onDone }: { patient: Patient; onDone: () => void | Promise<void> }) {
  const session = useSession(), baseline = useRef<PatientInput | null>(null);
  const [busy, setBusy] = useState(false), [error, setError] = useState(""), [mother, setMother] = useState<Patient | null>(null), [motherSearch, setMotherSearch] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    try {
      const form = event.currentTarget, input = readPatientInput(form), data = new FormData(form), patch: Partial<PatientInput> = {};
      for (const key of Object.keys(input) as (keyof PatientInput)[]) {
        if (key === "verification_source" || key === "evidence_note") continue;
        if (JSON.stringify(input[key]) !== JSON.stringify(baseline.current?.[key])) Object.assign(patch, { [key]: input[key] });
      }
      if (!Object.keys(patch).length) throw new Error("Ubah minimal satu data identitas sebelum mengajukan koreksi.");
      setBusy(true);
      await apiRequest(`mpi/patients/${patient.id}/corrections`, { method: "POST", body: JSON.stringify({ version: patient.version, reason: String(data.get("reason") ?? "").trim(), verification_source: input.verification_source, evidence_note: input.evidence_note, patch }) }, session.csrf_token);
      await onDone();
    } catch (error) { setError(errorMessage(error)); } finally { setBusy(false); }
  }
  return <Panel title="Ajukan koreksi identitas"><Text fontSize="12px" color="fg.muted" mb="4">Usulan menggunakan versi pasien {patient.version}. Data berubah setelah persetujuan petugas lain. Periksa kembali sumber bukti untuk perubahan ini.</Text><HStack mb="4" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy} onClick={() => setMotherSearch(v => !v)}>Pilih MPI ibu untuk koreksi relasi bayi</Button>{mother && <Text fontSize="12px">Ibu: {mother.name} · {mother.mrn}</Text>}</HStack>
    {motherSearch && <PatientSearch title="Cari MPI ibu" selectLabel="Pilih sebagai ibu" onSelect={p => { setMother(p); setMotherSearch(false); }} />}
    <form onSubmit={submit} ref={form => { if (form && !baseline.current) { try { baseline.current = readPatientInput(form); } catch { baseline.current = null; } } }}><fieldset disabled={busy} style={{ border: 0, padding: 0, margin: 0 }}><PatientFields initial={patient} motherID={mother?.id} /><Field.Root required mt="6"><Field.Label>Alasan koreksi</Field.Label><Textarea name="reason" required minLength={10} maxLength={500} rows={3} /></Field.Root><Button type="submit" colorPalette="brand" size="sm" mt="5" loading={busy}>Ajukan ke reviewer</Button></fieldset></form>{error && <Notice error>{error}</Notice>}
  </Panel>;
}

function PatientData({ patient }: { patient: Patient }) {
  return <Panel title="Kontak, hubungan dan bukti identitas"><Grid templateColumns={{ base: "1fr", md: "repeat(3, 1fr)" }} gap="5"><Datum label="Email" value={patient.email} /><Datum label="Alamat" value={patient.address} /><Datum label="Sumber verifikasi" value={sourceLabels[patient.verification_source ?? "unknown"]} /><Datum label="Catatan bukti" value={patient.evidence_note} /><Datum label="Verifikasi terakhir" value={timeLabel(patient.verified_at)} /><Datum label="ID pasien" value={patient.id} /></Grid>{patient.infant_of_patient_id && <Button asChild size="sm" variant="outline" mt="5"><Link href={`/patients/${patient.infant_of_patient_id}`}>Lihat MPI ibu</Link></Button>}<Text fontWeight="600" fontSize="13px" mt="6" mb="3">Keluarga / penanggung jawab</Text>{!patient.related_people?.length ? <Text fontSize="12px" color="fg.muted">Belum ada hubungan yang dicatat.</Text> : patient.related_people.map((person, i) => <Box key={person.id ?? i} borderTop="1px solid #DEE4E8" py="4"><Grid templateColumns={{ base: "1fr", md: "1fr 1fr 1fr" }} gap="4"><Datum label={person.relationship} value={person.name} /><Datum label="Telepon / email" value={[person.phone, person.email].filter(Boolean).join(" · ")} /><Datum label="Bukti hubungan" value={`${person.evidence_type} · ${person.evidence_reference}`} /><Datum label="Berlaku mulai" value={timeLabel(person.valid_from)} /><Datum label="Berlaku sampai" value={timeLabel(person.valid_until)} /></Grid></Box>)}</Panel>;
}

function Detail({ patientID }: { patientID: string }) {
  const [result, setResult] = useState<PatientResult | null>(null), [corrections, setCorrections] = useState<Correction[]>([]), [snapshots, setSnapshots] = useState<Snapshot[]>([]);
  const [selected, setSelected] = useState<Correction | null>(null), [snapshot, setSnapshot] = useState<Snapshot | null>(null), [editing, setEditing] = useState(false);
  const [loading, setLoading] = useState(true), [error, setError] = useState(""), [message, setMessage] = useState("");
  const session = useSession();
  const [scope, setScope] = useState<"canonical" | "original">("canonical"), [correctionOffset, setCorrectionOffset] = useState(0), [snapshotOffset, setSnapshotOffset] = useState(0);
  const historyLimit = 20;
  const sequence = useRef(0);
  const load = useCallback(() => {
    const request = ++sequence.current;
    return apiRequest<PatientResult>(`mpi/patients/${patientID}`).then(async patient => {
      if (request !== sequence.current) return;
      setError("");
      setResult(patient); setSelected(null); setSnapshot(null);
      const id = scope === "original" ? patient.patient.id : patient.canonical_patient.id;
      const history = await Promise.allSettled([apiRequest<ListResult<Correction>>(`mpi/patients/${id}/corrections?limit=${historyLimit}&offset=${correctionOffset}`), apiRequest<ListResult<Snapshot>>(`mpi/patients/${id}/snapshots?limit=${historyLimit}&offset=${snapshotOffset}`)]);
      if (request !== sequence.current) return;
      if (history[0].status === "fulfilled") setCorrections(history[0].value.items ?? []);
      if (history[1].status === "fulfilled") setSnapshots(history[1].value.items ?? []);
      if (history.some(v => v.status === "rejected")) setError("Identitas berhasil dimuat; sebagian riwayat belum dapat diambil. Muat ulang untuk mencoba kembali.");
    }).catch(error => { if (request === sequence.current) setError(errorMessage(error)); }).finally(() => { if (request === sequence.current) setLoading(false); });
  }, [patientID, scope, correctionOffset, snapshotOffset]);
  useEffect(() => { void load(); }, [load]);
  async function done() { setSelected(null); setEditing(false); setMessage("Perubahan dicatat. Usulan yang belum disetujui tetap menunggu reviewer."); await load(); }
  const patient = result?.canonical_patient;
  const historyPatient = scope === "original" ? result?.patient : patient;
  return <><PageIntro backHref="/patients" title="Identitas dan riwayatnya." description="Cocokkan pengenal pasien. Setiap koreksi, alias dan versi identitas dapat ditelusuri kembali." action={<HStack gap="2"><Button asChild size="sm" variant="outline" bg="white"><Link href={`/patients/${patientID}/label`}>Cetak label</Link></Button><Button size="sm" variant="outline" bg="white" loading={loading} onClick={() => { setLoading(true); void load(); }}>Muat ulang</Button></HStack>} /><MpiNav />{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}{!patient ? <Notice>{loading ? "Memuat identitas pasien…" : "Identitas belum tersedia."}</Notice> : <>
    {result.redirected && <><Notice>Anda membuka ID lama / alias. Identitas kanonis saat ini adalah <strong>{patient.name} · MRN {patient.mrn}</strong>. Periksa pengenal sebelum melanjutkan.</Notice><Box mb="4"><PatientIdentity patient={result.patient} heading="CATATAN ASAL / ID LAMA" /></Box></>}
    <PatientHeader name={patient.name} mrn={patient.mrn} birthDate={patient.birth_date} sex={patient.sex}
      badges={[{ label: identityLabels[patient.identity_status], tone: patient.identity_status === "verified" ? "success" : patient.identity_status === "temporary" ? "warning" : "neutral" }, { label: kindLabels[patient.identity_kind], tone: "primary" }, { label: `${stateLabels[patient.status]} · versi ${patient.version}`, tone: "neutral" }]}
      visit={[{ label: "Telepon", value: patient.phone || "—" }, { label: "Identifier", value: (patient.identifiers ?? []).map(v => `${v.system}: ${v.value}`).join(" · ") || "—" }, { label: "Identitas", value: "Kanonis" }]} /><PatientData patient={patient} />
    <IHSPatientPanel patient={patient} />
    <PatientVisits patientId={patient.id} />
    {!!result.alias_chain?.length && <Panel title="Jejak alias"><HStack flexWrap="wrap">{result.alias_chain.map(id => <Button key={id} asChild size="xs" variant="outline"><Link href={`/patients/${id}`}>{id === patient.id ? "Kanonis" : "ID lama"} {shortID(id)}</Link></Button>)}</HStack></Panel>}
    {session.permissions.includes("mpi.write") && <HStack mb="5"><Button size="sm" colorPalette="brand" onClick={() => setEditing(v => !v)}>{editing ? "Tutup formulir koreksi" : "Ajukan koreksi identitas"}</Button></HStack>}
    {editing && <CorrectionEditor key={`${patient.id}:${patient.version}`} patient={patient} onDone={done} />}
    {result.redirected && <HStack mb="5" flexWrap="wrap"><Button size="sm" colorPalette="brand" variant={scope === "canonical" ? "solid" : "outline"} onClick={() => { setScope("canonical"); setCorrectionOffset(0); setSnapshotOffset(0); setSelected(null); setSnapshot(null); setCorrections([]); setSnapshots([]); setLoading(true); }}>Riwayat identitas kanonis</Button><Button size="sm" colorPalette="brand" variant={scope === "original" ? "solid" : "outline"} onClick={() => { setScope("original"); setCorrectionOffset(0); setSnapshotOffset(0); setSelected(null); setSnapshot(null); setCorrections([]); setSnapshots([]); setLoading(true); }}>Riwayat catatan asal / ID lama</Button></HStack>}
    <Panel title={`Usulan dan riwayat koreksi — ${historyPatient?.mrn ?? ""}`}><Box overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Diajukan</Table.ColumnHeader><Table.ColumnHeader>Alasan</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{corrections.map(c => <Table.Row key={c.id}><Table.Cell>{timeLabel(c.created_at)}</Table.Cell><Table.Cell maxW="350px" whiteSpace="pre-wrap">{c.reason}</Table.Cell><Table.Cell>{stateLabels[c.status]}</Table.Cell><Table.Cell><Button size="xs" variant="outline" onClick={() => setSelected(c)}>Lihat usulan</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>{!corrections.length && <Text color="fg.muted" fontSize="12px">Belum ada usulan koreksi.</Text>}<HStack justify="space-between" mt="4" flexWrap="wrap"><Button size="xs" variant="outline" disabled={loading || correctionOffset === 0} onClick={() => { setCorrectionOffset(Math.max(0, correctionOffset - historyLimit)); setSelected(null); setLoading(true); }}>Sebelumnya</Button><Text fontSize="11px" color="fg.muted">Halaman {correctionOffset / historyLimit + 1}</Text><Button size="xs" variant="outline" disabled={loading || corrections.length < historyLimit} onClick={() => { setCorrectionOffset(correctionOffset + historyLimit); setSelected(null); setLoading(true); }}>Berikutnya</Button></HStack></Panel>
    {selected && historyPatient && <CorrectionReview key={`${selected.id}:${selected.version}`} correction={selected} patient={historyPatient} onDone={done} />}
    <Panel title={`Versi identitas tersimpan — ${historyPatient?.mrn ?? ""}`}><HStack flexWrap="wrap">{snapshots.map(s => <Button key={s.id} size="sm" variant="outline" onClick={() => setSnapshot(s)}>Versi {s.version} · {timeLabel(s.created_at)}</Button>)}</HStack>{!snapshots.length && <Text color="fg.muted" fontSize="12px">Belum ada snapshot yang tersedia.</Text>}{snapshot && <Box mt="5"><Text fontSize="12px" mb="3">{snapshot.kind} · {snapshot.reason}</Text><PatientIdentity patient={snapshot.payload} heading={`SNAPSHOT VERSI ${snapshot.version}`} /><Button size="xs" variant="ghost" mt="3" onClick={() => setSnapshot(null)}>Tutup versi</Button></Box>}<HStack justify="space-between" mt="4" flexWrap="wrap"><Button size="xs" variant="outline" disabled={loading || snapshotOffset === 0} onClick={() => { setSnapshotOffset(Math.max(0, snapshotOffset - historyLimit)); setSnapshot(null); setLoading(true); }}>Sebelumnya</Button><Text fontSize="11px" color="fg.muted">Halaman {snapshotOffset / historyLimit + 1}</Text><Button size="xs" variant="outline" disabled={loading || snapshots.length < historyLimit} onClick={() => { setSnapshotOffset(snapshotOffset + historyLimit); setSnapshot(null); setLoading(true); }}>Berikutnya</Button></HStack></Panel>
    {historyPatient && <PatientMergeHistory patientID={historyPatient.id} />}
  </>}</>;
}

export function PatientDetail({ patientID }: { patientID: string }) { return <MpiGate><Detail key={patientID} patientID={patientID} /></MpiGate>; }
