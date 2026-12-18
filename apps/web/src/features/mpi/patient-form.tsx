"use client";

import { useRef, useState } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { identityLabels, kindLabels, sexLabels, sourceLabels } from "./shared";
import { patientFormValues, type PatientErrors } from "./patient-validation";
import type { Patient, PatientInput } from "./types";

export function readPatientForm(form: HTMLFormElement) {
  const result = patientFormValues(new FormData(form));
  // A partially filled date may be serialized as an empty optional value.
  for (const control of form.elements) {
    if (!(control instanceof HTMLInputElement) || !control.name) continue;
    if (control.validity.badInput) {
      result.errors[control.name] =
        control.type === "date"
          ? "Lengkapi tanggal lahir atau kosongkan kolom ini."
          : "Lengkapi tanggal dan jam hubungan atau kosongkan kolom ini.";
    } else if (control.validity.typeMismatch && control.type === "email") {
      result.errors[control.name] ??= "Periksa format email, misalnya nama@contoh.id.";
    }
  }
  return result;
}

export function readPatientInput(form: HTMLFormElement): PatientInput {
  const { input, errors } = readPatientForm(form);
  const message = Object.values(errors)[0];
  if (message) throw new Error(message);
  return input;
}

function localTime(value?: string | null) {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

export function PatientFields({
  initial,
  motherID,
  onStructureChange,
  errors = {},
}: {
  errors?: PatientErrors;
  initial?: Partial<Patient>;
  motherID?: string | null;
  onStructureChange?: () => void;
}) {
  const counter = useRef(1000);
  const [identifiers, setIdentifiers] = useState(() =>
    (initial?.identifiers?.length ? initial.identifiers : [{ system: "nik", value: "" }]).map((entry, index) => ({
      key: String(index),
      entry,
    })),
  );
  const [related, setRelated] = useState(() => (initial?.related_people ?? []).map((entry, index) => ({ key: String(index), entry })));
  return (
    <>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4">
        <Field.Root invalid={!!errors["name"]} required>
          <Field.Label>Nama / label identitas sementara</Field.Label>
          <Input name="name" defaultValue={initial?.name} required minLength={2} maxLength={200} autoComplete="off" />
          <Field.HelperText>Pasien tanpa identitas dapat memakai label sesuai SOP rumah sakit.</Field.HelperText>
          <Field.ErrorText>{errors["name"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["birth_date"]}>
          <Field.Label>Tanggal lahir (opsional)</Field.Label>
          <Input name="birth_date" type="date" defaultValue={initial?.birth_date?.slice(0, 10)} />
          <Field.HelperText>Kosongkan jika belum diketahui.</Field.HelperText>
          <Field.ErrorText>{errors["birth_date"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["sex"]} required>
          <Field.Label>Jenis kelamin</Field.Label>
          <NativeSelect.Root>
            <NativeSelect.Field name="sex" defaultValue={initial?.sex ?? "unknown"}>
              {Object.entries(sexLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
          <Field.ErrorText>{errors["sex"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["identity_kind"]} required>
          <Field.Label>Jenis identitas</Field.Label>
          <NativeSelect.Root>
            <NativeSelect.Field name="identity_kind" defaultValue={initial?.identity_kind ?? "known"}>
              {Object.entries(kindLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
          <Field.ErrorText>{errors["identity_kind"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["identity_status"]} required>
          <Field.Label>Status verifikasi</Field.Label>
          <NativeSelect.Root>
            <NativeSelect.Field name="identity_status" defaultValue={initial?.identity_status ?? "unverified"}>
              {Object.entries(identityLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
          <Field.ErrorText>{errors["identity_status"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["verification_source"]} required>
          <Field.Label>Sumber verifikasi</Field.Label>
          <NativeSelect.Root>
            <NativeSelect.Field name="verification_source" defaultValue={initial?.verification_source ?? "unknown"}>
              {Object.entries(sourceLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
          <Field.ErrorText>{errors["verification_source"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["evidence_note"]} gridColumn={{ md: "1 / -1" }}>
          <Field.Label>Catatan bukti / provenance</Field.Label>
          <Textarea name="evidence_note" defaultValue={initial?.evidence_note} maxLength={500} rows={2} />
          <Field.HelperText>Catat sumber pemeriksaan dan referensi dokumen yang digunakan.</Field.HelperText>
          <Field.ErrorText>{errors["evidence_note"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["phone"]}>
          <Field.Label>Telepon (opsional)</Field.Label>
          <Input name="phone" type="tel" defaultValue={initial?.phone} maxLength={40} autoComplete="off" />
          <Field.ErrorText>{errors["phone"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["email"]}>
          <Field.Label>Email (opsional)</Field.Label>
          <Input name="email" type="email" defaultValue={initial?.email} maxLength={254} autoComplete="off" />
          <Field.ErrorText>{errors["email"]}</Field.ErrorText>
        </Field.Root>
        <Field.Root invalid={!!errors["address"]} gridColumn={{ md: "1 / -1" }}>
          <Field.Label>Alamat (opsional)</Field.Label>
          <Textarea name="address" defaultValue={initial?.address} maxLength={1000} rows={2} />
          <Field.ErrorText>{errors["address"]}</Field.ErrorText>
        </Field.Root>
      </Grid>
      <Input
        type="hidden"
        name="infant_of_patient_id"
        value={motherID === undefined ? (initial?.infant_of_patient_id ?? "") : (motherID ?? "")}
        readOnly
      />
      <Box mt="6">
        <Text fontWeight="600" fontSize="14px" mb="2">
          Identifier alternatif
        </Text>
        <Text fontSize="12px" color="fg.muted" mb="4">
          NIK bersifat opsional. Jika diisi, gunakan tepat 16 digit tanpa spasi.
        </Text>
        {identifiers.map(({ key, entry }) => (
          <Grid key={key} templateColumns={{ base: "1fr", md: "1fr 2fr auto" }} alignItems="end" gap="3" mb="3">
            <Input type="hidden" name="identifier_rows" value={key} readOnly />
            <Field.Root invalid={!!errors[`identifier.${key}.system`]}>
              <Field.Label>Jenis</Field.Label>
              <Input name={`identifier.${key}.system`} defaultValue={entry.system} maxLength={80} />
              <Field.ErrorText>{errors[`identifier.${key}.system`]}</Field.ErrorText>
            </Field.Root>
            <Field.Root invalid={!!errors[`identifier.${key}.value`]}>
              <Field.Label>Nilai</Field.Label>
              <Input name={`identifier.${key}.value`} defaultValue={entry.value} maxLength={120} autoComplete="off" />
              <Field.ErrorText>{errors[`identifier.${key}.value`]}</Field.ErrorText>
            </Field.Root>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => {
                setIdentifiers((v) => v.filter((r) => r.key !== key));
                onStructureChange?.();
              }}
            >
              Hapus identifier
            </Button>
          </Grid>
        ))}
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={identifiers.length >= 20}
          onClick={() => {
            setIdentifiers((v) => [...v, { key: String(++counter.current), entry: { system: "", value: "" } }]);
            onStructureChange?.();
          }}
        >
          Tambah identifier
        </Button>
      </Box>
      <Box mt="6">
        <Text fontWeight="600" fontSize="14px" mb="2">
          Keluarga / penanggung jawab
        </Text>
        <Text fontSize="12px" color="fg.muted" mb="4">
          Hubungan dicatat bersama bukti. Akses portal pasien ditetapkan melalui proses terpisah.
        </Text>
        {related.map(({ key, entry }) => (
          <Box key={key} border="1px solid #DBE1E6" borderRadius="lg" p="4" mb="4">
            <Input type="hidden" name="related_rows" value={key} readOnly />
            <Input type="hidden" name={`related.${key}.related_patient_id`} value={entry.related_patient_id ?? ""} readOnly />
            <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="3">
              {[
                ["name", "Nama", entry.name],
                ["relationship", "Hubungan", entry.relationship],
                ["phone", "Telepon", entry.phone],
                ["email", "Email", entry.email],
                ["evidence_type", "Jenis bukti", entry.evidence_type],
                ["evidence_reference", "Referensi bukti", entry.evidence_reference],
              ].map(([field, label, value]) => (
                <Field.Root
                  invalid={!!errors[`related.${key}.${field}`]}
                  key={field}
                  required={["name", "relationship", "evidence_type", "evidence_reference"].includes(field!)}
                >
                  <Field.Label>{label}</Field.Label>
                  <Input
                    name={`related.${key}.${field}`}
                    defaultValue={value}
                    type={field === "email" ? "email" : "text"}
                    required={["name", "relationship", "evidence_type", "evidence_reference"].includes(field!)}
                    maxLength={200}
                    autoComplete="off"
                  />
                  <Field.ErrorText>{errors[`related.${key}.${field}`]}</Field.ErrorText>
                </Field.Root>
              ))}
              <Field.Root invalid={!!errors[`related.${key}.valid_from`]}>
                <Field.Label>Hubungan berlaku mulai (opsional)</Field.Label>
                <Input name={`related.${key}.valid_from`} type="datetime-local" defaultValue={localTime(entry.valid_from)} />
                <Field.ErrorText>{errors[`related.${key}.valid_from`]}</Field.ErrorText>
              </Field.Root>
              <Field.Root invalid={!!errors[`related.${key}.valid_until`]}>
                <Field.Label>Berlaku sampai (opsional)</Field.Label>
                <Input name={`related.${key}.valid_until`} type="datetime-local" defaultValue={localTime(entry.valid_until)} />
                <Field.HelperText>Pilih waktu setelah waktu mulai atau kosongkan jika belum diketahui.</Field.HelperText>
                <Field.ErrorText>{errors[`related.${key}.valid_until`]}</Field.ErrorText>
              </Field.Root>
            </Grid>
            <HStack mt="3">
              <Button
                type="button"
                size="xs"
                variant="ghost"
                onClick={() => {
                  setRelated((v) => v.filter((r) => r.key !== key));
                  onStructureChange?.();
                }}
              >
                Hapus hubungan
              </Button>
            </HStack>
          </Box>
        ))}
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={related.length >= 20}
          onClick={() => {
            setRelated((v) => [
              ...v,
              { key: String(++counter.current), entry: { name: "", relationship: "", evidence_type: "", evidence_reference: "" } },
            ]);
            onStructureChange?.();
          }}
        >
          Tambah hubungan
        </Button>
      </Box>
    </>
  );
}
