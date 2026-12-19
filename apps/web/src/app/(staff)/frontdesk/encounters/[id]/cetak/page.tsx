import { notFound } from "next/navigation";
import { RegistrationSlip } from "@/features/frontdesk/registration-slip";
export const metadata = { title: "Cetak bukti pendaftaran" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <RegistrationSlip key={id} encounterID={id} />;
}
