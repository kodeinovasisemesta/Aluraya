"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Button, Field, Grid, HStack, Input, NativeSelect, Text, VStack } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, Panel, PatientIdentity, sexLabels } from "./shared";
import type { ListResult, Patient, SearchInput } from "./types";

export function usePatientSearch() {
  const { csrf_token } = useSession();
  const [items, setItems] = useState<Patient[]>([]);
  const [criteria, setCriteria] = useState<SearchInput | null>(null);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const current = useRef<AbortController | null>(null);
  const limit = 20;
  useEffect(() => () => current.current?.abort(), []);

  function clear() {
    current.current?.abort();
    setItems([]);
    setCriteria(null);
    setOffset(0);
    setHasMore(false);
    setBusy(false);
    setError("");
  }

  async function search(input: SearchInput, page = 0) {
    current.current?.abort();
    const request = new AbortController();
    current.current = request;
    setBusy(true);
    setError("");
    try {
      const result = await apiRequest<ListResult<Patient> & { has_more: boolean }>("mpi/patients/search", {
        method: "POST", signal: request.signal,
        body: JSON.stringify({ ...input, limit, offset: page }),
      }, csrf_token);
      if (request.signal.aborted) return;
      setItems(result.items ?? []);
      setHasMore(result.has_more);
      setCriteria(input);
      setOffset(page);
    } catch (err) {
      if (!request.signal.aborted) setError(errorMessage(err));
    } finally {
      if (!request.signal.aborted) setBusy(false);
    }
  }
  return { items, criteria, offset, hasMore, busy, error, setError, limit, search, clear };
}

export function PatientSearch({ onSelect, selectLabel = "Pilih pasien ini", title = "Cari identitas pasien" }: { onSelect?: (patient: Patient) => void; selectLabel?: string; title?: string }) {
  const { items, criteria, offset, hasMore, busy, error, setError, limit, search, clear } = usePatientSearch();
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const form = new FormData(event.currentTarget), input: SearchInput = {};
    for (const field of ["query", "mrn", "name", "birth_date", "sex", "phone"] as const) { const value = String(form.get(field) ?? "").trim(); if (value) input[field] = value; }
    const system = String(form.get("identifier_system") ?? "").trim(), value = String(form.get("identifier_value") ?? "").trim();
    if (system || value) { if (!system || !value) { setError("Isi jenis dan nilai identifier bersama-sama."); return; } input.identifier = { system, value }; }
    if (!Object.keys(input).length) { setError("Isi minimal satu kriteria pencarian."); return; }
    void search(input, 0);
  }
  return <Panel title={title}>
    <Text fontSize="12px" color="fg.muted" mb="5">Gunakan MRN atau gabungan atribut. Cocokkan sedikitnya dua pengenal sebelum memilih pasien.</Text>
    <form method="post" onChange={clear} onSubmit={submit}><Grid templateColumns={{ base: "1fr", md: "1fr 1fr", xl: "repeat(3, 1fr)" }} gap="4">
      <Field.Root><Field.Label>MRN / nama / telepon</Field.Label><Input name="query" maxLength={120} autoComplete="off" /></Field.Root>
      <Field.Root><Field.Label>MRN khusus</Field.Label><Input name="mrn" maxLength={64} autoComplete="off" /></Field.Root>
      <Field.Root><Field.Label>Nama</Field.Label><Input name="name" maxLength={200} autoComplete="off" /></Field.Root>
      <Field.Root><Field.Label>Tanggal lahir</Field.Label><Input name="birth_date" type="date" /></Field.Root>
      <Field.Root><Field.Label>Jenis kelamin</Field.Label><NativeSelect.Root><NativeSelect.Field name="sex"><option value="">Semua</option>{Object.entries(sexLabels).map(([v, l]) => <option key={v} value={v}>{l}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      <Field.Root><Field.Label>Telepon</Field.Label><Input name="phone" type="tel" maxLength={40} autoComplete="off" /></Field.Root>
      <Field.Root><Field.Label>Jenis identifier</Field.Label><Input name="identifier_system" placeholder="nik / paspor / jenis lain" maxLength={80} autoComplete="off" /></Field.Root>
      <Field.Root><Field.Label>Nilai identifier</Field.Label><Input name="identifier_value" maxLength={120} autoComplete="off" /></Field.Root>
    </Grid><Button type="submit" colorPalette="brand" size="sm" mt="5" loading={busy}>Cari pasien</Button></form>
    {error && <Notice error>{error}</Notice>}
    {criteria && <><Text fontSize="12px" mt="6" mb="4" color="fg.muted">Hasil halaman {offset / limit + 1} · {items.length} pasien</Text><VStack align="stretch" gap="4">{items.map(patient => <PatientIdentity key={patient.id} patient={patient} action={<><Button asChild size="sm" variant="outline"><Link href={`/patients/${patient.id}`}>Lihat identitas</Link></Button>{onSelect && <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => onSelect(patient)}>{selectLabel}</Button>}</>} />)}</VStack>{!items.length && <Notice>Tidak ada pasien yang cocok dengan kriteria ini.</Notice>}<HStack justify="space-between" mt="5" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => search(criteria, Math.max(0, offset - limit))}>Sebelumnya</Button><Button size="sm" variant="outline" disabled={busy || !hasMore} onClick={() => search(criteria, offset + limit)}>Berikutnya</Button></HStack></>}
  </Panel>;
}
