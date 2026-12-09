import { apiRequest } from "@/lib/api/client";
import { jakartaInput } from "./shared";
import type { Booking, ListResult, Schedule } from "./types";

export const serviceDay = (at = new Date().toISOString()) => jakartaInput(at).slice(0, 10);

// The underlying lists are paginated. In particular, an older booking still
// reserves its session even when it falls outside the first page of results.
export async function registrationRows<T>(path: string, options: RequestInit, csrf?: string): Promise<T[]> {
  const rows: T[] = [];
  const separator = path.includes("?") ? "&" : "?";
  const limit = 100;
  for (let offset = 0; ; offset += limit) {
    const page = await apiRequest<ListResult<T>>(path + separator + new URLSearchParams({
      limit: String(limit), offset: String(offset)
    }), options, csrf);
    const items = page.items ?? [];
    rows.push(...items);
    if (items.length < limit) return rows;
  }
}

export function patientBookings(patientID: string, date: string, csrf: string, signal?: AbortSignal) {
  return registrationRows<Booking>("frontdesk/bookings/search?date=" + date, {
    method: "POST", body: JSON.stringify({ patient_id: patientID }), signal
  }, csrf).then(rows => rows.filter(row => row.status !== "cancelled" && row.status !== "no_show"));
}

export async function openSchedules(date: string, signal: AbortSignal) {
  const start = Date.parse(date + "T00:00:00+07:00");
  const from = new Date().toISOString();
  const until = new Date(start + 86400000).toISOString();
  const search = new URLSearchParams({ status: "published", from, until });
  const rows = await registrationRows<Schedule>("frontdesk/schedules?" + search, { signal });
  return rows.filter(row => serviceDay(row.starts_at) === date && Date.parse(row.ends_at) > Date.now());
}

export function sameService(row: Booking, schedule: Schedule) {
  return row.schedule_id === schedule.id || (
    row.schedule_snapshot.unit_id === schedule.unit_id &&
    row.schedule_snapshot.doctor_staff_id === schedule.doctor_staff_id &&
    serviceDay(row.schedule_snapshot.starts_at) === serviceDay(schedule.starts_at)
  );
}
