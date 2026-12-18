"use client";
import { useCallback, useEffect, useState } from "react";
import { useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage } from "./shared";
export type Reference = { id: string; code?: string; employee_code?: string; name: string; active?: boolean; status?: string; profession?: string; version: number; guarantor_id?: string; effective_from?: string; effective_until?: string | null };
type References = { units: Reference[]; doctors: Reference[]; actions: Reference[]; guarantors: Reference[]; contracts: Reference[]; classes: Reference[] };
export function useFrontdeskReferences(page: "schedules" | "bookings") {
  const { permissions } = useSession();
  const [refs, setRefs] = useState<References>({ units: [], doctors: [], actions: [], guarantors: [], contracts: [], classes: [] }), [error, setError] = useState("");
  const reload = useCallback(() => {
    const schedules = page === "schedules";
    const bookings = page === "bookings" && permissions.includes("frontdesk.write") && permissions.includes("mpi.read");
    const load = (needed: boolean, permission: string, path: string) =>
      needed && permissions.includes(permission) ? apiRequest<{ items: Reference[] }>(path) : Promise.resolve({ items: [] });
    return Promise.allSettled([
      load(schedules, "master.read", "master/organization/units?limit=100"),
      load(schedules, "people.read", "people/staff?limit=100"),
      load(schedules && permissions.includes("frontdesk.schedule.write"), "catalog.read", "master/catalogs?kind=procedure&limit=100"),
      load(bookings, "revenue.read", "revenue/guarantors?limit=100"),
      load(bookings, "revenue.read", "revenue/contracts?limit=100"),
      load(bookings, "master.read", "master/organization/service-classes?limit=100"),
    ]).then(results => {
      const rows = (index: number) => results[index].status === "fulfilled" ? results[index].value.items ?? [] : [];
      setRefs({ units: rows(0), doctors: rows(1).filter(row => row.profession === "doctor"), actions: rows(2), guarantors: rows(3), contracts: rows(4), classes: rows(5) });
      setError(results.some(row => row.status === "rejected") ? "Sebagian referensi belum dimuat. Periksa izin dan master, lalu muat ulang referensi." : "");
    });
  }, [page, permissions]);
  useEffect(() => { void reload().catch(error => setError(errorMessage(error))); }, [reload]);
  return { refs, error, reload };
}
export const choices = (rows: Reference[], code = false) => rows.filter(row => row.active !== false && (!row.status || row.status === "active")).map(row => ({ value: code ? row.code ?? "" : row.id, label: `${row.name} · ${row.code ?? row.employee_code ?? row.id.slice(0, 8)}` }));
