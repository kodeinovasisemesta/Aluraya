// A4. Keluhan utama: aturan murni yang dipakai layar check-in, perawat dan dokter.
export type ComplaintOption = { id: string; code: string; name: string; snomed_code?: string; snomed_display?: string };
export type ComplaintItem = {
  id: string;
  code: string;
  name: string;
  code_system: string;
  code_version: string;
  snomed_code?: string;
  snomed_display?: string;
};
export type ChiefComplaint = {
  id: string;
  encounter_id: string;
  revision: number;
  items: ComplaintItem[];
  note: string;
  recorded_by: string;
  recorded_at: string;
};
export type ComplaintDraft = { codes: string[]; note: string };

export const emptyComplaint: ComplaintDraft = { codes: [], note: "" };
export const complaintNoteMax = 500;
export const complaintCodeMax = 10;

// Isi untuk API, atau undefined bila petugas tidak mengisi keluhan sama sekali.
export function complaintPayload(draft: ComplaintDraft): ComplaintDraft | undefined {
  const codes = [...new Set(draft.codes.map(c => c.trim()).filter(Boolean))].slice(0, complaintCodeMax);
  const note = draft.note.trim().slice(0, complaintNoteMax);
  return codes.length || note ? { codes, note } : undefined;
}

export function toggleComplaint(draft: ComplaintDraft, code: string): ComplaintDraft {
  if (draft.codes.includes(code)) return { ...draft, codes: draft.codes.filter(c => c !== code) };
  if (draft.codes.length >= complaintCodeMax) return draft;
  return { ...draft, codes: [...draft.codes, code] };
}

// Ringkasan satu baris: "Demam, Batuk — catatan".
export function complaintSummary(c: Pick<ChiefComplaint, "items" | "note"> | null | undefined): string {
  if (!c) return "Belum dicatat";
  const names = c.items.map(i => i.name).join(", ");
  const note = c.note.trim();
  return [names, note].filter(Boolean).join(" — ") || "Belum dicatat";
}

export function draftFrom(c: ChiefComplaint | null | undefined): ComplaintDraft {
  return c ? { codes: c.items.map(i => i.code), note: c.note } : emptyComplaint;
}
