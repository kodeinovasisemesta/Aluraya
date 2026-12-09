import { notFound } from "next/navigation";
import { PilotReleaseWorkspace } from "@/features/pilot/release-workspace";

export const metadata = { title: "Paket dan keputusan pilot" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <PilotReleaseWorkspace releaseID={id} />;
}
