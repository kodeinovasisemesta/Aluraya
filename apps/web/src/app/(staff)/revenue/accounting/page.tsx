import { RevenueAccounting } from "@/features/revenue/accounting";

export const metadata = { title: "Finance — Mapping & intent" };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export default async function Page({ searchParams }: { searchParams: Promise<{ source_kind?: string; source_id?: string; journal_id?: string }> }) {
  const params = await searchParams;
  const validSource = (params.source_kind === "intent" || params.source_kind === "settlement") && typeof params.source_id === "string" && uuid.test(params.source_id);
  const validJournal = params.journal_id === undefined || (typeof params.journal_id === "string" && uuid.test(params.journal_id));
  const initialSource = validSource && validJournal ? { kind: params.source_kind as "intent" | "settlement", id: params.source_id! } : null;
  const initialJournalID = initialSource && typeof params.journal_id === "string" && uuid.test(params.journal_id) ? params.journal_id : null;
  return <RevenueAccounting initialSource={initialSource} initialJournalID={initialJournalID} />;
}
