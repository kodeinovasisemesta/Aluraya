"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, HStack, Input, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { jakartaInput, utcInput } from "@/features/billing/shared";
import { TransactionDialog } from "@/features/billing/transaction-dialog";
import { formatIDR } from "@/features/revenue/decimal";
import { automaticTariff, procedureTariffInput, type ProcedureTariffs } from "./procedure-tariff";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { apiRequest } from "@/lib/api/client";
import { Confirmation, errorMessage, formValue, SelectField, TextArea, useIdempotency } from "./shared";
import { contextInput, type ClinicalContext, type Order, type Task } from "./types";

export function ProcedurePerformance({ context, order, task, changed, dirty }: {
  context: ClinicalContext; order: Order; task: Task; changed: () => Promise<void>; dirty: (value: boolean) => void;
}) {
  const session = useSession(), key = useIdempotency();
  const [open, setOpen] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(""), [at, setAt] = useState("");
  const [choice, setChoice] = useState<string>();
  let tariffTime = "";
  try { tariffTime = utcInput(at); } catch { /* A valid time is needed before loading tariffs. */ }
  const tariffs = useDeskRead<ProcedureTariffs>(open && tariffTime ? `emr/orders/${order.id}/procedure-tariffs?occurred_at=${encodeURIComponent(tariffTime)}` : null);
  const coverage = tariffs.data?.coverage;
  const preview = automaticTariff(context.encounter.encounter_kind, tariffs.data);
  const selected = choice ?? preview?.tariff_id ?? "";
  const usingPreview = preview && selected === preview.tariff_id;
  if (!["outpatient", "emergency", "inpatient"].includes(context.encounter.encounter_kind) || order.kind !== "procedure" || order.status !== "submitted" || task.status !== "pending" || !session.permissions.includes("emr.order")) return null;
  function close() { if (!busy) { setOpen(false); setError(""); dirty(false); } }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (busy || tariffs.loading) return;
    const fields = new FormData(event.currentTarget);
    let occurredAt: string;
    try { occurredAt = utcInput(formValue(fields, "occurred_at")); } catch { setError("Isi waktu pelaksanaan WIB."); return; }
    if (occurredAt !== tariffTime || formValue(fields, "tariff_id") !== selected) {
      setError("Periksa kembali waktu pelaksanaan dan pilihan tarif."); return;
    }
    const payload = { ...contextInput(context), order_version: order.version, task_version: task.version,
      ...procedureTariffInput(selected, preview), occurred_at: occurredAt, evidence: formValue(fields, "evidence") };
    setBusy(true); setError("");
    try {
      await apiRequest(`emr/orders/${order.id}/performed`, { method: "POST", body: JSON.stringify({ ...payload, idempotency_key: key(payload) }) }, session.csrf_token);
      setOpen(false); dirty(false); await changed();
    } catch (problem) { setError(errorMessage(problem)); } finally { setBusy(false); }
  }
  return <Box mt="4">
    <Button size="sm" colorPalette="brand" onClick={() => { setAt(jakartaInput()); setChoice(undefined); setOpen(true); setError(""); }}>Catat tindakan terlaksana</Button>
    <TransactionDialog open={open} title="Konfirmasi tindakan terlaksana" close={close}>
      <form onSubmit={save} onChange={() => dirty(true)}>
        <Text fontSize="sm" mb="3">{context.patient.canonical.name} · {context.patient.canonical.mrn}</Text>
        <Text fontSize="sm" mb="4">Tindakan {order.code} · jumlah {order.quantity}</Text>
        <Box mt="4" mb="4"><Field.Root required><Field.Label>Waktu pelaksanaan (WIB)</Field.Label><Input name="occurred_at" type="datetime-local" step="0.001" value={at} disabled={busy} onChange={event => { setChoice(undefined); setAt(event.currentTarget.value); }} required /></Field.Root></Box>
        {tariffs.loading && <Text role="status">Memuat tarif tindakan pada waktu pelaksanaan…</Text>}
        {tariffs.error && <Notice error>{tariffs.error}</Notice>}
        {tariffs.data && <>
          {coverage && <Text fontSize="sm" mb="2">
            {coverage.pricing_status === "self_pay" ? "Umum" : coverage.guarantor_name || "Penjamin belum ditetapkan"}
            {coverage.contract_name && " · " + coverage.contract_name}
            {" · Kelas saat tindakan " + (coverage.service_class_name || coverage.service_class_id || "belum ditentukan")}
          </Text>}
          {coverage && ["pending_contract", "not_selected"].includes(coverage.pricing_status) &&
            <Text fontSize="sm" mb="2">Catat tindakan tanpa tarif. Penagihan menunggu konfirmasi cara bayar.</Text>}
          <SelectField key={tariffTime} initial={preview?.tariff_id} onChange={setChoice} disabled={busy} name="tariff_id" label="Tarif tindakan (opsional)" emptyLabel="Biaya ditindaklanjuti Billing" options={tariffs.data.items.map(t => ({ value: t.id, label: `${t.code} · ${t.name} · ${formatIDR(t.price)} · berlaku ${t.effective_from}${t.effective_until ? ` s.d. ${t.effective_until}` : ""}` }))} />
          {usingPreview ? <Box role="status" bg="brand.50" borderRadius="md" p="3" mt="3" fontSize="sm" fontVariantNumeric="tabular-nums">
            <Text fontWeight="600" color="brand.800">Tarif dipilih otomatis · {formatIDR(preview.net_amount)}</Text>
            <Text mt="1">Pasien {formatIDR(preview.patient_amount)} · Penjamin {formatIDR(preview.payer_amount)}</Text>
            <Text mt="2" fontSize="xs">Satu tarif sesuai waktu, kelas dan cara bayar. Pilih “Biaya ditindaklanjuti Billing” untuk menunda penagihan.</Text>
          </Box> : tariffs.data.items.length > 0 && <Text fontSize="xs" color="fg.muted" mt="2">
            {tariffs.data.items.length > 1 && "Ada beberapa tarif yang sesuai. Pilih tarif secara manual atau teruskan ke Billing. "}
            Harga yang ditampilkan adalah harga satuan.
          </Text>}
        </>}
        {!tariffs.data?.items.length && !tariffs.loading && <Text fontSize="xs" mt="3">Bila tarif belum tersedia, Billing dapat menindaklanjuti biaya setelah tindakan tercatat.</Text>}
        <Box mt="4"><TextArea name="evidence" label="Bukti pelaksanaan" required minLength={10} maxLength={2000} hint="Catat pelaksanaan dan bukti sesuai prosedur unit." /></Box>
        {!tariffs.loading && <Confirmation key={[tariffTime, selected, preview?.token].join(":")}>
          Saya sudah memeriksa pasien, tindakan dan waktu pelaksanaan. {selected
            ? "Saya mengonfirmasi biaya sesuai tarif yang dipilih."
            : "Biaya akan ditindaklanjuti oleh Billing."}
        </Confirmation>}
        {(error || tariffs.error) && tariffTime && <Button size="xs" variant="outline" disabled={busy || tariffs.loading}
          onClick={() => { setError(""); setChoice(undefined); tariffs.reload(); }} type="button">Periksa ulang tarif</Button>}
        {error && <Notice error>{error}</Notice>}
        <HStack><Button type="submit" size="sm" colorPalette="brand" loading={busy} disabled={tariffs.loading}>Simpan pelaksanaan</Button><Button type="button" size="sm" variant="outline" disabled={busy} onClick={close}>Batal</Button></HStack>
      </form>
    </TransactionDialog>
  </Box>;
}
