import { notFound } from "next/navigation";
import { CareEncounterWorkspace } from "@/features/care/encounter-workspace";

export const metadata = { title: "Asuhan dan pemberian obat" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <CareEncounterWorkspace encounterID={id} />;
}
