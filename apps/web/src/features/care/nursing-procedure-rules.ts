// Pure helpers for nurse-recorded IGD and inpatient procedures. The server
// decides the price; these only describe what the screen shows and sends.

export type NursingTariff = { id: string; code: string; name: string; price: string; contract_id?: string | null; service_class_id?: string | null };
export type NursingAutoTariff = { tariff_id: string; unit_price: string; net_amount: string; patient_amount: string; payer_amount: string };
export type NursingOption = { code: string; name: string; tariffs: NursingTariff[]; auto_tariff?: NursingAutoTariff | null };
export type NursingProcedure = {
  id: string; code: string; name: string; quantity: string; occurred_at: string; note?: string; late_reason?: string;
  staff_id: string; tariff_id: string | null; charge_id: string | null; status: "recorded" | "cancelled";
  cancel_reason?: string; cancelled_at?: string | null; version: number; created_at: string;
};
export type NursingProcedures = { items: NursingProcedure[]; options: NursingOption[]; can_record: boolean };

export function rupiah(value?: string | null) {
  if (!value || !/^-?\d+(\.\d+)?$/.test(value)) return "—";
  const amount = Math.round(Number(value));
  return "Rp" + Math.abs(amount).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ".") + (amount < 0 ? " (kredit)" : "");
}

// What the nurse sees about the charge before saving.
export function priceHint(option?: NursingOption) {
  if (!option) return "";
  if (option.auto_tariff) return `Biaya otomatis ${rupiah(option.auto_tariff.unit_price)} per tindakan.`;
  if (option.tariffs.length > 1) return "Ada beberapa tarif; pilih tarif yang berlaku.";
  if (option.tariffs.length === 1) return `Tarif ${rupiah(option.tariffs[0].price)} per tindakan.`;
  return "Belum ada tarif aktif atau penjamin belum lengkap; tindakan tetap tercatat dan billing akan menindaklanjuti.";
}

export const needsTariffChoice = (option?: NursingOption) => !!option && !option.auto_tariff && option.tariffs.length > 1;

export function quantityValid(value: string) {
  if (!/^\d{1,3}(\.\d{1,4})?$/.test(value)) return false;
  const amount = Number(value);
  return amount > 0 && amount <= 100;
}

export function chargeLabel(item: NursingProcedure) {
  if (item.status === "cancelled") return item.charge_id ? "Biaya dibatalkan" : "Dibatalkan";
  return item.charge_id ? "Masuk biaya pasien" : "Tanpa biaya (menunggu tarif/penjamin)";
}

// BHP/alkes from the unit's stock. Quantities are in the item's base unit.
export type ConsumableOption = {
  item_id: string; item_code: string; item_name?: string; batch_id: string; batch_code: string; location_id: string; location_code: string;
  base_unit: string; available: string; expires_on?: string | null; balance_version: number;
  tariffs: NursingTariff[]; auto_tariff?: NursingAutoTariff | null;
};
export type ConsumableUse = {
  id: string; item_code: string; item_name: string; quantity: string; base_unit: string; occurred_at: string; note?: string; late_reason?: string;
  tariff_id: string | null; charge_id: string | null; status: "recorded" | "cancelled"; cancel_reason?: string; version: number; created_at: string;
};
export type ConsumableUses = { items: ConsumableUse[]; options: ConsumableOption[]; can_record: boolean };

export const stockKey = (row: Pick<ConsumableOption, "batch_id" | "location_id">) => `${row.batch_id}|${row.location_id}`;

export function stockLabel(row: ConsumableOption) {
  const expiry = row.expires_on ? ` · ED ${row.expires_on}` : "";
  return `${row.item_name || row.item_code} · batch ${row.batch_code} · ${row.location_code} · sisa ${Number(row.available)} ${row.base_unit}${expiry}`;
}

export function consumableQuantityValid(value: string, available?: string) {
  if (!/^\d{1,4}(\.\d{1,4})?$/.test(value)) return false;
  const amount = Number(value);
  return amount > 0 && amount <= 1000 && (available === undefined || amount <= Number(available));
}

export const consumablePriceHint = (option?: ConsumableOption) => option ? priceHint({ code: option.item_code, name: option.item_name ?? option.item_code, tariffs: option.tariffs, auto_tariff: option.auto_tariff }).replace("per tindakan", `per ${option.base_unit}`) : "";
export const consumableNeedsTariff = (option?: ConsumableOption) => !!option && !option.auto_tariff && option.tariffs.length > 1;
