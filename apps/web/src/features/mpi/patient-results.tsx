"use client";

import Link from "next/link";
import { useState } from "react";
import { Box, Button, HStack, Skeleton, Table, Text, VStack } from "@chakra-ui/react";
import { ChevronLeft, ChevronRight, Clock3, RefreshCw } from "lucide-react";
import { PatientAvatar } from "@/components/platform/patient-header";
import { usePrivacy } from "@/components/platform/privacy";
import { SectionCard } from "@/components/platform/section-card";
import { Notice } from "@/components/platform/shell";
import { StatusBadge } from "@/components/platform/status-badge";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { ageLabel } from "@/lib/age";
import { dateLabel, identityLabels, sexLabels } from "./shared";
import type { ListResult, Patient } from "./types";

type Summary = Pick<Patient, "id" | "name" | "mrn" | "birth_date" | "sex" | "identity_status" | "created_at" | "matched_aliases">;
type RecentPage = ListResult<Summary> & { has_more: boolean };
const registeredAt = new Intl.DateTimeFormat("id-ID", {
  timeZone: "Asia/Jakarta", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit",
});

export function RecentPatients() {
  const limit = 10;
  const [offset, setOffset] = useState(0);
  const { data, loading, error, reload } = useDeskRead<RecentPage>(`mpi/patients/recent?limit=${limit}&offset=${offset}`);
  return <SectionCard title="Pasien terbaru" icon={Clock3} action={
    <Button size="xs" variant="ghost" colorPalette="brand" disabled={loading} onClick={() => {
      if (offset === 0) reload();
      else setOffset(0);
    }}><RefreshCw size={14} />Muat ulang</Button>
  }>
    {loading && <VStack role="status" aria-label="Memuat pasien terbaru" align="stretch" gap="2">
      {[0, 1, 2].map(i => <Skeleton key={i} h="54px" borderRadius="lg" />)}
    </VStack>}
    {error && <Notice error>{error}</Notice>}
    {data && <PatientResults recent items={data.items} offset={offset} limit={limit} hasMore={data.has_more} onPage={setOffset} />}
  </SectionCard>;
}

type ResultsProps<T extends Summary> = {
  items: T[];
  offset: number;
  limit: number;
  hasMore: boolean;
  onPage: (offset: number) => void;
  recent?: boolean;
  busy?: boolean;
  selectLabel?: string;
  onSelect?: (patient: T) => void;
};

export function PatientResults<T extends Summary>({ items, offset, limit, hasMore, onPage, recent, busy, selectLabel, onSelect }: ResultsProps<T>) {
  const { display, hidden } = usePrivacy();
  const desktop = { base: "none", md: "table-cell" } as const;
  const wide = { base: "none", lg: "table-cell" } as const;
  return <Box mt={recent ? "0" : "5"}>
    {!items.length ? <Notice>{recent
      ? (offset ? "Tidak ada pasien di halaman ini. Kembali ke halaman sebelumnya." : "Belum ada pasien aktif yang terdaftar.")
      : "Tidak ada pasien yang cocok. Periksa ejaan, coba No. RM, atau buka pencarian lanjutan."}</Notice> :
      <Box overflowX="auto">
        <Table.Root size="sm" interactive aria-label={recent ? "Pasien terbaru" : "Hasil pencarian pasien"}>
          <Table.Header>
            <Table.Row bg="bg.page">
              <Table.ColumnHeader>Pasien</Table.ColumnHeader>
              <Table.ColumnHeader display={desktop}>No. RM</Table.ColumnHeader>
              <Table.ColumnHeader display={desktop}>Tanggal lahir</Table.ColumnHeader>
              <Table.ColumnHeader display={wide}>Jenis kelamin</Table.ColumnHeader>
              <Table.ColumnHeader display={wide}>Status identitas</Table.ColumnHeader>
              {recent && <Table.ColumnHeader display={desktop}>Terdaftar (WIB)</Table.ColumnHeader>}
              <Table.ColumnHeader textAlign="end">Tindakan</Table.ColumnHeader>
            </Table.Row>
          </Table.Header>
          <Table.Body>{items.map(patient => {
            const registered = recent && patient.created_at ? registeredAt.format(new Date(patient.created_at)) : "";
            const mrn = hidden ? "••••••" : patient.mrn;
            return <Table.Row key={patient.id}>
              <Table.Cell>
                <HStack gap="3">
                  <Box display={{ base: "none", md: "block" }}><PatientAvatar name={display(patient.name)} size={36} /></Box>
                  <Box minW="0" overflowWrap="anywhere">
                    <Text fontWeight="600" fontSize="14px">{display(patient.name)}</Text>
                    <Box display={{ md: "none" }} color="fg.muted" fontSize="xs">
                      <Text>No. RM {mrn}</Text>
                      {registered && <Text>{registered} WIB</Text>}
                    </Box>
                    {!hidden && !!patient.matched_aliases?.length && <Text fontSize="11px" color="brand.700">
                      Ditemukan lewat No. RM lama {patient.matched_aliases.map(a => a.mrn).join(", ")}
                    </Text>}
                  </Box>
                </HStack>
              </Table.Cell>
              <Table.Cell display={desktop} fontSize="13px" fontVariantNumeric="tabular-nums">{mrn}</Table.Cell>
              <Table.Cell display={desktop} fontSize="13px">
                {hidden ? "••/••/••••" : <>{dateLabel(patient.birth_date)}
                  {patient.birth_date && <Text as="span" color="fg.muted"> · {ageLabel(patient.birth_date, new Date())}</Text>}</>}
              </Table.Cell>
              <Table.Cell display={wide} fontSize="13px">{sexLabels[patient.sex]}</Table.Cell>
              <Table.Cell display={wide}>
                <StatusBadge tone={patient.identity_status === "verified" ? "success" : patient.identity_status === "temporary" ? "warning" : "neutral"}>
                  {identityLabels[patient.identity_status]}
                </StatusBadge>
              </Table.Cell>
              {recent && <Table.Cell display={desktop} fontSize="13px">{registered}</Table.Cell>}
              <Table.Cell textAlign="end">
                <HStack gap="2" justify="end" flexWrap="wrap">
                  <Button asChild size="xs" variant="outline"><Link prefetch={false} href={`/patients/${patient.id}`}>Lihat identitas</Link></Button>
                  {onSelect && <Button size="xs" colorPalette="brand" disabled={busy} onClick={() => onSelect(patient)}>{selectLabel}</Button>}
                </HStack>
              </Table.Cell>
            </Table.Row>;
          })}</Table.Body>
        </Table.Root>
      </Box>}
    {(items.length > 0 || offset > 0) && <HStack justify="space-between" mt="4" flexWrap="wrap" gap="3">
      <Text role="status" fontSize="sm" color="fg.muted">Halaman {offset / limit + 1} · {items.length} pasien</Text>
      <HStack gap="2">
        <Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => onPage(Math.max(0, offset - limit))}>
          <ChevronLeft size={15} />Sebelumnya
        </Button>
        <Button size="sm" variant="outline" disabled={busy || !hasMore || offset + limit > 100000} onClick={() => onPage(offset + limit)}>
          Berikutnya<ChevronRight size={15} />
        </Button>
      </HStack>
    </HStack>}
  </Box>;
}
