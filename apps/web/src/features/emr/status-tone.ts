import type { Tone } from "../../components/platform/status-badge";

const tones: Record<string, Tone> = {
  final: "success", finalized: "success", completed: "success", resolved: "success", granted: "success", acknowledged: "success", reviewed_none: "success", none: "success",
  cancelled: "danger", refused: "danger", revoked: "danger", escalated: "danger", present: "danger",
  pending: "warning", correction_requested: "warning", unknown: "warning", known: "warning",
  submitted: "primary", in_progress: "primary", accepted: "primary", registered: "primary", active: "primary",
  draft: "neutral",
};

/** Warna status klinis. Status yang tidak dikenal selalu netral agar tidak terbaca sebagai "aman". */
export function statusTone(value: string): Tone { return tones[value] ?? "neutral"; }
