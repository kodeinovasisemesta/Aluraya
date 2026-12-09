"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { PatientSearch } from "./search";
import { Datum, errorMessage, IdentityPair, MergeImpact, Panel, stateLabels, timeLabel } from "./shared";
import type { Impact, Merge, Patient, PatientResult, Recovery } from "./types";

export function MergeProposal({ onDone }: { onDone: (id: string) => void | Promise<void> }) {
  const session = useSession();
  const [source, setSource] = useState<Patient | null>(null), [target, setTarget] = useState<Patient | null>(null), [picking, setPicking] = useState<"source" | "target" | null>(null);
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!source || !target) return;
    if (source.id === target.id) { setError("Pasien sumber dan tujuan harus berbeda."); return; }
    const data = new FormData(event.currentTarget); setBusy(true); setError("");
    try {
      const result = await apiRequest<{ item: Merge }>("mpi/merges", { method: "POST", body: JSON.stringify({ source_id: source.id, target_id: target.id, source_version: source.version, target_version: target.version, reason: String(data.get("reason") ?? "").trim(), evidence: String(data.get("evidence") ?? "").trim() }) }, session.csrf_token);
      await onDone(result.item.id);
    } catch (error) { setError(errorMessage(error)); } finally { setBusy(false); }
  }
  return <>
    <Panel title="Ajukan penggabungan identitas"><Text fontSize="12px" color="fg.muted" mb="4">Pilih dua catatan secara terpisah. Sumber menjadi alias; tujuan menjadi identitas kanonis. Petugas lain memeriksa usulan sebelum perubahan diterapkan.</Text><HStack flexWrap="wrap" mb="5"><Button size="sm" variant="outline" disabled={busy} onClick={() => setPicking("source")}>{source ? "Ganti sumber" : "Pilih pasien sumber"}</Button><Button size="sm" variant="outline" disabled={busy} onClick={() => setPicking("target")}>{target ? "Ganti tujuan" : "Pilih pasien tujuan"}</Button></HStack>{source && target ? <IdentityPair source={source} target={target} /> : <Text fontSize="12px" mb="4">Sumber: {source ? `${source.name} · ${source.mrn}` : "belum dipilih"}<br />Tujuan: {target ? `${target.name} · ${target.mrn}` : "belum dipilih"}</Text>}
      {source && target && <form onSubmit={submit}><Field.Root required mb="4"><Field.Label>Alasan penggabungan</Field.Label><Textarea name="reason" required minLength={10} maxLength={2000} rows={3} /></Field.Root><Field.Root required><Field.Label>Bukti bahwa kedua catatan adalah orang yang sama</Field.Label><Textarea name="evidence" required minLength={10} maxLength={4000} rows={4} /><Field.HelperText>Catat hasil pencocokan pengenal serta sumber / referensi pemeriksaan.</Field.HelperText></Field.Root><Box as="label" display="flex" gap="3" fontSize="12px" my="5"><input type="checkbox" required disabled={busy} /><span>Saya telah memeriksa sedikitnya dua pengenal kedua catatan dan arah sumber → tujuan.</span></Box><Button type="submit" size="sm" colorPalette="brand" loading={busy} disabled={source.id === target.id}>Ajukan untuk review</Button></form>}{error && <Notice error>{error}</Notice>}
    </Panel>
    {picking && <PatientSearch key={picking} title={picking === "source" ? "Pilih SUMBER — catatan yang menjadi alias" : "Pilih TUJUAN — identitas kanonis"} selectLabel={picking === "source" ? "Pilih sebagai sumber" : "Pilih sebagai tujuan"} onSelect={patient => { if (patient.id === (picking === "source" ? target?.id : source?.id)) { setError("Pasien sumber dan tujuan harus berbeda."); return; } if (picking === "source") setSource(patient); else setTarget(patient); setError(""); setPicking(null); }} />}
  </>;
}

function CurrentIdentityFacts({ pair, sourceVersion, targetVersion }: { pair: { source: Patient; target: Patient } | null; sourceVersion: number; targetVersion: number }) {
  return <Box bg="#f5f7f0" border="1px solid #e0e6d8" borderRadius="lg" p="4" mb="4"><Text fontWeight="600" fontSize="12px" mb="3">Pemeriksaan identitas terbaru</Text>{pair ? <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4"><Box><Datum label="Sumber saat ini" value={`${pair.source.name} · MRN ${pair.source.mrn}`} /><Text fontSize="12px" mt="2">Versi {pair.source.version} (saat pengajuan {sourceVersion}) · {stateLabels[pair.source.status]}</Text></Box><Box><Datum label="Tujuan saat ini" value={`${pair.target.name} · MRN ${pair.target.mrn}`} /><Text fontSize="12px" mt="2">Versi {pair.target.version} (saat pengajuan {targetVersion}) · {stateLabels[pair.target.status]}</Text></Box></Grid> : <Text fontSize="12px" color="fg.muted">Persetujuan menunggu pemeriksaan versi dan status kedua identitas.</Text>}</Box>;
}

function Decision({ path, version, title, onDone, approvalBlocked }: { path: string; version: number; title: string; onDone: () => void | Promise<void>; approvalBlocked?: string }) {
  const session = useSession();
  const [decision, setDecision] = useState<"approve" | "reject" | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState("");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!decision) return;
    if (decision === "approve" && approvalBlocked) { setError(approvalBlocked); return; }
    setBusy(true); setError("");
    try {
      await apiRequest(`${path}/${decision}`, { method: "POST", body: JSON.stringify({ version, decision_note: String(new FormData(event.currentTarget).get("decision_note") ?? "").trim() }) }, session.csrf_token);
      setDecision(null); await onDone();
    } catch (error) { setError(errorMessage(error)); } finally { setBusy(false); }
  }
  return <Box mt="5"><HStack flexWrap="wrap"><Button size="sm" colorPalette="brand" disabled={busy || !!approvalBlocked} onClick={() => setDecision("approve")}>Tinjau persetujuan {title}</Button><Button size="sm" variant="outline" disabled={busy} onClick={() => setDecision("reject")}>Tolak usulan</Button></HStack>{decision && <Box key={decision} mt="5" p="4" borderRadius="lg" bg="#eef3e8"><form onSubmit={submit}><Text fontWeight="600" mb="3">Konfirmasi {decision === "approve" ? "persetujuan" : "penolakan"} {title}</Text><Field.Root required={decision === "reject"}><Field.Label>Catatan reviewer{decision === "approve" ? " (opsional)" : ""}</Field.Label><Textarea name="decision_note" required={decision === "reject"} minLength={decision === "reject" ? 10 : undefined} maxLength={1000} rows={3} /></Field.Root><Box as="label" display="flex" gap="3" fontSize="12px" my="4"><input type="checkbox" required disabled={busy} /><span>Saya telah memeriksa kedua identitas, bukti, versi dan dampak yang ditampilkan.</span></Box><HStack flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy} disabled={decision === "approve" && !!approvalBlocked}>Konfirmasi keputusan</Button><Button size="sm" variant="ghost" disabled={busy} onClick={() => setDecision(null)}>Batal</Button></HStack></form></Box>}{error && <Notice error>{error}</Notice>}</Box>;
}

function RecoveryProposal({ merge, onDone }: { merge: Merge; onDone: () => void | Promise<void> }) {
  const session = useSession();
  const [pair, setPair] = useState<{ source: Patient; target: Patient } | null>(null), [open, setOpen] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState("");
  async function inspect() {
    setBusy(true); setError("");
    try {
      const [source, target] = await Promise.all([apiRequest<PatientResult>(`mpi/patients/${merge.source_id}`), apiRequest<PatientResult>(`mpi/patients/${merge.target_id}`)]);
      setPair({ source: source.patient, target: target.patient }); setOpen(true);
    } catch (error) { setError(errorMessage(error)); } finally { setBusy(false); }
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!pair) return;
    setBusy(true); setError(""); const data = new FormData(event.currentTarget);
    try {
      await apiRequest(`mpi/merges/${merge.id}/recoveries`, { method: "POST", body: JSON.stringify({ source_version: pair.source.version, target_version: pair.target.version, reason: String(data.get("reason") ?? "").trim(), evidence: String(data.get("evidence") ?? "").trim() }) }, session.csrf_token);
      setOpen(false); await onDone();
    } catch (error) { setError(errorMessage(error)); } finally { setBusy(false); }
  }
  return <Box mt="5"><Button size="sm" variant="outline" loading={busy} onClick={inspect}>Periksa usulan pemulihan merge ini</Button>{open && pair && <Box mt="5"><Text fontWeight="600" mb="3">Identitas saat ini sebelum pemulihan</Text><IdentityPair source={pair.source} target={pair.target} sourceLabel="SUMBER — status saat ini" targetLabel="TUJUAN — status saat ini" /><Notice>Pemulihan memerlukan alasan, bukti dan persetujuan petugas lain. Sistem memeriksa perubahan lanjutan sebelum pemulihan disetujui.</Notice><form onSubmit={submit}><Field.Root required mb="4"><Field.Label>Alasan pemulihan</Field.Label><Textarea name="reason" required minLength={10} maxLength={2000} rows={3} /></Field.Root><Field.Root required><Field.Label>Bukti kesalahan penggabungan</Field.Label><Textarea name="evidence" required minLength={10} maxLength={4000} rows={3} /></Field.Root><Box as="label" display="flex" gap="3" fontSize="12px" my="4"><input type="checkbox" required disabled={busy} /><span>Saya telah memeriksa identitas dan riwayat penggabungan yang akan dipulihkan.</span></Box><HStack flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>Ajukan pemulihan ke reviewer</Button><Button size="sm" variant="ghost" disabled={busy} onClick={() => setOpen(false)}>Batal</Button></HStack></form></Box>}{error && <Notice error>{error}</Notice>}</Box>;
}

export function MergeReview({ mergeID, onDone }: { mergeID: string; onDone: () => void | Promise<void> }) {
  const session = useSession();
  const [merge, setMerge] = useState<Merge | null>(null), [impact, setImpact] = useState<Impact | undefined>(), [error, setError] = useState("");
  const [current, setCurrent] = useState<{ source: Patient; target: Patient } | null>(null), [factsLoading, setFactsLoading] = useState(true), [factsError, setFactsError] = useState(""), [reload, setReload] = useState(0);
  useEffect(() => {
    let active = true;
    void apiRequest<{ item: Merge; impact: Impact }>(`mpi/merges/${mergeID}`).then(async data => {
      if (!active) return;
      setMerge(data.item); setImpact(data.impact); setError("");
      if (data.item.status !== "proposed") { setFactsLoading(false); return; }
      try {
        const [source, target] = await Promise.all([apiRequest<PatientResult>(`mpi/patients/${data.item.source_id}`), apiRequest<PatientResult>(`mpi/patients/${data.item.target_id}`)]);
        if (active) { setCurrent({ source: source.patient, target: target.patient }); setFactsError(""); }
      } catch (error) { if (active) setFactsError(errorMessage(error)); }
      finally { if (active) setFactsLoading(false); }
    }).catch(error => { if (active) { setError(errorMessage(error)); setFactsError(errorMessage(error)); setFactsLoading(false); } });
    return () => { active = false; };
  }, [mergeID, reload]);
  if (!merge) return <Notice error={!!error}>{error || "Memuat usulan penggabungan…"}</Notice>;
  const self = merge.proposed_by === session.user.id;
  const stale = current !== null && (current.source.version !== merge.source_version || current.target.version !== merge.target_version || current.source.status !== "active" || current.target.status !== "active");
  const approvalBlocked = factsLoading ? "Identitas terbaru sedang diperiksa." : factsError || !current ? "Identitas terbaru belum dapat diperiksa. Muat ulang sebelum menyetujui." : stale ? "Versi atau status identitas telah berubah sejak pengajuan. Tolak usulan ini dan ajukan kembali berdasarkan data terbaru." : undefined;
  return <Panel title="Tinjauan penggabungan"><Text fontSize="12px" color="fg.muted" mb="4">{stateLabels[merge.status]} · {timeLabel(merge.created_at)} · versi usulan {merge.version}</Text><IdentityPair source={merge.source_before} target={merge.target_before} sourceLabel="SUMBER — saat pengajuan (menjadi alias)" targetLabel="TUJUAN — saat pengajuan (kanonis)" />{merge.status === "proposed" && <><CurrentIdentityFacts pair={current} sourceVersion={merge.source_version} targetVersion={merge.target_version} />{approvalBlocked && <Notice error={!factsLoading}>{approvalBlocked}</Notice>}<Button size="xs" variant="outline" mb="4" loading={factsLoading} onClick={() => { setCurrent(null); setFactsError(""); setFactsLoading(true); setReload(v => v + 1); }}>Muat ulang identitas terbaru</Button></>}<MergeImpact impact={impact} /><Datum label="Alasan" value={merge.reason} /><Box mt="4"><Datum label="Bukti yang diperiksa" value={merge.evidence} /></Box>{merge.decision_note && <Box mt="4"><Datum label="Catatan reviewer" value={merge.decision_note} /></Box>}{merge.status === "proposed" && (self ? <Notice>Usulan Anda menunggu reviewer lain.</Notice> : session.permissions.includes("mpi.merge") && <Decision path={`mpi/merges/${merge.id}`} version={merge.version} title="penggabungan" onDone={onDone} approvalBlocked={approvalBlocked} />)}{merge.status === "approved" && session.permissions.includes("mpi.recover") && <RecoveryProposal merge={merge} onDone={onDone} />}{error && <Notice error>{error}</Notice>}</Panel>;
}

export function RecoveryReview({ recoveryID, onDone }: { recoveryID: string; onDone: () => void | Promise<void> }) {
  const session = useSession();
  const [recovery, setRecovery] = useState<Recovery | null>(null), [merge, setMerge] = useState<Merge | null>(null), [pair, setPair] = useState<{ source: Patient; target: Patient } | null>(null), [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    void (async () => {
      try {
        const data = await apiRequest<{ item: Recovery }>(`mpi/recoveries/${recoveryID}`);
        const [original, source, target] = await Promise.all([apiRequest<{ item: Merge }>(`mpi/merges/${data.item.merge_id}`), apiRequest<PatientResult>(`mpi/patients/${data.item.source_id}`), apiRequest<PatientResult>(`mpi/patients/${data.item.target_id}`)]);
        if (active) { setRecovery(data.item); setMerge(original.item); setPair({ source: source.patient, target: target.patient }); }
      } catch (error) { if (active) setError(errorMessage(error)); }
    })(); return () => { active = false; };
  }, [recoveryID]);
  if (!recovery || !merge || !pair) return <Notice error={!!error}>{error || "Memuat bukti pemulihan…"}</Notice>;
  const self = recovery.proposed_by === session.user.id;
  const stale = pair.source.version !== recovery.source_version || pair.target.version !== recovery.target_version || pair.source.status !== "merged" || pair.source.merged_into !== recovery.target_id || pair.target.status !== "active";
  const approvalBlocked = stale ? "Versi atau status identitas telah berubah sejak usulan pemulihan. Tolak usulan ini dan periksa kembali riwayat terbaru." : undefined;
  return <Panel title="Tinjauan pemulihan identitas"><Text fontSize="12px" color="fg.muted" mb="4">{stateLabels[recovery.status]} · {timeLabel(recovery.created_at)} · versi usulan {recovery.version}</Text><Text fontWeight="600" fontSize="13px" mb="3">Identitas saat ini</Text><IdentityPair source={pair.source} target={pair.target} sourceLabel="SUMBER — status saat ini" targetLabel="TUJUAN — status saat ini" /><CurrentIdentityFacts pair={pair} sourceVersion={recovery.source_version} targetVersion={recovery.target_version} />{recovery.status === "proposed" && approvalBlocked && <Notice error>{approvalBlocked}</Notice>}<Text fontWeight="600" fontSize="13px" mb="3">Snapshot sebelum penggabungan</Text><IdentityPair source={merge.source_before} target={merge.target_before} sourceLabel="SUMBER — sebelum penggabungan" targetLabel="TUJUAN — sebelum penggabungan" /><Notice>Usulan memulihkan proyeksi identitas sebelum penggabungan. ID, MRN dan riwayat keputusan tetap dapat ditelusuri; sistem memeriksa versi serta perubahan lanjutan sebelum menyetujui.</Notice><Datum label="Alasan pemulihan" value={recovery.reason} /><Box mt="4"><Datum label="Bukti" value={recovery.evidence} /></Box>{recovery.decision_note && <Box mt="4"><Datum label="Catatan reviewer" value={recovery.decision_note} /></Box>}{recovery.status === "proposed" && (self ? <Notice>Usulan pemulihan Anda menunggu reviewer lain.</Notice> : session.permissions.includes("mpi.recover") && <Decision path={`mpi/recoveries/${recovery.id}`} version={recovery.version} title="pemulihan" onDone={onDone} approvalBlocked={approvalBlocked} />)}{error && <Notice error>{error}</Notice>}</Panel>;
}
