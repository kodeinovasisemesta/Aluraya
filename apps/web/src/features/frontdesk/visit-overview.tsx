"use client";

import type { Journey } from "./journey";
import type { VisitTimeline } from "./visit-times";
import { Box, Grid, HStack, Text } from "@chakra-ui/react";
import { dateLabel, Datum, Panel, Status, timeLabel } from "./shared";
import { EncounterPublication } from "./encounter-publication";
import { isEpisode, visitKindLabel } from "./visit-kind";

type Latest = { status: string; updated_at?: string; id?: string };
export type VisitOverview = {
  id: string;
  kind?: string;
  name: string;
  mrn: string;
  birth_date: string | null;
  unit: string;
  doctor: string;
  registered_at: string;
  administrative: Latest;
  integrations: { vclaim: string; antrean_jkn: string; satusehat: string };
  journey?: Journey;
  timeline?: VisitTimeline;
  emr?: Latest;
  clinical?: Latest;
  care?: Latest;
  invoice?: Latest;
};

export function VisitOverviewPanel({ visit }: { visit: VisitOverview }) {
  return (
    <Panel title={visit.name}>
      <Grid templateColumns={{ base: "repeat(2,minmax(0,1fr))", md: "repeat(4,minmax(0,1fr))" }} gap="4">
        <Datum label="Nomor rekam medis" value={visit.mrn} />
        <Datum label="Tanggal lahir" value={dateLabel(visit.birth_date)} />
        <Datum label={isEpisode(visit.kind) ? "Unit" : "Poli saat pendaftaran"} value={visit.unit} />
        <Datum
          label={isEpisode(visit.kind) ? "Dokter penanggung jawab" : "Dokter saat pendaftaran"}
          value={visit.doctor}
        />
        <Datum label="Jenis layanan" value={visitKindLabel(visit.kind)} />
        <Datum label="Waktu pendaftaran" value={timeLabel(visit.registered_at)} />
        <Datum label="Nomor kunjungan" value={visit.id} />
        <Box>
          <Text color="fg.muted" fontSize="xs" mb="1">
            Status administratif
          </Text>
          <Status value={visit.administrative.status} />
          {visit.administrative.updated_at && (
            <Text fontSize="xs" color="fg.muted" mt="1">
              {timeLabel(visit.administrative.updated_at)}
            </Text>
          )}
        </Box>
      </Grid>
    </Panel>
  );
}

export function PartnerStatus({ visit }: { visit: VisitOverview }) {
  const adapters = visit.integrations;
  const status = (value?: string) =>
    value === "not_configured"
      ? "Belum terhubung"
      : value === "configured_unverified"
        ? "Terkonfigurasi, menunggu verifikasi"
        : "Status belum tersedia";
  return (
    <Panel title="Integrasi mitra">
      <HStack flexWrap="wrap" gap="6">
        <Datum label="BPJS · VClaim" value={status(adapters?.vclaim)} />
        <Datum label="BPJS · Antrean JKN" value={status(adapters?.antrean_jkn)} />
      </HStack>
      <EncounterPublication visit={visit} />
    </Panel>
  );
}
