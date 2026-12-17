import { RevenueAccounting } from "@/features/revenue/accounting";

export const metadata = { title: "Keuangan — Akuntansi" };
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export default async function Page({ searchParams }: { searchParams: Promise<{ source_kind?: string; source_id?: string; journal_id?: string; tab?: string; reference?: string; status?: string }> }) {
  const params = await searchParams;
  const validSource = (params.source_kind === "intent" || params.source_kind === "settlement") && typeof params.source_id === "string" && uuid.test(params.source_id);
  const validJournal = params.journal_id === undefined || (typeof params.journal_id === "string" && uuid.test(params.journal_id));
  const initialSource = validSource && validJournal ? { kind: params.source_kind as "intent" | "settlement", id: params.source_id! } : null;
  const initialJournalID = initialSource && typeof params.journal_id === "string" && uuid.test(params.journal_id) ? params.journal_id : null;
  const supplierReference = typeof params.reference === "string" && /^(?:[a-z0-9][a-z0-9._/-]{0,63}|[a-z0-9._-]{1,64})$/i.test(params.reference)
    ? params.reference : "";
  const { status } = params;
  const queueStatus = !initialSource && params.tab === "reconciliation"
    && (status === "none" || status === "submitted" || status === "approved") ? status : undefined;
  const tab = !initialSource && typeof params.tab === "string" ? params.tab : undefined;
  const taskFilter = status === "submitted" || status === "due" ? status : undefined;
  return <RevenueAccounting initialTab={tab} taskFilter={taskFilter} key={queueStatus ?? initialJournalID ?? initialSource?.id ??
    [tab,taskFilter,supplierReference].join(":")}
    queueStatus={queueStatus} initialSource={initialSource} initialJournalID={initialJournalID}
    supplierReference={!initialSource && params.tab === "supplier-documents" ? supplierReference : undefined} />;
}
