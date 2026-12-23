"use client";

import { Box, Grid, Text } from "@chakra-ui/react";
import { Panel } from "./shared";
import { pointLabels, pointValue, spanValue, timelineStages, waitLabels, type VisitTimeline } from "./visit-times";

const missing = "#933d18";

/** I2. Jam setiap tahap dan lama tunggu satu kunjungan rawat jalan. */
export function VisitTimelinePanel({ timeline }: { timeline: VisitTimeline }) {
  const waits = timeline.waits.filter(wait => wait.state !== "none");
  return (
    <Panel title="Waktu layanan">
      <Grid
        templateColumns={{ base: "1fr", sm: "repeat(2, minmax(0, 1fr))", lg: "repeat(3, minmax(0, 1fr))" }}
        gap="5"
        data-testid="visit-timeline"
      >
        {timelineStages(timeline).map(stage => (
          <Box key={stage.title} minW="0">
            <Text as="h3" fontSize="sm" fontWeight="600" mb="2">
              {stage.title}
            </Text>
            {stage.points.map(point => (
              <Box
                key={point.key}
                display="flex"
                justifyContent="space-between"
                gap="3"
                py="1"
                borderTop="1px solid #EAEEF0"
              >
                <Text fontSize="xs" color="fg.muted">
                  {pointLabels[point.key] ?? point.key}
                </Text>
                <Text
                  fontSize="xs"
                  fontWeight={point.state === "recorded" ? "600" : "400"}
                  color={point.state === "missing" ? missing : point.state === "pending" ? "fg.muted" : undefined}
                  whiteSpace="nowrap"
                  fontVariantNumeric="tabular-nums"
                >
                  {pointValue(point)}
                </Text>
              </Box>
            ))}
          </Box>
        ))}
      </Grid>
      <Text as="h3" fontSize="sm" fontWeight="600" mt="6" mb="2">
        Lama tunggu
      </Text>
      <Grid
        as="dl"
        templateColumns={{ base: "repeat(2, minmax(0, 1fr))", md: "repeat(4, minmax(0, 1fr))" }}
        gap="4"
        data-testid="visit-waits"
      >
        {waits.map(wait => (
          <Box key={wait.key} minW="0">
            <Text as="dt" fontSize="xs" color="fg.muted">
              {waitLabels[wait.key] ?? wait.key}
            </Text>
            <Text
              as="dd"
              fontSize="sm"
              fontWeight={wait.state === "recorded" ? "600" : "400"}
              color={wait.state === "missing" ? missing : wait.state === "pending" ? "fg.muted" : undefined}
            >
              {spanValue(wait)}
            </Text>
          </Box>
        ))}
      </Grid>
      <Text fontSize="xs" color="fg.muted" mt="4">
        Jam diambil dari tombol yang ditekan petugas. &quot;Tidak tercatat&quot; berarti tombolnya tidak ditekan dan
        jamnya tidak dapat diisi belakangan.
      </Text>
    </Panel>
  );
}
