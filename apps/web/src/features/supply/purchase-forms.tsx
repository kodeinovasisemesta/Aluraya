"use client";

import { useContext, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Trash2 } from "lucide-react";
import { formatIDR } from "@/features/revenue/decimal";
import { checkOrder, cost, destinations, documentCode, eligibleBatch, proof, receiptCost, type DraftLine, type PurchaseOrder, type PurchaseLine, type Supplier } from "./purchase";
import { Confirmation, Datum, Feedback, FormButtons, fv, gridColumns, jakartaInput, messageOf, Pagination, Panel, Select, SupplyDirty, TextField, timeLabel, useList, type useMutation, utcInput } from "./shared";
import type { Batch, Item, Location } from "./types";

type Controls<T> = { command: ReturnType<typeof useMutation>; cancel: () => void; saved: (row: T) => void };
const disabledStyle = { border: 0, padding: 0, minWidth: 0 };
const evidenceHint = "10–200 karakter tanpa identitas pasien atau nomor rekening.";
const twoCols = { base: "1fr", md: "repeat(2, minmax(0, 1fr))" };

export function Evidence({ decision = false }: { decision?: boolean }) {
  return <Field.Root required>
    <Field.Label>{decision ? "Alasan keputusan" : "Referensi bukti"}</Field.Label>
    <Input name={decision ? "reason" : "evidence_ref"} minLength={10} maxLength={200} required autoComplete="off" />
    <Field.HelperText>{evidenceHint}</Field.HelperText>
  </Field.Root>;
}

export function SupplierForm({ command, cancel, saved }: Controls<Supplier>) {
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      const code = documentCode(fv(data, "code")), name = fv(data, "name"), evidence_ref = proof(fv(data, "evidence_ref"));
      if (name.length < 2) throw new Error("Nama pemasok minimal dua karakter.");
      const result = await command.run<{ item: Supplier }>("suppliers", { code, name, evidence_ref }, "Pemasok tersimpan.");
      if (result) saved(result.item);
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title="Tambah pemasok"><form onSubmit={submit}><fieldset disabled={command.busy} style={disabledStyle}>
    <Grid templateColumns={gridColumns} gap="4">
      <TextField name="code" label="Kode pemasok" required maxLength={64} />
      <TextField name="name" label="Nama pemasok" required maxLength={120} />
      <Evidence />
    </Grid>
    <Confirmation>Kode dan nama cocok dengan bukti pemasok yang akan dipakai untuk PO dan faktur.</Confirmation>
    <Feedback error={command.error} />
    <FormButtons busy={command.busy} label="Simpan pemasok" cancel={cancel} />
  </fieldset></form></Panel>;
}

export function ItemChoices({ query, rows, add }: { query: string; rows: DraftLine[]; add: (item: Item) => void }) {
  const items = useList<Item>("items", "&q=" + encodeURIComponent(query));
  const options = items.items.filter(item => item.active && !rows.some(row => row.item.id === item.id));
  if (items.loading) return <Text fontSize="sm">Memuat barang…</Text>;
  if (items.error) return <Feedback error={items.error} />;
  return <>
    <Select name="item_id" label="Tambahkan barang" required={false} value=""
      options={options.map(item => ({ value: item.id, label: item.code + " · " + item.name + " (" + item.base_unit + ")" }))}
      onChange={id => {
        const item = options.find(option => option.id === id);
        if (item) add(item);
      }} />
    {!options.length && <Text fontSize="sm" color="fg.muted">Tidak ada barang aktif lain pada halaman ini. Periksa Item & lokasi atau ubah pencarian.</Text>}
    {(items.offset > 0 || items.items.length === 20) && <Pagination offset={items.offset} count={items.items.length} loading={items.loading} change={items.setOffset} />}
  </>;
}

export function NumberField({ name, label, value, onChange, readOnly }: { name: string; label: string; value: string; onChange: (text: string) => void; readOnly?: boolean }) {
  return <Field.Root required><Field.Label>{label}</Field.Label>
    <Input name={name} inputMode="decimal" readOnly={readOnly} autoComplete="off" maxLength={21} required value={value} onChange={event => onChange(event.target.value)} />
  </Field.Root>;
}

export function preview(calculate: () => string) {
  try { return formatIDR(calculate()); } catch { return "—"; }
}

export function OrderForm({ supplier, command, saved, cancel }: Controls<PurchaseOrder> & { supplier: Supplier }) {
  const [rows, setRows] = useState<DraftLine[]>([]), [query, setQuery] = useState("");
  const markDirty = useContext(SupplyDirty);
  function update(index: number, changes: Partial<DraftLine>) {
    setRows(current => current.map((row, i) => i === index ? { ...row, ...changes } : row));
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      const { lines } = checkOrder(rows);
      const body = { supplier_id: supplier.id, po_number: documentCode(fv(data, "po_number")), evidence_ref: proof(fv(data, "evidence_ref")), lines };
      const result = await command.run<{ item: PurchaseOrder }>("purchase-orders", body, "PO diajukan. Pemeriksa lain dapat meninjau pesanan ini.");
      if (result) saved(result.item);
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title="Buat pesanan pembelian">
    <Text fontSize="sm" mb="4" color="fg.muted">PO langsung ini tidak menggunakan anggaran. Untuk memesan dengan anggaran, buka Anggaran &amp; permintaan lalu pilih penawaran yang sudah disetujui.</Text>
    <form onSubmit={submit}><fieldset style={disabledStyle} disabled={command.busy}>
    <Grid templateColumns={gridColumns} gap="4" mb="5">
      <Datum label="Pemasok" value={supplier.code + " · " + supplier.name} />
      <TextField name="po_number" label="Nomor PO" required maxLength={64} />
      <Evidence />
    </Grid>
    <Text fontSize="sm" mb="3">Masukkan harga per satuan dasar dalam rupiah tanpa pemisah ribuan. Gunakan titik untuk maksimal empat angka desimal. Aset harus berupa barang non-obat berserial.</Text>
    {rows.map(({ item, kind, quantity, unit_price }, i) => <Box borderTopWidth="1px" py="4" key={item.id}>
      <HStack justify="space-between" mb="3">
        <Text fontWeight="600" fontSize="sm">{i + 1}. {item.code} · {item.name}</Text>
        <Button type="button" size="xs" variant="ghost" aria-label={"Hapus " + item.code} onClick={() => { setRows(rows.filter(row => row.item.id !== item.id)); markDirty(true); }}><Trash2 /> Hapus</Button>
      </HStack>
      <Grid templateColumns={{ base: "1fr", md: "repeat(2, minmax(0,1fr))", xl: "repeat(4, minmax(0,1fr))" }} gap="4">
        <Select name={"kind_" + i} label="Tujuan" value={kind}
          onChange={value => { if (value === "inventory" || value === "asset") update(i, { kind: value }); }}
          options={[{ value: "inventory", label: destinations.inventory }, ...(item.serial_tracked && item.kind === "consumable" ? [{ value: "asset", label: destinations.asset }] : [])]} />
        <NumberField name={"quantity_" + i} label={"Jumlah (" + item.base_unit + ")"} value={quantity} onChange={value => update(i, { quantity: value })} />
        <NumberField name={"unit_price_" + i} label="Harga satuan (Rp)" value={unit_price} onChange={value => update(i, { unit_price: value })} />
        <Datum label="Nilai baris" value={preview(() => cost(quantity, unit_price))} />
      </Grid>
    </Box>)}
    {rows.length < 50 && <Grid bg="bg.subtle" borderRadius="lg" p="4" gap="4" templateColumns={twoCols}>
      <Field.Root><Field.Label>Cari kode atau nama barang</Field.Label><Input maxLength={100} value={query} onChange={event => setQuery(event.target.value)} /></Field.Root>
      <Box minW="0"><ItemChoices key={query} query={query.trim()} rows={rows} add={item => {
        setRows([...rows, { item, quantity: "1", unit_price: "", kind: "inventory" }]); setQuery("");
      }} /></Box>
    </Grid>}
    <HStack mt="5" justify="space-between" flexWrap="wrap">
      <Text fontSize="sm">{rows.length} dari 50 baris</Text>
      <Text fontWeight="600">Total PO · {preview(() => checkOrder(rows).total)}</Text>
    </HStack>
    <Confirmation>Saya sudah memeriksa pemasok, barang, tujuan, harga dan total pesanan.</Confirmation>
    <Feedback error={command.error} />
    <FormButtons busy={command.busy} label="Ajukan PO" cancel={cancel} disabled={!rows.length} />
  </fieldset></form></Panel>;
}

type OrderControls = Controls<PurchaseOrder> & { order: PurchaseOrder };
export function DecisionForm({ order, action, command, saved, cancel }: OrderControls & { action: "approve" | "cancel" }) {
  const approve = action === "approve";
  const label = approve ? "Setujui PO" : order.status === "partial" ? "Batalkan sisa PO" : "Batalkan PO";
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    try {
      const reason = proof(fv(new FormData(event.currentTarget), "reason"));
      const result = await command.run<{ item: PurchaseOrder }>("purchase-orders/" + order.id + "/" + action, { version: order.version, reason },
        approve ? "PO disetujui dan siap diterima." : "Sisa PO dibatalkan. Penerimaan sebelumnya tetap tercatat.");
      if (result) saved(result.item);
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title={label}><form onSubmit={submit}><fieldset disabled={command.busy} style={disabledStyle}>
    <Evidence decision />
    <Confirmation>{approve ? "Pemasok, tujuan, jumlah dan harga sesuai dokumen PO." : "Batalkan semua jumlah yang belum diterima. Penerimaan yang sudah tercatat tetap berlaku."}</Confirmation>
    <Feedback error={command.error} />
    <FormButtons busy={command.busy} label={label} cancel={cancel} />
  </fieldset></form></Panel>;
}

export function ReceiptForm({ order, line, command, saved, cancel }: OrderControls & { line: PurchaseLine }) {
  const batches = useList<Batch>("batches", "&item_id=" + encodeURIComponent(line.item_id));
  const locations = useList<Location>("locations");
  const [initialTime] = useState(jakartaInput);
  const [received, setReceived] = useState(initialTime);
  const [batchID, setBatchID] = useState(""), [locationID, setLocationID] = useState(order.destination_id ?? "");
  const serial = line.kind === "asset" || line.serial_tracked;
  const [quantity, setQuantity] = useState(serial ? "1" : "");
  const choices = batches.items.filter(batch => eligibleBatch(batch, line, initialTime.slice(0, 10))
    && (!serial || !order.receipts.some(row => row.line_id === line.id && row.serial_number === batch.serial_number)));
  const destinations = locations.items.filter(location => location.active);
  const loading = batches.loading || locations.loading;
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      if (!choices.some(batch => batch.id === batchID) || (order.destination_id ? order.destination_id !== locationID : !destinations.some(location => location.id === locationID))) {
        throw new Error("Periksa batch yang telah dirilis dan lokasi aktif.");
      }
      receiptCost(line, quantity);
      const occurred_at = utcInput(received);
      if (occurred_at > utcInput(jakartaInput())) throw new Error("Waktu penerimaan tidak boleh di masa mendatang.");
      if (order.approved_at && new Date(Date.parse(order.approved_at) + 7 * 3600000).toISOString().slice(0, 10) > received.slice(0, 10)) {
        throw new Error("Penerimaan paling awal pada tanggal persetujuan PO dalam WIB.");
      }
      const body = {
        version: order.version, line_id: line.id, batch_id: batchID, location_id: locationID,
        quantity, receipt_number: documentCode(fv(data, "receipt_number")), evidence_ref: proof(fv(data, "evidence_ref")), occurred_at,
      };
      const result = await command.run<{ item: PurchaseOrder }>("purchase-orders/" + order.id + "/receive", body, line.kind === "asset"
        ? "Penerimaan aset tersimpan. Lanjutkan pencatatan aset tetap di Akuntansi."
        : "Stok bertambah. Lanjutkan valuasi persediaan di Akuntansi.");
      if (result) saved(result.item);
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title={"Terima barang · " + order.po_number}><form onSubmit={submit}><fieldset style={disabledStyle} disabled={command.busy}>
    <Grid templateColumns={gridColumns} gap="4" mb="5">
      <Datum label="Pemasok" value={order.supplier_code + " · " + order.supplier_name} />
      <Datum label="Barang" value={line.item_code + " · " + line.item_name} />
      <Datum label="Sisa pesanan" value={line.remaining + " " + line.base_unit} />
      <Datum label="Harga per satuan" value={formatIDR(line.unit_price)} />
      <Datum label="PO disetujui" value={timeLabel(order.approved_at)} />
      <Datum label="Tujuan" value={line.kind === "asset" ? "Aset tetap" : "Persediaan"} />
    </Grid>
    <Feedback error={batches.error || locations.error} />
    <Grid templateColumns={twoCols} gap="4">
      <TextField name="receipt_number" label="Nomor penerimaan" required maxLength={64} />
      <Field.Root required><Field.Label>Waktu penerimaan (WIB)</Field.Label>
        <Input type="datetime-local" name="occurred_at" step="0.001" value={received} required onChange={event => setReceived(event.target.value)} />
      </Field.Root>
      <Box minW="0">
        <Select label="Batch / serial" name="batch_id" disabled={batches.loading} value={batchID} onChange={setBatchID} options={choices.map(row => ({ value: row.id, label: row.code + (row.serial_number ? " · " + row.serial_number : "") }))} />
        {!batches.loading && !batches.error && !choices.length && <Text fontSize="sm" mt="2" color="fg.muted">Belum ada batch yang layak di halaman ini. Periksa tanggal kedaluwarsa dan status rilis di Batch & status.</Text>}
        {(batches.offset > 0 || batches.items.length === 20) && <Pagination offset={batches.offset} count={batches.items.length} loading={batches.loading} change={page => { setBatchID(""); batches.setOffset(page); }} />}
      </Box>
      <Box minW="0">
        {order.destination_id ? <Text fontSize="sm">Lokasi penerimaan · <strong>{order.destination_code}</strong> (stok minimum)</Text> : <>
        <Select label="Lokasi penerimaan" name="location_id" disabled={locations.loading} value={locationID} onChange={setLocationID} options={destinations.map(row => ({ value: row.id, label: row.code + " · " + row.name }))} />
        {!locations.loading && !locations.error && !destinations.length && <Text fontSize="sm" mt="2" color="fg.muted">Belum ada lokasi aktif di halaman ini. Periksa Item & lokasi.</Text>}
        {(locations.offset > 0 || locations.items.length === 20) && <Pagination offset={locations.offset} count={locations.items.length} loading={locations.loading} change={page => { setLocationID(""); locations.setOffset(page); }} />}
        </>}
      </Box>
      <NumberField name="quantity" label={serial ? "Jumlah per serial" : "Jumlah diterima (" + line.base_unit + ")"} value={quantity} onChange={setQuantity} readOnly={serial} />
      <Evidence />
    </Grid>
    <Text fontWeight="600" mt="5">Nilai penerimaan · {preview(() => receiptCost(line, quantity))}</Text>
    <Text fontSize="sm" mt="2" color="fg.muted">{line.kind === "asset" ? "Satu serial menjadi satu penerimaan aset dan tidak menambah stok barang." : "Stok bertambah sesuai jumlah yang diterima. Jangan catat ulang di Terima & transfer."}</Text>
    <Confirmation>Saya telah memeriksa kondisi barang, jumlah, batch atau serial dan lokasi sesuai bukti penerimaan.</Confirmation>
    <Feedback error={command.error} />
    <FormButtons busy={command.busy} disabled={loading || Boolean(batches.error || locations.error)} label="Simpan penerimaan" cancel={cancel} />
  </fieldset></form></Panel>;
}
