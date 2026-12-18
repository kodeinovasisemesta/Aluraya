export type VisitKind = "outpatient" | "emergency" | "inpatient";

const kindLabels: Record<VisitKind, string> = { outpatient: "Rawat jalan", emergency: "IGD", inpatient: "Rawat inap" };
const outcomeLabels: Record<string, string> = {
  discharged: "Pulang", admitted: "Dirawat inap", referred: "Dirujuk", deceased: "Meninggal",
};

export const visitKindLabel = (kind?: string) => kindLabels[kind as VisitKind] ?? "Rawat jalan";
export const isEpisode = (kind?: string) => kind === "emergency" || kind === "inpatient";

export type StepState = { tone: "done" | "waiting"; label: string };

// Outpatient visits are closed by the doctor's review; IGD and inpatient
// episodes by their recorded clinical outcome.
export function clinicalState(kind: string | undefined, status: string): StepState {
  if (!isEpisode(kind)) return status === "completed" ? { tone: "done", label: "Selesai klinis" } : { tone: "waiting", label: "Masih dalam pelayanan" };
  const label = outcomeLabels[status];
  return label ? { tone: "done", label } : { tone: "waiting", label: "Masih dalam pelayanan" };
}
