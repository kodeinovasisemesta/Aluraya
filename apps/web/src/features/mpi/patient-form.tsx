"use client";

import { useRef, useState } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { identityLabels, kindLabels, sexLabels, sourceLabels } from "./shared";
import type { Identifier, Patient, PatientInput, RelatedPerson } from "./types";

export function readPatientInput(form: HTMLFormElement): PatientInput {
  const data = new FormData(form), text = (key: string) => String(data.get(key) ?? "").trim();
  const identifiers: Identifier[] = [];
  for (const key of data.getAll("identifier_rows")) {
    const system = text(`identifier.${key}.system`), value = text(`identifier.${key}.value`);
    if (!value) continue;
    if (!system) throw new Error("Setiap identifier perlu jenis dan nilai.");
    identifiers.push({ system, value });
  }
  const related_people: RelatedPerson[] = [];
  for (const key of data.getAll("related_rows")) {
    const row: RelatedPerson = { name: text(`related.${key}.name`), relationship: text(`related.${key}.relationship`), related_patient_id: text(`related.${key}.related_patient_id`) || null, phone: text(`related.${key}.phone`), email: text(`related.${key}.email`), evidence_type: text(`related.${key}.evidence_type`), evidence_reference: text(`related.${key}.evidence_reference`) };
    if (!row.name || !row.relationship || !row.evidence_type || !row.evidence_reference) throw new Error("Lengkapi nama, hubungan, jenis dan referensi bukti anggota keluarga.");
    const from = text(`related.${key}.valid_from`), until = text(`related.${key}.valid_until`);
    if (from) row.valid_from = new Date(from).toISOString();
    if (until) row.valid_until = new Date(until).toISOString();
    related_people.push(row);
  }
  const input: PatientInput = { name: text("name"), birth_date: text("birth_date") || null, sex: text("sex") as Patient["sex"], identity_status: text("identity_status") as Patient["identity_status"], identity_kind: text("identity_kind") as Patient["identity_kind"], phone: text("phone"), email: text("email"), address: text("address"), verification_source: text("verification_source"), evidence_note: text("evidence_note"), identifiers, related_people };
  if (input.name.length < 2) throw new Error("Nama atau label identitas sementara minimal dua karakter.");
  if (input.identity_status === "verified" && (input.verification_source === "unknown" || input.evidence_note.length < 5)) throw new Error("Identitas terverifikasi memerlukan sumber dan catatan bukti minimal lima karakter.");
  if (input.identity_kind === "infant") input.infant_of_patient_id = text("infant_of_patient_id") || null;
  else input.infant_of_patient_id = null;
  return input;
}

function localTime(value?: string | null) {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

export function PatientFields({ initial, motherID, onStructureChange }: { initial?: Partial<Patient>; motherID?: string | null; onStructureChange?: () => void }) {
  const counter = useRef(1000);
  const [identifiers, setIdentifiers] = useState(() => (initial?.identifiers?.length ? initial.identifiers : [{ system: "nik", value: "" }]).map((entry, index) => ({ key: String(index), entry })));
  const [related, setRelated] = useState(() => (initial?.related_people ?? []).map((entry, index) => ({ key: String(index), entry })));
  return <>
    <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4">
      <Field.Root required><Field.Label>Nama / label identitas sementara</Field.Label><Input name="name" defaultValue={initial?.name} required minLength={2} maxLength={200} autoComplete="off" /><Field.HelperText>Pasien tanpa identitas dapat memakai label sesuai SOP rumah sakit.</Field.HelperText></Field.Root>
      <Field.Root><Field.Label>Tanggal lahir (opsional)</Field.Label><Input name="birth_date" type="date" defaultValue={initial?.birth_date?.slice(0, 10)} /><Field.HelperText>Kosongkan jika belum diketahui.</Field.HelperText></Field.Root>
      <Field.Root required><Field.Label>Jenis kelamin</Field.Label><NativeSelect.Root><NativeSelect.Field name="sex" defaultValue={initial?.sex ?? "unknown"}>{Object.entries(sexLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      <Field.Root required><Field.Label>Jenis identitas</Field.Label><NativeSelect.Root><NativeSelect.Field name="identity_kind" defaultValue={initial?.identity_kind ?? "known"}>{Object.entries(kindLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      <Field.Root required><Field.Label>Status verifikasi</Field.Label><NativeSelect.Root><NativeSelect.Field name="identity_status" defaultValue={initial?.identity_status ?? "unverified"}>{Object.entries(identityLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      <Field.Root required><Field.Label>Sumber verifikasi</Field.Label><NativeSelect.Root><NativeSelect.Field name="verification_source" defaultValue={initial?.verification_source ?? "unknown"}>{Object.entries(sourceLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      <Field.Root gridColumn={{ md: "1 / -1" }}><Field.Label>Catatan bukti / provenance</Field.Label><Textarea name="evidence_note" defaultValue={initial?.evidence_note} maxLength={500} rows={2} /><Field.HelperText>Catat sumber pemeriksaan dan referensi dokumen yang digunakan.</Field.HelperText></Field.Root>
      <Field.Root><Field.Label>Telepon (opsional)</Field.Label><Input name="phone" type="tel" defaultValue={initial?.phone} maxLength={40} autoComplete="off" /></Field.Root>
      <Field.Root><Field.Label>Email (opsional)</Field.Label><Input name="email" type="email" defaultValue={initial?.email} maxLength={254} autoComplete="off" /></Field.Root>
      <Field.Root gridColumn={{ md: "1 / -1" }}><Field.Label>Alamat (opsional)</Field.Label><Textarea name="address" defaultValue={initial?.address} maxLength={1000} rows={2} /></Field.Root>
    </Grid>
    <Input type="hidden" name="infant_of_patient_id" value={motherID === undefined ? initial?.infant_of_patient_id ?? "" : motherID ?? ""} readOnly />
    <Box mt="6"><Text fontWeight="600" fontSize="14px" mb="2">Identifier alternatif</Text><Text fontSize="12px" color="fg.muted" mb="4">NIK bersifat opsional. Tambahkan identifier sesuai jenis dan sumbernya.</Text>{identifiers.map(({ key, entry }) => <Grid key={key} templateColumns={{ base: "1fr", md: "1fr 2fr auto" }} alignItems="end" gap="3" mb="3"><Input type="hidden" name="identifier_rows" value={key} readOnly /><Field.Root><Field.Label>Jenis</Field.Label><Input name={`identifier.${key}.system`} defaultValue={entry.system} maxLength={80} /></Field.Root><Field.Root><Field.Label>Nilai</Field.Label><Input name={`identifier.${key}.value`} defaultValue={entry.value} maxLength={120} autoComplete="off" /></Field.Root><Button size="sm" variant="ghost" onClick={() => { setIdentifiers(v => v.filter(r => r.key !== key)); onStructureChange?.(); }}>Hapus identifier</Button></Grid>)}<Button size="sm" variant="outline" onClick={() => { setIdentifiers(v => [...v, { key: String(++counter.current), entry: { system: "", value: "" } }]); onStructureChange?.(); }}>Tambah identifier</Button></Box>
    <Box mt="6"><Text fontWeight="600" fontSize="14px" mb="2">Keluarga / penanggung jawab</Text><Text fontSize="12px" color="fg.muted" mb="4">Hubungan dicatat bersama bukti. Akses portal pasien ditetapkan melalui proses terpisah.</Text>{related.map(({ key, entry }) => <Box key={key} border="1px solid #DBE1E6" borderRadius="lg" p="4" mb="4"><Input type="hidden" name="related_rows" value={key} readOnly /><Input type="hidden" name={`related.${key}.related_patient_id`} value={entry.related_patient_id ?? ""} readOnly /><Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="3">{[["name", "Nama", entry.name], ["relationship", "Hubungan", entry.relationship], ["phone", "Telepon", entry.phone], ["email", "Email", entry.email], ["evidence_type", "Jenis bukti", entry.evidence_type], ["evidence_reference", "Referensi bukti", entry.evidence_reference]].map(([field, label, value]) => <Field.Root key={field} required={["name", "relationship", "evidence_type", "evidence_reference"].includes(field!)}><Field.Label>{label}</Field.Label><Input name={`related.${key}.${field}`} defaultValue={value} type={field === "email" ? "email" : "text"} required={["name", "relationship", "evidence_type", "evidence_reference"].includes(field!)} maxLength={200} autoComplete="off" /></Field.Root>)}<Field.Root><Field.Label>Hubungan berlaku mulai (opsional)</Field.Label><Input name={`related.${key}.valid_from`} type="datetime-local" defaultValue={localTime(entry.valid_from)} /></Field.Root><Field.Root><Field.Label>Berlaku sampai (opsional)</Field.Label><Input name={`related.${key}.valid_until`} type="datetime-local" defaultValue={localTime(entry.valid_until)} /></Field.Root></Grid><HStack mt="3"><Button size="xs" variant="ghost" onClick={() => { setRelated(v => v.filter(r => r.key !== key)); onStructureChange?.(); }}>Hapus hubungan</Button></HStack></Box>)}<Button size="sm" variant="outline" onClick={() => { setRelated(v => [...v, { key: String(++counter.current), entry: { name: "", relationship: "", evidence_type: "", evidence_reference: "" } }]); onStructureChange?.(); }}>Tambah hubungan</Button></Box>
  </>;
}
