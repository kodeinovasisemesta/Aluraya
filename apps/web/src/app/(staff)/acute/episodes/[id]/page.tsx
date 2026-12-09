import { notFound } from "next/navigation";
import { EpisodeWorkspace } from "@/features/episodes/episode-workspace";

export const metadata = { title: "Episode IGD dan rawat inap" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <EpisodeWorkspace episodeID={id} />;
}
