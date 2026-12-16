"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Skeleton, Table, Text, VStack } from "@chakra-ui/react";
import { Search, SlidersHorizontal } from "lucide-react";
import { PatientAvatar } from "@/components/platform/patient-header";
import { usePrivacy } from "@/components/platform/privacy";
import { SectionCard } from "@/components/platform/section-card";
import { StatusBadge } from "@/components/platform/status-badge";
import { ageLabel } from "@/lib/age";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { dateLabel, errorMessage, identityLabels, sexLabels } from "./shared";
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
  const [advanced, setAdvanced] = useState(false), { display } = usePrivacy();
  return <SectionCard title={title} icon={Search}>
    <form method="post" onChange={clear} onSubmit={submit}>
      <HStack gap="2" align="stretch" flexWrap={{ base: "wrap", md: "nowrap" }}>
        <Box position="relative" flex="1" minW="0"><Box position="absolute" left="3.5" top="50%" transform="translateY(-50%)" color="fg.muted" pointerEvents="none" zIndex="1"><Search size={18} aria-hidden /></Box><Input name="query" aria-label="Cari pasien dengan No. RM, nama atau telepon" placeholder="Ketik No. RM, nama atau telepon pasien" maxLength={120} autoComplete="off" h="46px" ps="10" fontSize="15px" bg="bg.page" /></Box>
        <Button type="submit" colorPalette="brand" h="46px" px="6" loading={busy}>Cari pasien</Button>
      </HStack>
      <HStack justify="space-between" mt="2.5" flexWrap="wrap" gap="2"><Text fontSize="12px" color="fg.muted">Cocokkan sedikitnya dua pengenal sebelum memilih pasien.</Text><Button type="button" size="xs" variant="ghost" colorPalette="brand" aria-expanded={advanced} onClick={() => setAdvanced(v => !v)}><SlidersHorizontal size={14} />{advanced ? "Tutup pencarian lanjutan" : "Pencarian lanjutan"}</Button></HStack>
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
    {criteria && <>
      <Text fontSize="12px" mt="5" mb="2" color="fg.muted">Halaman {offset / limit + 1} · {items.length} pasien ditemukan</Text>
      {items.length > 0 && <Box overflowX="auto"><Table.Root size="sm" interactive>
        <Table.Header><Table.Row bg="bg.page"><Table.ColumnHeader>Pasien</Table.ColumnHeader><Table.ColumnHeader>No. RM</Table.ColumnHeader><Table.ColumnHeader display={{ base: "none", md: "table-cell" }}>Tanggal lahir</Table.ColumnHeader><Table.ColumnHeader display={{ base: "none", lg: "table-cell" }}>Jenis kelamin</Table.ColumnHeader><Table.ColumnHeader display={{ base: "none", lg: "table-cell" }}>Status identitas</Table.ColumnHeader><Table.ColumnHeader textAlign="end">Tindakan</Table.ColumnHeader></Table.Row></Table.Header>
        <Table.Body>{items.map(patient => <Table.Row key={patient.id}>
          <Table.Cell><HStack gap="3"><PatientAvatar name={patient.name} size={36} /><Box minW="0"><Text fontWeight="600" fontSize="14px" overflowWrap="anywhere">{display(patient.name)}</Text>{!!patient.matched_aliases?.length && <Text fontSize="11px" color="brand.700">Ditemukan lewat No. RM lama {patient.matched_aliases.map(a => a.mrn).join(", ")}</Text>}</Box></HStack></Table.Cell>
          <Table.Cell fontSize="13px" style={{ fontVariantNumeric: "tabular-nums" }}>{patient.mrn}</Table.Cell>
          <Table.Cell display={{ base: "none", md: "table-cell" }} fontSize="13px">{dateLabel(patient.birth_date)}<Text as="span" color="fg.muted"> · {ageLabel(patient.birth_date, new Date())}</Text></Table.Cell>
          <Table.Cell display={{ base: "none", lg: "table-cell" }} fontSize="13px">{sexLabels[patient.sex]}</Table.Cell>
          <Table.Cell display={{ base: "none", lg: "table-cell" }}><StatusBadge tone={patient.identity_status === "verified" ? "success" : patient.identity_status === "temporary" ? "warning" : "neutral"}>{identityLabels[patient.identity_status]}</StatusBadge></Table.Cell>
          <Table.Cell textAlign="end"><HStack gap="2" justify="end" flexWrap="wrap"><Button asChild size="xs" variant="outline"><Link href={`/patients/${patient.id}`}>Lihat identitas</Link></Button>{onSelect && <Button size="xs" colorPalette="brand" disabled={busy} onClick={() => onSelect(patient)}>{selectLabel}</Button>}</HStack></Table.Cell>
        </Table.Row>)}</Table.Body>
      </Table.Root></Box>}
      {!items.length && <Notice>Tidak ada pasien yang cocok. Periksa ejaan, coba No. RM, atau buka pencarian lanjutan.</Notice>}
      <HStack justify="space-between" mt="4" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => search(criteria, Math.max(0, offset - limit))}>Sebelumnya</Button><Button size="sm" variant="outline" disabled={busy || !hasMore} onClick={() => search(criteria, offset + limit)}>Berikutnya</Button></HStack>
    </>}
  </SectionCard>;
}
