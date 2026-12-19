import { notFound } from "next/navigation";
import { InvoicePrint } from "@/features/billing/print-pages";
export const metadata = { title: "Cetak invoice" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <InvoicePrint key={id} invoiceID={id} />;
}
