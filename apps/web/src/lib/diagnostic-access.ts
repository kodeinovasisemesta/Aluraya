// Lab and radiology have separate permissions (lab.*, radiology.*); diagnostics.*
// grants both. The server enforces this per case; the UI only hides actions.
export type DiagnosticAction = "read" | "write" | "review";
export function canDiagnostics(permissions: readonly string[], action: DiagnosticAction, kind?: string | null): boolean {
  if (permissions.includes(`diagnostics.${action}`)) return true;
  if (kind === "lab" || kind === "radiology") return permissions.includes(`${kind}.${action}`);
  return permissions.includes(`lab.${action}`) || permissions.includes(`radiology.${action}`);
}
