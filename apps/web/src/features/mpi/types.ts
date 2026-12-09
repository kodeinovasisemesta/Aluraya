export type Identifier = { id?: string; system: string; value: string };
export type RelatedPerson = {
  id?: string; name: string; relationship: string; related_patient_id?: string | null;
  phone?: string; email?: string; evidence_type: string; evidence_reference: string;
  valid_from?: string; valid_until?: string | null;
};
export type Patient = {
  id: string; mrn: string; name: string; birth_date: string | null;
  sex: "male" | "female" | "other" | "unknown";
  identity_status: "temporary" | "unverified" | "verified";
  identity_kind: "known" | "unknown" | "infant";
  status: "active" | "merged"; merged_into: string | null;
  infant_of_patient_id?: string | null; phone?: string; email?: string; address?: string;
  identifiers: Identifier[]; related_people: RelatedPerson[]; version: number;
  verification_source?: string; evidence_note?: string; verified_by?: string | null;
  verified_at?: string | null; created_at?: string; updated_at?: string;
  matched_aliases?: { id: string; mrn: string }[];
};
export type PatientInput = {
  name: string; birth_date: string | null; sex: Patient["sex"];
  identity_status: Patient["identity_status"]; identity_kind: Patient["identity_kind"];
  infant_of_patient_id?: string | null; phone: string; email: string; address: string;
  identifiers: Identifier[]; related_people: RelatedPerson[];
  verification_source: string; evidence_note: string;
};
export type SearchInput = {
  query?: string; mrn?: string; name?: string; birth_date?: string; sex?: string;
  phone?: string; identifier?: Identifier; limit?: number; offset?: number;
};
export type PatientResult = { patient: Patient; canonical_patient: Patient; redirected: boolean; alias_chain: string[] };
export type Match = { patient: Patient; score: number; reasons: string[] };
export type Correction = {
  id: string; patient_id: string; base_version: number; version: number;
  status: "pending" | "approved" | "rejected"; reason: string;
  verification_source: string; evidence_note?: string; patch: Partial<PatientInput>;
  proposed_by: string; reviewed_by?: string | null; review_note?: string; created_at: string;
};
export type Snapshot = { id: string; patient_id: string; version: number; payload: Patient; kind: string; reason: string; actor_id: string; created_at: string };
export type Impact = { preserves_source_uuid: boolean; preserves_source_mrn: boolean; moves_identifiers: boolean; rewrites_clinical_rows: boolean; clinical_rows_present: boolean };
export type Merge = {
  id: string; source_id: string; target_id: string; source_version: number; target_version: number;
  version: number; status: "proposed" | "approved" | "rejected"; reason: string; evidence: string;
  proposed_by: string; reviewed_by?: string | null; decision_note?: string; created_at: string;
  source_before: Patient; target_before: Patient; source_after?: Patient; target_after?: Patient;
  post_source_version?: number; post_target_version?: number; impact?: Impact;
};
export type Recovery = {
  id: string; merge_id: string; source_id: string; target_id: string; source_version: number;
  target_version: number; version: number; status: "proposed" | "approved" | "rejected";
  reason: string; evidence: string; proposed_by: string; reviewed_by?: string | null;
  decision_note?: string; created_at: string; impact?: Impact;
};
export type ListResult<T> = { items: T[]; limit: number; offset: number };
