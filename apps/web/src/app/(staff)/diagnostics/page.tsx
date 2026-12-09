import { diagnosticFilters, type DiagnosticQuery } from "@/features/diagnostics/navigation";
import { DiagnosticsWorkspace } from "@/features/diagnostics/workspace";
export const metadata = { title: "Diagnostics — Laboratorium & radiologi" };
export default async function Page({ searchParams }: { searchParams: Promise<DiagnosticQuery> }) {
  return <DiagnosticsWorkspace {...diagnosticFilters(await searchParams)} />;
}
