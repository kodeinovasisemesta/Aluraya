"use client";

import Link from "next/link";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { QueueActions, queueStages, stageLabels } from "./queue-actions";
import { Status, timeLabel } from "./shared";
import type { QueueTicket } from "./types";

type Props = { encounterID: string; tickets: QueueTicket[]; onRefresh: () => void };

export function EncounterQueue({ encounterID, tickets, onRefresh }: Props) {
  const sameEncounter = tickets.filter(ticket => ticket.encounter_id === encounterID);
  return <Box as="section" aria-labelledby="judul-antrean-kunjungan" bg="white" border="1px solid #DAE1E7" borderRadius="xl" p={{ base: "4", md: "6" }} mb="5">
    <HStack justify="space-between" align="start" gap="3" flexWrap="wrap" mb="4">
      <Text as="h2" id="judul-antrean-kunjungan" scrollMarginTop="24" tabIndex={-1} fontSize="lg" fontWeight="600">Perjalanan antrean</Text>
      {sameEncounter.some(ticket => ticket.stage === "registration") &&
        <Button size="xs" asChild variant="outline"><Link href={`/frontdesk/encounters/${encounterID}/tiket`}>Lihat tiket loket</Link></Button>}
    </HStack>
    <Box as="ol" m="0" p="0" listStyleType="none">
      {queueStages.map(stage => {
        const ticket = sameEncounter.find(item => item.stage === stage);
        const time = ticket && (ticket.cancelled_at ?? ticket.finished_at ??
          (ticket.status === "skipped" ? ticket.skipped_at : ticket.status === "serving" ? ticket.started_at : ticket.called_at) ?? ticket.created_at);
        return <Box as="li" key={stage} data-testid={`visit-queue-${stage}`} py="4" borderTop="1px solid #DDE4E9">
          <HStack justify="space-between" gap="3" align="center" flexWrap="wrap">
            <Box><Text fontSize="sm" fontWeight="600">{stageLabels[stage]}</Text>
              {ticket && <Text fontSize="xl" fontWeight="600" fontVariantNumeric="tabular-nums" color="brand.700">{ticket.number}</Text>}</Box>
            {ticket ? <Status value={ticket.status} /> : <Text color="fg.muted" fontSize="xs">Belum diterbitkan</Text>}
          </HStack>
          {ticket && <>
            <Text fontSize="xs" color="fg.muted" mt="1">Diperbarui {timeLabel(time)}</Text>
            <QueueActions key={ticket.id + ":" + ticket.version} ticket={ticket} encounterID={encounterID} onRefresh={onRefresh} />
          </>}
        </Box>;
      })}
    </Box>
  </Box>;
}
