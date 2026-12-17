"use client";

import { useContext, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Undo2 } from "lucide-react";
import { useSession } from "@/components/platform/shell";
import { formatIDR } from "@/features/revenue/decimal";
import { canRequestReturn, documentCode, procurementAccess, proof, qty, returnCost, type PurchaseOrder } from "./purchase";
import { Confirmation, Datum, Feedback, FormButtons, fv, gridColumns, jakartaInput, messageOf,
  Pagination, Panel, Select, SupplyDirty, TextField, timeLabel, useList, useMutation, utcInput } from "./shared";

const labels = { submitted: "Menunggu pemeriksaan", approved: "Stok sudah berkurang", returned: "Ditolak" };
type ReturnRow = {
  id: string; reference: string; version: number; mine: boolean; receipt_id: string;
  quantity: string; amount: string; status: keyof typeof labels; evidence_ref: string;
  reason: string; occurred_at: string; reviewed_at?: string; review_reason?: string; movement_id?: string;
};
type Review = { row: ReturnRow; action: "approve" | "reject" };
type Command = ReturnType<typeof useMutation>;

function ReturnForm({ order, command, cancel }: { order: PurchaseOrder; command: Command; cancel: () => void }) {
  const choices = order.receipts.filter(canRequestReturn);
  const [selected, setSelected] = useState(choices.length === 1 ? choices[0].receipt_id : "");
  const [quantity, setQuantity] = useState("");
  const [when] = useState(jakartaInput);
  const source = choices.find(r => r.receipt_id === selected);
  const line = order.lines.find(l => l.id === source?.line_id);
  let preview = "", warning = "";
  if (source && line && quantity) {
    try { preview = formatIDR(returnCost(source, line, quantity)); }
    catch (error) { warning = messageOf(error); }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    try {
      if (!source || !line) throw new Error("Pilih penerimaan persediaan.");
      returnCost(source, line, quantity);
      const occurred_at = utcInput(fv(form, "occurred_at"));
      if (Date.parse(occurred_at) < Date.parse(source.occurred_at) || occurred_at > utcInput(jakartaInput())) {
        throw new Error("Masukkan waktu antara penerimaan barang dan saat ini.");
      }
      await command.run("purchase-returns", {
        receipt_id: source.receipt_id, quantity, occurred_at, reference: documentCode(fv(form, "reference")),
        evidence_ref: proof(fv(form, "evidence_ref")), reason: proof(fv(form, "reason")),
      }, "Retur diajukan. Nilainya disisihkan dari utang yang bisa dibayar. Stok menunggu persetujuan petugas lain.");
    } catch (error) { command.setError(messageOf(error)); }
  }

  return <form onSubmit={submit}><fieldset disabled={command.busy} style={{ minWidth: 0 }}>
    <Text fontSize="sm" mb="4">Gunakan penerimaan dengan faktur yang sudah disetujui. Periksa stok di lokasi asal dan sisa utang sebelum mengajukan.</Text>
    <Select name="receipt" label="Penerimaan persediaan" value={selected} onChange={id => { setSelected(id); setQuantity(""); }}
      options={choices.map(r => ({ value: r.receipt_id, label: [r.receipt_number, r.item_code, r.batch_code, r.location_code].join(" · ") }))} />
    {line && source && <Grid templateColumns={gridColumns} gap="3" my="3" bg="bg.muted" p="3" borderRadius="md">
      <Datum label="Barang" value={line.item_name} />
      <Datum label="Sisa penerimaan sebelum cek stok dan utang" value={qty(source.return_remaining!) + " " + line.base_unit} />
      <Datum label="Harga satuan PO" value={formatIDR(line.unit_price)} />
    </Grid>}
    <Grid templateColumns={gridColumns} gap="4" mt="4">
      <TextField label="Nomor retur" name="reference" required maxLength={64} />
      <TextField label="Waktu retur (WIB)" name="occurred_at" required type="datetime-local" initial={when} />
      <Field.Root required invalid={!!warning}>
        <Field.Label>Jumlah retur {line ? "(" + line.base_unit + ")" : ""}</Field.Label>
        <Input required inputMode="decimal" maxLength={21} placeholder="1" value={quantity} onChange={e => setQuantity(e.target.value)} />
        <Field.ErrorText>{warning}</Field.ErrorText>
      </Field.Root>
      <TextField label="Alasan retur" name="reason" hint="10–200 karakter" required />
      <TextField label="Referensi bukti" name="evidence_ref" hint="10–200 karakter, tanpa data pasien" required />
      <Box aria-live="polite"><Datum label="Nilai retur" value={preview || "—"} /></Box>
    </Grid>
    <Confirmation>Saya sudah memeriksa barang, jumlah dan dokumen retur kepada {order.supplier_name}.</Confirmation>
    <Feedback error={command.error} />
    <FormButtons label="Ajukan retur" cancel={cancel} busy={command.busy} disabled={!preview} />
  </fieldset></form>;
}

function Decision({ review, command, cancel }: { review: Review; command: Command; cancel: () => void }) {
  const { row, action } = review;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    try {
      const reason = proof(fv(new FormData(event.currentTarget), "reason"));
      await command.run("purchase-returns/" + row.id + "/" + action, { reason, version: row.version }, action === "approve"
        ? "Stok berkurang sesuai retur. Lanjutkan valuasi mutasi keluar dan nota kredit di Akuntansi."
        : "Usulan retur ditolak. Stok tetap dan nilai yang disisihkan untuk retur ini dilepas.");
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <form onSubmit={submit}><fieldset disabled={command.busy} style={{ minWidth: 0 }}>
    <TextField label="Alasan keputusan" name="reason" required hint="10–200 karakter" />
    <Confirmation>{action === "approve"
      ? "Barang sudah diserahkan kepada pemasok. Persetujuan ini akan mengurangi stok di lokasi penerimaan."
      : "Usulan ini ditolak dan stok tetap di gudang."}</Confirmation>
    <Feedback error={command.error} />
    <FormButtons label={action === "approve" ? "Setujui dan kurangi stok" : "Tolak usulan"} cancel={cancel} busy={command.busy} />
  </fieldset></form>;
}

export function PurchaseReturns({ order, refresh }: { order: PurchaseOrder; refresh: () => void }) {
  const access = procurementAccess(useSession().permissions);
  const dirty = useContext(SupplyDirty);
  const list = useList<ReturnRow>("purchase-returns", "&po_id=" + encodeURIComponent(order.id));
  const [form, setForm] = useState<"new" | Review | null>(null);
  const command = useMutation(() => {
    dirty(false); setForm(null); refresh();
    if (list.offset) list.setOffset(0); else list.reload();
  });
  function change(next: typeof form) { command.clear(); setForm(next); }
  const canCreate = access.write && order.receipts.some(canRequestReturn);
  return <Panel title="Retur pembelian">
    <Feedback error={list.error} message={command.message} />
    {list.loading ? <Text role="status" fontSize="sm">Memuat retur…</Text> : !list.error && <>
      {form === "new" ? <ReturnForm order={order} command={command} cancel={() => change(null)} /> : <>
        <HStack justify="space-between" gap="3" flexWrap="wrap">
          <Text color="fg.muted" fontSize="sm">{list.items.length || list.offset
            ? "Riwayat retur persediaan untuk " + order.po_number
            : "Belum ada retur persediaan untuk PO ini."}</Text>
          {!form && canCreate && <Button size="sm" colorPalette="brand" variant="outline" onClick={() => change("new")}><Undo2 /> Buat retur</Button>}
        </HStack>
        {access.write && !canCreate && <Text fontSize="sm" color="fg.muted" mt="2">
          Retur memerlukan sisa penerimaan stok dan faktur yang sudah disetujui dengan saldo utang tersedia.
        </Text>}
        {list.items.map(row => {
          const receipt = order.receipts.find(r => r.receipt_id === row.receipt_id);
          const line = order.lines.find(l => l.id === receipt?.line_id);
          return <Box key={row.id} mt="4" pt="4" borderTopWidth="1px">
            <HStack justify="space-between" mb="3" gap="2" flexWrap="wrap">
              <Text fontSize="sm" fontWeight="600">{row.reference} · {receipt?.receipt_number} · {line?.item_name}</Text>
              <Text color={row.status === "submitted" ? "#92400E" : "fg.muted"} fontSize="xs" fontWeight="600">{labels[row.status]}</Text>
            </HStack>
            <Grid templateColumns={gridColumns} gap="3" mb="4">
              <Datum label="Batch dan lokasi" value={receipt?.batch_code + " · " + receipt?.location_code} />
              <Datum label="Jumlah dan nilai" value={qty(row.quantity) + " " + line?.base_unit + " · " + formatIDR(row.amount)} />
              <Datum label="Waktu retur" value={timeLabel(row.occurred_at)} />
              <Datum label="Alasan" value={row.reason} /><Datum label="Bukti" value={row.evidence_ref} />
              {row.reviewed_at && <Datum label={"Keputusan · " + timeLabel(row.reviewed_at)} value={row.review_reason} />}
              {row.movement_id && <Datum label="ID mutasi keluar" value={row.movement_id} />}
            </Grid>
            {row.status === "submitted" && access.review && row.mine === false && (!form ? <HStack>
              <Button size="sm" colorPalette="brand" onClick={() => change({ row, action: "approve" })}>Periksa retur</Button>
              <Button size="sm" colorPalette="red" variant="outline" onClick={() => change({ row, action: "reject" })}>Tolak</Button>
            </HStack> : form.row.id === row.id && <Decision review={form} command={command} cancel={() => change(null)} />)}
          </Box>;
        })}
        {!form && (list.items.length >= 20 || list.offset > 0) &&
          <Pagination count={list.items.length} offset={list.offset} loading={list.loading} change={list.setOffset} />}
      </>}
    </>}
  </Panel>;
}
