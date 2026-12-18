"use client";

import { Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { useDetail } from "@/features/billing/shared";
import { PatientJourney } from "@/features/frontdesk/patient-journey";
import type { VisitOverview } from "@/features/frontdesk/visit-overview";

// Orders, charges, invoices and cash for one IGD or inpatient episode. The
// server trims each stage to the reader's own access.
export function EpisodeJourney({ episodeID, revision }: { episodeID: string; revision: number }) {
  const { permissions } = useSession();
  const allowed = ["frontdesk.read", "care.read", "emr.read"].some(code => permissions.includes(code));
  const summary = useDetail<VisitOverview>(`frontdesk/encounters/${episodeID}/summary`, revision, allowed);
  if (!allowed) return null;
  if (summary.error) return <Text fontSize="12px" color="fg.muted" mb="5">Perjalanan layanan dan biaya belum dapat dimuat: {summary.error}</Text>;
  return summary.data ? <PatientJourney visit={summary.data} /> : null;
}
