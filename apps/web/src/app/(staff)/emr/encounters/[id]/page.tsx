import { notFound } from "next/navigation";
import { EmrWorkspace } from "@/features/emr/workspace";
export const metadata = { title: "RME — Workspace kunjungan" };
export default async function Page({ params, searchParams }: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ tab?: string | string[] }>;
}) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  const { tab } = await searchParams;
  return <EmrWorkspace encounterID={id} initialTab={tab === "diagnostics" ? "diagnostics" : "timeline"} />;
}
