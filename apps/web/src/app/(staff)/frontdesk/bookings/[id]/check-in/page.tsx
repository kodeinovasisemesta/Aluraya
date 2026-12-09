import { notFound } from "next/navigation";
import { DeskCheckIn } from "@/features/frontdesk/desk-check-in";
export const metadata = { title: "Check-in booking rawat jalan" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <DeskCheckIn key={id} bookingID={id} />;
}
