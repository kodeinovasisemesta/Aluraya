"use client";

import Link from "next/link";
import { Box, Button, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { TicketCheck } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import { PrintPortal, receiptText, useLetterhead, usePrintRecord } from "@/components/print/print-document";
import type { PrintReceipt } from "@/components/print/print-rules";
import { useDeskRead } from "./desk-read";
import { Datum, FrontdeskGate, Panel, Status, timeLabel } from "./shared";
import type { Encounter, QueueTicket } from "./types";

// Tiket antrean cetak 80 mm (B2). Tanpa nama pasien: tiket bisa terlihat orang lain.
function PaperTicket({ ticket, unit, doctor, facility, receipt }: { ticket: QueueTicket; unit: string; doctor?: string; facility?: string; receipt: PrintReceipt | null }) {
  return <Box w="80mm" px="5mm" py="4mm" bg="white" color="black" textAlign="center" fontFamily="Arial, sans-serif">
    <Text fontSize="10pt" fontWeight="700">{facility ?? ""}</Text>
    <Text fontSize="8pt" mt="1">Antrean pendaftaran rawat jalan</Text>
    <Text fontSize="40pt" fontWeight="700" lineHeight="1.1" my="2">{ticket.number}</Text>
    <Text fontSize="9pt" fontWeight="600">{unit}</Text>
    {doctor && <Text fontSize="8pt">{doctor}</Text>}
    <Text fontSize="8pt" mt="2">{timeLabel(ticket.created_at)}</Text>
    <Text fontSize="7pt" mt="3">Simpan tiket ini. Nomor Anda akan dipanggil di loket.</Text>
    <Text fontSize="6pt" mt="2" color="#44525E">{receiptText(receipt)}</Text>
  </Box>;
}

function Ticket({ encounterID }: { encounterID: string }) {
  const session = useSession();
  const letterhead = useLetterhead();
  const detail = useDeskRead<{ item: Encounter; queue: QueueTicket[] }>(`frontdesk/encounters/${encounterID}`);
  const encounter = detail.data?.item;
  const ticket = detail.data?.queue.find(item => item.encounter_id === encounterID && item.stage === "registration");
  const printing = usePrintRecord(`frontdesk/queue/${ticket?.id ?? "none"}/prints`, session.csrf_token);
  const unit = encounter?.schedule_snapshot.unit_snapshot?.name ?? encounter?.schedule_snapshot.name ?? "";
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
      {printing.error && <Notice error>{printing.error}</Notice>}
      <HStack mb="4" gap="3" flexWrap="wrap">
        <Button size="sm" loading={printing.busy} onClick={() => printing.print()}>{printing.receipt ? "Cetak ulang tiket" : "Cetak tiket"}</Button>
        <Text fontSize="11px" color="fg.muted" data-testid="print-receipt">{receiptText(printing.receipt)}</Text>
      </HStack>
      <PrintPortal page="ticket"><PaperTicket ticket={ticket} unit={unit} doctor={encounter.schedule_snapshot.doctor_snapshot?.name} facility={letterhead.data?.name} receipt={printing.receipt} /></PrintPortal>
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
