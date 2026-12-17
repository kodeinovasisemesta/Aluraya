"use client";

import { useSession } from "@/components/platform/shell";
import { useDetail } from "@/features/billing/shared";
import type { Reference, TriageProtocol } from "./types";
import { parseDangerThresholds } from "./triage-rules";

export function useEpisodeReferences() {
  const units = useDetail<{ items: Reference[] }>("master/organization/units?limit=100");
  const canRegister = useSession().permissions.includes("episodes.write");
  const doctors = useDetail<{ items: Reference[] }>(canRegister ? "frontdesk/episodes/references?kind=doctor&limit=100" : "people/staff?limit=100");
  const actions = useDetail<{ items: Reference[] }>("master/catalogs?kind=procedure&limit=100");
  return { units: units.data?.items ?? [], doctors: (doctors.data?.items ?? []).filter(row => row.profession === "doctor"), actions: actions.data?.items ?? [], loading: units.loading || doctors.loading || actions.loading, error: units.error || doctors.error || actions.error };
}
export function referenceOptions(rows: Reference[], code = false) {
  return rows.filter(row => row.active !== false && (!row.status || row.status === "active")).map(row => ({ value: code ? row.code ?? "" : row.id, label: `${row.name ?? row.title ?? row.code ?? "Referensi"} · ${row.code ?? row.employee_code ?? row.id.slice(0, 8)}` }));
}
export function triageProtocols(rows: Reference[]): TriageProtocol[] {
  return rows.flatMap(row => {
    const source = row.body ? row : row.snapshot;
    if (!source?.body || !row.id) return [];
    try {
      const body: { purpose?: string; levels?: { code?: string; label?: string }[]; danger_thresholds?: unknown } = JSON.parse(source.body);
      if (body.purpose !== "emergency_triage" || !Array.isArray(body.levels) || !body.levels.length || body.levels.some(level => !level.code || !level.label)) return [];
      const danger = parseDangerThresholds(body.danger_thresholds);
      return [{ id: row.id, title: row.title ?? source.title ?? row.name ?? "Protokol triase", content_hash: row.content_hash ?? source.content_hash ?? "", levels: body.levels.map(level => ({ code: level.code as string, label: level.label as string, max_wait_minutes: typeof (level as { max_wait_minutes?: unknown }).max_wait_minutes === "number" ? (level as { max_wait_minutes: number }).max_wait_minutes : null })), danger: danger.thresholds, dangerError: danger.error }];
    } catch { return []; }
  });
}
