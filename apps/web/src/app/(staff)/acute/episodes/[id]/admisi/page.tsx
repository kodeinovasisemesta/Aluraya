import { notFound } from "next/navigation";
import { EmergencyAdmissionRequest } from "@/features/episodes/handoff";

export const metadata = { title: "Ajukan rawat inap dari IGD" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <EmergencyAdmissionRequest episodeID={id} />;
}
