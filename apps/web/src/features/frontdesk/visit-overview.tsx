"use client";

import Link from "next/link";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { dateLabel, Datum, Panel, Status, timeLabel } from "./shared";
import { EncounterPublication } from "./encounter-publication";

type Latest = { status: string; updated_at?: string; id?: string };
export type VisitOverview = {
  id: string; name: string; mrn: string; birth_date: string | null;
  unit: string; doctor: string; registered_at: string; administrative: Latest;
  integrations: { vclaim: string; antrean_jkn: string; satusehat: string };
  emr?: Latest; clinical?: Latest; care?: Latest; invoice?: Latest;
};

const labels: Record<string, string> = {
  open: "Masih dalam pelayanan", completed: "Selesai klinis", empty: "Belum ada", draft: "Draf", final: "Final", finalized: "Final",
  issued: "Terbit", void: "Dibatalkan", voided: "Dibatalkan",
};

function LatestRecord({ title, record, href, action }: { title: string; record: Latest; href?: string; action: string }) {
  return <Box borderTopWidth="1px" pt="3">
    <Text fontSize="sm" fontWeight="600">{title}</Text>
    <Text fontSize="sm" mt="1">{labels[record.status] ?? record.status}</Text>
    {record.updated_at && <Text fontSize="xs" color="fg.muted">{timeLabel(record.updated_at)}</Text>}
    {href && <Button asChild size="xs" variant="outline" mt="3"><Link href={href}>{action}</Link></Button>}
  </Box>;
}

export function VisitOverviewPanel({ visit }: { visit: VisitOverview }) {
  return <Panel title={visit.name}>
    <Grid templateColumns={{ base: "1fr 1fr", md: "repeat(4,1fr)" }} gap="4">
      <Datum label="Nomor rekam medis" value={visit.mrn} />
      <Datum label="Tanggal lahir" value={dateLabel(visit.birth_date)} />
      <Datum label="Poli saat pendaftaran" value={visit.unit} />
      <Datum label="Dokter saat pendaftaran" value={visit.doctor} />
      <Datum label="Jenis layanan" value="Rawat jalan" />
      <Datum label="Waktu pendaftaran" value={timeLabel(visit.registered_at)} />
      <Datum label="Nomor kunjungan" value={visit.id} />
      <Box><Text color="fg.muted" fontSize="xs" mb="1">Status administratif</Text>
        <Status value={visit.administrative.status} />
        {visit.administrative.updated_at && <Text fontSize="xs" color="fg.muted" mt="1">{timeLabel(visit.administrative.updated_at)}</Text>}
      </Box>
    </Grid>
    {(visit.care || visit.emr || visit.clinical || visit.invoice) && <Grid templateColumns={{ base: "1fr", md: "repeat(auto-fit, minmax(170px,1fr))" }} gap="4" mt="5">
      {visit.care && <LatestRecord title="Catatan keperawatan terakhir" record={visit.care} href={`/care/encounters/${visit.id}`} action="Buka asuhan keperawatan" />}
      {visit.clinical && <LatestRecord title="Status klinis" record={visit.clinical} href={`/emr/encounters/${visit.id}`} action="Tinjau kunjungan" />}
      {visit.emr && <LatestRecord title="Dokumen RME terakhir" record={visit.emr} href={`/emr/encounters/${visit.id}`} action="Buka RME dokter" />}
      {visit.invoice && <LatestRecord title="Invoice terakhir diperbarui" record={visit.invoice} href={visit.invoice.id ? `/billing/invoices/${visit.invoice.id}?from=visit` : undefined} action="Buka invoice" />}
    </Grid>}
  </Panel>;
}

export function PartnerStatus({ visit }: { visit: VisitOverview }) {
  const adapters = visit.integrations;
  const status = (value?: string) => value === "not_configured" ? "Belum terhubung" : value === "configured_unverified" ? "Terkonfigurasi, menunggu verifikasi" : "Status belum tersedia";
  return <Panel title="Integrasi mitra"><HStack flexWrap="wrap" gap="6">
    <Datum label="BPJS · VClaim" value={status(adapters?.vclaim)} />
    <Datum label="BPJS · Antrean JKN" value={status(adapters?.antrean_jkn)} />
  </HStack>
    <EncounterPublication visit={visit} />
  </Panel>;
}
