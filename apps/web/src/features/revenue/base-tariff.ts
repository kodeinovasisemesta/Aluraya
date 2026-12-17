export type BaseTariff = {
  id: string; code?: string; name?: string; price?: string; status?: string;
  service_kind?: string; service_code?: string; contract_id?: string | null; service_class_id?: string | null;
  priced_on?: string; complete_page?: boolean;
};

export function tariffReferences<T extends BaseTariff>(page: {
  items: T[]; limit: number; offset: number; has_more?: boolean; total_count?: number;
}) {
  const rows = page.items ?? [];
  // Current reference APIs do not indicate whether a full page is the last page.
  const complete = page.offset === 0 && page.limit === 100 && rows.length < page.limit
    && page.has_more !== true && (page.total_count === undefined || page.total_count === rows.length);
  return rows.map(row => ({ ...row, complete_page: complete }));
}

// Both operational forms submit the basic tariff only. Contract/class pricing
// needs a separate verified context and is never inferred from a code match.
export function baseTariffOptions(rows: BaseTariff[], kind: "drug" | "examination", code: string) {
  return rows.filter(row => row.service_kind === kind && !!code && row.service_code?.toLowerCase() === code.toLowerCase()
    && !row.contract_id && !row.service_class_id);
}

export function suggestedBaseTariff(options: BaseTariff[], eligible: boolean, eventTime?: string | null) {
  if (!eligible || options.length !== 1 || !eventTime || !/(Z|[+-]\d{2}:\d{2})$/.test(eventTime)) return;
  const at = Date.parse(eventTime);
  if (!Number.isFinite(at)) return;
  const day = new Date(at + 7 * 60 * 60 * 1000).toISOString().slice(0, 10);
  const [row] = options;
  if (row.complete_page !== true || row.status !== "active" || row.priced_on !== day
    || row.contract_id !== null || row.service_class_id !== null
    || !row.id || !row.price || !/^\d+(?:\.\d{1,4})?$/.test(row.price) || !/[1-9]/.test(row.price)) return;
  return row;
}

export function firstRelease(
  row: { status: string; released_at?: string | null }, result: { revision: number; amendment_of_id?: string | null },
  hasReleasedResult: boolean,
) {
  return row.status === "performed" && !row.released_at && !hasReleasedResult
    && result.revision === 1 && !result.amendment_of_id;
}
