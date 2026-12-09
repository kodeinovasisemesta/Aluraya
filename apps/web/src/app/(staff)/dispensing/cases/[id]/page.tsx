import { notFound } from "next/navigation";
import { DispensingCaseWorkspace } from "@/features/dispensing/case-workspace";
export const metadata = { title: "Farmasi — Pelayanan resep" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) { const { id } = await params; if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound(); return <DispensingCaseWorkspace caseID={id} />; }
