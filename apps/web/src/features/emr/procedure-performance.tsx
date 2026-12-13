"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, HStack, Input, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { jakartaInput, utcInput } from "@/features/billing/shared";
import { TransactionDialog } from "@/features/billing/transaction-dialog";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { apiRequest } from "@/lib/api/client";
import { Confirmation, errorMessage, formValue, SelectField, TextArea, useIdempotency } from "./shared";
import { contextInput, type ClinicalContext, type Order, type Task } from "./types";

type Tariff = { id: string; code: string; name: string; service_code: string; price: string; effective_from: string; effective_until?: string | null; contract_id?: string | null; service_class_id?: string | null };

export function ProcedurePerformance({ context, order, task, changed, dirty }: {
  context: ClinicalContext; order: Order; task: Task; changed: () => Promise<void>; dirty: (value: boolean) => void;
}) {
  const session = useSession(), key = useIdempotency();
  const [open, setOpen] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(""), [at, setAt] = useState("");
  let tariffTime = "";
  try { tariffTime = utcInput(at); } catch { /* A valid time is needed before loading tariffs. */ }
  const tariffs = useDeskRead<{items: Tariff[]}>(open && tariffTime ? `emr/orders/${order.id}/procedure-tariffs?occurred_at=${encodeURIComponent(tariffTime)}` : null);
  if (!["outpatient", "emergency", "inpatient"].includes(context.encounter.encounter_kind) || order.kind !== "procedure" || order.status !== "submitted" || task.status !== "pending" || !session.permissions.includes("emr.order")) return null;
  function close() { if (!busy) { setOpen(false); setError(""); dirty(false); } }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (busy) return;
    const fields = new FormData(event.currentTarget);
    let occurredAt: string;
    try { occurredAt = utcInput(formValue(fields, "occurred_at")); } catch { setError("Isi waktu pelaksanaan WIB."); return; }
    const payload = { ...contextInput(context), order_version: order.version, task_version: task.version,
      tariff_id: formValue(fields, "tariff_id") || null, occurred_at: occurredAt, evidence: formValue(fields, "evidence") };
    setBusy(true); setError("");
    try {
      await apiRequest(`emr/orders/${order.id}/performed`, { method: "POST", body: JSON.stringify({ ...payload, idempotency_key: key(payload) }) }, session.csrf_token);
      setOpen(false); dirty(false); await changed();
    } catch (problem) { setError(errorMessage(problem)); } finally { setBusy(false); }
  }
  return <Box mt="4">
    <Button size="sm" colorPalette="brand" onClick={() => { setAt(jakartaInput()); setOpen(true); setError(""); }}>Catat tindakan terlaksana</Button>
    <TransactionDialog open={open} title="Konfirmasi tindakan terlaksana" close={close}>
      <form onSubmit={save} onChange={() => dirty(true)}>
        <Text fontSize="sm" mb="3">{context.patient.canonical.name} · {context.patient.canonical.mrn}</Text>
        <Text fontSize="sm" mb="4">Tindakan {order.code} · jumlah {order.quantity}</Text>
        <Box mt="4" mb="4"><Field.Root required><Field.Label>Waktu pelaksanaan (WIB)</Field.Label><Input name="occurred_at" type="datetime-local" step="0.001" value={at} onChange={event => setAt(event.currentTarget.value)} required /></Field.Root></Box>
        {tariffs.loading && <Text role="status">Memuat tarif tindakan pada waktu pelaksanaan…</Text>}
        {tariffs.error && <Notice error>{tariffs.error}</Notice>}
        {tariffs.data && <>
          <SelectField name="tariff_id" label="Tarif tindakan (opsional)" emptyLabel="Biaya ditindaklanjuti Billing" options={tariffs.data.items.map(t => ({ value: t.id, label: `${t.code} · ${t.name} · Rp ${t.price} · berlaku ${t.effective_from}${t.effective_until ? ` s.d. ${t.effective_until}` : ""}` }))} />
          <Text fontSize="xs" color="fg.muted" mt="2">Harga tarif adalah harga satuan. Porsi penjamin dihitung sesuai konfigurasi dan kontrak yang berlaku.</Text>
        </>}
        {!tariffs.data?.items.length && !tariffs.loading && <Text fontSize="xs" mt="3">Bila tarif belum tersedia, Billing dapat menindaklanjuti biaya setelah tindakan tercatat.</Text>}
        <Box mt="4"><TextArea name="evidence" label="Bukti pelaksanaan" required minLength={10} maxLength={2000} hint="Catat pelaksanaan dan bukti sesuai prosedur unit." /></Box>
        <Confirmation>Saya memastikan pasien, tindakan dan waktu sesuai pelayanan yang telah dilakukan.</Confirmation>
        {error && <Notice error>{error}</Notice>}
        <HStack><Button type="submit" size="sm" colorPalette="brand" loading={busy}>Simpan pelaksanaan</Button><Button type="button" size="sm" variant="outline" disabled={busy} onClick={close}>Batal</Button></HStack>
      </form>
    </TransactionDialog>
  </Box>;
}
