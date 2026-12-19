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
  return openForDoctorChange(item) && permissions.includes("episodes.clinical") && (admin || item.doctor_user_id === userID);
}

export const doctorHistoryLabels: Record<string, string> = {
  doctor_taken_over: "Diambil alih dokter jaga",
  doctor_delegated: "Didelegasikan ke dokter lain",
};
