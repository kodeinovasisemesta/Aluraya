import { serviceHealth } from "@/lib/api/server";
import { Overview } from "@/features/platform/overview";

export const metadata = { title: "Ringkasan" };
export default async function Workspace() { return <Overview initialReady={await serviceHealth()} />; }
