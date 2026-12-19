"use client";

import { useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Box, Button, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { usePrivacy } from "@/components/platform/privacy";
import { Confirmation, Feedback, FormButtons, fv, Narrative, Panel, Select, TextField, useDetail, useMutation } from "@/features/billing/shared";
import { episodeBase } from "./shared";
import { canDelegate, leaveDelegatedNote } from "./doctor-duty-rules";
import { patientContext, type Episode, type EpisodeDetail } from "./types";

// Reason and evidence are prefilled for the common case and stay editable.
function HandoverFields({ reason, evidence }: { reason: string; evidence: string }) {
  return <>
    <Narrative name="reason" label="Alasan" required minLength={10} maxLength={1000} initial={reason} />
    <TextField name="evidence_ref" label="Referensi bukti (misalnya nomor serah terima jaga)" required maxLength={500} initial={evidence} />
  </>;
}

/** Ambil alih dari papan IGD oleh dokter yang bertugas di unit pasien. */
export function TakeOverForm({ item, done, cancel }: { item: Episode; done: () => void; cancel: () => void }) {
  const { display } = usePrivacy();
  const command = useMutation(done);
  const patient = item.patient_snapshot?.canonical;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    await command.run(`${episodeBase}/${item.id}/take-over`, {
      patient_id: patient?.id, patient_version: patient?.version, identity_confirmed: true, version: item.version,
      reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref"),
    }, "Pasien sekarang menjadi tanggung jawab Anda.");
  }
  return <Box ref={(node: HTMLDivElement | null) => { node?.scrollIntoView({ block: "start", behavior: "smooth" }); }}><Panel title={`Ambil alih ${patient?.name ? display(patient.name) : "pasien"}`}>
    <Text fontSize="12px" color="fg.muted" mb="4">Anda menjadi dokter penanggung jawab. Dokter sebelumnya ({item.doctor_snapshot?.name ?? "—"}) tidak lagi bisa mencatat RME pasien ini. Server memeriksa penugasan, STR/SIP dan kewenangan Anda di unit ini.</Text>
    <Feedback error={command.error} />
    <form onSubmit={submit}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
      <HandoverFields reason="Dokter jaga IGD mengambil alih penanganan pasien" evidence="SERAH-TERIMA-JAGA-IGD" />
      <Confirmation>Saya mencocokkan identitas pasien ({patient?.mrn ?? "—"}) dan bersedia menjadi dokter penanggung jawab.</Confirmation>
      <FormButtons busy={command.busy} label="Ambil alih pasien" cancel={cancel} />
    </fieldset></form>
  </Panel></Box>;
}

type Candidate = { id: string; name: string; employee_code?: string };

/** Delegasi oleh dokter penanggung jawab ke dokter lain yang berwenang di unit itu. */
export function DelegatePanel({ detail, changed }: { detail: EpisodeDetail; changed: () => void }) {
  const session = useSession(), item = detail.item;
  const allowed = canDelegate(item, session.user.id, session.permissions, session.user.role === "admin");
  const [open, setOpen] = useState(false);
  const candidates = useDetail<{ items: Candidate[] }>(`${episodeBase}/${item.id}/doctor-candidates`, item.version, allowed && open);
  const router = useRouter();
  const admin = session.user.role === "admin";
  const target = useRef("");
  // A doctor who hands the patient over loses access to this page; an
  // administrator stays and sees the new doctor.
  const command = useMutation(() => {
    setOpen(false);
    if (admin) { changed(); return; }
    leaveDelegatedNote(window.sessionStorage, target.current);
    router.replace("/acute");
  });
  if (!allowed) return null;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    target.current = (candidates.data?.items.find(row => row.id === fv(data, "doctor_staff_id"))?.name ?? "");
    await command.run(`${episodeBase}/${item.id}/delegate`, {
      ...patientContext(detail), doctor_staff_id: fv(data, "doctor_staff_id"), reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref"),
    }, "Pasien didelegasikan; dokter tujuan kini menjadi penanggung jawab.");
  }
  const options = (candidates.data?.items ?? []).map(row => ({ value: row.id, label: row.employee_code ? `${row.name} · ${row.employee_code}` : row.name }));
  return <Panel title="Dokter penanggung jawab">
    <Feedback error={command.error || candidates.error} message={command.message} />
    {!open && <Box>
      <Text fontSize="12px" color="fg.muted" mb="3">Serahkan pasien ke dokter lain yang punya penugasan dan kewenangan di unit ini, misalnya saat pergantian jaga.</Text>
      <Button size="sm" variant="outline" onClick={() => { command.clear(); setOpen(true); }}>Delegasikan ke dokter lain</Button>
    </Box>}
    {open && <form onSubmit={submit}><fieldset disabled={command.busy || candidates.loading} style={{ border: 0, padding: 0, minWidth: 0 }}>
      <Select name="doctor_staff_id" label="Dokter tujuan" options={options} empty={candidates.loading ? "Memuat dokter yang berwenang…" : options.length ? "Pilih dokter…" : "Tidak ada dokter lain yang berwenang saat ini"} />
      <HandoverFields reason="Pergantian jaga dokter IGD, pasien diserahkan" evidence="SERAH-TERIMA-JAGA-IGD" />
      <Confirmation>Saya sudah menyampaikan kondisi pasien kepada dokter tujuan. Setelah disimpan, saya tidak lagi menjadi dokter penanggung jawab.</Confirmation>
      <FormButtons busy={command.busy} label="Delegasikan" cancel={() => setOpen(false)} disabled={!options.length} />
    </fieldset></form>}
  </Panel>;
}
