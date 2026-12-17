import type { DangerThresholds } from "./triage-rules";
import type { IdentitySnapshot, Patient } from "@/features/billing/types";
import type { ClinicalContext, ClinicalDocument } from "@/features/emr/types";

export type Reference = { id: string; code?: string; employee_code?: string; name?: string; title?: string; active?: boolean; status?: string; profession?: string; version?: number; content_hash?: string; body?: string; content_type?: string; snapshot?: Reference };
export type Episode = {
  id: string; facility_id: string; kind: "emergency" | "inpatient"; parent_encounter_id?: string | null;
  original_patient_id: string; canonical_patient_id: string; patient_snapshot: IdentitySnapshot;
  unit_id: string; doctor_staff_id: string; doctor_user_id: string; action_code: string; doctor_snapshot?: { name?: string };
  status: "waiting" | "active" | "exited" | "cancelled"; clinical_outcome: string; outcome_document_id?: string | null;
  outcome_at?: string | null; destination_ref?: string; physical_exited_at?: string | null; administrative_status: string;
  service_class_id?: string | null; service_class_name?: string; version: number; registered_at: string; created_by: string; created_at: string; updated_at: string;
};
export type ClinicalReference = { document_id: string; sha256: string; kind: string; status?: string; occurred_at?: string; source?: string; protocol_document_id?: string; protocol_hash?: string; level_code?: string };
export type ClinicalReceipt = { id: string; kind: string; reference: ClinicalReference; actor_id?: string; created_at: string };
export type EpisodeHistory = { id: string; action: string; version: number; actor_id?: string; occurred_at: string; snapshot?: Episode };
export type InpatientHandoff = Pick<Episode, "id" | "status" | "registered_at"> & { can_open: boolean };
export type EpisodeCoverage = {
  pricing_status: "self_pay" | "pending_contract" | "contract_reference" | "not_selected";
  guarantor_id?: string | null; contract_id?: string | null; service_class_id?: string | null;
  guarantor_name?: string; contract_name?: string; service_class_name?: string;
};
export type EpisodeDetail = { coverage?: EpisodeCoverage; linked_inpatient?: InpatientHandoff | null; can_open_emergency_parent?: boolean; item: Episode; patient: IdentitySnapshot; encounter: ClinicalContext["encounter"]; history: EpisodeHistory[]; clinical_references: ClinicalReceipt[] };
export type TriageProtocol = { id: string; title: string; content_hash: string; levels: { code: string; label: string; max_wait_minutes?: number | null }[]; danger: DangerThresholds | null; dangerError: string };
export type AcuteDocument = ClinicalDocument & { content: ClinicalDocument["content"] & { triage?: { protocol_document_id: string; protocol_hash: string; level_code: string; source: string }; outcome?: { code: string; event_at: string; destination_ref?: string } } };
export type PatientSelection = Patient;
export const patientContext = (detail: EpisodeDetail) => ({ patient_id: detail.patient.canonical.id, patient_version: detail.patient.canonical.version, identity_confirmed: true, version: detail.item.version });
export const adtContext = (detail: EpisodeDetail) => ({ episode_id: detail.item.id, episode_version: detail.item.version, patient_id: detail.patient.canonical.id, patient_version: detail.patient.canonical.version, identity_confirmed: true });
