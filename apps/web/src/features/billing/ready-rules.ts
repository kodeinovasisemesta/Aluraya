// Draft dari kunjungan selesai (C2): semua charge layak milik kunjungan itu
// dipilih otomatis. Petugas tetap mencocokkan identitas sebelum menyimpan.
export type ReadyVisit = {
  encounter_id: string;
  encounter_kind?: string;
  original_patient_id: string;
  patient_name: string;
  mrn: string;
  service_date?: string;
  completed_at?: string;
  reviewed_at?: string;
  reviewed_count?: number;
};
type Row = { id: string; eligible?: boolean; eligibility?: boolean; source?: { encounter_id?: string } | null };

export function eligibleForEncounter<T extends Row>(rows: readonly T[], encounterID: string): T[] {
  const want = encounterID.toLowerCase();
  return rows.filter(
    row => (row.eligible ?? row.eligibility ?? false) && row.source?.encounter_id?.toLowerCase() === want
  );
}

export function todayJakarta(now = new Date()): string {
  return new Date(now.getTime() + 7 * 3600 * 1000).toISOString().slice(0, 10);
}

export const visitKindLabels: Record<string, string> = {
  outpatient: "Rawat jalan",
  emergency: "IGD",
  inpatient: "Rawat inap"
};
