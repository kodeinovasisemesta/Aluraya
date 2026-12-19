import type { Session } from "@/lib/api/types";

const teams = {
  desk: { name: "Loket", read: ["frontdesk.read"] },
  care: { name: "Keperawatan", read: ["care.read"] },
  doctor: { name: "RME dokter", read: ["emr.read"] },
  lab: { name: "Laboratorium", read: ["diagnostics.read", "lab.read"] },
  radiology: { name: "Radiologi", read: ["diagnostics.read", "radiology.read"] },
  pharmacy: { name: "Farmasi", read: ["pharmacy.dispensing.read"] },
  billing: { name: "Billing", read: ["billing.read"] },
  cashier: { name: "Kasir", read: ["billing.read"] },
  attendance: { name: "SDM", read: ["people.attendance.read"] },
  payroll: { name: "Payroll", read: ["people.payroll.read"] },
  stock: { name: "Gudang", read: ["supply.read"] },
  ipsrs: { name: "IPSRS", read: ["supply.equipment.read"] },
  finance: { name: "Akuntansi", read: ["finance.read"] },
};
export type Team = keyof typeof teams;

type Definition = { team: Team; title: string; route: string; detail?: string };
// Keep all text and navigation local. Never render links or descriptions supplied by the API.
const tasks: Record<string, Definition> = {
  check_in: { team: "desk", title: "Menunggu check-in", route: "/frontdesk", detail: "/frontdesk/bookings/:id/check-in" },
  queue: { team: "desk", title: "Antrean aktif", route: "/frontdesk/queue", detail: "/frontdesk/encounters/:id" },
  assessment: { team: "care", title: "Asesmen awal belum selesai", route: "/care", detail: "/care/encounters/:id" },
  consultation: { team: "doctor", title: "Kunjungan belum selesai", route: "/emr", detail: "/emr/encounters/:id" },
  emergency_patient: { team: "doctor", title: "Pasien IGD belum ada hasil akhir", route: "/emr", detail: "/emr/encounters/:id" },
  inpatient_patient: { team: "doctor", title: "Pasien rawat inap dalam perawatan", route: "/emr", detail: "/emr/encounters/:id" },
  lab_result: { team: "doctor", title: "Hasil laboratorium tersedia", route: "/emr", detail: "/emr/encounters/:id?tab=diagnostics" },
  radiology_result: { team: "doctor", title: "Hasil radiologi tersedia", route: "/emr", detail: "/emr/encounters/:id?tab=diagnostics" },
  lab_order: { team: "lab", title: "Order menunggu penerimaan", route: "/diagnostics?kind=lab" },
  lab_case: { team: "lab", title: "Pemeriksaan dalam proses", route: "/diagnostics?kind=lab&tab=cases", detail: "/diagnostics/cases/:id?kind=lab&tab=cases" },
  radiology_order: { team: "radiology", title: "Order menunggu penerimaan", route: "/diagnostics?kind=radiology" },
  radiology_case: { team: "radiology", title: "Pemeriksaan dalam proses", route: "/diagnostics?kind=radiology&tab=cases", detail: "/diagnostics/cases/:id?kind=radiology&tab=cases" },
  prescription: { team: "pharmacy", title: "Resep menunggu penerimaan", route: "/dispensing" },
  dispensing_case: { team: "pharmacy", title: "Pelayanan resep dalam proses", route: "/dispensing?tab=cases", detail: "/dispensing/cases/:id" },
  missing_tariff: { team: "billing", title: "Tindakan tanpa tarif", route: "/billing?tab=pending-procedures" },
  care_missing_tariff: { team: "billing", title: "Tindakan perawat atau BHP tanpa tarif", route: "/billing?tab=pending-procedures" },
  unbilled: { team: "billing", title: "Biaya belum masuk invoice", route: "/billing?tab=sources" },
  invoice_draft: { team: "billing", title: "Draf invoice belum terbit", route: "/billing", detail: "/billing/invoices/:id" },
  payment_due: { team: "cashier", title: "Tagihan pasien belum lunas", route: "/billing", detail: "/billing/invoices/:id" },
  book_review: { team: "finance", title: "Perubahan status buku menunggu pemeriksaan", route: "/revenue/accounting?tab=book-closing&status=submitted" },
  transfer_dispatch: { team: "stock", title: "Permintaan transfer menunggu pemeriksaan", route: "/supply?tab=transfers&filter=requested", detail: "/supply?tab=transfers&transfer=:id" },
  transfer_receive: { team: "stock", title: "Barang dalam perjalanan menunggu penerimaan", route: "/supply?tab=transfers&filter=in_transit", detail: "/supply?tab=transfers&transfer=:id" },
  stock_count_enter: { team: "stock", title: "Opname menunggu jumlah fisik", route: "/supply?tab=counts&filter=cutoff", detail: "/supply?tab=counts&count=:id" },
  stock_count_review: { team: "stock", title: "Hasil opname menunggu pemeriksaan", route: "/supply?tab=counts&filter=pending", detail: "/supply?tab=counts&count=:id" },
  stock_disposal_review: { team: "stock", title: "Pemusnahan menunggu pemeriksaan", route: "/supply?tab=disposals&filter=pending", detail: "/supply?tab=disposals&disposal=:id" },
  stock_reorder: { team: "stock", title: "Stok perlu diisi kembali", route: "/supply?tab=reorder&filter=low", detail: "/supply?tab=reorder&rule=:id" },
  attendance_enter: { team: "attendance", title: "Shift selesai menunggu presensi", route: "/people/attendance", detail: "/people/attendance?shift=:id" },
  attendance_review: { team: "attendance", title: "Shift atau presensi perlu diperiksa", route: "/people/attendance", detail: "/people/attendance?shift=:id" },
  payroll_revise: { team: "payroll", title: "Penggajian dikembalikan untuk perbaikan", route: "/people/payroll", detail: "/people/payroll?run=:id" },
  payroll_review: { team: "payroll", title: "Perhitungan gaji menunggu pemeriksaan", route: "/people/payroll", detail: "/people/payroll?run=:id" },
  payroll_finance_prepare: { team: "finance", title: "Siapkan akrual atau pembayaran gaji", route: "/revenue/accounting?tab=payroll", detail: "/revenue/accounting?tab=payroll&run=:id" },
  payroll_finance_review: { team: "finance", title: "Periksa akrual atau pembayaran gaji", route: "/revenue/accounting?tab=payroll", detail: "/revenue/accounting?tab=payroll&run=:id" },
  stock_cost_prepare: { team: "finance", title: "Koreksi stok perlu valuasi", route: "/revenue/accounting?tab=inventory-valuations&status=corrections", detail: "/revenue/accounting?tab=inventory-valuations&movement=:id" },
  stock_cost_review: { team: "finance", title: "Valuasi koreksi stok perlu pemeriksaan", route: "/revenue/accounting?tab=inventory-valuations&status=corrections", detail: "/revenue/accounting?tab=inventory-valuations&movement=:id" },
  equipment_blocked: { team: "desk", title: "Jadwal terbit dengan alat tidak tersedia", route: "/frontdesk/schedules?equipment=blocked" },
  equipment_due: { team: "ipsrs", title: "Pemeliharaan atau kalibrasi jatuh tempo dalam 30 hari atau terlambat", route: "/supply?tab=equipment&filter=due", detail: "/supply?tab=equipment&equipment=:id" },
  equipment_damaged: { team: "ipsrs", title: "Alat rusak menunggu perbaikan", route: "/supply?tab=equipment&filter=damaged", detail: "/supply?tab=equipment&equipment=:id" },
  equipment_review: { team: "ipsrs", title: "Bukti kelayakan alat menunggu pemeriksaan", route: "/supply?tab=equipment&filter=review", detail: "/supply?tab=equipment&equipment=:id" },
  asset_review: { team: "finance", title: "Dokumen aset menunggu pemeriksaan", route: "/revenue/accounting?tab=fixed-assets&status=submitted" },
  depreciation_due: { team: "finance", title: "Penyusutan aset jatuh tempo", route: "/revenue/accounting?tab=fixed-assets&status=due" },
  supplier_review: { team: "finance", title: "Dokumen pemasok menunggu pemeriksaan", route: "/revenue/accounting?tab=supplier-documents&status=submitted" },
  journal_prepare: { team: "finance", title: "Sumber belum memiliki jurnal", route: "/revenue/accounting?tab=reconciliation&status=none" },
  journal_review: { team: "finance", title: "Jurnal menunggu persetujuan", route: "/revenue/accounting?tab=reconciliation&status=submitted" },
  journal_post: { team: "finance", title: "Jurnal menunggu pembukuan", route: "/revenue/accounting?tab=reconciliation&status=approved" },
};

export type Task = {
  key: string; team: Team; unit: string; title: string; count: number; updatedAt: string; href: string;
};
export type Snapshot = { asOf: string; items: Task[]; total: number };

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
function timestamp(value: unknown): value is string {
  return typeof value === "string" && /^\d{4}-\d{2}-\d{2}T/.test(value) && Number.isFinite(Date.parse(value));
}

export function tasksEnabled(session: Session) {
  return session.user.active && !session.mfa_setup_required && !!session.csrf_token &&
    Object.values(teams).some(team => team.read.some(grant => session.permissions.includes(grant)));
}

export function taskSnapshot(raw: unknown, permissions: readonly string[]): Snapshot {
  if (!raw || typeof raw !== "object" || !("as_of" in raw) || !timestamp(raw.as_of) ||
      !("items" in raw) || !Array.isArray(raw.items)) throw new Error("Invalid task snapshot");
  const rows = new Map<string, Task>();
  for (const row of raw.items) {
    if (!row || typeof row.key !== "string" || !Object.hasOwn(tasks, row.key)) continue;
    const { team, title, route, detail } = tasks[row.key];
    if (!teams[team].read.some(grant => permissions.includes(grant))) continue;
    if (team === "stock" && !permissions.includes(["transfer_dispatch","stock_count_review","stock_disposal_review"].includes(row.key) ? "supply.review" : "supply.write")) continue;
    if (team === "attendance" && !permissions.includes(row.key === "attendance_review" ? "people.attendance.review" : "people.attendance.write")) continue;
    if (team === "payroll" && !permissions.includes(row.key === "payroll_review" ? "people.payroll.review" : "people.payroll.write")) continue;
    if (["payroll_finance_prepare", "stock_cost_prepare"].includes(row.key) && !permissions.includes("finance.write")) continue;
    if (["payroll_finance_review", "stock_cost_review"].includes(row.key) && !permissions.includes("finance.review")) continue;
    if (team === "ipsrs" && (!permissions.includes("supply.read") ||
        !permissions.includes(row.key === "equipment_review" ? "supply.equipment.review" : "supply.equipment.write"))) continue;
    if (row.key === "equipment_blocked" && !permissions.includes("frontdesk.schedule.write")) continue;
    if (row.key === "missing_tariff" && !permissions.includes("billing.procedure.charge")) continue;
    if (["asset_review", "book_review", "supplier_review"].includes(row.key) && !permissions.includes("finance.review")) continue;
    if (row.key === "depreciation_due" && !permissions.includes("finance.write")) continue;
    if (row.count === 0) continue;
    if (!Number.isSafeInteger(row.count) || row.count < 1 || !timestamp(row.updated_at)) throw new Error("Invalid task group");
    const previous = rows.get(row.key);
    if (previous && Date.parse(previous.updatedAt) >= Date.parse(row.updated_at)) continue;
    const id = row.target_id;
    // A group can contain different patients. Let the user choose from the list.
    const href = row.count === 1 && detail && typeof id === "string" && uuid.test(id) ? detail.replace(":id", id) : route;
    rows.set(row.key, { key: row.key, team, unit: teams[team].name, title, count: row.count, updatedAt: row.updated_at, href });
  }
  const items = [...rows.values()];
  return { asOf: raw.as_of, items, total: items.reduce((sum, row) => sum + row.count, 0) };
}
