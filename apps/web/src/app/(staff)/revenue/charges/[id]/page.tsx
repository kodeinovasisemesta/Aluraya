import { notFound } from "next/navigation";
import { RevenueChargeDetail } from "@/features/revenue/charges";

export const metadata = { title: "Revenue — Rincian charge" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <RevenueChargeDetail chargeID={id} />;
}
