import type { Session } from "@/lib/api/types";

export type DailyDemo = {
  date: string;
  schedule_id?: string;
  schedule_code?: string;
  patient_mrn?: string;
  booking_id?: string;
  encounter_id?: string;
  services?: { lab: boolean; radiology: boolean; pharmacy: boolean };
  checks: { key: string; label: string; ready: boolean; detail: string }[];
};

export type DemoRegistration = { date: string; mrn: string; scheduleID: string };

const required = [
  "frontdesk.read", "frontdesk.schedule.write", "frontdesk.write", "care.assign", "care.read", "emr.read",
  "mpi.read", "billing.read", "finance.read", "supply.read", "revenue.read",
];

export function canPrepareDemo({ local_demo_password_only, user, permissions }: Session) {
  return local_demo_password_only === true && user.role === "admin"
    && user.email.toLowerCase() === "admin.test@aluraya.local"
    && required.every(key => permissions.includes(key));
}

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

export function nextDemoStep(demo: DailyDemo, today: string) {
  if (demo.date !== today) return null;
  if (demo.encounter_id) return uuid.test(demo.encounter_id)
    ? { href: `/frontdesk/encounters/${demo.encounter_id}`, action: "Lihat perjalanan pasien" } : null;
  if (demo.booking_id) return uuid.test(demo.booking_id)
    ? { href: `/frontdesk/bookings/${demo.booking_id}/check-in`, action: "Lanjut ke check-in" } : null;
  if (!demo.patient_mrn || !demo.schedule_id || !uuid.test(demo.schedule_id)) return null;
  if (!["patient", "schedule"].every(key => demo.checks.some(row => row.key === key && row.ready))) return null;
  return { registration: { date: today, mrn: demo.patient_mrn, scheduleID: demo.schedule_id }, action: "Daftarkan pasien demo" };
}
