import { notFound } from "next/navigation";
import { BedsWorkspace } from "@/features/adt/workspace";

export const metadata = { title: "Bed board dan ADT" };
export default async function Page({ searchParams }: { searchParams: Promise<{ episode?: string | string[] }> }) {
  const { episode } = await searchParams;
  if (episode !== undefined && (typeof episode !== "string" || !/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(episode))) notFound();
  return <BedsWorkspace episodeID={episode} />;
}
