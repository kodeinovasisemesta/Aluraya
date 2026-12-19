import { notFound } from "next/navigation";
import { ReceiptPrint } from "@/features/billing/print-pages";
export const metadata = { title: "Cetak kuitansi" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <ReceiptPrint key={id} paymentID={id} />;
}
