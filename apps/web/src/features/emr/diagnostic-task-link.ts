import type { Task } from "./types";
import { canDiagnostics } from "@/lib/diagnostic-access";

type DiagnosticTask = Pick<Task, "kind" | "status" | "source_domain" | "source_key">;
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

/** A task binding names a case only after the owning diagnostics unit accepts it. */
export function diagnosticCaseHref(task: DiagnosticTask, permissions: readonly string[]): string | null {
  if (!canDiagnostics(permissions, "read", task.kind)) return null;
  if (task.kind !== "lab" && task.kind !== "radiology") return null;
  if (!["accepted", "started", "completed", "cancelled"].includes(task.status)) return null;
  if (task.source_domain !== `diagnostics.${task.kind}` || !uuid.test(task.source_key ?? "")) return null;
  return `/diagnostics/cases/${task.source_key}?kind=${task.kind}&tab=cases`;
}
