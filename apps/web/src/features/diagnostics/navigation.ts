export type DiagnosticKind = "lab" | "radiology";
export type DiagnosticTab = "worklist" | "cases" | "profiles";
export type DiagnosticFilters = { kind: DiagnosticKind; tab: DiagnosticTab };
export type DiagnosticQuery = Record<string, string | string[] | undefined>;

export function diagnosticFilters(query: DiagnosticQuery): DiagnosticFilters {
  return {
    kind: query.kind === "radiology" ? "radiology" : "lab",
    tab: query.tab === "cases" || query.tab === "profiles" ? query.tab : "worklist",
  };
}

export function diagnosticHref(kind: DiagnosticKind, tab: DiagnosticTab = "worklist") {
  return `/diagnostics?kind=${kind}${tab === "worklist" ? "" : `&tab=${tab}`}`;
}
