"use client";

import { useEffect, useState } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Datum, errorMessage, Panel, Status, timeLabel } from "./shared";
import type { AssessmentScreening } from "@/features/care/types";
import { screeningDomains } from "@/features/care/screening-rules";
import { ScreeningHistory } from "@/features/care/screening-history";
import type { NoteScreening } from "@/features/care/types";

type Assessment = {
  complaint: string;
  vitals: { code: string; value: string; unit: string; occurred_at: string }[];
  allergy: { status: "present" | "denied" | "unknown"; allergen: string; reaction: string; source: string };
  recorded_by_name?: string;
  screenings?: AssessmentScreening[];
};
type AssessmentNote = {
  id: string; kind: string; title: string; text: string; status: string; event_at: string;
  created_at: string; finalized_at?: string | null; author_id: string; author_staff_id: string; assessment?: Assessment | null; screening?: NoteScreening | null;
};

type AssessmentAddendum = { id: string; note_id: string; text: string; actor_id: string; event_at: string; created_at: string };

const vitalLabels: Record<string, string> = {
  systolic: "Tekanan darah sistolik", diastolic: "Tekanan darah diastolik",
  pulse: "Nadi", respiratory_rate: "Frekuensi napas", temperature: "Suhu",
  oxygen_saturation: "Saturasi oksigen", weight: "Berat badan", height: "Tinggi badan",
};
const allergyLabels: Record<string, string> = {
  present: "Ada riwayat alergi", denied: "Disangkal oleh sumber", unknown: "Belum diketahui",
};

export function NursingAssessmentSummary({ encounterID }: { encounterID: string }) {
  const [revision, setRevision] = useState(0);
  const [state, setState] = useState<{ key: number; notes?: AssessmentNote[]; addenda?: AssessmentAddendum[]; error?: string } | null>(null);
  const current = state?.key === revision ? state : null;
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<{ notes: AssessmentNote[]; addenda: AssessmentAddendum[] }>(`care/encounters/${encounterID}`, { signal: controller.signal })
      .then(data => {
        if (!controller.signal.aborted) setState({ key: revision, notes: data.notes ?? [], addenda: data.addenda ?? [] });
      })
      .catch(error => {
        if (!controller.signal.aborted) setState({ key: revision, error: errorMessage(error) });
      });
    return () => controller.abort();
  }, [encounterID, revision]);

  const assessments = current?.notes
    ?.filter(note => note.kind === "assessment" && note.status === "final" && note.assessment)
    .sort((a, b) => b.event_at.localeCompare(a.event_at) || b.created_at.localeCompare(a.created_at)) ?? [];

  return <Panel title="Asesmen awal perawat">
    <HStack justify="space-between" align="start" gap="4" flexWrap="wrap" mb="4">
      <Text fontSize="12px" color="fg.muted">Keluhan, tanda vital, riwayat alergi dan hasil skrining yang dicatat pada kunjungan ini.</Text>
      <Button size="xs" variant="outline" onClick={() => setRevision(value => value + 1)}>Muat ulang asesmen</Button>
    </HStack>
    {!current && <Text fontSize="12px" role="status">Memuat asesmen…</Text>}
    {current?.error && <Notice error>{current.error}</Notice>}
    {current?.notes && !assessments.length && <Text fontSize="12px">Belum ada asesmen terstruktur yang difinalisasi pada kunjungan ini. Catatan asuhan sebelumnya tersedia di Asuhan &amp; eMAR.</Text>}
    {assessments.map(note => {
      const assessment = note.assessment!;
      return <Box key={note.id} borderTopWidth="1px" py="4">
        <HStack justify="space-between" flexWrap="wrap" align="start">
          <Box><Text fontWeight="600" fontSize="sm">{note.title}</Text>
            <Text fontSize="xs" color="fg.muted">{assessment.recorded_by_name || `Petugas ${note.author_staff_id}`} · {timeLabel(note.event_at)}</Text>
          </Box>
          <Status value={note.status} />
        </HStack>
        <Grid templateColumns={{ base: "1fr", md: "repeat(2,1fr)" }} gap="4" mt="4">
          <Datum label="Keluhan utama" value={assessment.complaint} />
          <Datum label="Riwayat alergi" value={allergyLabels[assessment.allergy.status] ?? assessment.allergy.status} />
          {assessment.allergy.status === "present" && <>
            <Datum label="Zat penyebab menurut sumber" value={assessment.allergy.allergen} />
            <Datum label="Reaksi menurut sumber" value={assessment.allergy.reaction} />
          </>}
          <Datum label="Sumber riwayat alergi" value={assessment.allergy.source} />
          <Datum label="Waktu pencatatan" value={timeLabel(note.created_at)} />
          {note.finalized_at && <Datum label="Waktu finalisasi" value={timeLabel(note.finalized_at)} />}
        </Grid>
        {(assessment.vitals?.length ?? 0) > 0 && <Box mt="4"><Text fontWeight="600" fontSize="sm" mb="2">Tanda vital</Text>
          <Grid templateColumns={{ base: "1fr 1fr", md: "repeat(3,1fr)" }} gap="4">
            {assessment.vitals?.map(vital => <Datum key={vital.code} label={vitalLabels[vital.code] ?? vital.code}
              value={`${vital.value} ${vital.unit} · ${timeLabel(vital.occurred_at)}`} />)}
          </Grid>
        </Box>}
        {assessment.screenings?.map(screening => screening.result && <Box key={screening.instrument_document_id} mt="4" p="3" borderWidth="1px" borderRadius="md" data-testid="screening-result">
          <Text fontWeight="600" fontSize="sm">{screeningDomains[screening.result.domain] ?? screening.result.domain} · {screening.instrument_title}</Text>
          <Text fontSize="13px" mt="1">Skor {screening.result.total} · <b>{screening.result.band_label}</b>{screening.result.follow_up ? ` · Tindak lanjut: ${screening.result.follow_up}` : ""}</Text>
          <Text fontSize="12px" color="fg.muted" mt="1">{screening.result.answers.map(answer => `${answer.item_label}: ${answer.option_label} (${answer.score})`).join("; ")}</Text>
          <Text fontSize="11px" color="fg.muted" mt="1">Acuan: {screening.result.source}</Text>
        </Box>)}
        {note.text && <Box mt="4"><Datum label="Catatan tambahan" value={note.text} /></Box>}
        {current?.addenda?.filter(item => item.note_id === note.id)
          .sort((a, b) => a.created_at.localeCompare(b.created_at))
          .map(item => <Box key={item.id} mt="4" p="4" bg="#F3F5F7" borderRadius="lg">
            <Text fontWeight="600" fontSize="sm">Addendum asesmen</Text>
            <Text fontSize="xs" color="fg.muted" mt="1">Kejadian {timeLabel(item.event_at)} · dicatat {timeLabel(item.created_at)}</Text>
            <Datum label="Petugas" value={item.actor_id === note.author_id && assessment.recorded_by_name ? assessment.recorded_by_name : item.actor_id} />
            <Text fontSize="sm" whiteSpace="pre-wrap" overflowWrap="anywhere" mt="2">{item.text}</Text>
          </Box>)}
      </Box>;
    })}
    {current?.notes && <ScreeningHistory notes={current.notes} finalOnly />}
  </Panel>;
}
