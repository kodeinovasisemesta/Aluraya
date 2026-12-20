import { notFound } from "next/navigation";
import { ResultPrint } from "@/features/diagnostics/result-print";
export const metadata = { title: "Cetak hasil penunjang" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <ResultPrint key={id} caseID={id} />;
}
