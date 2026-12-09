import { notFound } from "next/navigation";
import { InvoiceWorkspace } from "@/features/billing/invoice-workspace";
export const metadata = { title: "Billing — Invoice dan pembayaran" };
export default async function Page({ params, searchParams }: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ from?: string | string[]; return_id?: string | string[] }>;
}) {
  const [{ id }, { from, return_id }] = await Promise.all([params, searchParams]);
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  const validReturn = typeof return_id === "string" && /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(return_id);
  return <InvoiceWorkspace invoiceID={id} fromVisit={from === "visit"} returnID={validReturn ? return_id : ""} invalidReturn={return_id !== undefined && !validReturn} />;
}
