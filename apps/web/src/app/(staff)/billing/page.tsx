import { BillingWorkspace } from "@/features/billing/workspace";
export const metadata = { title: "Billing dan kasir" };
export default async function Page({ searchParams }: { searchParams: Promise<{ tab?: string | string[] }> }) {
  const { tab } = await searchParams;
  const initialTab = tab === "sources" || tab === "pending-procedures" ? tab : "invoices";
  return <BillingWorkspace key={initialTab} initialTab={initialTab} />;
}
