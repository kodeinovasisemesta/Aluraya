"use client";

import { Box, Grid, Text } from "@chakra-ui/react";
import { Datum, Details, timeLabel, useMutation } from "@/features/billing/shared";
import { CareForm, careBase, type CareField } from "./shared";
import { contextInput, type CareContext, type NursingAssessment } from "./types";
import { utcInput } from "@/features/billing/shared";

const vitalFields = [
  { code: "systolic", label: "Tekanan darah sistolik (mmHg)", unit: "mmHg" },
  { code: "diastolic", label: "Tekanan darah diastolik (mmHg)", unit: "mmHg" },
  { code: "pulse", label: "Nadi (kali/menit)", unit: "kali/menit" },
  { code: "respiratory_rate", label: "Frekuensi napas (kali/menit)", unit: "kali/menit" },
  { code: "temperature", label: "Suhu (°C)", unit: "°C" },
  { code: "oxygen_saturation", label: "Saturasi oksigen (%)", unit: "%" },
  { code: "weight", label: "Berat badan (kg)", unit: "kg" },
  { code: "height", label: "Tinggi badan (cm)", unit: "cm" },
];

export function AssessmentDetails({ assessment }: { assessment: NursingAssessment }) {
  const allergyLabels = { present: "Ada", denied: "Disangkal", unknown: "Belum diketahui" };
  return <Box mt="4"><Details>
    <Datum label="Keluhan utama" value={assessment.complaint} />
    <Datum label="Riwayat alergi" value={allergyLabels[assessment.allergy.status]} />
    <Datum label="Sumber riwayat alergi" value={assessment.allergy.source} />
    {assessment.allergy.status === "present" && <>
      <Datum label="Zat penyebab" value={assessment.allergy.allergen} />
      <Datum label="Reaksi yang dilaporkan" value={assessment.allergy.reaction} />
    </>}
    <Datum label="Pencatat" value={assessment.recorded_by_name} />
  </Details>
  <Text fontWeight="600" fontSize="sm" mt="4" mb="2">Tanda vital</Text>
  {assessment.vitals.length ? <Grid templateColumns={{ base: "1fr", md: "repeat(2,minmax(0,1fr))" }} gap="3">
    {assessment.vitals.map(vital => <Datum key={vital.code} label={vitalFields.find(field => field.code === vital.code)?.label ?? vital.code} value={`${vital.value} ${vital.unit} · ${timeLabel(vital.occurred_at)}`} />)}
  </Grid> : <Text fontSize="sm">Tidak ada tanda vital yang dicatat.</Text>}
  </Box>;
}

export function AssessmentForm({ context, changed, cancel }: { context: CareContext; changed: () => void; cancel: () => void }) {
  const command = useMutation(() => { cancel(); changed(); });
  const fields: CareField[] = [
    { name: "complaint", label: "Keluhan utama", type: "narrative", minLength: 2, maxLength: 4000 },
    { name: "event_at", label: "Waktu asesmen dan pengukuran (WIB)", type: "datetime-local" },
    ...vitalFields.map(field => ({ name: field.code, label: field.label, required: false, maxLength: 7, hint: "Isi angka jika diukur. Gunakan titik untuk desimal." })),
    { name: "allergy_status", label: "Riwayat alergi", type: "select", options: [
      { value: "present", label: "Ada" }, { value: "denied", label: "Disangkal" }, { value: "unknown", label: "Belum diketahui" },
    ] },
    { name: "allergen", label: "Zat penyebab alergi", required: false, maxLength: 500, hint: "Wajib diisi jika riwayat alergi ada." },
    { name: "reaction", label: "Reaksi yang dilaporkan", required: false, maxLength: 1000, hint: "Wajib diisi jika riwayat alergi ada." },
    { name: "allergy_source", label: "Sumber riwayat alergi", maxLength: 500, hint: "Contoh: pasien, keluarga, atau rekam medis." },
    { name: "text", label: "Catatan tambahan", type: "narrative", required: false, maxLength: 12000 },
    { name: "late_reason", label: "Alasan pencatatan terlambat / downtime", type: "narrative", required: false, maxLength: 1000 },
  ];
  async function save(values: Record<string, string>) {
    const eventAt = utcInput(values.event_at);
    const vitals = vitalFields.filter(field => values[field.code]).map(field => ({
      code: field.code, value: values[field.code].trim(), unit: field.unit, occurred_at: eventAt,
    }));
    await command.run(`${careBase}/encounters/${context.encounter.id}/notes`, {
      ...contextInput(context), reason: values.reason, evidence_ref: values.evidence_ref,
      kind: "assessment", title: "Asesmen awal keperawatan", text: values.text || values.complaint,
      event_at: eventAt, late_reason: values.late_reason,
      assessment: { complaint: values.complaint, vitals, allergy: {
        status: values.allergy_status, allergen: values.allergen, reaction: values.reaction, source: values.allergy_source,
      } },
    }, "Draft asesmen tercatat. Periksa isi sebelum finalisasi.");
  }
  return <><CareForm title="Asesmen awal rawat jalan" fields={fields} save={save} cancel={cancel} busy={command.busy} label="Simpan draft asesmen" description="Catat hasil pengukuran pada waktu yang dipilih. Riwayat alergi ini memerlukan rekonsiliasi dokter." />
    {command.error && <Text role="alert" color="red.700">{command.error}</Text>}
  </>;
}
