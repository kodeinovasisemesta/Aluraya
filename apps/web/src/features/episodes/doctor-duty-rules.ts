import type { Episode } from "./types";

type DoctorChangeItem = Pick<Episode, "kind" | "status" | "clinical_outcome" | "doctor_user_id">;

// G5. The server checks the unit, assignment, credential and privilege again;
// these rules only decide which buttons to offer.
export function openForDoctorChange(item: Pick<Episode, "kind" | "status" | "clinical_outcome">) {
  return item.kind === "emergency" && item.status === "active" && item.clinical_outcome === "pending";
}

export function canTakeOver(item: DoctorChangeItem, userID: string, permissions: readonly string[]) {
  return openForDoctorChange(item) && item.doctor_user_id !== userID && permissions.includes("episodes.clinical");
}

export function canDelegate(item: DoctorChangeItem, userID: string, permissions: readonly string[], admin = false) {
  return (
    openForDoctorChange(item) && permissions.includes("episodes.clinical") && (admin || item.doctor_user_id === userID)
  );
}

export const doctorHistoryLabels: Record<string, string> = {
  doctor_taken_over: "Diambil alih dokter jaga",
  doctor_delegated: "Didelegasikan ke dokter lain",
  doctor_transferred: "Alih DPJP (rawat inap)"
};

// After delegating, the former doctor no longer opens the episode. The episode
// page leaves a one-time note for the IGD board (doctor name only, no patient
// data) and returns there.
const delegatedKey = "aluraya.episode.delegated";
type NoteStore = Pick<Storage, "getItem" | "setItem" | "removeItem">;

export function leaveDelegatedNote(store: NoteStore, doctorName: string) {
  store.setItem(delegatedKey, doctorName.slice(0, 120));
}

export function takeDelegatedNote(store: NoteStore) {
  const value = store.getItem(delegatedKey);
  if (value === null) return null;
  store.removeItem(delegatedKey);
  return value.trim()
    ? `Pasien sudah diserahkan kepada ${value.trim()}.`
    : "Pasien sudah diserahkan kepada dokter tujuan.";
}
