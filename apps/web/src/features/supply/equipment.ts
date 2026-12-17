export const workLabels = { maintenance: "Pemeliharaan", calibration: "Kalibrasi", repair: "Perbaikan" } as const;
export const equipmentStatuses = {
  review: "Perlu pemeriksaan", damaged: "Rusak", overdue: "Lewat jatuh tempo",
  planned: "Pekerjaan terjadwal", working: "Dalam pengerjaan", available: "Laik pakai",
} as const;
export const statusFilters = {
  attention: "Perlu tindak lanjut", due: "Jatuh tempo ≤ 30 hari", ...equipmentStatuses,
};
export const actionLabels = {
  register: "Daftarkan alat", damage: "Laporkan kerusakan", reassign: "Ubah penempatan",
  plan: "Buat perintah kerja", reschedule: "Ubah jadwal kerja", start: "Mulai pekerjaan",
  complete: "Catat hasil pengujian", review: "Periksa kelayakan",
};
export type WorkKind = keyof typeof workLabels;
export type Action = Exclude<keyof typeof actionLabels, "register">;
export type Candidate = {
  asset_id: string; code: string; name: string; serial_number?: string; po_number?: string; receipt_number?: string;
};
type Work = {
  location_code: string; responsible: string; ticket_number?: string; work_number?: string;
  work_kind?: WorkKind; technician?: string; starts_at?: string | null; ends_at?: string | null;
  started_at?: string | null; completed_at?: string | null;
  reason?: string; evidence_ref: string; next_due?: string | null;
  created_at: string; maintenance_due: string; calibration_due: string;
};
export type Equipment = Work & {
  id: string; asset_id: string; code: string; name: string; serial_number: string; modality?: string;
  version: number; status: keyof typeof equipmentStatuses; location_id: string;
  available: boolean; can_review: boolean; due_soon: boolean; updated_at: string;
  schedule_count: number; blocked_schedules: number; study_count: number; blocked_studies: number;
};
export type EquipmentEvent = Work & {
  version: number; action: keyof typeof actionLabels; actor_id: string;
  passed?: boolean | null; approved?: boolean | null;
};

export function equipmentAccess(permissions: readonly string[]) {
  const read = permissions.includes("supply.read") && permissions.includes("supply.equipment.read");
  return { read, write: read && permissions.includes("supply.equipment.write"),
    review: read && permissions.includes("supply.equipment.review") };
}

export function allowedActions(row: Equipment, permissions: readonly string[], now = Date.now()): Action[] {
  const access = equipmentAccess(permissions);
  if (!Object.hasOwn(equipmentStatuses, row.status) || !Number.isSafeInteger(row.version) || row.version < 1) return [];
  const actions: Action[] = [];
  if (access.review && row.status === "review" && row.can_review === true) actions.push("review");
  if (!access.write) return actions;
  if (["damaged", "available", "overdue"].includes(row.status)) actions.push("plan", "reassign");
  if (row.status === "planned") {
    if (row.starts_at && now >= Date.parse(row.starts_at)) actions.push("start");
    actions.push("reschedule");
  }
  if (row.status === "working") actions.push("complete");
  actions.push("damage");
  return actions;
}

export function upcomingDate(value: string, today: string) {
  const parsed = Date.parse(value + "T00:00:00Z");
  if (!Number.isFinite(parsed) || new Date(parsed).toISOString().slice(0, 10) !== value || value <= today) {
    throw new Error("Jatuh tempo berikutnya harus sesudah hari ini (WIB).");
  }
  return value;
}

export function checkDowntime(start: string, end: string, today: string, now = Date.now()) {
  const a = Date.parse(start), b = Date.parse(end);
  if (!Number.isFinite(a) || !Number.isFinite(b) || a < Date.parse(today + "T00:00:00+07:00") || b <= a || b <= now) {
    throw new Error("Jadwalkan mulai hari ini atau sesudahnya (WIB). Waktu selesai harus setelah waktu mulai dan waktu saat ini.");
  }
  return { starts_at: start, ends_at: end };
}

export function testOutcome(kind: WorkKind | undefined, outcome: string, nextDue: string, today: string) {
  if (!kind || !Object.hasOwn(workLabels, kind)) throw new Error("Periksa jenis pekerjaan.");
  if (outcome === "failed") return { passed: false };
  if (outcome !== "passed") throw new Error("Pilih hasil pengujian.");
  if (kind === "repair") return { passed: true };
  return { passed: true, next_due: upcomingDate(nextDue, today) };
}
