export type ReportPeriod = {
  id: string;
  code: string;
  name: string;
  status: string;
  start_date: string;
  end_date: string;
};
export type AmountPair = { current: string; previous: string };

const day = (value: string) =>
  new Date(`${value}T00:00:00Z`).toLocaleDateString("id-ID", {
    day: "numeric",
    month: "long",
    year: "numeric",
    timeZone: "UTC"
  });

export const reportDay = day;

/** Laba rugi mencakup satu rentang; posisi keuangan adalah keadaan pada satu tanggal. */
export function reportSpan(kind: "range" | "date", period: { start_date: string; end_date: string }) {
  return kind === "range" ? `${day(period.start_date)} – ${day(period.end_date)}` : `Per ${day(period.end_date)}`;
}

export function incomeLabel(value: string) {
  return value.startsWith("-") ? "Rugi periode" : "Laba periode";
}

const sources: Record<string, string> = {
  charge: "Biaya layanan",
  reversal: "Pembatalan biaya layanan",
  cash_receipt: "Penerimaan tunai",
  digital_receipt: "Pembayaran digital",
  bank_receipt: "Transfer penjamin",
  deposit_receipt: "Penerimaan deposit",
  deposit_apply: "Pemakaian deposit",
  deposit_refund: "Pengembalian deposit",
  credit: "Kredit invoice",
  refund: "Pengembalian pembayaran",
  package_adjustment: "Penyesuaian paket",
  provider_fee: "Biaya penyedia",
  inventory_cost: "Biaya persediaan",
  price_correction: "Koreksi harga beli",
  supplier_invoice: "Faktur pemasok",
  supplier_payment: "Pembayaran pemasok",
  supplier_credit: "Nota kredit pemasok",
  asset_opening: "Saldo awal aset tetap",
  asset_depreciation: "Penyusutan aset tetap",
  payroll_accrual: "Beban gaji",
  payroll_payment: "Pembayaran gaji",
  payer_overpayment: "Titipan lebih bayar penjamin"
};

/** Uraian baris buku besar: sumber transaksi, dengan tanda bila pembalikan. */
export function sourceLabel(row: { kind: string; source_type: string }) {
  const label = sources[row.source_type] ?? row.source_type.replaceAll("_", " ");
  return row.kind === "reversal" ? `Pembalikan: ${label}` : label;
}

/** Bagian laporan yang sedang tampil; null bila seluruh baris sudah termuat. */
export function reportPart(offset: number, shown: number, total: number) {
  return offset === 0 && shown >= total ? null : `Baris ${offset + 1}–${offset + shown} dari ${total}`;
}
