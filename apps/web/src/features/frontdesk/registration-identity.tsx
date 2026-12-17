"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text, VStack } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { PatientRegistration } from "@/features/mpi/registration";
import { usePatientSearch } from "@/features/mpi/search";
import { MpiGate, Panel, PatientIdentity } from "@/features/mpi/shared";
import type { Patient, SearchInput } from "@/features/mpi/types";

type Mode = "mrn" | "nik" | "demographics";
type Selection = { demoMRN?: string; onSelect: (patient: Patient) => void; onCancel?: () => void; allowCreate?: boolean };

function IdentityLookup({ onSelect, onCancel, allowCreate = true, demoMRN }: Selection) {
  const session = useSession();
  const [mode, setMode] = useState<Mode>("mrn");
  const [lookup, setLookup] = useState(demoMRN ?? "");
  const [name, setName] = useState("");
  const [dob, setDob] = useState("");
  const [newPatient, setNewPatient] = useState<Partial<Patient> | null>(null);
  const { items, criteria, offset, hasMore, busy, error, setError, limit, clear, search } = usePatientSearch();

  function findPatient(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    let input: SearchInput;
    if (mode === "demographics") {
      if (name.trim().length < 2) {
        setError("Isi nama pasien dengan sedikitnya dua karakter.");
        return;
      }
      input = { name: name.trim() };
      if (dob) input.birth_date = dob;
    } else if (mode === "nik") {
      input = { identifier: { system: "nik", value: lookup.trim() } };
    } else {
      input = { mrn: lookup.trim() };
    }
    void search(input);
  }

  function beginRegistration() {
    clear();
    if (mode === "nik" && /^\d{16}$/.test(lookup.trim())) {
      setNewPatient({ identifiers: [{ system: "nik", value: lookup.trim() }] });
    } else if (mode === "demographics") {
      setNewPatient({ name: name.trim(), birth_date: dob || null });
    } else {
      setNewPatient({});
    }
  }

  if (allowCreate && newPatient) return <PatientRegistration initial={newPatient} onSelect={onSelect} onCancel={() => setNewPatient(null)} />;

  return <Panel title="Identitas pasien">
    <Text fontSize="sm" color="fg.muted" mb="4">Cari pasien dan cocokkan sedikitnya dua pengenal sebelum melanjutkan ke layanan.</Text>
    <form method="post" onSubmit={findPatient} onChange={clear}>
      <Grid templateColumns={{ base: "1fr", md: mode === "demographics" ? "1fr 1.25fr 1fr" : "1fr 2fr" }} gap="4" alignItems="end">
        <Field.Root>
          <Field.Label>Cari berdasarkan</Field.Label>
          <NativeSelect.Root disabled={!!demoMRN}>
            <NativeSelect.Field name="lookup_mode" value={mode} onChange={event => {
              setMode(event.target.value as Mode);
              setLookup("");
            }}>
              <option value="mrn">Nomor RM</option>
              <option value="nik">NIK</option>
              <option value="demographics">Nama dan tanggal lahir</option>
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
        </Field.Root>
        {mode === "demographics" ? <>
          <Field.Root required>
            <Field.Label>Nama pasien</Field.Label>
            <Input name="identity_name" value={name} onChange={event => setName(event.target.value)}
              required minLength={2} maxLength={200} autoComplete="off" />
          </Field.Root>
          <Field.Root>
            <Field.Label>Tanggal lahir</Field.Label>
            <Input name="identity_birth_date" type="date" value={dob} onChange={event => setDob(event.target.value)} />
          </Field.Root>
        </> : <Field.Root required>
          <Field.Label>{mode === "nik" ? "NIK" : "Nomor RM"}</Field.Label>
          <Input readOnly={!!demoMRN} name="identity_lookup" value={lookup} onChange={event => setLookup(event.target.value)}
            required autoComplete="off" inputMode={mode === "nik" ? "numeric" : "text"}
            minLength={mode === "nik" ? 16 : 2} maxLength={mode === "nik" ? 16 : 80}
            pattern={mode === "nik" ? "[0-9]{16}" : undefined}
            title={mode === "nik" ? "Masukkan 16 digit NIK" : undefined} />
        </Field.Root>}
      </Grid>
      <HStack mt="5" gap="3" flexWrap="wrap">
        <Button type="submit" size="sm" colorPalette="brand" loading={busy}>Cari pasien</Button>
        {allowCreate && session.permissions.includes("mpi.write") &&
          <Button type="button" size="sm" variant="outline" disabled={busy} onClick={beginRegistration}>Buat identitas pasien baru</Button>}
        {onCancel && <Button type="button" size="sm" variant="ghost" onClick={onCancel}>Kembali ke loket</Button>}
      </HStack>
    </form>
    {error && <Notice error>{error}</Notice>}
    {criteria && <Box mt="5" aria-live="polite">
      {!items.length ? <Notice>Tidak ada pasien yang cocok. Periksa kembali pengenal atau cari melalui nama dan tanggal lahir.</Notice> :
        <VStack align="stretch" gap="3">
          {items.map(patient => <PatientIdentity key={patient.id} patient={patient} action={
            <Button type="button" size="sm" colorPalette="brand" disabled={busy || (!!demoMRN && patient.mrn !== demoMRN)} onClick={() => onSelect(patient)}>Pilih pasien</Button>
          } />)}
        </VStack>}
      {(offset > 0 || hasMore) && <HStack mt="4" flexWrap="wrap">
        <Button type="button" size="sm" variant="outline" disabled={busy || offset === 0}
          onClick={() => void search(criteria, offset - limit)}>Sebelumnya</Button>
        <Text fontSize="sm">Halaman {offset / limit + 1}</Text>
        <Button type="button" size="sm" variant="outline" disabled={busy || !hasMore}
          onClick={() => void search(criteria, offset + limit)}>Berikutnya</Button>
      </HStack>}
    </Box>}
  </Panel>;
}

export function RegistrationIdentity(props: Selection) {
  return <MpiGate><IdentityLookup {...props} /></MpiGate>;
}
