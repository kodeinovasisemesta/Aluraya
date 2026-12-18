import type { EpisodeCoverage } from "@/features/episodes/types";

export type AutoTariff = {
  tariff_id: string; unit_price: string; net_amount: string;
  patient_amount: string; payer_amount: string; token: string;
};
export type ProcedureTariffs = {
  items: {
    id: string; code: string; name: string; price: string; effective_from: string; effective_until?: string | null;
    contract_id?: string | null; service_class_id?: string | null;
  }[];
  coverage?: EpisodeCoverage;
  auto_tariff?: AutoTariff;
};

const pricedKinds = new Set(["outpatient", "emergency", "inpatient"]);

// Only the server can price an order. A single list item on its own is not a preview.
// IGD and inpatient coverage carries the room class at the service instant.
export function automaticTariff(kind: string, data?: ProcedureTariffs) {
  if (!pricedKinds.has(kind) || data?.items.length !== 1 || !data.auto_tariff || !data.coverage) return;
  const { coverage, items: [item], auto_tariff: preview } = data;
  const confirmed = coverage.pricing_status === "self_pay" && !coverage.contract_id
    || coverage.pricing_status === "contract_reference" && coverage.contract_id && coverage.guarantor_id;
  if (!confirmed || item.id !== preview.tariff_id || !/^[a-f0-9]{64}$/.test(preview.token)
    || (item.contract_id && item.contract_id !== coverage.contract_id)
    || (item.service_class_id && item.service_class_id !== coverage.service_class_id)) return;
  return preview;
}

export function procedureTariffInput(selected: string, preview?: AutoTariff) {
  if (selected && selected === preview?.tariff_id) {
    return { tariff_id: selected, auto_tariff_token: preview.token };
  }
  return { tariff_id: selected || null };
}
