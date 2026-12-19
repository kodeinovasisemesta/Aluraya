export type MasterKind = "guarantors" | "contracts" | "tariffs" | "packages";
export type ServiceKind = "procedure" | "examination" | "drug" | "room" | "support" | "consumable";
export type ListResult<T> = { items: T[]; limit: number; offset: number };
export type Reference = { id: string; code: string; name: string; kind?: string; active?: boolean; status?: string; version: number; effective_from?: string; effective_until?: string | null };
export type PackageComponent = { service_kind: ServiceKind; service_code: string; quantity: string; included: boolean };
export type MasterRow = Reference & {
  lineage_id?: string; revision?: number; created_by: string; updated_by?: string | null;
  reviewed_by?: string | null; submitted_by?: string | null; kind?: string; guarantor_id?: string; coverage_percent?: string;
  coverage_cap?: string | null; discount_percent?: string; discount_cap?: string | null;
  service_kind?: ServiceKind; service_code?: string; service_class_id?: string | null; contract_id?: string | null; price?: string; currency?: string; superseded_from?: string | null;
  components?: PackageComponent[]; created_at?: string; updated_at?: string;
};
export type RevenueReferences = { guarantors: MasterRow[]; contracts: MasterRow[]; tariffs: MasterRow[]; packages: MasterRow[]; services: Reference[]; classes: Reference[] };
export type ResourceRef = { id: string; kind: string; code: string; name: string; version: number };
export type PriceSnapshot = {
  currency: string; scale: number; policy: string; quantity: string; unit_price: string;
  gross_amount: string; discount_amount: string; unrounded_net_amount: string;
  rounding_adjustment: string; net_amount: string; unrounded_payer_amount: string;
  patient_amount: string; payer_amount: string; tariff_id?: string; contract_id?: string | null;
  guarantor_id?: string | null; package_id?: string | null; service_kind: string; service_code: string;
  service_class_id?: string | null; effective_at: string; tariff_snapshot?: MasterRow;
  contract_snapshot?: MasterRow; payer_snapshot?: MasterRow; package_snapshot?: MasterRow;
  service_snapshot?: ResourceRef; class_snapshot?: ResourceRef;
};
export type Quote = { id: string; price_snapshot: PriceSnapshot; expires_at: string; created_at: string };
export type FinancialIdentity = { id: string; mrn: string; name: string; birth_date: string | null; sex: string; identity_status: string; version: number };
export type Charge = {
  id: string; kind: "charge" | "reversal"; quote_id: string; source_domain: string; source_key: string;
  source_revision: number; component_key: string; event_kind: string; synthetic: boolean;
  original_patient_id: string; canonical_patient_id: string;
  patient_snapshot: { original: FinancialIdentity; canonical: FinancialIdentity; resolution: { alias_chain: string[] } };
  price_snapshot: PriceSnapshot; currency: string; quantity: string; net_amount: string;
  patient_amount: string; payer_amount: string; finance_intent_id: string; reversal_of_id?: string | null;
  reason: string; created_by: string; created_at: string;
};
export type ChargeResult = { item: Charge; reversal?: Charge; active: boolean; replayed?: boolean };
