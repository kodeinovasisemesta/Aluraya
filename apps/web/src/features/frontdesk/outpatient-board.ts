// Logika tampilan papan rawat jalan. Data berasal dari GET frontdesk/outpatient-board.
export type BoardAge = { years: number; months: number; days: number };
export type BoardBooking = {
  id: string; patient_id: string; patient_name: string; mrn: string; sex: string; age?: BoardAge;
  unit_id: string; unit_name: string; payer: "bpjs" | "other"; payer_name: string; sep_reference?: string; sep_externally_verified: boolean;
  visit: "self" | "control" | "referral"; status: string; priority: string; encounter_id: string | null; schedule_starts_at: string; created_at: string; verification_pending: boolean;
};
export type BoardCounts = { total: number; bpjs: number; bpjs_with_sep_reference: number; bpjs_without_sep_reference: number; other: number; waiting: number; checked_in: number; no_show_or_cancelled: number };
export type BoardDoctor = { doctor_staff_id: string; name: string; units: string[]; quota: number; starts_at: string; ends_at: string; bookings: BoardBooking[]; counts: BoardCounts };
export type Board = { date: string; payer: string; q: string; summary: BoardCounts; doctors: BoardDoctor[]; sep_note: string };
export type BoardTab = "all" | "bpjs" | "other";

export const boardTabs: [BoardTab, string][] = [["all", "Semua"], ["bpjs", "BPJS"], ["other", "Umum"]];

export function ageLabel(age?: BoardAge): string {
  if (!age) return "Umur belum diketahui";
  const parts: string[] = [];
  if (age.years) parts.push(`${age.years} thn`);
  if (age.months || age.years) parts.push(`${age.months} bln`);
  if (!age.years) parts.push(`${age.days} hr`);
  return parts.join(" ");
}

export function sexLabel(sex: string): string {
  return sex === "male" ? "Laki-laki" : sex === "female" ? "Perempuan" : "Jenis kelamin belum diketahui";
}

export function visitLabel(visit: string): string {
  return visit === "control" ? "Kontrol" : visit === "referral" ? "Rujukan" : "Datang sendiri";
}

export type StatusTone = "waiting" | "arrived" | "closed" | "attention";
export function statusLabel(status: string): { label: string; tone: StatusTone } {
  switch (status) {
    case "booked": case "confirmed": return { label: "Menunggu kedatangan", tone: "waiting" };
    case "checked_in": return { label: "Sudah datang", tone: "arrived" };
    case "needs_reschedule": return { label: "Perlu jadwal ulang", tone: "attention" };
    case "no_show": return { label: "Tidak hadir", tone: "closed" };
    case "cancelled": return { label: "Dibatalkan", tone: "closed" };
    default: return { label: "Status tidak dikenal", tone: "attention" };
  }
}

// Label SEP hanya untuk pasien BPJS. Referensi tercatat petugas tidak sama dengan SEP terbit BPJS.
export function sepLabel(b: BoardBooking): string | null {
  if (b.payer !== "bpjs") return null;
  if (!b.sep_reference) return "Belum ada referensi SEP";
  return b.sep_externally_verified ? `SEP ${b.sep_reference}` : `Ref. SEP ${b.sep_reference} (dicatat petugas)`;
}

export function tabBookings(doctor: BoardDoctor, tab: BoardTab): BoardBooking[] {
  return tab === "all" ? doctor.bookings : doctor.bookings.filter(b => b.payer === tab);
}

export function tabCount(doctor: BoardDoctor, tab: BoardTab): number {
  return tab === "all" ? doctor.counts.total : tab === "bpjs" ? doctor.counts.bpjs : doctor.counts.other;
}

// Tujuan klik kartu: check-in bila pasien belum datang dan petugas boleh check-in; kunjungan bila sudah ada.
export function cardHref(b: BoardBooking, canCheckIn: boolean): string | null {
  if (b.encounter_id) return `/frontdesk/encounters/${b.encounter_id}`;
  if (canCheckIn && (b.status === "booked" || b.status === "confirmed")) return `/frontdesk/bookings/${b.id}/check-in`;
  return null;
}

export function boardQuery(date: string, doctor: string, q: string): string {
  const params = new URLSearchParams({ date });
  if (doctor) params.set("doctor_staff_id", doctor);
  if (q.trim().length >= 2) params.set("q", q.trim());
  return `frontdesk/outpatient-board?${params}`;
}
