import type { FinancialIdentity } from "@/features/revenue/types";
export type ListResult<T> = { items: T[]; limit: number; offset: number };
export type Ref = { id: string; name: string; code?: string; version: number; snapshot?: Record<string, unknown> };
export type IdentitySnapshot = { original: FinancialIdentity; canonical: FinancialIdentity; resolution: { requested_patient_id: string; canonical_patient_id: string; version: number; alias_chain: string[] } };
export type Schedule = {
  equipment_id?: string; equipment_code?: string; equipment_name?: string; equipment_location?: string; equipment_blocked?: boolean;
  id: string; facility_id: string; code: string; name: string; unit_id: string; doctor_staff_id: string; action_code: string;
  starts_at: string; ends_at: string; quota: number; status: "draft" | "published" | "suspended" | "cancelled";
  version: number; unit_snapshot?: Ref; doctor_snapshot?: Ref; reserved_count?: number; available_count?: number; change_reason?: string; created_at: string;
};
export type Leave = { id: string; doctor_staff_id: string; starts_at: string; ends_at: string; reason: string; status: string; version: number; created_at: string };
export type Referral = { kind: "self" | "internal" | "external"; reference: string; source: string };
export type Verification = { status: "pending" | "manual" | "failed" | "override"; source: string; reference: string; reason: string; checked_at?: string; adapter_status?: string };
export type CoverageSnapshot = { guarantor?: Ref & { kind?: string }; contract?: Ref; class?: Ref; guarantor_id?: string | null; contract_id?: string | null; service_class_id?: string | null; pricing_status?: string; external_verification?: string; contract_validated?: boolean };
export type Booking = {
  id: string; facility_id: string; schedule_id: string; original_patient_id: string; canonical_patient_id: string;
  patient_snapshot: IdentitySnapshot; schedule_snapshot: Schedule; coverage_snapshot: CoverageSnapshot; referral: Referral; verification: Verification;
  priority: "normal" | "priority"; priority_reason: string; status: "booked" | "confirmed" | "needs_reschedule" | "cancelled" | "no_show" | "checked_in";
  impact_reason: string; version: number; encounter_id?: string | null; created_at: string; updated_at: string;
};
export type Encounter = {
  encounter_kind?: string; id: string; facility_id: string; booking_id: string; schedule_id: string; original_patient_id: string; canonical_patient_id: string;
  patient_snapshot: IdentitySnapshot; schedule_snapshot: Schedule; coverage_snapshot: CoverageSnapshot; referral: Referral; verification: Verification;
  administrative_status: "registered" | "completed" | "cancelled"; clinical_status: "not_documented"; financial_status: "not_invoiced";
  version: number; registered_at: string; updated_at: string;
};
export type QueueStage = "registration" | "clinic" | "doctor";
export type QueueTicket = { id: string; encounter_id: string; unit_id: string; schedule_id: string; service_date: string; stage: QueueStage; number: string; sequence: number; priority: string; status: string; version: number; created_at: string; called_at?: string | null; started_at?: string | null; skipped_at?: string | null; finished_at?: string | null; cancelled_at?: string | null };
export type QueueHistory = { id: string; from_status: string; to_status: string; action: string; reason: string; actor_id: string; occurred_at: string };
