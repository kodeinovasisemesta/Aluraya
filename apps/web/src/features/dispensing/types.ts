export type Identity = { id: string; mrn: string; name: string; birth_date?: string | null; version: number };
export type Patient = {
  original: Identity;
  canonical: Identity;
  resolution: { version: number; canonical_patient_id: string };
};
export type Reference = {
  priced_on?: string;
  complete_page?: boolean;
  id: string;
  code?: string;
  name?: string;
  title?: string;
  user_id?: string;
  version?: number;
  revision?: number;
  status?: string;
  service_kind?: string;
  service_code?: string;
  price?: string;
  contract_id?: string | null;
  service_class_id?: string | null;
  base_unit?: string;
  dispense_unit?: string;
  conversion_factor?: string;
  dosage_form?: string;
  strength?: string;
  control_class?: string;
  body?: string;
  content_hash?: string;
};
export type References = {
  drug: Reference[];
  unit: Reference[];
  procedure: Reference[];
  template: Reference[];
  pharmacist: Reference[];
  tariff: Reference[];
};
export const emptyReferences: References = {
  drug: [],
  unit: [],
  procedure: [],
  template: [],
  pharmacist: [],
  tariff: []
};
export type Plan = {
  code: string;
  quantity: string;
  dose: string;
  dose_unit: string;
  route: string;
  frequency: string;
  duration: string;
  quantity_unit: string;
  source_snapshot?: Reference;
  drug_snapshot?: Reference;
  version?: number;
  components?: Component[];
  yield?: string;
};
export type Prescription = {
  dose: string;
  dose_unit: string;
  route: string;
  frequency: string;
  duration: string;
  quantity_unit: string;
  allergy_review_version?: number;
  allergy_review_reason?: string;
};
export type Order = {
  payment_status?: string;
  base_tariff_eligible?: boolean;
  id: string;
  encounter_id: string;
  original_patient_id: string;
  canonical_patient_id: string;
  kind: string;
  code: string;
  quantity: string;
  priority: string;
  instructions: string;
  requested_at: string;
  status: string;
  version: number;
  encounter_version: number;
  patient_version: number;
  administrative_status: string;
  created_by?: string;
  prescriber_user_id?: string;
  patient_snapshot: Patient;
  source_snapshot: Reference;
  prescription: Prescription;
  current_safety?: SafetyReview;
  previous_safety?: SafetyReview[];
  retained_safety?: { positive_history: boolean; history_count: number; evidence_hash: string };
  allergy_snapshot?: {
    review?: SafetyReview;
    previous_reviews?: SafetyReview[];
    prior_positive_review?: boolean;
    coded_match?: boolean;
    review_reason?: string;
  };
  task: { id: string; status: string; version: number };
};
export type SafetyReview = {
  id?: string;
  version?: number;
  allergy_status: string;
  source?: string;
  reviewed_at?: string;
  allergies?: { drug_code?: string; substance: string; manifestation?: string; severity?: string }[];
};
export type Policy = {
  id: string;
  code: string;
  name: string;
  unit_id: string;
  action_code: string;
  safety_template_id: string;
  status: string;
  version: number;
  created_by: string;
  created_at?: string;
  unit_snapshot?: Reference;
  action_snapshot?: Reference;
  template_snapshot?: Reference;
};
export type Case = {
  payment_status?: string;
  id: string;
  order_id: string;
  encounter_id: string;
  task_id: string;
  task_version: number;
  status: string;
  version: number;
  original_patient_id: string;
  canonical_patient_id: string;
  patient_snapshot: Patient;
  order_snapshot: Order;
  policy_snapshot: Policy;
  effective_plan: Plan;
  ordered_quantity: string;
  committed_quantity: string;
  returned_quantity: string;
  created_by: string;
  created_at: string;
  reviewed_at?: string | null;
};
export type Review = {
  id: string;
  safety_version?: number;
  pharmacist_staff_id?: string;
  actor_id?: string;
  created_by?: string;
  allergy_status: string;
  interaction_status: string;
  findings: string;
  source_ref: string;
  decision: string;
  reason: string;
  evidence_ref: string;
  created_at?: string;
  occurred_at?: string;
  version?: number;
};
export type Clarification = {
  id: string;
  safety_version?: number;
  case_id: string;
  encounter_id?: string;
  version: number;
  status: string;
  proposed_plan: Plan;
  reason: string;
  evidence_ref: string;
  requested_by?: string;
  created_by?: string;
  created_at?: string;
  decided_by?: string;
  decision_reason?: string;
  decided_at?: string | null;
};
export type Stock = {
  item_id: string;
  batch_id: string;
  location_id: string;
  item_code: string;
  batch_code: string;
  location_code: string;
  base_unit: string;
  dispense_unit: string;
  conversion_factor: string;
  source_snapshot: Reference;
  available: string;
  on_hand: string;
  reserved: string;
  expires_on?: string | null;
  status: string;
  blocked: boolean;
  balance_version: number;
  batch_version?: number;
  component_code?: string;
};
export type Component = {
  code: string;
  quantity: string;
  unit: string;
  instructions: string;
  source_snapshot?: Reference;
};
export type Preparation = {
  id: string;
  case_id: string;
  plan_snapshot?: Plan;
  kind: string;
  quantity: string;
  status: string;
  version: number;
  prepared_by: string;
  verified_by?: string | null;
  committed_by?: string | null;
  prepared_at?: string;
  created_at?: string;
  verified_at?: string | null;
  committed_at?: string | null;
  handed_at?: string | null;
  label_token?: string;
  components?: Component[];
  yield?: string;
  beyond_use_at?: string | null;
  instructions?: string;
  recipient_name?: string;
  recipient_role?: string;
  witness_ref?: string;
  reason?: string;
  evidence_ref?: string;
};
export type Line = {
  id: string;
  preparation_id: string;
  code: string;
  batch_id: string;
  location_id: string;
  quantity: string;
  base_quantity: string;
  reservation_id: string;
  reservation_version: number;
  stock_snapshot?: Stock;
  issue_movement_id?: string | null;
  source_snapshot?: Reference;
  charge_snapshot?: { charge_id?: string; finance_intent_id?: string; net_amount?: string };
  returned_quantity?: string;
};
export type Return = {
  id: string;
  line_id: string;
  quantity: string;
  base_quantity?: string;
  movement_id?: string;
  returned_at?: string;
  created_at?: string;
  financial_status: string;
  reason: string;
  evidence_ref?: string;
  inventory_snapshot?: { movement_id?: string };
};
export type Reconciliation = {
  id: string;
  event: string;
  medications: { code: string; name: string; instructions: string; action: string; source_ref: string }[];
  reason: string;
  evidence_ref: string;
  created_at?: string;
};
export type Adverse = {
  id: string;
  summary?: string;
  description?: string;
  severity?: string;
  occurred_at?: string;
  quality_snapshot?: { id?: string; case_id?: string };
  created_at?: string;
  reason?: string;
  evidence_ref?: string;
};
export type History = {
  id: string;
  action: string;
  version?: number;
  actor_id?: string;
  occurred_at: string;
  reason?: string;
  evidence_ref?: string;
};
export type CaseDetail = {
  item: Case;
  reviews: Review[];
  clarifications: Clarification[];
  preparations: Preparation[];
  lines: Line[];
  returns: Return[];
  reconciliations: Reconciliation[];
  adverse_reports: Adverse[];
  history: History[];
};
export type CaseContext = { item: Case; patient: Patient; order: Order };
export type Disposal = {
  id: string;
  policy_id: string;
  batch_id: string;
  location_id: string;
  base_quantity: string;
  balance_version?: number;
  version: number;
  status: string;
  created_by: string;
  approved_by?: string | null;
  reason: string;
  evidence_ref: string;
  witness_ref?: string;
  created_at?: string;
  approved_at?: string | null;
  inventory_snapshot?: { movement_id?: string };
};
export type Trace = {
  case_id: string;
  preparation_id?: string;
  line_id?: string;
  patient_snapshot?: Patient;
  patient?: Identity;
  original_patient_id?: string;
  quantity?: string;
  returned_quantity?: string;
  batch_id?: string;
  location_id?: string;
  committed_at?: string;
  issue_movement_id?: string;
  code?: string;
};
export function caseContext(c: CaseContext) {
  return {
    patient_id: c.patient.canonical.id,
    patient_version: c.patient.resolution.version,
    encounter_version: c.order.encounter_version,
    identity_confirmed: true
  };
}
export function orderContext(o: Order) {
  if (!o.patient_snapshot?.canonical) throw Error("Identitas pasien belum tersedia; muat ulang worklist.");
  return {
    patient_id: o.patient_snapshot.canonical.id,
    patient_version: o.patient_version ?? o.patient_snapshot.resolution.version,
    encounter_version: o.encounter_version,
    identity_confirmed: true
  };
}
export function drugOf(c: Case) {
  return c.effective_plan.source_snapshot ?? c.effective_plan.drug_snapshot ?? c.order_snapshot.source_snapshot;
}
