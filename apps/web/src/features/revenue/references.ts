"use client";

import { useCallback, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api/client";
import { useSession } from "@/components/platform/shell";
import { loadRevenueReferences } from "./reference-access";
import type { Reference, RevenueReferences } from "./types";

export function useRevenueReferences() {
  const { permissions } = useSession();
  const [references, setReferences] = useState<RevenueReferences>({ guarantors: [], contracts: [], tariffs: [], packages: [], services: [], classes: [] });
  const [error, setError] = useState("");
  const reload = useCallback(() => loadRevenueReferences(permissions, apiRequest).then(({ references, failed }) => {
    setReferences(references);
    setError(failed ? "Sebagian referensi belum dapat dimuat. Muat ulang setelah master terkait tersedia." : "");
  }), [permissions]);
  useEffect(() => { void reload(); }, [reload]);
  return { references, error, reload };
}

export const referenceOptions = (rows: Reference[], activeOnly = false) => rows.filter(row => !activeOnly || (row.active !== false && (!row.status || row.status === "active"))).map(row => ({ value: row.id, label: `${row.name} · ${row.code}` }));
export const serviceOptions = (rows: Reference[]) => rows.filter(row => row.active !== false && (!row.status || row.status === "active")).map(row => ({ value: row.code, label: `${row.code} · ${row.name}` }));
export const referenceName = (rows: Reference[], id?: string | null) => id ? rows.find(row => row.id === id)?.name ?? `Referensi ${id.slice(0, 8)}…` : "Umum / tidak dibatasi";
