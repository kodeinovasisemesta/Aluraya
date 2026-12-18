"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Skeleton, Text, VStack } from "@chakra-ui/react";
import { Search, SlidersHorizontal } from "lucide-react";
import { SectionCard } from "@/components/platform/section-card";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { PatientResults, RecentPatients } from "./patient-results";
import { errorMessage, sexLabels } from "./shared";
import type { ListResult, Patient, SearchInput } from "./types";

export function usePatientSearch(limit = 20) {
  const { csrf_token } = useSession();
  const [items, setItems] = useState<Patient[]>([]);
  const [criteria, setCriteria] = useState<SearchInput | null>(null);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const current = useRef<AbortController | null>(null);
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

type PatientSearchProps = {
  onSelect?: (patient: Patient) => void;
  selectLabel?: string;
  title?: string;
  showRecent?: boolean;
};

export function PatientSearch({ onSelect, selectLabel = "Pilih pasien ini", title = "Cari identitas pasien", showRecent = false }: PatientSearchProps) {
  const { items, criteria, offset, hasMore, busy, error, setError, limit, search, clear } = usePatientSearch(showRecent ? 10 : 20);
  const [advanced, setAdvanced] = useState(false);
  const [filtering, setFiltering] = useState(false);
  const [revision, setRevision] = useState(0);

  function showLatest() {
    clear();
    setFiltering(false);
    setRevision(value => value + 1);
  }

  function filtersChanged(form: HTMLFormElement) {
    clear();
    if (showRecent) setFiltering(Array.from(new FormData(form).values()).some(value => String(value).trim()));
  }

  function toggleAdvanced(form: HTMLFormElement | null) {
    if (advanced && form && showRecent) {
      clear();
      setFiltering(!!String(new FormData(form).get("query") ?? "").trim());
    }
    setAdvanced(!advanced);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const form = new FormData(event.currentTarget), input: SearchInput = {};
    for (const field of ["query", "mrn", "name", "birth_date", "sex", "phone"] as const) { const value = String(form.get(field) ?? "").trim(); if (value) input[field] = value; }
    const system = String(form.get("identifier_system") ?? "").trim(), value = String(form.get("identifier_value") ?? "").trim();
    if (showRecent) setFiltering(true);
    if (system || value) { if (!system || !value) { setError("Isi jenis dan nilai identifier bersama-sama."); return; } input.identifier = { system, value }; }
    if (!Object.keys(input).length) {
      if (showRecent) showLatest();
      else setError("Isi minimal satu kriteria pencarian.");
      return;
    }
    void search(input, 0);
  }
  return <>
    <SectionCard title={title} icon={Search}>
      <form key={revision} method="post" onChange={event => filtersChanged(event.currentTarget)} onSubmit={submit} onReset={showLatest}>
        <HStack gap="2" align="stretch" flexWrap={{ base: "wrap", md: "nowrap" }} justify="end">
          <Box position="relative" flex={{ base: "1 0 100%", md: "1" }} minW="0">
            <Box position="absolute" left="3.5" top="50%" transform="translateY(-50%)" color="fg.muted" pointerEvents="none" zIndex="1"><Search size={18} aria-hidden /></Box>
            <Input name="query" aria-label="Cari pasien dengan No. RM, nama atau telepon" placeholder="Ketik No. RM, nama atau telepon pasien" maxLength={120} autoComplete="off" h="46px" ps="10" fontSize="15px" bg="bg.page" />
          </Box>
          {showRecent && filtering && <Button type="reset" variant="outline" h="46px" flex={{ base: "1", md: "none" }}>Hapus filter</Button>}
          <Button type="submit" colorPalette="brand" h="46px" px={{ base: "3", md: "6" }} flex={{ base: "1", md: "none" }} loading={busy}>Cari pasien</Button>
        </HStack>
        <HStack justify="space-between" mt="2.5" flexWrap="wrap" gap="2"><Text fontSize="12px" color="fg.muted">Cocokkan sedikitnya dua pengenal sebelum memilih pasien.</Text><Button type="button" size="xs" variant="ghost" colorPalette="brand" aria-expanded={advanced} onClick={event => toggleAdvanced(event.currentTarget.form)}><SlidersHorizontal size={14} />{advanced ? "Tutup pencarian lanjutan" : "Pencarian lanjutan"}</Button></HStack>
        {advanced && <Grid templateColumns={{ base: "1fr", md: "1fr 1fr", xl: "repeat(4, 1fr)" }} gap="4" mt="3" p="4" bg="bg.page" borderRadius="lg">
          <Field.Root><Field.Label>No. RM khusus</Field.Label><Input name="mrn" maxLength={64} autoComplete="off" bg="white" /></Field.Root>
          <Field.Root><Field.Label>Nama</Field.Label><Input name="name" maxLength={200} autoComplete="off" bg="white" /></Field.Root>
          <Field.Root><Field.Label>Tanggal lahir</Field.Label><Input name="birth_date" type="date" bg="white" /></Field.Root>
          <Field.Root><Field.Label>Jenis kelamin</Field.Label><NativeSelect.Root><NativeSelect.Field name="sex" bg="white"><option value="">Semua</option>{Object.entries(sexLabels).map(([v, l]) => <option key={v} value={v}>{l}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
          <Field.Root><Field.Label>Telepon</Field.Label><Input name="phone" type="tel" maxLength={40} autoComplete="off" bg="white" /></Field.Root>
          <Field.Root><Field.Label>Jenis identifier</Field.Label><Input name="identifier_system" placeholder="nik / paspor / jenis lain" maxLength={80} autoComplete="off" bg="white" /></Field.Root>
          <Field.Root><Field.Label>Nilai identifier</Field.Label><Input name="identifier_value" maxLength={120} autoComplete="off" bg="white" /></Field.Root>
        </Grid>}
      </form>
      {error && <Notice error>{error}</Notice>}
      {busy && !items.length && <VStack align="stretch" gap="2" mt="5">{[0, 1, 2].map(i => <Skeleton key={i} h="52px" borderRadius="lg" />)}</VStack>}
      {criteria && <PatientResults items={items} offset={offset} limit={limit} hasMore={hasMore} busy={busy}
        onPage={next => void search(criteria, next)} onSelect={onSelect} selectLabel={selectLabel} />}
    </SectionCard>
    {showRecent && !filtering && <RecentPatients key={revision} />}
  </>;
}
