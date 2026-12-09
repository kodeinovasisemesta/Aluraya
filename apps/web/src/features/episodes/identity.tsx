"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { Confirmation, Feedback, FormButtons, fv, Narrative, Panel, Select, TextField, useMutation } from "@/features/billing/shared";
import { PatientLookup } from "@/features/billing/patient";
import type { Patient } from "@/features/billing/types";

export function EmergencyPatientPicker({ patient, change }: { patient: Patient | null; change: (patient: Patient | null) => void }) {
  const session = useSession(), [temporary, setTemporary] = useState(false), command = useMutation(() => {}, true);
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const data = new FormData(event.currentTarget);
    const result = await command.run<{ patient: Patient }>("mpi/patients", { name: fv(data, "temporary_name"), sex: fv(data, "temporary_sex"), identity_status: "temporary", identity_kind: "unknown", verification_source: "unknown", evidence_note: fv(data, "temporary_evidence") }, "Identitas sementara dicatat; cocokkan MRN sebelum registrasi IGD.", "POST", false, true);
    if (result) { change(result.patient); setTemporary(false); }
  }
  return <Panel title="Cocokkan identitas pasien"><PatientLookup selected={patient} change={change} disabled={command.busy} />{!patient && session.permissions.includes("mpi.write") && <Box mt="5"><Button size="sm" variant="outline" disabled={command.busy} onClick={() => setTemporary(value => !value)}>{temporary ? "Tutup identitas sementara" : "Pasien belum dikenal: identitas sementara"}</Button><Text mt="3" fontSize="12px" color="fg.muted">NIK dan tanggal lahir tidak wajib untuk identitas sementara. Gunakan label serta pembeda sesuai SOP RS; koreksi/merge tetap melalui MPI.</Text></Box>}<Feedback error={command.error} message={command.message} />{temporary && !patient && <form onSubmit={create}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}><Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4" mt="5"><TextField name="temporary_name" label="Label identitas sementara" required maxLength={200} /><Select name="temporary_sex" label="Jenis kelamin yang diketahui" initial="unknown" options={[{ value: "unknown", label: "Belum diketahui" }, { value: "male", label: "Laki-laki" }, { value: "female", label: "Perempuan" }, { value: "other", label: "Lainnya" }]} /></Grid><Narrative name="temporary_evidence" label="Sumber dan pembeda identitas sementara" required minLength={10} maxLength={500} /><Confirmation>Saya telah memeriksa identitas/kandidat yang tersedia dan mencatat label pembeda sesuai SOP untuk pasien yang belum dikenal.</Confirmation><HStack><FormButtons busy={command.busy} label="Catat identitas sementara" cancel={() => setTemporary(false)} /></HStack></fieldset></form>}</Panel>;
}
