"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { BaseHint, batchLabel, Confirmation, Datum, Feedback, FormButtons, fv, gridColumns, itemLabel, jakartaInput, messageOf, ObjectContext, Pagination, Panel, quantity, Reason, Select, Status, TextField, useList, useMutation, utcInput, dateLabel } from "./shared";
import { balanceIssue, stockAccess } from "./warehouse";
import type { Balance, ReferenceData } from "./types";

export type StockAction = "receipt" | "transfer" | "reservation" | "count" | "disposal";
export function Balances({ refs, navigate }: { refs: ReferenceData; navigate: (action: StockAction, balance: Balance) => void }) {
  const session = useSession(), canWrite = stockAccess(session.permissions).write, [filterItem, setFilterItem] = useState("");
  const list = useList<Balance>("balances", filterItem ? `&item_id=${encodeURIComponent(filterItem)}` : "");
  return <><Feedback error={list.error} /><Panel title="Saldo per item, batch dan lokasi"><HStack align="end" justify="space-between" gap="4" flexWrap="wrap" mb="5"><Box w={{ base: "full", md: "360px" }}><Select name="filter_item" label="Filter item" required={false} options={refs.items.map(row => ({ value: row.id, label: `${row.code} · ${row.name}` }))} value={filterItem} onChange={value => { setFilterItem(value); list.setOffset(0); }} /></Box><Button size="sm" variant="outline" onClick={list.reload}>Muat ulang saldo</Button></HStack><Text fontSize="12px" color="fg.muted" mb="5">Tersedia memperhitungkan reservasi serta kelayakan batch, item, lokasi dan gudang. Reservasi pada batch yang kemudian diblokir tetap terlihat dan dapat dilepas.</Text>
      {list.loading ? <Text fontSize="13px">Memuat saldo…</Text> : list.items.map(row => <Box key={row.id} p={{ base: "4", md: "5" }} border="1px solid #DAE1E7" borderRadius="lg" mb="4"><HStack justify="space-between" align="start" flexWrap="wrap" mb="4"><Box minW="0"><Text fontWeight="600" fontSize="15px">{row.item_name}</Text><Text fontSize="12px" color="fg.muted" overflowWrap="anywhere">{row.item_code} · batch {row.batch_code} · {row.location_code}{row.serial_number && " · Seri " + row.serial_number}</Text></Box><Status value={row.blocked && row.batch_status === "released" ? "blocked" : row.batch_status} /></HStack><Grid templateColumns={{ base: "repeat(2,minmax(0,1fr))", md: "repeat(4,minmax(0,1fr))" }} gap="4"><Datum label={`Fisik / ${row.base_unit}`} value={row.on_hand} /><Box><Text fontSize="10px" color="fg.muted" mb="1">Tersedia / {row.base_unit}</Text><Text fontSize="22px" color="brand.700" fontWeight="600">{row.available}</Text></Box><Datum label={`Direservasi / ${row.base_unit}`} value={row.reserved} /><Datum label={`Diblokir / ${row.base_unit}`} value={typeof row.blocked === "string" ? row.blocked : row.blocked ? row.on_hand : "0"} /></Grid><HStack justify="space-between" flexWrap="wrap" gap="3" mt="4"><Text fontSize="11px" color="fg.muted">Kedaluwarsa {dateLabel(row.expires_on)} · versi saldo {row.version}</Text>{canWrite && <HStack flexWrap="wrap" gap="2">{([["receipt", "Terima"], ["transfer", "Minta transfer"], ["reservation", "Reservasi"], ["count", "Stok opname"], ["disposal", "Pemusnahan"]] as [StockAction, string][]).filter(([action]) => {
        const today = jakartaInput().slice(0, 10);
        if (action === "disposal") return !balanceIssue("disposals", row, today);
        if (action === "transfer") return !balanceIssue("transfers", row, today);
        if (action === "count") return !balanceIssue("counts", row, today);
        return action !== "reservation" || !row.blocked;
      }).map(([action, label]) => <Button key={action} size="xs" variant="outline" onClick={() => navigate(action, row)}>{label}</Button>)}</HStack>}</HStack></Box>)}{!list.loading && !list.items.length && <Notice>Belum ada saldo pada halaman ini. Siapkan item, lokasi dan batch, lalu catat penerimaan atau saldo awal berbukti.</Notice>}<Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} /></Panel></>;
}

export function StockTransactions({ refs, initial, refresh }: { refs: ReferenceData; initial: Balance | null; refresh: () => void }) {
  const session = useSession(), canWrite = stockAccess(session.permissions).write, [kind, setKind] = useState("receipt"), [batchID, setBatchID] = useState(initial?.batch_id ?? ""), [locationID, setLocationID] = useState(initial?.location_id ?? ""), [formKey, setFormKey] = useState(0);
  const command = useMutation(refresh), batch = refs.batches.find(row => row.id === batchID), item = refs.items.find(row => row.id === batch?.item_id);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const data = new FormData(event.currentTarget); command.setError("");
    try { if (!batch || !refs.locations.some(row => row.id === locationID && row.active)) throw new Error("Pilih batch dan lokasi aktif dari referensi saat ini.");
      const common = { batch_id: batchID, base_quantity: quantity(fv(data, "base_quantity")), source_key: fv(data, "source_key"), evidence_ref: fv(data, "evidence_ref"), reason: fv(data, "reason") };
      const payload = { ...common, location_id: locationID, kind, occurred_at: utcInput(fv(data, "occurred_at")), cutoff_at: kind === "opening" ? utcInput(fv(data, "cutoff_at")) : null };
      if (await command.run("receipts", payload, "Penerimaan tersimpan pada ledger dan saldo fisik.")) setFormKey(value => value + 1);
    } catch (error) { command.setError(messageOf(error)); }
  }
  if (!canWrite) return <Notice>Akun ini dapat membaca saldo, tetapi belum memiliki kewenangan mutasi persediaan.</Notice>;
  return <><Feedback error={command.error} message={command.message} /><Panel title="Penerimaan dan saldo awal">
    <Text fontSize="sm" color="fg.muted" mb="5">Catat penerimaan di luar PO. Saldo awal memerlukan batas waktu pencatatan dan hanya dapat dibuat pada batch dan lokasi tanpa mutasi sebelumnya. Gunakan Transfer antarunit untuk perpindahan stok.</Text>
    <form key={formKey} onSubmit={submit}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
      <Grid templateColumns={gridColumns} gap="4">
        <Select name="batch_id" label="Batch / serial" value={batchID} onChange={setBatchID}
          options={refs.batches.map(row => ({ value: row.id, label: batchLabel(refs, row.id) + " · " + itemLabel(refs, row.item_id) }))} />
        <Select name="location_id" label="Lokasi penerimaan" value={locationID} onChange={setLocationID}
          options={refs.locations.filter(row => row.active).map(row => ({ value: row.id, label: row.code + " · " + row.name }))} />
        <Select name="kind" label="Jenis penerimaan" value={kind} onChange={setKind} options={[
          { value: "receipt", label: "Penerimaan barang" }, { value: "opening", label: "Saldo awal dengan cutoff" },
        ]} />
      </Grid>
      {batchID && locationID && <Box mt="5"><ObjectContext refs={refs} batchID={batchID} locationID={locationID} /></Box>}
      <Grid templateColumns={gridColumns} gap="4" mt="5">
        <TextField name="base_quantity" label={"Jumlah dalam satuan dasar" + (item ? " (" + item.base_unit + ")" : "")}
          required hint={item?.serial_tracked ? "Gunakan tepat satu unit untuk barang berseri." : "Maksimal empat angka desimal."} />
        <TextField name="source_key" label="Nomor sumber unik" required maxLength={128} hint="Gunakan referensi transaksi yang sama saat mencoba kembali." />
        <TextField name="evidence_ref" label="Referensi bukti barang" required maxLength={200} />
        <TextField name="occurred_at" label="Waktu barang diterima / dihitung (WIB)" type="datetime-local" initial={jakartaInput()} required />
        {kind === "opening" && <TextField name="cutoff_at" label="Cutoff saldo awal (WIB)" type="datetime-local" required hint="Sesudah waktu hitung, tidak melebihi waktu sekarang." />}
      </Grid>
      <Reason label="Alasan dan sumber penerimaan" /><BaseHint />
      <Confirmation>Saya telah memeriksa barang, jumlah, lokasi, sumber dan bukti penerimaan atau saldo awal ini.</Confirmation>
      <FormButtons busy={command.busy} disabled={!batchID || !locationID} label="Simpan penerimaan"
        cancel={() => { setBatchID(""); setLocationID(""); setFormKey(value => value + 1); command.clear(); }} />
    </fieldset></form>
  </Panel></>;
}
