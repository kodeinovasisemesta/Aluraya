"use client";

import { useState, type FormEvent, type ReactNode } from "react";
import { Box, Field, Grid, Input, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { documentCode } from "./purchase";
import {
  Confirmation, dateLabel, Datum, Feedback, FormButtons, fv, gridColumns, jakartaInput, messageOf, Pagination, Panel,
  quantity, Reason, Select, statusLabels, TextField, useList, useMutation,
} from "./shared";
import type { Balance, Location } from "./types";
import {
  balanceIssue, controlActions, difference, maxQuantity, movementQuantity, proofFields, transferActions,
  type Control, type ControlAction, type Transfer, type TransferAction, type WarehouseKind,
} from "./warehouse";

export type Edit =
  | { type: "create"; balance: Balance }
  | { type: "transfer"; row: Transfer; action: TransferAction }
  | { type: "control"; row: Control; action: ControlAction };

export const actionLabel = {
  dispatch: "Kirim barang", reject: "Tolak", receive: "Terima barang", return: "Kembalikan ke asal",
  approve: "Setujui", cancel: "Batalkan", submit: "Catat hitung fisik",
};
const createLabels = {
  transfers: "Ajukan permintaan transfer", counts: "Simpan saldo acuan", disposals: "Ajukan pemusnahan",
};
const confirmations = {
  transfers: "Saya sudah memeriksa kebutuhan, jumlah dan kedua lokasi. Permintaan belum mencadangkan atau memindahkan barang.",
  counts: "Saya akan menghitung fisik berdasarkan saldo acuan ini. Jika saldo atau batch berubah, saya akan mengulang dari awal.",
  disposals: "Saya sudah memeriksa berita acara, saksi, batch dan jumlah. Saldo baru berkurang setelah persetujuan petugas lain.",
  dispatch: "Saya sudah memeriksa permintaan dan menyerahkan barang untuk dikirim. Stok asal akan berkurang sekarang.",
  receive: "Saya menerima seluruh jumlah di lokasi tujuan. Saldo di lokasi tersebut akan bertambah.",
  return: "Semua barang telah kembali ke lokasi asal. Status pembatasan batch tetap berlaku.",
  approve: "Saya sudah memeriksa bukti dan jumlah secara independen. Saya menyetujui pencatatan perubahan saldo yang ditampilkan.",
  reject: "Saya menolak dokumen ini dengan alasan dan bukti yang telah diperiksa. Saldo tidak berubah.",
  cancel: "Saya membatalkan pengajuan ini. Saldo tidak berubah dan riwayat tetap tersedia.",
  submit: "Saya sudah menghitung fisik pada batch dan lokasi ini. Selisih menunggu persetujuan petugas lain.",
};
const outcomes = {
  transfers: "Permintaan tersimpan. Tunggu pengiriman oleh petugas lain.",
  counts: "Saldo acuan tersimpan. Lanjutkan dengan hitung fisik.",
  disposals: "Pemusnahan menunggu persetujuan petugas lain.",
  dispatch: "Barang dalam perjalanan. Stok asal sudah berkurang.",
  receive: "Stok tujuan sudah bertambah sesuai bukti penerimaan.",
  return: "Barang sudah dicatat kembali di lokasi asal.",
  approve: "Dokumen disetujui. Periksa mutasi dan tindak lanjuti valuasi bila ada selisih.",
  reject: "Dokumen ditolak. Saldo tetap.", cancel: "Dokumen dibatalkan. Saldo tetap.",
  submit: "Hasil hitung tersimpan dan menunggu pemeriksaan petugas lain.",
};

function Destination({ origin }: { origin: string }) {
  const list = useList<Location>("locations");
  const [selected, setSelected] = useState<Location>();
  const rows = list.items.filter(row => row.active && row.id !== origin);
  if (selected && !rows.some(row => row.id === selected.id)) rows.unshift(selected);
  return <Box>
    <Select name="to_location_id" label="Lokasi tujuan" value={selected?.id ?? ""}
      options={rows.map(row => ({ value: row.id, label: row.code + " · " + row.name }))}
      onChange={id => setSelected(rows.find(row => row.id === id))} />
    <Feedback error={list.error} />
    {!list.loading && !list.error && !rows.length && <Text fontSize="xs">Belum ada lokasi tujuan aktif di halaman ini.</Text>}
    {(list.offset > 0 || list.items.length === 20) &&
      <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />}
  </Box>;
}

function Creation({ kind, balance }: { kind: WarehouseKind; balance: Balance }) {
  const row = balance;
  return <>
    <Grid templateColumns={gridColumns} gap="4" bg="gray.50" p="4" mb="5" borderRadius="lg">
      <Datum label="Item" value={row.item_code + " · " + row.item_name} />
      <Datum label="Batch dan nomor seri" value={[row.batch_code, row.serial_number].filter(Boolean).join(" · ")} />
      <Datum label={kind === "transfers" ? "Lokasi asal" : "Lokasi"} value={row.location_code} />
      <Datum label={"Fisik / reservasi (" + row.base_unit + ")"} value={row.on_hand + " / " + row.reserved} />
      <Datum label="Versi saldo" value={row.version} />
      <Datum label="Status / kedaluwarsa" value={(statusLabels[row.batch_status] ?? row.batch_status) + " · " + dateLabel(row.expires_on)} />
    </Grid>
    {kind === "counts" ? <Text fontSize="sm" mb="4">Simpan saldo dan waktu acuan terlebih dahulu. Anda dapat mengisi hasil setelah penghitungan barang selesai.</Text> :
      <Grid templateColumns={gridColumns} gap="4" mb="5">
        {kind === "transfers" ? <>
          <Destination origin={row.location_id} />
          <TextField name="source_key" label="Nomor permintaan unik" maxLength={128} required />
        </> : <>
          <TextField name="document_number" label="Nomor berita acara" maxLength={64} required />
          <TextField name="witness_ref" label="Referensi saksi" maxLength={500} required />
        </>}
        <TextField name="base_quantity" label={"Jumlah (" + row.base_unit + ")"} required
          hint={"Maksimal " + maxQuantity(kind, row) + " " + row.base_unit + ". Gunakan titik untuk pecahan."} />
      </Grid>}
  </>;
}

function CountResult({ row }: { row: Control }) {
  const [value, setValue] = useState("");
  let preview = "Isi jumlah fisik termasuk barang yang sudah direservasi.";
  if (value) {
    try { preview = "Selisih terhadap saldo acuan · " + difference(value.trim(), row.expected_quantity) + " " + row.base_unit; }
    catch (error) { preview = messageOf(error); }
  }
  return <Field.Root required mb="4">
    <Field.Label>Hasil hitung fisik ({row.base_unit})</Field.Label>
    <Input name="counted_quantity" required inputMode="decimal" autoComplete="off" value={value} onChange={e => setValue(e.target.value)} />
    <Field.HelperText aria-live="polite">{preview}</Field.HelperText>
  </Field.Root>;
}

function creation(kind: WarehouseKind, balance: Balance, data: FormData) {
  const issue = balanceIssue(kind, balance, jakartaInput().slice(0, 10));
  if (issue) throw new Error(issue);
  const stock = { batch_id: balance.batch_id, location_id: balance.location_id, balance_version: balance.version };
  if (kind === "counts") return stock;
  const base_quantity = movementQuantity(kind, balance, fv(data, "base_quantity"));
  if (kind === "transfers") {
    const source_key = fv(data, "source_key"), to_location_id = fv(data, "to_location_id");
    if (!to_location_id || to_location_id === stock.location_id) throw new Error("Pilih lokasi tujuan aktif yang berbeda dari asal.");
    if (source_key.length < 3) throw new Error("Nomor permintaan minimal 3 karakter.");
    return { batch_id: stock.batch_id, from_location_id: stock.location_id, to_location_id, base_quantity, source_key };
  }
  const witness_ref = fv(data, "witness_ref");
  if (witness_ref.length < 3) throw new Error("Referensi saksi minimal 3 karakter.");
  return { ...stock, base_quantity, batch_version: balance.batch_version, witness_ref, document_number: documentCode(fv(data, "document_number")) };
}

export function WarehouseForm({ edit, kind, saved, cancel, children }: {
  edit: Edit; kind: WarehouseKind; saved: (id: string, message: string) => void; cancel: () => void; children: ReactNode;
}) {
  const { user, permissions } = useSession();
  const command = useMutation();
  const action = edit.type === "create" ? kind : edit.action;
  const label = edit.type === "create" ? createLabels[kind] : actionLabel[edit.action];
  const allowed = edit.type === "create" ? permissions.includes("supply.write")
    : edit.type === "transfer" ? transferActions(edit.row, permissions, user.id).includes(edit.action)
    : controlActions(edit.row, permissions, user.id).includes(edit.action);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (command.busy || !allowed) return;
    const data = new FormData(event.currentTarget);
    try {
      const path = edit.type === "create" ? kind : kind + "/" + edit.row.id + "/" + edit.action;
      const input = edit.type === "create" ? creation(kind, edit.balance, data) : {
        version: edit.row.version,
        ...(edit.action === "submit" ? { counted_quantity: quantity(fv(data, "counted_quantity"), false) } : {}),
      };
      const result = await command.run<{ item: { id: string } }>(path, { ...input, ...proofFields(data) }, outcomes[action]);
      if (result) saved(result.item.id, outcomes[action]);
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title={label}>
    {children}
    {edit.type !== "create" && <Box mb="4" bg="gray.50" p="3" borderRadius="md">
      <Grid templateColumns={gridColumns} gap="3">
        <Datum label="Alasan pengajuan" value={edit.row.reason} />
        <Datum label="Bukti pengajuan" value={edit.row.evidence_ref} />
        {edit.type === "transfer" && edit.row.dispatch_evidence_ref && <Datum label="Bukti pengiriman" value={edit.row.dispatch_evidence_ref} />}
      </Grid>
    </Box>}
    <form onSubmit={submit}>
      <fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        {edit.type === "create" && <Creation kind={kind} balance={edit.balance} />}
        {edit.type === "control" && edit.action === "submit" && <CountResult row={edit.row} />}
        <TextField name="evidence_ref" label="Referensi bukti" required maxLength={500} hint="Minimal 3 karakter, tanpa identitas pasien." />
        <Reason label={action === "reject" ? "Alasan penolakan" : "Alasan dan catatan tindakan"} />
        <Confirmation>{confirmations[action]}</Confirmation>
        <Feedback error={command.error} />
        <FormButtons busy={command.busy} label={label} disabled={!allowed} cancel={cancel} />
      </fieldset>
    </form>
  </Panel>;
}
