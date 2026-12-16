"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { TransactionDialog } from "@/features/billing/transaction-dialog";
import { useDeskRead } from "./desk-read";
import { Confirmation, errorMessage, formValue, Panel, SelectField, timeLabel, useIdempotency } from "./shared";
import { TextArea } from "@/features/emr/shared";
import { ConditionPublication } from "@/features/emr/condition-publication";
import { EncounterFinishPublication } from "@/features/emr/encounter-finish-publication";
import { apiRequest } from "@/lib/api/client";
import type { ClinicalContext } from "@/features/emr/types";

type Document = { id: string; title: string; kind: string; status: string; version: number; finalized_at?: string };
type Order = { id: string; kind: string; code: string; status: string; version: number };
type Task = { id: string; order_id: string; status: string };
type Critical = { id: string; order_id: string; status: string; summary: string; occurred_at: string };
type Completion = { document_id: string; completed_at: string; responsible_user_id: string; followup_instructions: string; reviewed_snapshot: {
  results: { id: string }[]; documents: { id: string; version: number }[]; orders: { id: string; version: number }[];
} };
type DiagnosticResult = { id: string; order_id: string; source_revision: number; received_at: string };
const stateLabels: Record<string, string> = {
  draft: "Draf", submitted: "Dikirim", pending: "Menunggu", accepted: "Diterima",
  started: "Dalam proses", completed: "Selesai", cancelled: "Dibatalkan",
  received: "Menunggu tindak lanjut", acknowledged: "Sudah diterima", escalated: "Dieskalasi",
};
const statusLabel = (status: string) => stateLabels[status] ?? status;

type Review = { context: ClinicalContext; sources: { documents: Document[]; orders: Order[]; tasks: Task[]; critical: Critical[]; results: DiagnosticResult[] }; review_hash: string; completion: Completion | null };

export function ClinicalCompletion({ encounterID }: { encounterID: string }) {
  const session = useSession();
  const review = useDeskRead<Review>(`emr/encounters/${encounterID}/completion`);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const key = useIdempotency();
  const current = review.data;
  const pending = current?.sources.tasks.filter(task => !["completed", "cancelled"].includes(task.status)) ?? [];
  const drafts = current?.sources.orders.filter(order => order.status === "draft") ?? [];
  const critical = current?.sources.critical.filter(item => ["received", "escalated"].includes(item.status)) ?? [];
  const reviewedResults = new Set(current?.completion?.reviewed_snapshot.results.map(result => result.id) ?? []);
  const lateResults = current?.completion ? current.sources.results.filter(result => !reviewedResults.has(result.id)) : [];
  const reviewedDocumentVersions = new Map(current?.completion?.reviewed_snapshot.documents.map(item => [item.id, item.version]) ?? []);
  const reviewedOrderVersions = new Map(current?.completion?.reviewed_snapshot.orders.map(item => [item.id, item.version]) ?? []);
  const changedDocuments = current?.completion ? current.sources.documents.filter(item => reviewedDocumentVersions.get(item.id) !== item.version) : [];
  const changedOrders = current?.completion ? current.sources.orders.filter(item => reviewedOrderVersions.get(item.id) !== item.version) : [];
  const needFollowup = pending.length + drafts.length + critical.length > 0;
  const finalDocs = current?.sources.documents.filter(doc => doc.status === "final") ?? [];

  async function complete(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!current || busy) return;
    const data = new FormData(event.currentTarget);
    const body = {
      encounter_id: encounterID,
      patient_id: current.context.patient.canonical.id,
      patient_version: current.context.patient.canonical.version,
      encounter_version: current.context.encounter.version,
      identity_confirmed: true,
      review_hash: current.review_hash,
      document_id: formValue(data, "document_id"),
      followup_instructions: formValue(data, "followup_instructions"),
      responsible_confirmed: true,
    };
    setBusy(true); setError("");
    try {
      await apiRequest(`emr/encounters/${encounterID}/completion`, { method: "POST", body: JSON.stringify({ ...body, idempotency_key: key(body) }) }, session.csrf_token);
      setOpen(false); review.reload();
    } catch (problem) { setError(errorMessage(problem)); } finally { setBusy(false); }
  }

  return <Panel title="Tinjau akhir kunjungan">
    {review.loading && <Text role="status" fontSize="sm">Memuat dokumen dan pekerjaan kunjungan…</Text>}
    {review.error && <Notice error>{review.error}</Notice>}
    {current && <>
      {current.completion ? <Box>
        <Text fontWeight="600">Selesai klinis · {timeLabel(current.completion.completed_at)}</Text>
        <Text fontSize="sm" mt="2">Penanggung jawab tindak lanjut adalah dokter yang menyelesaikan kunjungan.</Text>
        {current.completion.followup_instructions && <Text fontSize="sm" mt="2">Tindak lanjut · {current.completion.followup_instructions}</Text>}
        <Text color="fg.muted" fontSize="xs" mt="3">Tinjauan akhir tersimpan sebagai riwayat. Dokumen final tetap terkunci, sementara addendum, hasil dan tindak lanjut dapat dicatat kemudian.</Text>
      </Box> : <Text fontSize="sm">Tinjau dokumen final, order, hasil kritis dan tindak lanjut sebelum menyelesaikan pelayanan klinis.</Text>}
      <HStack gap="5" flexWrap="wrap" my="4">
        <Text fontSize="sm">Dokumen final {finalDocs.length}</Text>
        <Text fontSize="sm">Pekerjaan berjalan {pending.length}</Text>
        <Text fontSize="sm">Order draf {drafts.length}</Text>
        <Text fontSize="sm">Hasil kritis menunggu {critical.length}</Text>
      </HStack>
      {lateResults.length > 0 && <Notice>Ada {lateResults.length} hasil atau revisi hasil setelah kunjungan diselesaikan. Tinjau pada tab Hasil penunjang.</Notice>}
      {changedDocuments.length + changedOrders.length > 0 && <Notice>Dokumen atau order telah berubah setelah tinjauan akhir. Tinjau perubahan pada RME dan pekerjaan yang masih berjalan.</Notice>}
      {current.sources.orders.length > 0 && <Box mb="4">
        <Text fontWeight="600" fontSize="sm">Order dan status terbaru</Text>
        {current.sources.orders.map(order => {
          const task = current.sources.tasks.find(item => item.order_id === order.id);
          return <Text key={order.id} fontSize="sm" mt="1">{order.kind} · {order.code} · {statusLabel(order.status)}{task ? ` · ${statusLabel(task.status)}` : ""}</Text>;
        })}
      </Box>}
      {current.sources.critical.length > 0 && <Box mb="4">
        <Text fontWeight="600" fontSize="sm">Hasil kritis</Text>
        {current.sources.critical.map(item => {
          const order = current.sources.orders.find(row => row.id === item.order_id);
          return <Text key={item.id} fontSize="sm" mt="1">{order?.kind ?? "Order"} · {order?.code ?? item.order_id} · {item.summary} · {statusLabel(item.status)} · {timeLabel(item.occurred_at)}</Text>;
        })}
      </Box>}
      <HStack gap="3" flexWrap="wrap">
        <Button size="sm" variant="outline" onClick={() => { setError(""); review.reload(); }}>Muat ulang tinjauan</Button>
        {!current.completion && session.permissions.includes("emr.finalize") && <Button size="sm" colorPalette="brand" disabled={finalDocs.length === 0} onClick={() => setOpen(true)}>Tinjau dan selesaikan kunjungan</Button>}
      </HStack>
      {!current.completion && finalDocs.length === 0 && <Text mt="3" color="fg.muted" fontSize="xs">Finalkan dokumen klinis untuk memilih bukti penyelesaian.</Text>}
      {current.completion && <ConditionPublication key={`${encounterID}:${current.completion.document_id}:${current.context.patient.canonical.version}`}
        context={current.context} documentID={current.completion.document_id}
        documentTitle={finalDocs.find(doc => doc.id === current.completion?.document_id)?.title}
      />}
      {current.completion && <EncounterFinishPublication key={`${encounterID}:${current.completion.document_id}:${current.context.patient.canonical.version}`}
        context={current.context} documentTitle={finalDocs.find(doc => doc.id === current.completion?.document_id)?.title} />}
      <TransactionDialog open={open} title="Konfirmasi selesai klinis" close={() => { if (!busy) setOpen(false); }}>
        <form onSubmit={complete}>
          <Text fontSize="sm" mb="4">{current.context.patient.canonical.name} · {current.context.patient.canonical.mrn}</Text>
          {needFollowup && <Box mb="4" p="3" bg="#FEF3E2" borderRadius="md">
            <Text fontWeight="600" fontSize="sm">Pekerjaan yang memerlukan tindak lanjut</Text>
            {current.sources.orders.filter(order => drafts.some(draft => draft.id === order.id) || pending.some(task => task.order_id === order.id)).map(order => {
              const task = pending.find(item => item.order_id === order.id);
              return <Text key={order.id} fontSize="sm" mt="1">{order.kind} · {order.code} · {statusLabel(task?.status ?? order.status)}</Text>;
            })}
            {critical.map(item => {
              const order = current.sources.orders.find(row => row.id === item.order_id);
              return <Text key={item.id} fontSize="sm" mt="1">Hasil kritis · {order?.code ?? item.order_id} · {item.summary} · {timeLabel(item.occurred_at)}</Text>;
            })}
          </Box>}
          <SelectField name="document_id" label="Dokumen klinis final" required options={finalDocs.map(doc => ({ value: doc.id, label: `${doc.title} · ${timeLabel(doc.finalized_at)}` }))} />
          <Box mt="4"><TextArea name="followup_instructions" label="Rencana tindak lanjut" required={needFollowup} minLength={needFollowup ? 10 : undefined} maxLength={4000} hint={needFollowup ? "Masih ada pekerjaan tertunda. Catat cara dan waktu tindak lanjut." : "Isi bila ada instruksi tindak lanjut."} /></Box>
          <Confirmation>Saya telah meninjau dokumen dan pekerjaan kunjungan ini, serta bertanggung jawab atas tindak lanjut yang masih diperlukan.</Confirmation>
          {error && <Notice error>{error}</Notice>}
          <HStack><Button type="submit" colorPalette="brand" loading={busy}>Konfirmasi selesai klinis</Button><Button type="button" variant="outline" disabled={busy} onClick={() => setOpen(false)}>Batal</Button></HStack>
        </form>
      </TransactionDialog>
    </>}
  </Panel>;
}
