export type Capability = {
  code: string;
  status: "enabled" | "partial" | "excluded";
  requirement_status: "met" | "partial" | "excluded";
  requirement_ids: string[];
  acceptance_criteria: string;
  reason: string;
  required_integrations: string[];
};
export type Integration = { code: string; configured: boolean; verified: boolean; status: string };
export type Runtime = { environment: string; ready: boolean; schema_version: number; required_schema_version: number; integrations: Integration[] };
export type Gate = { code: string; name: string; operational_origins: string[] };
export type Catalog = { gates: Gate[]; capabilities: { code: string; name: string }[]; runtime: Runtime };
export type Release = {
  id: string; facility_id: string; lineage_id: string; parent_id?: string | null;
  code: string; name: string; unit_id: string;
  purpose: "engineering_rehearsal" | "operational_pilot";
  target_environment: "development" | "staging" | "production";
  starts_at: string; ends_at: string; capabilities: Capability[]; sop_document_ids: string[];
  support_contact: string; rollback_plan: string; scope_hash: string;
  status: "draft" | "submitted" | "closed"; revision: number; version: number;
  created_by: string; last_edited_by: string; submitted_by?: string | null;
  created_at: string; updated_at: string;
};
export type Evidence = {
  id: string; release_id: string; gate_code: string;
  origin: "engineering" | "rs_attestation" | "partner_attestation";
  reference: string; content_sha256: string; summary: string;
  observed_at: string; expires_at: string; scope_hash: string; created_by: string; created_at: string;
  review?: { id: string; outcome: "accepted" | "rejected"; reviewed_by: string; reason: string; evidence_ref: string; created_at: string } | null;
};
export type Issue = {
  id: string; release_id: string; title: string; severity: "blocker" | "high" | "medium" | "low";
  risk_class: "patient_identity" | "record_privacy" | "stock_money" | "core_availability" | "general";
  description: string; reported_by: string; created_at: string;
  resolution?: { id: string; resolved_by: string; reason: string; evidence_ref: string; created_at: string } | null;
};
export type Readiness = {
  ready: boolean; result: "not_ready" | "ready_for_rehearsal" | "ready_for_operational_review";
  blockers: string[]; checked_at: string;
  gates: { code: string; name: string; status: "missing" | "satisfied"; accepted_evidence_id?: string; required_origins: string[] }[];
};
export type Decision = {
  id: string; release_id: string; outcome: "go" | "no_go";
  acknowledgement: string; snapshot: Omit<Detail, "decision">; snapshot_hash: string;
  created_by: string; reason: string; evidence_ref: string; created_at: string;
};
export type History = { id: string; action: string; actor_id?: string; version?: number; reason?: string; evidence_ref?: string; created_at?: string; occurred_at?: string };
export type SOP = { id: string; code?: string; title?: string; status?: string; revision?: number; version?: number; content_hash?: string };
export type Detail = { item: Release; readiness: Readiness; evidence: Evidence[]; issues: Issue[]; history: History[]; decision?: Decision | null; runtime: Runtime; sops?: SOP[] };
export const base = "governance/pilot";
export const origins: Record<string, string> = { engineering: "Hasil engineering", rs_attestation: "Pernyataan pihak RS", partner_attestation: "Pernyataan mitra" };
export const capabilityLabels: Record<string, string> = { enabled: "Disertakan", partial: "Sebagian", excluded: "Dikecualikan", met: "Terpenuhi" };
export const purposeLabels: Record<string, string> = { engineering_rehearsal: "Latihan engineering", operational_pilot: "Pilot operasional RS" };
export const riskLabels: Record<string, string> = { patient_identity: "Identitas pasien", record_privacy: "Privasi / catatan", stock_money: "Stok / uang", core_availability: "Ketersediaan layanan inti", general: "Umum" };
export const severityLabels: Record<string, string> = { blocker: "Penghalang utama", high: "Tinggi", medium: "Sedang", low: "Rendah" };
export const pilotLabels: Record<string, string> = { draft: "Draft", submitted: "Menunggu keputusan", closed: "Keputusan tercatat", not_ready: "Belum siap", ready_for_rehearsal: "Siap latihan engineering", ready_for_operational_review: "Siap ditelaah untuk operasional", no_go: "NO-GO", go: "GO", accepted: "Bukti diterima", rejected: "Bukti ditolak", satisfied: "Terpenuhi", missing: "Bukti belum memenuhi" };
