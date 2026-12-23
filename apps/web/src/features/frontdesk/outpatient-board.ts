// Logika tampilan papan rawat jalan. Data berasal dari GET frontdesk/outpatient-board.
export type BoardAge = { years: number; months: number; days: number };
export type BoardBooking = {
  id: string;
  version: number;
  arrived_at?: string | null;
  patient_id: string;
  patient_name: string;
  mrn: string;
  sex: string;
  age?: BoardAge;
  unit_id: string;
  unit_name: string;
  payer: "bpjs" | "other";
  payer_name: string;
  sep_reference?: string;
  sep_externally_verified: boolean;
  visit: "self" | "control" | "referral";
  status: string;
  priority: string;
  encounter_id: string | null;
  schedule_starts_at: string;
  created_at: string;
  verification_pending: boolean;
  queue?: BoardQueue;
  stages?: BoardStages;
  // I3. Tahap yang sedang ditunggu; hanya dikirim untuk papan hari ini.
  wait?: BoardWait;
  complaint?: BoardComplaint;
};
// A4. Keluhan utama terakhir; hanya dikirim di papan perawat.
export type BoardComplaint = { names: string[]; note: string };
export function boardComplaintText(c: BoardComplaint | undefined): string {
  if (!c) return "";
  return [c.names.join(", "), c.note.trim()].filter(Boolean).join(" — ");
}
export type BoardQueue = {
  ticket_id: string;
  stage: "registration" | "clinic" | "doctor";
  number: string;
  status: string;
  version: number;
};
export type BoardWait = {
  stage: "checkin" | "desk" | "nurse" | "doctor" | "pharmacy" | "cashier";
  state: "waiting" | "called" | "serving" | "skipped";
  since: string;
};
const waitPlaces: Record<BoardWait["stage"], string> = {
  checkin: "check-in",
  desk: "loket",
  nurse: "perawat",
  doctor: "dokter",
  pharmacy: "farmasi",
  cashier: "kasir"
};
const waitVerbs: Record<BoardWait["state"], string> = {
  waiting: "Menunggu",
  called: "Dipanggil",
  serving: "Dilayani",
  skipped: "Dilewati"
};
/** Contoh: "Menunggu dokter". Lamanya dihitung dari jam layar terhadap `since`. */
export const waitLabel = (wait: BoardWait) => `${waitVerbs[wait.state]} ${waitPlaces[wait.stage]}`;
export const waitMinutes = (since: string, now: string) =>
  Math.max(0, Math.floor((Date.parse(now) - Date.parse(since)) / 60_000));

export type StageState = "none" | "pending" | "done";
export type BoardStages = {
  assessment: StageState;
  exam: StageState;
  support: StageState;
  pharmacy: StageState;
  payment: StageState;
};
export type BoardCounts = {
  total: number;
  bpjs: number;
  bpjs_with_sep_reference: number;
  bpjs_without_sep_reference: number;
  other: number;
  waiting: number;
  checked_in: number;
  no_show_or_cancelled: number;
};
export type BoardDoctor = {
  doctor_staff_id: string;
  name: string;
  units: string[];
  quota: number;
  starts_at: string;
  ends_at: string;
  bookings: BoardBooking[];
  counts: BoardCounts;
};
export type DutyUnit = { id: string; name: string };
// `duty_units` hanya ada di papan perawat (A3): unit tempat perawat sedang bertugas.
export type Board = {
  date: string;
  payer: string;
  q: string;
  scope?: "all" | "nurse";
  duty_units?: DutyUnit[] | null;
  summary: BoardCounts;
  doctors: BoardDoctor[];
  sep_note: string;
};
// Papan petugas pendaftaran ("desk") atau papan perawat ("nurse", A3).
export type BoardMode = "desk" | "nurse";
export type BoardTab = "all" | "bpjs" | "other";

export const boardTabs: [BoardTab, string][] = [
  ["all", "Semua"],
  ["bpjs", "BPJS"],
  ["other", "Umum"]
];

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
export function statusLabel(status: string, arrived = false): { label: string; tone: StatusTone } {
  switch (status) {
    case "booked":
    case "confirmed":
      if (arrived) return { label: "Datang, belum check-in", tone: "arrived" };
      return { label: "Menunggu kedatangan", tone: "waiting" };
    case "checked_in":
      return { label: "Sudah datang", tone: "arrived" };
    case "needs_reschedule":
      return { label: "Perlu jadwal ulang", tone: "attention" };
    case "no_show":
      return { label: "Tidak hadir", tone: "closed" };
    case "cancelled":
      return { label: "Dibatalkan", tone: "closed" };
    default:
      return { label: "Status tidak dikenal", tone: "attention" };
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
// `from` adalah alamat papan saat ini; halaman check-in memakainya untuk tombol kembali.
export function cardHref(b: BoardBooking, canCheckIn: boolean, from = "", mode: BoardMode = "desk"): string | null {
  if (b.encounter_id)
    return mode === "nurse" ? `/care/encounters/${b.encounter_id}` : `/frontdesk/encounters/${b.encounter_id}`;
  if (mode === "nurse") return null;
  if (canCheckIn && (b.status === "booked" || b.status === "confirmed")) {
    return `/frontdesk/bookings/${b.id}/check-in` + (from ? `?kembali=${encodeURIComponent(from)}` : "");
  }
  return null;
}

export function boardQuery(date: string, doctor: string, q: string, mode: BoardMode = "desk"): string {
  const params = new URLSearchParams({ date });
  if (doctor) params.set("doctor_staff_id", doctor);
  if (q.trim().length >= 2) params.set("q", q.trim());
  return `frontdesk/outpatient-board${mode === "nurse" ? "/nurse" : ""}?${params}`;
}

export const boardPaths: Record<BoardMode, string> = { desk: "/frontdesk/papan", nurse: "/care/papan" };

// Pilihan papan disimpan di alamat halaman (?date=&doctor=&q=) agar kembali dari check-in
// membuka papan yang sama. Nilai yang tidak sah diabaikan.
export type BoardParams = { date: string; doctor: string; q: string };
const isDate = (v: string) =>
  /^\d{4}-\d{2}-\d{2}$/.test(v) &&
  !Number.isNaN(new Date(`${v}T00:00:00Z`).getTime()) &&
  new Date(`${v}T00:00:00Z`).toISOString().slice(0, 10) === v;

export function readBoardParams(search: URLSearchParams, today: string): BoardParams {
  const date = search.get("date") ?? "",
    doctor = search.get("doctor") ?? "",
    q = (search.get("q") ?? "").trim().slice(0, 80);
  return {
    date: isDate(date) ? date : today,
    doctor: /^[0-9a-f-]{36}$/i.test(doctor) ? doctor : "",
    q: q.length >= 2 ? q : ""
  };
}

export function boardPageURL(p: BoardParams, today: string, mode: BoardMode = "desk"): string {
  const params = new URLSearchParams();
  if (p.date && p.date !== today) params.set("date", p.date);
  if (p.doctor) params.set("doctor", p.doctor);
  if (p.q.trim().length >= 2) params.set("q", p.q.trim());
  const query = params.toString();
  return query ? `${boardPaths[mode]}?${query}` : boardPaths[mode];
}

export function dayHint(total: number, date: string, today: string): string {
  return `dari ${total} pasien ${date === today ? "hari ini" : "pada tanggal ini"}`;
}

// Hanya alamat papan yang diterima sebagai tujuan kembali, dan isinya disaring ulang,
// sehingga parameter ini tidak bisa dipakai untuk mengarahkan ke halaman lain.
export function boardBackHref(raw: string | null): string | null {
  if (!raw || !raw.startsWith("/frontdesk/papan")) return null;
  let url: URL;
  try {
    url = new URL(raw, "http://aluraya.invalid");
  } catch {
    return null;
  }
  if (url.origin !== "http://aluraya.invalid" || url.pathname !== "/frontdesk/papan") return null;
  return boardPageURL(readBoardParams(url.searchParams, ""), "");
}

// A1. Aksi pada menu (>) kartu, sesuai hak akses. Server tetap memeriksa ulang.
export type CardAction = {
  key: "summary" | "checkin" | "arrive" | "call" | "patient" | "care";
  label: string;
  href?: string;
};

// A3. Keterangan unit bertugas di papan perawat.
export function dutyLabel(units: DutyUnit[] | null | undefined): string {
  if (!units?.length)
    return "Anda sedang tidak bertugas di unit mana pun. Papan perawat hanya menampilkan pasien di unit dengan penugasan aktif.";
  return `Unit bertugas: ${units.map(u => u.name || "Unit tanpa nama").join(", ")}`;
}
const queueStageNames: Record<BoardQueue["stage"], string> = {
  registration: "loket",
  clinic: "poli",
  doctor: "dokter"
};

export function cardActions(
  b: BoardBooking,
  permissions: readonly string[],
  from = "",
  mode: BoardMode = "desk",
  today = false
): CardAction[] {
  const actions: CardAction[] = [];
  if (mode === "nurse") {
    if (b.encounter_id)
      actions.push({ key: "care", label: "Buka asuhan keperawatan", href: `/care/encounters/${b.encounter_id}` });
    return actions;
  }
  const canCheckIn = permissions.includes("frontdesk.write") && permissions.includes("mpi.read");
  if (b.encounter_id)
    actions.push({ key: "summary", label: "Ringkasan kunjungan", href: `/frontdesk/encounters/${b.encounter_id}` });
  // I2. Jam datang hanya dicatat sekali, pada hari layanan, sebelum check-in.
  if (
    today &&
    !b.encounter_id &&
    !b.arrived_at &&
    permissions.includes("frontdesk.write") &&
    (b.status === "booked" || b.status === "confirmed")
  )
    actions.push({ key: "arrive", label: "Pasien datang" });
  if (!b.encounter_id && canCheckIn && (b.status === "booked" || b.status === "confirmed")) {
    actions.push({ key: "checkin", label: "Check-in", href: cardHref(b, true, from) ?? undefined });
  }
  if (
    b.queue &&
    b.status === "checked_in" &&
    ["waiting", "skipped"].includes(b.queue.status) &&
    permissions.includes("frontdesk.queue")
  ) {
    actions.push({ key: "call", label: `Panggil ${b.queue.number} (${queueStageNames[b.queue.stage]})` });
  }
  if (permissions.includes("mpi.read") && b.patient_id)
    actions.push({ key: "patient", label: "Detail pasien", href: `/patients/${b.patient_id}` });
  return actions;
}

// A2. Jejak perjalanan di kartu: Daftar → Asesmen → Periksa → Penunjang → Farmasi → Bayar.
export type JourneyStep = { key: string; label: string; state: StageState };
export const stageStateLabels: Record<StageState, string> = { none: "belum", pending: "berjalan", done: "selesai" };

export function journeySteps(b: BoardBooking): JourneyStep[] {
  const arrived = b.status === "checked_in" || !!b.encounter_id;
  const waiting = b.status === "booked" || b.status === "confirmed";
  const st: BoardStages = b.stages ?? {
    assessment: "none",
    exam: "none",
    support: "none",
    pharmacy: "none",
    payment: "none"
  };
  return [
    { key: "register", label: "Daftar", state: arrived ? "done" : waiting ? "pending" : "none" },
    { key: "assessment", label: "Asesmen", state: arrived ? st.assessment : "none" },
    { key: "exam", label: "Periksa", state: arrived ? st.exam : "none" },
    { key: "support", label: "Penunjang", state: arrived ? st.support : "none" },
    { key: "pharmacy", label: "Farmasi", state: arrived ? st.pharmacy : "none" },
    { key: "payment", label: "Bayar", state: arrived ? st.payment : "none" }
  ];
}

export function journeySummary(steps: JourneyStep[]): string {
  return steps.map(step => `${step.label} ${stageStateLabels[step.state]}`).join(", ");
}
