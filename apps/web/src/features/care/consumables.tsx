"use client";

import { useState } from "react";
import { Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { Datum, Details, Feedback, Panel, timeLabel, useDetail, useMutation, useWorkspaceNavigation, utcInput } from "@/features/billing/shared";
import { CareCard, careBase, CareForm, type CareField } from "./shared";
import { contextInput, type CareContext } from "./types";
import { chargeLabel, consumableNeedsTariff, consumablePriceHint, consumableQuantityValid, rupiah, stockKey, stockLabel, type ConsumableUse, type ConsumableUses } from "./nursing-procedure-rules";

// BHP and medical supplies a nurse takes from the unit's own stock for a patient.
// Supply keeps the stock; the charge comes from a "BHP / alkes" tariff when one
// exists. Without a tariff the use is still recorded and Billing completes it.
export function ConsumableWorkspace({ context, revision, changed }: { context: CareContext; revision: number; changed: () => void }) {
  const canWrite = useSession().permissions.includes("care.write");
  const navigation = useWorkspaceNavigation(), [action, setAction] = useState<{ kind: "create" } | { kind: "cancel"; item: ConsumableUse } | null>(null), [key, setKey] = useState("");
  const data = useDetail<ConsumableUses>(`${careBase}/encounters/${context.encounter.id}/consumables`, revision), command = useMutation(() => { setAction(null); setKey(""); changed(); });
  const options = data.data?.options ?? [], option = options.find(row => stockKey(row) === key);
  const fields: CareField[] = [
    { name: "stock", label: "BHP / alkes dari stok unit", type: "select", options: options.map(row => ({ value: stockKey(row), label: stockLabel(row) })) },
    ...(consumableNeedsTariff(option) ? [{ name: "tariff_id", label: "Tarif yang berlaku", type: "select" as const, options: option!.tariffs.map(row => ({ value: row.id, label: `${row.name} · ${rupiah(row.price)}` })) }] : []),
    { name: "quantity", label: `Jumlah${option ? ` (${option.base_unit})` : ""}`, initial: "1", maxLength: 9, hint: "Dalam satuan dasar barang, tidak melebihi sisa stok." },
    { name: "occurred_at", label: "Waktu pemakaian (WIB)", type: "datetime-local" },
    { name: "late_reason", label: "Alasan pencatatan terlambat", required: false, maxLength: 1000, hint: "Wajib bila dicatat lebih dari 1 jam setelah dipakai." },
    { name: "note", label: "Catatan tambahan", type: "narrative", required: false, maxLength: 1000 },
  ];
  async function record(values: Record<string, string>) {
    const stock = options.find(row => stockKey(row) === values.stock);
    if (!stock) throw new Error("Pilih BHP dari stok unit.");
    if (!consumableQuantityValid(values.quantity, stock.available)) throw new Error(`Jumlah harus lebih dari 0, paling banyak 4 desimal, dan tidak melebihi sisa ${Number(stock.available)} ${stock.base_unit}.`);
    await command.run(`${careBase}/encounters/${context.encounter.id}/consumables`, { ...contextInput(context), reason: values.reason, evidence_ref: values.evidence_ref, batch_id: stock.batch_id, location_id: stock.location_id, balance_version: stock.balance_version, quantity: values.quantity, occurred_at: utcInput(values.occurred_at), late_reason: values.late_reason, note: values.note, tariff_id: values.tariff_id || null }, "Pemakaian BHP dicatat dan stok unit berkurang.");
  }
  async function cancel(item: ConsumableUse, values: Record<string, string>) {
    await command.run(`${careBase}/consumables/${item.id}/cancel`, { ...contextInput(context), version: item.version, reason: values.reason, evidence_ref: values.evidence_ref }, "Pemakaian dibatalkan. Barang kembali ke rak unit; batch menunggu pemeriksaan gudang.");
  }
  const open = (next: typeof action) => { if (navigation.canLeave()) { navigation.clearDirty(); setKey(""); setAction(next); } };
  const close = () => { navigation.clearDirty(); setKey(""); setAction(null); };
  return <>
    <Panel title="BHP dan alkes">
      <Text fontSize="12px" color="fg.muted" mb="4">Barang diambil dari gudang unit pasien. Stok langsung berkurang; biaya mengikuti tarif BHP RS bila ada.</Text>
      <Feedback error={data.error || command.error} message={command.message} />
      {data.loading && <Text fontSize="12px">Memuat stok unit…</Text>}
      {canWrite && data.data?.can_record && !options.length && <Notice>Belum ada stok BHP di gudang unit ini. Minta petugas gudang memindahkan stok ke lokasi unit.</Notice>}
      {canWrite && data.data?.can_record && options.length > 0 && !action && <Button size="sm" colorPalette="brand" onClick={() => open({ kind: "create" })} disabled={navigation.busy}>Catat pemakaian BHP</Button>}
      {data.data && !data.data.items.length && <Text fontSize="12px" mt="4">Belum ada pemakaian BHP pada episode ini.</Text>}
      {data.data?.items.map(item => <CareCard key={item.id} id={item.id} title={`${item.item_name} × ${Number(item.quantity)} ${item.base_unit}`} status={item.status === "recorded" ? "Tercatat" : item.status} at={item.occurred_at}>
        <Details><Datum label="Kode barang" value={item.item_code} /><Datum label="Biaya" value={chargeLabel({ ...item, code: item.item_code, name: item.item_name, staff_id: "" })} /><Datum label="Dicatat" value={timeLabel(item.created_at)} />{item.note && <Datum label="Catatan" value={item.note} />}{item.late_reason && <Datum label="Alasan terlambat" value={item.late_reason} />}{item.status === "cancelled" && <Datum label="Alasan pembatalan" value={item.cancel_reason} />}</Details>
        {canWrite && data.data?.can_record && item.status === "recorded" && !action && <HStack mt="3"><Button size="xs" variant="outline" colorPalette="red" onClick={() => open({ kind: "cancel", item })} disabled={navigation.busy}>Batalkan dengan alasan</Button></HStack>}
      </CareCard>)}
    </Panel>
    {action?.kind === "create" && <CareForm key="create" title="Catat pemakaian BHP" fields={fields} save={record} cancel={close} busy={command.busy} label="Simpan pemakaian" onSelect={(name, value) => { if (name === "stock") setKey(value); }} confirmation="Saya telah mencocokkan identitas pasien dan barang yang dipakai. Catatan yang sudah disimpan tidak dapat diubah, hanya dibatalkan dengan alasan.">
      {option && <Text fontSize="12px" mb="4" color="fg.muted">{consumablePriceHint(option)}</Text>}
    </CareForm>}
    {action?.kind === "cancel" && <CareForm key={action.item.id} title={`Batalkan ${action.item.item_name}`} fields={[]} save={values => cancel(action.item, values)} cancel={close} busy={command.busy} label="Batalkan pemakaian" description="Pembatalan tidak menghapus catatan. Barang dikembalikan ke lokasi asal dan biaya yang belum masuk invoice ditarik otomatis. Sesuai aturan gudang, batch itu dikarantina dulu sampai petugas gudang memeriksa dan melepasnya." confirmation="Saya memastikan barang ini salah catat atau tidak jadi dipakai dan barangnya kembali utuh ke stok unit." />}
  </>;
}
