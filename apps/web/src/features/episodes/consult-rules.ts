// F3. Konsultasi, rawat bersama dan alih DPJP. Server memeriksa ulang semua
// hak; aturan ini hanya memutuskan tombol yang ditawarkan.
export type ConsultKind = "consult" | "co_care" | "transfer";
export type ConsultStatus = "requested" | "answered" | "accepted" | "declined" | "cancelled" | "ended";
export type Consultation = {
  id: string;
  episode_id: string;
  kind: ConsultKind;
  status: ConsultStatus;
  requested_by: string;
  from_snapshot?: { name?: string };
  to_staff_id: string;
  to_user_id: string;
  to_snapshot?: { name?: string; employee_code?: string };
  question: string;
  answer: string;
  responded_at?: string | null;
  closed_at?: string | null;
  close_reason: string;
  version: number;
  requested_at: string;
};
export type DPJPPeriod = {
  staff_id: string;
  user_id: string;
  snapshot?: { name?: string };
  from: string;
  to?: string | null;
  action: string;
};
export type ConsultRole = "dpjp" | "admin" | "team";
export type Consultations = {
  items: Consultation[];
  dpjp: DPJPPeriod[];
  role: ConsultRole;
  episode: { id: string; kind: string; version: number; open: boolean };
};
export type InboxItem = Consultation & {
  patient_snapshot?: { canonical?: { name?: string; mrn?: string } };
  episode_kind: string;
};

export const consultKindLabels: Record<ConsultKind, string> = {
  consult: "Konsultasi",
  co_care: "Rawat bersama",
  transfer: "Alih DPJP"
};
/** Nama jenis di tengah kalimat; singkatan DPJP tetap huruf besar. */
export const consultKindPhrase = (kind: ConsultKind) =>
  kind === "transfer" ? "alih DPJP" : consultKindLabels[kind].toLowerCase();
export const consultStatusLabels: Record<ConsultStatus, string> = {
  requested: "Menunggu jawaban",
  answered: "Sudah dijawab",
  accepted: "Diterima",
  declined: "Ditolak",
  cancelled: "Dibatalkan",
  ended: "Selesai"
};

export function requestKinds(episodeKind: string): ConsultKind[] {
  return episodeKind === "inpatient" ? ["consult", "co_care", "transfer"] : ["consult", "co_care"];
}

export function canRequest(data: Pick<Consultations, "role" | "episode">) {
  return data.role === "dpjp" && data.episode.open;
}

/** Jawaban yang boleh diberikan dokter tujuan untuk permintaan yang masih menunggu. */
export function responseChoices(item: Pick<Consultation, "kind" | "status" | "to_user_id">, userID: string) {
  if (item.status !== "requested" || item.to_user_id !== userID) return [];
  return item.kind === "consult" ? (["answer", "decline"] as const) : (["accept", "decline"] as const);
}

/** Batalkan permintaan yang belum dijawab, atau akhiri rawat bersama yang berjalan. */
export function closeAction(
  item: Pick<Consultation, "kind" | "status" | "requested_by" | "to_user_id">,
  userID: string,
  role: ConsultRole
) {
  if (item.status === "requested" && (role === "dpjp" || role === "admin" || item.requested_by === userID))
    return "cancel" as const;
  if (
    item.status === "accepted" &&
    item.kind === "co_care" &&
    (role === "dpjp" || role === "admin" || item.to_user_id === userID)
  )
    return "end" as const;
  return null;
}

export const responseLabels = { answer: "Jawab konsultasi", accept: "Terima", decline: "Tolak dengan alasan" } as const;
