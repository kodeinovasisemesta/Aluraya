"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, HStack, Text, VStack } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { PatientFields, readPatientInput } from "./patient-form";
import { PatientSearch } from "./search";
import { errorMessage, Panel, PatientIdentity } from "./shared";
import type { Match, Patient, PatientInput } from "./types";

type Review = { input: PatientInput; matches: Match[]; truncated: boolean };
type RegistrationProps = {
  initial?: Partial<Patient>;
  onSelect?: (patient: Patient) => void;
  onCancel?: () => void;
};

export function PatientRegistration({ initial, onSelect, onCancel }: RegistrationProps) {
  const session = useSession();
  const [mother, setMother] = useState<Patient | null>(null);
  const [motherSearch, setMotherSearch] = useState(false);
  const [review, setReview] = useState<Review | null>(null);
  const [created, setCreated] = useState<Patient | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [formVersion, setFormVersion] = useState(0);
  const key = useRef<string | null>(null);
  const mounted = useRef(false);
  const submitting = useRef(false);
  const edited = useRef(false);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  function changed() {
    edited.current = true;
    setReview(null);
    setCreated(null);
    setError("");
  }

  function reset() {
    setFormVersion(value => value + 1);
    setMother(null);
    setMotherSearch(false);
    setReview(null);
    setError("");
    setCreated(null);
    edited.current = false;
    key.current = null;
  }

  async function precheck(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError("");
    setCreated(null);
    setReview(null);
    setMotherSearch(false);
    try {
      const input = readPatientInput(event.currentTarget);
      const response = await apiRequest<{ candidates: Match[]; truncated?: boolean }>("mpi/patients/matches", {
        method: "POST",
        body: JSON.stringify({
          name: input.name, birth_date: input.birth_date, sex: input.sex,
          phone: input.phone, identifiers: input.identifiers, limit: 20,
        }),
      }, session.csrf_token);
      if (mounted.current) setReview({ input, matches: response.candidates ?? [], truncated: !!response.truncated });
    } catch (err) {
      if (mounted.current) setError(errorMessage(err));
    } finally {
      submitting.current = false;
      if (mounted.current) setBusy(false);
    }
  }

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!review || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError("");
    try {
      key.current ??= crypto.randomUUID();
      const { patient } = await apiRequest<{ patient: Patient }>("mpi/patients", {
        method: "POST", headers: { "Idempotency-Key": key.current }, body: JSON.stringify(review.input),
      }, session.csrf_token);
      if (mounted.current) {
        reset();
        if (onSelect) onSelect(patient);
        else setCreated(patient);
      }
    } catch (err) {
      if (mounted.current) setError(errorMessage(err));
    } finally {
      submitting.current = false;
      if (mounted.current) setBusy(false);
    }
  }

  if (!session.permissions.includes("mpi.write")) {
    return <Notice>Izin membuat identitas pasien belum diberikan untuk akun ini.</Notice>;
  }

  return <>
    <Panel title="Daftarkan identitas pasien">
      <Text fontSize="sm" color="fg.muted" mb="5">Nomor rekam medis diterbitkan saat identitas tersimpan. Periksa kandidat pasien sebelum membuat identitas baru.</Text>
      <form key={formVersion} method="post" onSubmit={precheck} onChange={changed}>
        <fieldset disabled={busy} style={{ border: 0, padding: 0, margin: 0 }}>
          <PatientFields initial={formVersion === 0 ? initial : undefined} motherID={mother?.id} onStructureChange={changed} />
          <HStack mt="4" flexWrap="wrap">
            <Button type="button" size="sm" variant="outline" onClick={() => setMotherSearch(!motherSearch)}>
              Cari / tautkan MPI ibu untuk bayi
            </Button>
            {mother && <Button type="button" size="sm" variant="ghost" onClick={() => { setMother(null); changed(); }}>Lepas tautan ibu</Button>}
          </HStack>
          {mother && <Box mt="3"><PatientIdentity patient={mother} heading="MPI IBU YANG DIPILIH" /></Box>}
          <HStack mt="6" flexWrap="wrap">
            <Button type="submit" size="sm" colorPalette="brand" loading={busy}>Periksa kandidat duplikat</Button>
            {onCancel
              ? <Button type="button" size="sm" variant="ghost" onClick={() => {
                if (!edited.current || window.confirm("Kembali ke pencarian dan abaikan isian identitas yang belum disimpan?")) onCancel();
              }}>Kembali ke pencarian pasien</Button>
              : <Button type="button" size="sm" variant="ghost" onClick={reset}>Kosongkan formulir</Button>}
          </HStack>
        </fieldset>
      </form>
    </Panel>
    {motherSearch && !busy && <PatientSearch title="Pilih MPI ibu — cocokkan pengenal" selectLabel="Gunakan sebagai MPI ibu"
      onSelect={patient => { setMother(patient); setMotherSearch(false); changed(); }} />}
    {error && <Notice error>{error}</Notice>}
    {review && <Panel title="Tinjau hasil pemeriksaan duplikat">
      <Text fontSize="sm" mb="4">Usulan <strong>{review.input.name}</strong> · tanggal lahir {review.input.birth_date || "belum diketahui"}. Cocokkan hasil dengan pengenal pasien.</Text>
      {review.truncated && <Notice error>Pencarian kandidat mencapai batas. Periksa identifier, tanggal lahir atau telepon untuk mempersempit pemeriksaan.</Notice>}
      <VStack align="stretch" gap="4">
        {review.matches.map(match => <Box key={match.patient.id}>
          <PatientIdentity patient={match.patient} action={onSelect
            ? <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => onSelect(match.patient)}>Gunakan pasien ini</Button>
            : <Button asChild size="sm" variant="outline"><Link href={`/patients/${match.patient.id}`}>Buka pasien yang sudah ada</Link></Button>} />
          <Text fontSize="xs" color="fg.muted" mt="2">Skor {match.score} · {match.reasons.join(" · ")}</Text>
        </Box>)}
      </VStack>
      {!review.matches.length && <Notice>Tidak ada kandidat pada hasil pemeriksaan ini. Periksa kembali pengenal sebelum menyimpan.</Notice>}
      <form method="post" onSubmit={create}>
        <Box as="label" display="flex" gap="3" alignItems="start" my="5" fontSize="sm">
          <input type="checkbox" required disabled={busy} />
          <span>Saya telah memeriksa pengenal dan kandidat yang tersedia. Pendaftaran ini merupakan pasien baru.</span>
        </Box>
        <HStack flexWrap="wrap">
          <Button type="submit" colorPalette="brand" size="sm" loading={busy}>Konfirmasi pendaftaran pasien baru</Button>
          <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setReview(null)}>Kembali periksa formulir</Button>
        </HStack>
      </form>
    </Panel>}
    {created && <Panel title="Pasien berhasil didaftarkan">
      <PatientIdentity patient={created} action={<Button asChild colorPalette="brand" size="sm"><Link href={`/patients/${created.id}`}>Buka identitas pasien</Link></Button>} />
    </Panel>}
  </>;
}
