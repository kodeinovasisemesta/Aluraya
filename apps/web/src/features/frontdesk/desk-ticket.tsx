"use client";

import Link from "next/link";
import { Box, Button, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { TicketCheck } from "lucide-react";
import { Notice } from "@/components/platform/shell";
import { useDeskRead } from "./desk-read";
import { Datum, FrontdeskGate, Panel, Status, timeLabel } from "./shared";
import type { Encounter, QueueTicket } from "./types";

function Ticket({ encounterID }: { encounterID: string }) {
  const detail = useDeskRead<{ item: Encounter; queue: QueueTicket[] }>(`frontdesk/encounters/${encounterID}`);
  const encounter = detail.data?.item;
  const ticket = detail.data?.queue.find(item => item.encounter_id === encounterID && item.stage === "registration");
  return <Box maxW="740px">
    <Text as="h1" fontSize={{ base: "2xl", md: "3xl" }} fontWeight="700" letterSpacing="-.4px" mb="5">Nomor antrean loket</Text>
    {detail.loading && <Text role="status" mb="4">Mengambil tiket kunjungan…</Text>}
    {detail.error && <Notice error>{detail.error}</Notice>}
    {encounter && ticket && <>
      <Box bg="#E9EEF1" border="1px solid #C7D3DB" p={{ base: "5", md: "7" }} borderRadius="xl" mb="4">
        <Flex align="center" justify="space-between" gap="4" flexWrap="wrap">
          <Box><HStack color="brand.700" fontSize="sm"><TicketCheck size={18} /><Text>Antrean pendaftaran rawat jalan</Text></HStack>
            <Text as="p" data-testid="queue-number" fontSize={{ base: "4xl", md: "5xl" }} fontWeight="600" letterSpacing="-1px">{ticket.number}</Text></Box>
          <Box><Text fontSize="xs" mb="1">Status tiket</Text><Status value={ticket.status} /></Box>
        </Flex>
        {ticket.status === "waiting" && <Text fontSize="sm" mt="3">Tiket poli diterbitkan setelah petugas menyelesaikan tahap loket.</Text>}
      </Box>
      <Panel title="Kunjungan terdaftar">
        <Grid templateColumns={{ base: "1fr", sm: "1fr 1fr" }} gap="4">
          <Datum label="Pasien" value={encounter.patient_snapshot.canonical.name} />
          <Datum label="Nomor RM" value={encounter.patient_snapshot.canonical.mrn} />
          <Datum label="Poli" value={encounter.schedule_snapshot.unit_snapshot?.name ?? encounter.schedule_snapshot.name} />
          <Datum label="Dokter" value={encounter.schedule_snapshot.doctor_snapshot?.name} />
          <Datum label="Waktu check-in" value={timeLabel(encounter.registered_at)} />
        </Grid>
      </Panel>
    </>}
    {encounter && !ticket && <Notice>Nomor antrean loket belum ditemukan pada kunjungan ini. Periksa rincian kunjungan atau muat ulang tiket.</Notice>}
    <HStack gap="3" flexWrap="wrap">
      <Button asChild colorPalette="brand"><Link href="/frontdesk">Kembali ke loket</Link></Button>
      {encounter && <Button asChild variant="outline"><Link href={`/frontdesk/encounters/${encounterID}`}>Ringkasan kunjungan</Link></Button>}
      <Button size="sm" variant="ghost" disabled={detail.loading} onClick={detail.reload}>Muat ulang tiket</Button>
    </HStack>
  </Box>;
}

export function DeskTicket({ encounterID }: { encounterID: string }) {
  return <FrontdeskGate><Ticket encounterID={encounterID} /></FrontdeskGate>;
}
