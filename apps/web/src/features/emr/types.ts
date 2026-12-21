import type { DischargePlan } from "./discharge-plan-rules";
export type ListResult<T> = { items: T[]; limit?: number; offset?: number; has_more?: boolean };
export type Identity = {
  id: string;
  mrn: string;
  name: string;
  birth_date?: string | null;
  sex: string;
  identity_status: string;
  version: number;
};
export type PatientSnapshot = {
  original: Identity;
  canonical: Identity;
  resolution: { requested_patient_id: string; canonical_patient_id: string; version: number; alias_chain: string[] };
};
export type EncounterReference = {
  encounter_kind: string;
  id: string;
  facility_id: string;
  booking_id: string;
  original_patient_id: string;
  canonical_patient_id: string;
  unit_id: string;
  doctor_staff_id: string;
  doctor_user_id: string;
  action_code: string;
  administrative_status: string;
  version: number;
  registered_at: string;
};
export type Reference = {
  id?: string;
  code: string;
  name: string;
  version?: number;
  revision?: number;
  kind?: string;
  dosage_form?: string;
  strength?: string;
  base_unit?: string;
  dispense_unit?: string;
  conversion_factor?: string;
  title?: string;
  body?: string;
  content_type?: string;
  content_hash?: string;
  snapshot?: Reference;
};
export type ClinicalContext = {
  encounter: EncounterReference;
  patient: PatientSnapshot;
  doctor: { id?: string; name?: string; staff_id?: string; profession?: string; action_code?: string };
  staff_id?: string;
  team_role?: "consultant" | "co_care";
};
export type ContextInput = {
  encounter_id: string;
  patient_id: string;
  patient_version: number;
  encounter_version: number;
  identity_confirmed: true;
};
export function contextInput(context: ClinicalContext): ContextInput {
  return {
    encounter_id: context.encounter.id,
    patient_id: context.patient.canonical.id,
    patient_version: context.patient.canonical.version,
    encounter_version: context.encounter.version,
    identity_confirmed: true
  };
}
export type OrderKind = "procedure" | "consultation" | "lab" | "radiology" | "prescription";
export type Prescription = {
  dose: string;
  dose_unit: string;
  route: string;
  frequency: string;
  duration: string;
  quantity_unit: string;
  allergy_review_version: number;
  allergy_review_confirmed: boolean;
  allergy_review_reason: string;
};
export type Order = {
  id: string;
  facility_id: string;
  encounter_id: string;
  original_patient_id: string;
  canonical_patient_id: string;
  patient_snapshot: PatientSnapshot;
  kind: OrderKind;
  code: string;
  priority: string;
  instructions: string;
  quantity: string;
  requested_at: string;
  consent_id?: string | null;
  prescription?: Prescription | null;
  source_snapshot?: Reference;
  allergy_snapshot?: unknown;
  status: string;
  version: number;
  created_by: string;
  updated_by: string;
  submitted_at?: string | null;
  cancelled_at?: string | null;
  cancel_reason?: string;
  created_at: string;
  updated_at: string;
};
export type Task = {
  id: string;
  encounter_id: string;
  order_id: string;
  kind: OrderKind;
  status: string;
  source_domain?: string;
  source_key?: string;
  source_revision?: number;
  version: number;
  created_at: string;
  updated_at: string;
};
export type OrderHistory = {
  id: string;
  action: string;
  version: number;
  snapshot: Order;
  actor_id?: string;
  occurred_at?: string;
  created_at?: string;
};
export type Correction = { id: string; reason: string; status: string; created_at?: string; requested_at?: string };
export type OrderResult = { item: Order; task?: Task | null; history?: OrderHistory[]; corrections?: Correction[] };
export type CriticalResult = {
  id: string;
  encounter_id: string;
  order_id: string;
  source_domain: string;
  source_key: string;
  source_revision: number;
  summary: string;
  occurred_at: string;
  received_at: string;
  status: string;
  acknowledged_at?: string | null;
  acknowledged_by?: string | null;
  escalated_at?: string | null;
  escalated_by?: string | null;
  version: number;
  created_at: string;
};
export const orderKindLabels: Record<OrderKind, string> = {
  procedure: "Tindakan",
  consultation: "Konsultasi",
  lab: "Laboratorium",
  radiology: "Radiologi",
  prescription: "E-resep"
};
export type AllergyState = {
  status: string;
  version: number;
  items?: { substance_code?: string; code?: string; substance?: string; reaction?: string; status?: string }[];
};
export type ConsentChoice = {
  id: string;
  decision?: string;
  status?: string;
  action_code?: string;
  procedure_code?: string;
  title?: string;
  created_at?: string;
};
export type OrderReferences = Record<OrderKind, Reference[]>;
export type DocumentKind =
  "assessment" | "soap" | "discharge_summary" | "instructions" | "medical_letter" | "visit" | "discharge_plan";
export type Diagnosis = { code: string; role: "primary" | "secondary"; snapshot?: Reference };
export type Vital = { code: string; value: string; unit: string; occurred_at: string };
export type TriageAssessment = {
  protocol_document_id: string;
  protocol_hash: string;
  level_code: string;
  source: string;
  protocol_snapshot?: Record<string, unknown>;
};
export type EpisodeOutcome = {
  code: "discharged" | "referred" | "deceased" | "admitted";
  event_at: string;
  destination_ref?: string;
};
export type DocumentContent = {
  assessment: string;
  subjective: string;
  objective: string;
  plan: string;
  summary: string;
  instructions: string;
  text: string;
  diagnoses: Diagnosis[];
  vitals: Vital[];
  triage?: TriageAssessment;
  outcome?: EpisodeOutcome;
  visit?: { code: string; tariff_id?: string };
  discharge_plan?: DischargePlan;
};
export type ClinicalDocument = {
  id: string;
  facility_id: string;
  encounter_id: string;
  original_patient_id: string;
  canonical_patient_id: string;
  kind: DocumentKind;
  title: string;
  content: DocumentContent;
  occurred_at: string;
  status: "draft" | "final";
  version: number;
  author_id: string;
  author_snapshot?: { name?: string; staff_name?: string; profession?: string };
  patient_snapshot: PatientSnapshot;
  context_snapshot?: ClinicalContext;
  addendum_of_id?: string | null;
  addendum_reason?: string;
  finalized_at?: string | null;
  finalized_by?: string | null;
  sha256?: string;
  attestation?: { method?: string; actor_id?: string; attested_at?: string; recorded_at?: string };
  created_at: string;
  updated_at: string;
};
export type DocumentHistory = {
  id: string;
  document_id: string;
  version: number;
  action: string;
  actor_id: string;
  occurred_at: string;
  snapshot: ClinicalDocument;
};
export type DocumentResult = { item: ClinicalDocument; history?: DocumentHistory[] };
export type Allergy = {
  drug_code: string;
  substance: string;
  manifestation: string;
  severity: "unknown" | "mild" | "moderate" | "severe";
};
export type Problem = { code: string; name?: string; status: "active" | "resolved"; snapshot?: Reference };
export type SafetyReview = {
  id: string;
  encounter_id: string;
  original_patient_id: string;
  canonical_patient_id: string;
  allergy_status: "unknown" | "reviewed_none" | "present";
  allergies: Allergy[];
  problems: Problem[];
  source: string;
  reviewed_at: string;
  version: number;
  author_id: string;
  updated_at: string;
};
export type Consent = {
  id: string;
  encounter_id: string;
  original_patient_id: string;
  canonical_patient_id: string;
  action_code: string;
  template_id: string;
  template_snapshot: Reference;
  patient_snapshot: PatientSnapshot;
  status: "granted" | "refused" | "revoked";
  signatory_type: "patient" | "representative";
  signatory_name: string;
  relationship: string;
  authority_source: string;
  authority_reference: string;
  evidence_reference: string;
  decision_at: string;
  recorded_by: string;
  version: number;
  revoked_at?: string | null;
  revoke_reason?: string;
  created_at: string;
};
export type ConsentEvent = {
  id: string;
  consent_id: string;
  snapshot: Consent;
  action: "recorded" | "revoked";
  actor_id: string;
  occurred_at: string;
};
export type TimelineResult = { documents: ClinicalDocument[]; consents: Consent[]; safety_reviews: SafetyReview[] };
export type ContextResult = {
  context: ClinicalContext;
  safety: SafetyReview | null;
  previous_safety_reviews?: SafetyReview[];
};
export type WorklistItem = EncounterReference & {
  patient_snapshot: PatientSnapshot;
  schedule_snapshot: {
    name: string;
    starts_at: string;
    unit_snapshot?: { name?: string; code?: string };
    doctor_snapshot?: { name?: string };
  };
};
export const documentKindLabels: Record<DocumentKind, string> = {
  assessment: "Asesmen",
  soap: "SOAP",
  discharge_summary: "Resume / ringkasan kunjungan",
  instructions: "Instruksi pasien",
  medical_letter: "Surat medis",
  visit: "Visite dokter (rawat inap)",
  discharge_plan: "Rencana pulang (IGD/rawat inap)"
};
