"use client";

import Link from "next/link";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { PrintDocument, usePrintRecord } from "@/components/print/print-document";
import { useDeskRead } from "./desk-read";
import { FrontdeskGate, timeLabel } from "./shared";
import type { Encounter, QueueTicket } from "./types";
import type { VisitOverview } from "./visit-overview";

const stageNames: Record<string, string> = { registration: "Loket", clinic: "Poli", doctor: "Dokter" };
const referralNames: Record<string, string> = { self: "Datang sendiri", internal: "Rujukan internal", external: "Rujukan eksternal" };

function Row({ label, value }: { label: string; value: string }) {
  return <><Text fontSize="12px" color="#44525E">{label}</Text><Text fontSize="13px" fontWeight="600" overflowWrap="anywhere">{value || "—"}</Text></>;
}

// Bukti pendaftaran rawat jalan (B1): dokumen cetak pertama di atas fondasi cetak.
export function RegistrationSlip({ encounterID }: { encounterID: string }) {
  return <FrontdeskGate><Slip encounterID={encounterID} /></FrontdeskGate>;
}

function Slip({ encounterID }: { encounterID: string }) {
  const session = useSession();
  const summary = useDeskRead<VisitOverview>(`frontdesk/encounters/${encounterID}/summary`);
  const details = useDeskRead<{ item: Encounter; queue: QueueTicket[] }>(`frontdesk/encounters/${encounterID}`);
  const printing = usePrintRecord(`frontdesk/encounters/${encounterID}/prints`, session.csrf_token);
  const visit = summary.data, row = details.data?.item, queue = details.data?.queue ?? [];
  const ready = !!visit && !!row && visit.kind !== "emergency" && visit.kind !== "inpatient";
  return <Box>
    <HStack className="no-print" justify="space-between" mb="4" flexWrap="wrap" gap="2">
      <Button asChild size="sm" variant="outline"><Link href={`/frontdesk/encounters/${encounterID}`}>Kembali ke ringkasan</Link></Button>
      <Button size="sm" onClick={printing.print} loading={printing.busy} disabled={!ready}>{printing.receipt ? "Cetak ulang" : "Cetak"}</Button>
    </HStack>
    <Box className="no-print">
      {(summary.error || details.error) && <Notice error>{summary.error || details.error}</Notice>}
      {printing.error && <Notice error>{printing.error}</Notice>}
      {(summary.loading || details.loading) && <Text role="status" fontSize="sm">Memuat bukti pendaftaran…</Text>}
    </Box>
    {ready && <PrintDocument title="Bukti pendaftaran rawat jalan" receipt={printing.receipt}>
      <Grid templateColumns="max-content 1fr" columnGap="6" rowGap="1.5">
        <Row label="Nama pasien" value={visit.name} />
        <Row label="No. rekam medis" value={visit.mrn} />
        <Row label="Tanggal lahir" value={visit.birth_date ? new Date(`${visit.birth_date}T00:00:00Z`).toLocaleDateString("id-ID", { timeZone: "UTC", dateStyle: "long" }) : ""} />
        <Row label="Poli / unit" value={visit.unit} />
        <Row label="Dokter" value={visit.doctor} />
        <Row label="Waktu pendaftaran" value={timeLabel(visit.registered_at)} />
        <Row label="Penjamin" value={row.coverage_snapshot.guarantor?.name ?? "Pasien umum"} />
        <Row label="Rujukan" value={[referralNames[row.referral.kind], row.referral.reference].filter(Boolean).join(" · ")} />
        <Row label="Nomor antrean" value={queue.map(t => `${stageNames[t.stage] ?? t.stage} ${t.number}`).join(" · ")} />
      </Grid>
      <Text mt="6" fontSize="11px">Bawa bukti ini saat dipanggil. Cocokkan nama dan tanggal lahir dengan petugas.</Text>
    </PrintDocument>}
  </Box>;
}
