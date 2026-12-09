"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Datum, errorMessage, Panel, PatientIdentity, readableField, readableValue, sourceLabels, stateLabels, timeLabel } from "./shared";
import type { Correction, Patient } from "./types";

export function CorrectionReview({ correction, patient, onDone }: { correction: Correction; patient: Patient; onDone: () => void | Promise<void> }) {
  const session = useSession();
  const [decision, setDecision] = useState<"approve" | "reject" | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState("");
  const self = correction.proposed_by === session.user.id;
  const stale = patient.version !== correction.base_version;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!decision) return;
    setBusy(true); setError("");
    try {
      const note = String(new FormData(event.currentTarget).get("note") ?? "").trim();
      await apiRequest(`mpi/corrections/${correction.id}/${decision}`, { method: "POST", body: JSON.stringify({ version: correction.version, note }) }, session.csrf_token);
      setDecision(null); await onDone();
    } catch (error) { setError(errorMessage(error)); } finally { setBusy(false); }
  }
  return <Panel title="Tinjau usulan koreksi"><PatientIdentity patient={patient} heading="IDENTITAS PASIEN SAAT INI" /><Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4" my="5"><Datum label="Status usulan" value={stateLabels[correction.status]} /><Datum label="Diajukan" value={timeLabel(correction.created_at)} /><Datum label="Versi pasien dasar / saat ini" value={`${correction.base_version} / ${patient.version}`} /><Datum label="Sumber verifikasi" value={sourceLabels[correction.verification_source] ?? correction.verification_source} /></Grid><Text fontSize="12px" whiteSpace="pre-wrap" mb="3"><strong>Alasan:</strong> {correction.reason}</Text>{correction.evidence_note && <Text fontSize="12px" whiteSpace="pre-wrap" mb="4"><strong>Bukti:</strong> {correction.evidence_note}</Text>}<Box overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Data</Table.ColumnHeader><Table.ColumnHeader>Saat ini</Table.ColumnHeader><Table.ColumnHeader>Usulan</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{Object.entries(correction.patch).map(([key, value]) => <Table.Row key={key}><Table.Cell>{readableField(key)}</Table.Cell><Table.Cell maxW="300px" whiteSpace="pre-wrap" overflowWrap="anywhere">{readableValue(key, patient[key as keyof Patient])}</Table.Cell><Table.Cell maxW="300px" whiteSpace="pre-wrap" overflowWrap="anywhere">{readableValue(key, value, true)}</Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>
    {correction.review_note && <Text fontSize="12px" mt="4">Catatan reviewer: {correction.review_note}</Text>}
    {correction.status === "pending" && stale && <Notice error>Versi pasien sudah berubah. Usulan ini perlu diperiksa ulang; persetujuan akan ditolak jika versi dasarnya tidak sesuai.</Notice>}
    {correction.status === "pending" && self && <Notice>Usulan Anda menunggu review petugas lain.</Notice>}
    {correction.status === "pending" && !self && session.permissions.includes("mpi.review") && <HStack mt="5" flexWrap="wrap"><Button size="sm" colorPalette="brand" disabled={busy || stale} onClick={() => setDecision("approve")}>Tinjau persetujuan koreksi</Button><Button size="sm" variant="outline" disabled={busy} onClick={() => setDecision("reject")}>Tolak usulan</Button></HStack>}
    {decision && <Box key={decision} border="1px solid #dbe3d3" bg="#f5f8ef" p="4" borderRadius="lg" mt="5"><form onSubmit={submit}><Text fontWeight="600" fontSize="13px" mb="4">{decision === "approve" ? "Setujui perubahan yang ditampilkan" : "Tolak usulan koreksi"}</Text><Field.Root required={decision === "reject"}><Field.Label>Catatan review{decision === "approve" ? " (opsional)" : ""}</Field.Label><Textarea name="note" required={decision === "reject"} minLength={decision === "reject" ? 10 : undefined} maxLength={500} rows={3} /></Field.Root><Box as="label" display="flex" gap="3" fontSize="12px" my="4"><input type="checkbox" required disabled={busy} /><span>Saya telah memeriksa identitas pasien, sumber bukti dan dampak perubahan di atas.</span></Box><HStack flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>Konfirmasi {decision === "approve" ? "persetujuan" : "penolakan"}</Button><Button size="sm" variant="ghost" disabled={busy} onClick={() => setDecision(null)}>Batal</Button></HStack></form></Box>}{error && <Notice error>{error}</Notice>}
  </Panel>;
}
