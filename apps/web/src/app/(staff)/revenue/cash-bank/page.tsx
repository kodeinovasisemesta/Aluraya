import { CashBankPage } from "@/features/revenue/cash-bank";

export const metadata = { title: "Finance — Cash & Bank" };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export default async function Page({ searchParams }: { searchParams: Promise<{ account?: string; statement?: string }> }) {
  const { account, statement } = await searchParams;
  const selected = typeof account === "string" && uuid.test(account) ? account : "";
  const line = selected && typeof statement === "string" && uuid.test(statement) ? statement : "";
  return <CashBankPage key={selected + line} initialAccount={selected} initialStatement={line} />;
}
