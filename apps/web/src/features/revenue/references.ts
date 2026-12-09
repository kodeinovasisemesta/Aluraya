"use client";

import { useCallback, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api/client";
import type { ListResult, MasterRow, Reference, RevenueReferences } from "./types";

export function useRevenueReferences() {
  const [references, setReferences] = useState<RevenueReferences>({ guarantors: [], contracts: [], tariffs: [], packages: [], services: [], classes: [] });
  const [error, setError] = useState("");
  const reload = useCallback(() => Promise.allSettled([
    ...["guarantors", "contracts", "tariffs", "packages"].map(kind => apiRequest<ListResult<MasterRow>>(`revenue/${kind}?limit=100&offset=0`)),
    apiRequest<ListResult<Reference>>("master/catalogs?kind=procedure&limit=100&offset=0"),
    apiRequest<ListResult<Reference>>("master/catalogs?kind=examination&limit=100&offset=0"),
    apiRequest<ListResult<Reference>>("master/organization/service-classes?limit=100&offset=0"),
    apiRequest<ListResult<Reference>>("pharmacy/formulary?limit=100&offset=0"),
    apiRequest<ListResult<Reference>>("master/organization/rooms?limit=100&offset=0"),
  ]).then(results => {
    const rows = (index: number) => results[index].status === "fulfilled" ? results[index].value.items ?? [] : [];
    setReferences({ guarantors: rows(0) as MasterRow[], contracts: rows(1) as MasterRow[], tariffs: rows(2) as MasterRow[], packages: rows(3) as MasterRow[], services: [...rows(4), ...rows(5), ...rows(7).map(row => ({ ...row, kind: "drug" })), ...rows(8).map(row => ({ ...row, kind: "room" }))], classes: rows(6) });
    setError(results.some(result => result.status === "rejected") ? "Sebagian referensi belum dapat dimuat. Muat ulang setelah master terkait tersedia." : "");
  }), []);
  useEffect(() => { void reload(); }, [reload]);
  return { references, error, reload };
}

export const referenceOptions = (rows: Reference[], activeOnly = false) => rows.filter(row => !activeOnly || (row.active !== false && (!row.status || row.status === "active"))).map(row => ({ value: row.id, label: `${row.name} · ${row.code}` }));
export const serviceOptions = (rows: Reference[]) => rows.filter(row => row.active !== false && (!row.status || row.status === "active")).map(row => ({ value: row.code, label: `${row.code} · ${row.name}` }));
export const referenceName = (rows: Reference[], id?: string | null) => id ? rows.find(row => row.id === id)?.name ?? `Referensi ${id.slice(0, 8)}…` : "Umum / tidak dibatasi";
