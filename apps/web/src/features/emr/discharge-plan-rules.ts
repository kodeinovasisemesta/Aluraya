import type { Order, Prescription } from "./types";

// F4. Rencana pulang pasien IGD dan rawat inap.
export type DischargeMedication = {
  order_id: string;
  code?: string;
  quantity?: string;
  instructions?: string;
  prescription?: Prescription | null;
  drug?: { name?: string };
};
export type DischargePlan = {
  planned_date: string;
  medications: DischargeMedication[];
  education: string;
  control_date: string;
  control_place: string;
  patient_notes: string;
};

export const dischargePlanKinds = (encounterKind: string) =>
  encounterKind === "inpatient" || encounterKind === "emergency";

/** Resep yang boleh dipilih sebagai obat pulang: sudah dikirim dan tidak dibatalkan. */
export function prescriptionChoices<T extends Pick<Order, "id" | "kind" | "status">>(orders: readonly T[]): T[] {
  return orders.filter(order => order.kind === "prescription" && order.status === "submitted");
}

export function dischargePlanPayload(get: (name: string) => string, medications: readonly string[]): DischargePlan {
  return {
    planned_date: get("plan_planned_date"),
    medications: [...new Set(medications)].map(order_id => ({ order_id })),
    education: get("plan_education"),
    control_date: get("plan_control_date"),
    control_place: get("plan_control_place"),
    patient_notes: get("plan_patient_notes")
  };
}

/** Dosis untuk pasien: "1.0000" ditulis "1" dan "0.5000" ditulis "0,5" agar tidak salah baca. */
export function doseLabel(value: string) {
  if (!/^\d+(\.\d+)?$/.test(value)) return value;
  const [whole, frac = ""] = value.split("."),
    rest = frac.replace(/0+$/, "");
  return rest ? `${whole},${rest}` : whole;
}

/** Satu baris aturan pakai untuk lembar pasien. */
export function medicationLine(m: DischargeMedication) {
  const name = m.drug?.name ?? m.code ?? "Obat";
  const rx = m.prescription;
  const dose = rx
    ? [
        rx.dose && `${doseLabel(rx.dose)} ${rx.dose_unit}`.trim(),
        rx.route,
        rx.frequency,
        rx.duration && `selama ${rx.duration}`
      ]
        .filter(Boolean)
        .join(", ")
    : "";
  return [name, dose, m.instructions].filter(Boolean).join(" · ");
}

export function dateLabel(value?: string) {
  if (!value || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return "—";
  return new Date(`${value}T00:00:00Z`).toLocaleDateString("id-ID", { timeZone: "UTC", dateStyle: "long" });
}
