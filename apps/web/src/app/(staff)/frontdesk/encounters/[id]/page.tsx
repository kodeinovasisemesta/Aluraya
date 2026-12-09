import { notFound } from "next/navigation";
import { FrontdeskEncounterDetail } from "@/features/frontdesk/encounters";
export const metadata = { title: "Ringkasan kunjungan rawat jalan" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) { const { id } = await params; if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound(); return <FrontdeskEncounterDetail encounterID={id} />; }
