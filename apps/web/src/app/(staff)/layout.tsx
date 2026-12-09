import { requireSession } from "@/lib/api/server";
import { Shell } from "@/components/platform/shell";

export const dynamic = "force-dynamic";
export default async function StaffLayout({ children }: { children: React.ReactNode }) {
  return <Shell session={await requireSession()}>{children}</Shell>;
}
