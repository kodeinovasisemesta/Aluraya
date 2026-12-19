"use client";

import { useState } from "react";
import { Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { Datum, Details, Feedback, Panel, timeLabel, useDetail, useMutation, useWorkspaceNavigation, utcInput } from "@/features/billing/shared";
import { CareCard, careBase, CareForm, type CareField } from "./shared";
import { contextInput, type CareContext } from "./types";
import { chargeLabel, needsTariffChoice, priceHint, quantityValid, rupiah, type NursingProcedure, type NursingProcedures } from "./nursing-procedure-rules";

// Procedures a nurse on shift performs on an IGD or inpatient patient. The list
// holds only the codes RS has granted the nurse on this unit; the price comes
// from the tariff master. A saved row is never edited: it is cancelled with a reason.
export function NursingProcedureWorkspace({ context, revision, changed }: { context: CareContext; revision: number; changed: () => void }) {
  const canWrite = useSession().permissions.includes("care.write");
  const navigation = useWorkspaceNavigation(), [action, setAction] = useState<{ kind: "create" } | { kind: "cancel"; item: NursingProcedure } | null>(null), [code, setCode] = useState("");
  const data = useDetail<NursingProcedures>(`${careBase}/encounters/${context.encounter.id}/nursing-procedures`, revision), command = useMutation(() => { setAction(null); setCode(""); changed(); });
  const options = data.data?.options ?? [], option = options.find(row => row.code === code);
  const fields: CareField[] = [
    { name: "code", label: "Tindakan sesuai kewenangan Anda", type: "select", options: options.map(row => ({ value: row.code, label: `${row.name} (${row.code})` })) },
    ...(needsTariffChoice(option) ? [{ name: "tariff_id", label: "Tarif yang berlaku", type: "select" as const, options: option!.tariffs.map(row => ({ value: row.id, label: `${row.name} · ${rupiah(row.price)}` })) }] : []),
    { name: "quantity", label: "Jumlah", initial: "1", maxLength: 8, hint: "Angka lebih dari 0 sampai 100, misalnya 1 atau 2." },
    { name: "occurred_at", label: "Waktu tindakan (WIB)", type: "datetime-local" },
    { name: "late_reason", label: "Alasan pencatatan terlambat", required: false, maxLength: 1000, hint: "Diisi bila tindakan dicatat lebih dari 15 menit setelah dilakukan." },
    { name: "note", label: "Catatan tambahan", type: "narrative", required: false, maxLength: 1000 },
  ];
  async function record(values: Record<string, string>) {
    if (!quantityValid(values.quantity)) throw new Error("Jumlah harus lebih dari 0 sampai 100, paling banyak 4 angka desimal.");
    await command.run(`${careBase}/encounters/${context.encounter.id}/nursing-procedures`, { ...contextInput(context), reason: values.reason, evidence_ref: values.evidence_ref, code: values.code, quantity: values.quantity, occurred_at: utcInput(values.occurred_at), late_reason: values.late_reason, note: values.note, tariff_id: values.tariff_id || null }, "Tindakan dicatat. Biaya mengikuti tarif RS bila tersedia.");
  }
  async function cancel(item: NursingProcedure, values: Record<string, string>) {
    await command.run(`${careBase}/nursing-procedures/${item.id}/cancel`, { ...contextInput(context), version: item.version, reason: values.reason, evidence_ref: values.evidence_ref }, item.charge_id ? "Tindakan dibatalkan dan biayanya ditarik." : "Tindakan dibatalkan.");
  }
  const open = (next: typeof action) => { if (navigation.canLeave()) { navigation.clearDirty(); setCode(""); setAction(next); } };
  const close = () => { navigation.clearDirty(); setCode(""); setAction(null); };
  return <>
    <Panel title="Tindakan keperawatan">
      <Text fontSize="12px" color="fg.muted" mb="4">Pilihan tindakan hanya berisi kode yang menjadi kewenangan Anda di unit ini. Biaya diambil dari master tarif RS; tindakan tanpa tarif tetap tercatat untuk ditindaklanjuti billing.</Text>
      <Feedback error={data.error || command.error} message={command.message} />
      {data.loading && <Text fontSize="12px">Memuat tindakan dan kewenangan…</Text>}
      {canWrite && data.data && !data.data.can_record && <Notice>Hanya perawat/bidan yang bertugas pada episode aktif yang dapat mencatat tindakan.</Notice>}
      {canWrite && data.data?.can_record && !options.length && <Notice>Belum ada tindakan yang dapat Anda catat. Minta pengelola SDM menambahkan kewenangan tindakan (privilege) Anda untuk unit ini.</Notice>}
      {canWrite && data.data?.can_record && options.length > 0 && !action && <Button size="sm" colorPalette="brand" onClick={() => open({ kind: "create" })} disabled={navigation.busy}>Catat tindakan</Button>}
      {data.data && !data.data.items.length && <Text fontSize="12px" mt="4">Belum ada tindakan keperawatan pada episode ini.</Text>}
      {data.data?.items.map(item => <CareCard key={item.id} id={item.id} title={`${item.name} × ${Number(item.quantity)}`} status={item.status === "recorded" ? "Tercatat" : item.status} at={item.occurred_at}>
        <Details><Datum label="Kode" value={item.code} /><Datum label="Biaya" value={chargeLabel(item)} /><Datum label="Dicatat" value={timeLabel(item.created_at)} />{item.note && <Datum label="Catatan" value={item.note} />}{item.late_reason && <Datum label="Alasan terlambat" value={item.late_reason} />}{item.status === "cancelled" && <Datum label="Alasan pembatalan" value={item.cancel_reason} />}</Details>
        {canWrite && data.data?.can_record && item.status === "recorded" && !action && <HStack mt="3"><Button size="xs" variant="outline" colorPalette="red" onClick={() => open({ kind: "cancel", item })} disabled={navigation.busy}>Batalkan dengan alasan</Button></HStack>}
      </CareCard>)}
    </Panel>
    {action?.kind === "create" && <CareForm key="create" title="Catat tindakan keperawatan" fields={fields} save={record} cancel={close} busy={command.busy} label="Simpan tindakan" onSelect={(name, value) => { if (name === "code") setCode(value); }} confirmation="Saya telah mencocokkan identitas pasien dan melakukan tindakan ini sesuai kewenangan saya. Catatan yang sudah disimpan tidak dapat diubah, hanya dibatalkan dengan alasan.">
      {option && <Text fontSize="12px" mb="4" color="fg.muted">{priceHint(option)}</Text>}
    </CareForm>}
    {action?.kind === "cancel" && <CareForm key={action.item.id} title={`Batalkan ${action.item.name}`} fields={[]} save={values => cancel(action.item, values)} cancel={close} busy={command.busy} label="Batalkan tindakan" description="Pembatalan tidak menghapus catatan. Biaya yang belum masuk invoice ditarik otomatis; biaya yang sudah masuk invoice dikoreksi melalui billing." confirmation="Saya memastikan tindakan ini salah catat atau tidak jadi dilakukan." />}
  </>;
}
