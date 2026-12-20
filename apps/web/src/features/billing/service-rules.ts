// Layanan kasir (C5): invoice dikelompokkan menurut jenis kunjungan asalnya.
export const serviceTabs: { value: string; label: string }[] = [
  { value: "", label: "Semua layanan" },
  { value: "outpatient", label: "Rawat jalan" },
  { value: "emergency", label: "IGD" },
  { value: "inpatient", label: "Rawat inap" },
];
export const serviceLabels: Record<string, string> = { outpatient: "Rawat jalan", emergency: "IGD", inpatient: "Rawat inap", unknown: "Layanan tidak diketahui", deposit: "Deposit pasien" };
export type ServiceRecap = { service: string; cash: string; noncash: string };

const order = ["outpatient", "emergency", "inpatient", "unknown", "deposit"];
export function sortedRecap(rows: readonly ServiceRecap[] = []): ServiceRecap[] {
  return [...rows].sort((a, b) => (order.indexOf(a.service) + 1 || 99) - (order.indexOf(b.service) + 1 || 99));
}
