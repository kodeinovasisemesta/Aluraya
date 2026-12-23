// F1 Visite dokter rawat inap. Aturan tampilan murni agar bisa diuji tanpa browser.
export type VisitTariff = {
  id: string;
  name?: string;
  price?: string;
  service_class_id?: string | null;
  contract_id?: string | null;
};
export type VisitOption = {
  code: string;
  name: string;
  tariffs: VisitTariff[];
  auto_tariff?: { tariff_id: string; net_amount: string } | null;
};
export type VisitOptions = { items: VisitOption[]; today_count: number; code_prefix: string };
export type DoctorVisit = {
  id: string;
  encounter_id: string;
  document_id: string;
  doctor_user_id?: string;
  code: string;
  name: string;
  occurred_at: string;
  doctor_snapshot?: { name?: string; staff_name?: string };
  tariff_id?: string | null;
  charge_id?: string | null;
  status: "recorded" | "cancelled";
  cancel_reason?: string;
  version: number;
};

export const visitDocumentKinds = (encounterKind: string) => encounterKind === "inpatient";

// F3. Dokter rawat bersama hanya menulis SOAP atau visite; DPJP semua jenis.
export function teamDocumentKind(kind: string, teamRole?: string) {
  return !teamRole || kind === "soap" || kind === "visit";
}

// Tarif yang dipakai saat finalisasi: satu tarif dipilih server, beberapa tarif dipilih dokter,
// tanpa tarif visite tetap tercatat dan kasir menetapkan tarif kemudian.
export function visitTariffState(option?: VisitOption): "auto" | "choose" | "pending" | "none" {
  if (!option) return "none";
  if (option.tariffs.length > 1) return "choose";
  if (option.tariffs.length === 1 && option.auto_tariff) return "auto";
  return "pending";
}

export function visitPayload(code: string, tariffID: string, option?: VisitOption) {
  if (!code) return undefined;
  return visitTariffState(option) === "choose" && tariffID ? { code, tariff_id: tariffID } : { code };
}

export function sameDayWarning(todayCount: number) {
  return todayCount > 0
    ? `Anda sudah mencatat ${todayCount} visite untuk pasien ini hari ini. Visite berikutnya tetap ditagih.`
    : "";
}

export function visitChargeLabel(v: Pick<DoctorVisit, "status" | "charge_id">) {
  if (v.status === "cancelled") return v.charge_id ? "Dibatalkan, biaya dibalik" : "Dibatalkan";
  return v.charge_id ? "Sudah ditagihkan" : "Menunggu tarif dari kasir";
}

export const rupiah = (value?: string) => {
  const n = Number(value ?? "");
  return Number.isFinite(n) && value ? `Rp${n.toLocaleString("id-ID", { maximumFractionDigits: 0 })}` : "—";
};

/** Visite dibatalkan oleh dokter yang mencatatnya atau admin; server memeriksa ulang. */
export function canCancelVisit(
  visit: Pick<DoctorVisit, "status" | "doctor_user_id">,
  user: { id: string; role: string },
  permissions: readonly string[]
) {
  return (
    visit.status === "recorded" &&
    permissions.includes("emr.write") &&
    (user.role === "admin" || visit.doctor_user_id === user.id)
  );
}
