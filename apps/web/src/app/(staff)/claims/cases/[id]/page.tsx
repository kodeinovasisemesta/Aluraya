import { notFound } from "next/navigation";
import { ClaimWorkspace } from "@/features/claims/case-workspace";
export const metadata = { title: "Klaim — Coding dan paket klaim" };
export default async function Page({ params, searchParams }: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ from?: string | string[] }>;
}) {
  const [{ id }, { from }] = await Promise.all([params, searchParams]);
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <ClaimWorkspace caseID={id} fromVisit={from === "visit"} />;
}
