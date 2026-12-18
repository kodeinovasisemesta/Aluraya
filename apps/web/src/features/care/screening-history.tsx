"use client";

import { Box, Grid, HStack, Text } from "@chakra-ui/react";
import { timeLabel } from "@/features/billing/shared";
import { scoreChange, screeningHistory, type HistoryNote } from "./screening-rules";

// Riwayat skor per jenis skrining, terbaru di atas. Dipakai perawat (termasuk draft) dan dokter (final saja).
export function ScreeningHistory({ notes, finalOnly = false }: { notes: HistoryNote[]; finalOnly?: boolean }) {
  const groups = screeningHistory(notes, finalOnly);
  if (!groups.length) return null;
  return <Box mt="4" data-testid="screening-history">
    <Text fontWeight="600" fontSize="sm">Riwayat skrining</Text>
    <Text fontSize="12px" color="fg.muted" mb="2">Skor dibandingkan dengan skrining sebelumnya yang memakai instrumen yang sama. Tafsiran mengikuti kategori dan tindak lanjut dari instrumen RS.</Text>
    <Grid gap="3">{groups.map(group => <Box key={group.domain} borderWidth="1px" borderRadius="md" p="3">
      <Text fontWeight="600" fontSize="sm" mb="1">{group.label}</Text>
      {group.rows.map(row => <Box key={`${row.note_id}:${row.instrument_id}`} borderTopWidth="1px" pt="2" mt="2" data-testid="screening-history-row">
        <HStack justify="space-between" align="start" gap="2" flexWrap="wrap">
          <Text fontSize="13px">Skor <b>{row.total}</b> · <b>{row.band_label}</b>{scoreChange(row) ? ` · ${scoreChange(row)}` : ""}</Text>
          {row.status !== "final" && <Text fontSize="11px" px="2" borderRadius="full" bg="orange.100" color="orange.800">Draft</Text>}
        </HStack>
        <Text fontSize="12px" color="fg.muted">{timeLabel(row.at)} · {row.source === "assessment" ? "Asesmen awal" : "Skrining ulang"} · {row.instrument_title}{row.recorded_by ? ` · ${row.recorded_by}` : ""}</Text>
        {row.follow_up && <Text fontSize="12px" mt="0.5">Tindak lanjut menurut instrumen: {row.follow_up}</Text>}
      </Box>)}
    </Box>)}</Grid>
  </Box>;
}
