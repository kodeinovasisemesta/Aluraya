import { diagnosticFilters, type DiagnosticQuery } from "@/features/diagnostics/navigation";
import { notFound } from "next/navigation";
import { DiagnosticsCaseWorkspace } from "@/features/diagnostics/case-workspace";
export const metadata = { title: "Diagnostics — Kasus penunjang" };
export default async function Page({ params, searchParams }: { params: Promise<{ id: string }>; searchParams: Promise<DiagnosticQuery> }) { const { id } = await params; if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound(); return <DiagnosticsCaseWorkspace caseID={id} origin={diagnosticFilters(await searchParams)} />; }
