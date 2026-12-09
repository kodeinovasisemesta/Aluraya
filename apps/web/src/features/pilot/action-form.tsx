"use client";

import { useState, type FormEvent } from "react";
import { Text } from "@chakra-ui/react";
import { Confirmation, Evidence as ActionEvidence, Feedback, FormButtons, fv, Narrative, Panel, Select, TextField, utcInput } from "@/features/billing/shared";
import { localTime } from "./shared";
import { base, origins, riskLabels, severityLabels, type Detail, type Evidence, type Issue } from "./types";

export type Action = { kind: "evidence"; gate?: string } | { kind: "review"; evidence: Evidence } | { kind: "issue" } | { kind: "resolve"; issue: Issue } | { kind: "submit" } | { kind: "decision" } | { kind: "revision" };
const titles: Record<Action["kind"], string> = { evidence: "Catat bukti gate", review: "Telaah bukti secara independen", issue: "Catat masalah pilot", resolve: "Catat penyelesaian masalah", submit: "Ajukan paket untuk keputusan", decision: "Catat keputusan go/no-go", revision: "Buat revisi paket pilot" };

export function ActionForm({ action, detail, busy, save, cancel }: { action: Action; detail: Detail; busy: boolean; save: (path: string, body: Record<string, unknown>) => Promise<boolean>; cancel: () => void }) {
  const [error, setError] = useState("");
  const [gate, setGate] = useState(action.kind === "evidence" ? action.gate ?? "" : "");
  const [outcome, setOutcome] = useState("no_go");
  const [observed] = useState(() => localTime(new Date().toISOString()));
  const [expires] = useState(() => localTime(new Date(Date.now() + 7 * 86400000).toISOString()));
  const release = detail.item;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    try {
      const data = new FormData(event.currentTarget), body: Record<string, unknown> = { version: release.version, reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref") };
      let suffix = "";
      switch (action.kind) {
        case "evidence":
          suffix = "evidence";
          Object.assign(body, { gate_code: gate, origin: fv(data, "origin"), reference: fv(data, "reference"), content_sha256: fv(data, "content_sha256"), summary: fv(data, "summary"), observed_at: utcInput(fv(data, "observed_at")), expires_at: utcInput(fv(data, "expires_at")) });
          break;
        case "review": suffix = `evidence/${action.evidence.id}/review`; body.outcome = fv(data, "review_outcome"); break;
        case "issue": suffix = "issues"; Object.assign(body, { title: fv(data, "title"), severity: fv(data, "severity"), risk_class: fv(data, "risk_class"), description: fv(data, "description") }); break;
        case "resolve": suffix = `issues/${action.issue.id}/resolve`; break;
        case "submit": suffix = "submit"; break;
        case "revision": suffix = "revisions"; break;
        case "decision":
          if (outcome === "go" && !detail.readiness.ready) throw new Error("Kesiapan saat ini belum memenuhi syarat go. Periksa gate dan masalah yang masih terbuka.");
          suffix = "decisions"; body.outcome = outcome; body.acknowledgement = outcome === "no_go" ? "no_go_review_only" : release.purpose === "engineering_rehearsal" ? "engineering_rehearsal_only" : "rs_operational_authorization_recorded";
          break;
      }
      await save(`${base}/releases/${release.id}/${suffix}`, body);
    } catch (e) { setError(e instanceof Error ? e.message : "Isian belum dapat diproses."); }
  }
  return <Panel title={titles[action.kind]}><Feedback error={error} /><form onSubmit={submit}><fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
    {action.kind === "evidence" && <><Select name="gate_code" label="Gate bukti" value={gate} onChange={setGate} options={detail.readiness.gates.map(row => ({ value: row.code, label: row.name }))} /><Text fontSize="12px" mt="3" mb="4" color="fg.muted">Sumber yang diperlukan gate ini: {detail.readiness.gates.find(row => row.code === gate)?.required_origins.map(value => origins[value] ?? value).join(", ") || "pilih gate dahulu"}. Sumber lain tetap memerlukan penelaahan dan belum memenuhi gate ini.</Text><Select name="origin" label="Asal bukti" options={Object.entries(origins).map(([value, label]) => ({ value, label }))} /><TextField name="reference" label="Referensi dokumen sumber" required maxLength={500} hint="Pengenal sumber privat yang dapat diperiksa pihak berwenang." /><TextField name="content_sha256" label="SHA-256 isi bukti" required maxLength={64} hint="64 karakter heksadesimal dari isi dokumen sumber yang ditelaah." /><Narrative name="summary" label="Ringkasan pemeriksaan dan batas bukti" required minLength={10} maxLength={4000} /><TextField name="observed_at" label="Waktu pemeriksaan aktual (WIB)" type="datetime-local" initial={observed} required /><TextField name="expires_at" label="Berlaku sampai (WIB)" type="datetime-local" initial={expires} required /><Text fontSize="12px" color="fg.muted" mt="3">Bukti terikat pada cakupan saat disimpan dan memerlukan reviewer berbeda. Masa berlaku paling lama90 hari; perubahan cakupan atau kedaluwarsa memerlukan bukti yang sesuai.</Text></>}
    {action.kind === "review" && <><Text fontSize="12px" color="fg.muted" mb="4">Periksa sumber {action.evidence.reference}, ringkasan, cakupan, asal dan masa berlakunya sebelum mencatat keputusan. Keputusan disimpan bersama bukti asal.</Text><Select name="review_outcome" label="Keputusan terhadap bukti" options={[{ value: "accepted", label: "Terima bukti" }, { value: "rejected", label: "Tolak bukti" }]} /></>}
    {action.kind === "issue" && <><TextField name="title" label="Judul masalah" required maxLength={200} /><Select name="severity" label="Tingkat dampak" options={Object.entries(severityLabels).map(([value, label]) => ({ value, label }))} /><Select name="risk_class" label="Risiko terhadap layanan" options={Object.entries(riskLabels).map(([value, label]) => ({ value, label }))} /><Narrative name="description" label="Uraian dan tindak lanjut yang diperlukan" required minLength={10} maxLength={4000} /></>}
    {action.kind === "resolve" && <Text fontSize="12px" color="fg.muted">Penyelesaian masalah “{action.issue.title}” harus merujuk bukti tindak lanjut yang diperiksa. Pelapor sendiri tidak dapat mencatat penyelesaian.</Text>}
    {action.kind === "submit" && <Text fontSize="12px" color="fg.muted">Pengajuan membekukan cakupan untuk keputusan independen. Bukti dan masalah yang belum memenuhi tetap terbuka; pengajuan belum menjadi keputusan go.</Text>}
    {action.kind === "revision" && <Text fontSize="12px" color="fg.muted">Revisi membuat draft baru dengan hubungan ke paket ini. Bukti yang diterima dan keputusan lama tetap tersimpan pada versi asal; revisi membutuhkan penelaahan baru.</Text>}
    {action.kind === "decision" && <><Select name="decision_outcome" label="Keputusan pilot" value={outcome} onChange={setOutcome} options={[{ value: "no_go", label: "NO-GO — catat alasan dan pekerjaan lanjut" }, ...(detail.readiness.ready ? [{ value: "go", label: release.purpose === "engineering_rehearsal" ? "GO — hanya untuk latihan engineering" : "GO — otorisasi operasional RS telah dicatat" }] : [])]} /><Text fontSize="12px" color="fg.muted" mt="4">{outcome === "no_go" ? "No-go mempertahankan daftar masalah dan bukti pada snapshot keputusan. Ini tidak menyatakan otorisasi operasional RS telah diberikan." : release.purpose === "engineering_rehearsal" ? "Keputusan go hanya berlaku untuk latihan pada cakupan ini. Keputusan tidak mengaktifkan unit atau koneksi mitra." : "Saya telah memeriksa bukti otorisasi RS dan mitra yang diwajibkan untuk cakupan operasional ini. Aktivasi unit tetap mengikuti rencana cutover yang disahkan."}</Text></>}
    <ActionEvidence /><Confirmation>Saya memeriksa cakupan, sumber bukti dan kewenangan yang sesuai untuk tindakan ini. Hasil tercatat dapat ditelusuri pada histori paket.</Confirmation>
    <FormButtons busy={busy} cancel={cancel} label={action.kind === "decision" ? "Simpan keputusan pilot" : action.kind === "review" ? "Simpan penelaahan bukti" : action.kind === "resolve" ? "Simpan penyelesaian masalah" : action.kind === "submit" ? "Ajukan paket untuk reviewer" : action.kind === "revision" ? "Buat draft revisi" : "Simpan catatan pilot"} />
  </fieldset></form></Panel>;
}
