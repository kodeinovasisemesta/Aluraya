"use client";

import Link from "next/link";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Feedback, Panel, timeLabel, useList } from "@/features/billing/shared";
import { adtBase } from "@/features/episodes/shared";
import { useDeskClock } from "@/features/frontdesk/desk-read";
import { pickupBedLabel, pickupQuery, waitingLabel, waitingMinutes, type PickupAllocation } from "./pickup-rules";

// F7. Daftar pasien yang bed-nya sudah disiapkan tetapi belum dijemput ke bangsal.
export function AwaitingPickup({ unitID }: { unitID: string }) {
  const list = useList<PickupAllocation>(`${adtBase}/allocations`, pickupQuery(unitID));
  const now = Date.parse(useDeskClock());
  return (
    <Panel title={`Menunggu dijemput${list.items.length ? ` (${list.items.length}${list.hasMore ? "+" : ""})` : ""}`}>
      <Box data-testid="awaiting-pickup">
        <Feedback error={list.error} />
        {list.loading && <Text fontSize="12px">Memuat reservasi bed…</Text>}
        {!list.loading && !list.error && !list.items.length && (
          <Text fontSize="12px" color="fg.muted">
            Tidak ada pasien yang menunggu dijemput{unitID ? " di unit ini" : ""}.
          </Text>
        )}
        {list.items.map(a => (
          <HStack
            key={a.id}
            justify="space-between"
            gap="3"
            flexWrap="wrap"
            borderTop="1px solid #DBE1E6"
            py="3"
            data-record-id={a.id}
          >
            <Box minW="0">
              <HStack gap="2">
                <Box
                  as="span"
                  px="2"
                  py="0.5"
                  borderRadius="full"
                  bg="#FFF4E5"
                  color="#8A4B00"
                  fontSize="11px"
                  fontWeight="650"
                >
                  Menunggu dijemput
                </Box>
                <Text fontSize="14px" fontWeight="600">
                  {pickupBedLabel(a)}
                </Text>
              </HStack>
              <Text fontSize="12px" color="fg.muted" mt="1">
                Bed disiapkan {timeLabel(a.claim_start_at)} · menunggu{" "}
                {waitingLabel(waitingMinutes(a.claim_start_at, now))}
                {a.claim_end_at ? ` · reservasi berlaku sampai ${timeLabel(a.claim_end_at)}` : ""}
              </Text>
            </Box>
            <Button asChild size="sm" variant="outline">
              <Link href={`/acute/episodes/${a.episode_id}`}>Buka episode pasien</Link>
            </Button>
          </HStack>
        ))}
        <Text fontSize="11px" color="fg.muted" mt="3">
          Penanda hilang setelah pasien ditempatkan di bed, atau bila reservasi dibatalkan atau kedaluwarsa.
        </Text>
      </Box>
    </Panel>
  );
}
