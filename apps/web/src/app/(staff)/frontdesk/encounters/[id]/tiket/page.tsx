import { notFound } from "next/navigation";
import { DeskTicket } from "@/features/frontdesk/desk-ticket";
export const metadata = { title: "Nomor antrean loket" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <DeskTicket key={id} encounterID={id} />;
}
