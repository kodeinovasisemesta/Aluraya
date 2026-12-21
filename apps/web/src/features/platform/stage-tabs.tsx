"use client";

import { useEffect, useState } from "react";
import { Box, Button, HStack } from "@chakra-ui/react";
import { apiRequest } from "@/lib/api/client";
import { toneColors } from "@/components/platform/status-badge";
import { paymentLabel, stageCount, type StageCounts, type StageTab } from "./stage-tabs-rules";

// D2. Tab tahap kerja; jumlah dibaca dari endpoint hitung (tanpa data pasien).
export function StageTabs({
  countsPath,
  tabs,
  value,
  onChange,
  revision = 0,
  label
}: {
  countsPath: string;
  tabs: StageTab[];
  value: string;
  onChange: (key: string) => void;
  revision?: number;
  label: string;
}) {
  const [counts, setCounts] = useState<StageCounts>();
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<{ counts: StageCounts }>(countsPath, { signal: controller.signal })
      .then(r => {
        if (!controller.signal.aborted) setCounts(r.counts);
      })
      .catch(() => {
        if (!controller.signal.aborted) setCounts(undefined);
      });
    return () => controller.abort();
  }, [countsPath, revision]);
  return (
    <HStack role="tablist" aria-label={label} gap="2" flexWrap="wrap" mb="4" data-testid="stage-tabs">
      {tabs.map(tab => {
        const n = stageCount(counts, tab.key);
        return (
          <Button
            key={tab.key}
            role="tab"
            aria-selected={value === tab.key}
            size="xs"
            colorPalette="brand"
            variant={value === tab.key ? "solid" : "outline"}
            bg={value === tab.key ? undefined : "white"}
            onClick={() => onChange(tab.key)}
          >
            {tab.label}
            {n === undefined ? "" : ` (${n})`}
          </Button>
        );
      })}
    </HStack>
  );
}

export function PaymentBadge({ value }: { value?: string }) {
  const p = paymentLabel(value);
  if (!p) return null;
  const tone = toneColors[p.tone];
  return (
    <Box
      as="span"
      display="inline-block"
      px="2"
      py="0.5"
      borderRadius="full"
      bg={tone.bg}
      color={tone.fg}
      fontSize="11px"
      fontWeight="650"
      data-testid="payment-badge"
    >
      {p.label}
    </Box>
  );
}
