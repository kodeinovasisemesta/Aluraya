import { DispensingWorkspace } from "@/features/dispensing/workspace";
export const metadata = { title: "Farmasi — Telaah dan dispensing" };
export default async function Page({ searchParams }: { searchParams: Promise<{ tab?: string | string[] }> }) {
  const { tab } = await searchParams;
  return <DispensingWorkspace initialTab={tab === "cases" ? "cases" : "worklist"} />;
}
