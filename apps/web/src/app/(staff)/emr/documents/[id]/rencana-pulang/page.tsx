import { notFound } from "next/navigation";
import { DischargePlanPrint } from "@/features/emr/discharge-plan";
export const metadata = { title: "Cetak rencana pulang" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <DischargePlanPrint key={id} documentID={id} />;
}
