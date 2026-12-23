export type Receivable = {
  invoice_number: string;
  issued_at: string | null;
  due_date: string;
  days_overdue: number;
  due: string;
  reserved: string;
  available: string;
  claim_status: string;
  claim_remaining?: string;
  suggested: string;
};
type Choice = { invoice_number: string; amount: string };

/** Rupiah bulat dari numeric(20,4) tanpa lewat Number; null bila tidak bulat atau tidak sah. */
export function wholeRupiah(value: string): bigint | null {
  return /^\d{1,16}(?:\.0{1,4})?$/.test(value) ? BigInt(value.split(".")[0]) : null;
}

/** Nominal yang diisikan saat invoice dicentang; null berarti belum bisa dipilih. */
export function choosable(row: Receivable): string | null {
  const amount = wholeRupiah(row.suggested);
  return amount ? amount.toString() : null;
}

export function toggleChoice(items: Choice[], row: Receivable): Choice[] {
  if (items.some(item => item.invoice_number === row.invoice_number))
    return items.filter(item => item.invoice_number !== row.invoice_number);
  const amount = choosable(row);
  return amount === null || items.length >= 50 ? items : [...items, { invoice_number: row.invoice_number, amount }];
}

/** Total alokasi dan selisihnya terhadap mutasi; null selama ada nominal yang belum sah. */
export function allocationGap(statement: string, items: Choice[]): { total: string; gap: string } | null {
  const received = wholeRupiah(statement);
  let total = 0n;
  for (const item of items) {
    const amount = wholeRupiah(item.amount.trim());
    if (amount === null) return null;
    total += amount;
  }
  return received === null ? null : { total: total.toString(), gap: (received - total).toString() };
}
