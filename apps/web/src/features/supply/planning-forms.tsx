"use client";

import { useState, type FormEvent, type ReactNode } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { formatIDR } from "@/features/revenue/decimal";
import {
  checkRequest, compareAmount, cost, destinations, documentCode, proof, qty,
  type Budget, type DraftLine, type Requisition, type Supplier, type SupplierQuote,
} from "./purchase";
import { Evidence, ItemChoices, NumberField, preview } from "./purchase-forms";
import {
  Confirmation, Datum, Feedback, FormButtons, fv, gridColumns, jakartaInput,
  messageOf, Pagination, Panel, Select, TextField, useList, type useMutation,
} from "./shared";

type Controls = { command: ReturnType<typeof useMutation>; cancel: () => void };
type FormProps = Controls & {
  title: string; label: string; confirmation: string; children: ReactNode;
  disabled?: boolean; save: (data: FormData) => Promise<void>;
};
const twoCols = { base: "1fr", md: "repeat(2,minmax(0,1fr))" };

function Form({ title, label, confirmation, children, save, command, cancel, disabled }: FormProps) {
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    try { await save(new FormData(event.currentTarget)); }
    catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title={title}><form onSubmit={submit}>
    <fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
      {children}
      <Confirmation>{confirmation}</Confirmation>
      <Feedback error={command.error} />
      <FormButtons busy={command.busy} disabled={disabled} label={label} cancel={cancel} />
    </fieldset>
  </form></Panel>;
}

export function BudgetForm({ command, cancel, saved }: Controls & { saved: () => void }) {
  const [year] = useState(() => Number(jakartaInput().slice(0, 4)));
  const [ceiling, setCeiling] = useState("");
  async function save(data: FormData) {
    const center_name = fv(data, "center_name");
    if (center_name.length < 2) throw new Error("Nama pusat biaya minimal dua karakter.");
    const body = {
      center_code: documentCode(fv(data, "center_code")), center_name, year: Number(fv(data, "year")),
      ceiling: cost("1", ceiling), evidence_ref: proof(fv(data, "evidence_ref")),
    };
    if (await command.run("budgets", body, "Anggaran pusat biaya tersimpan.")) saved();
  }
  return <Form title="Tambah anggaran tahunan" label="Simpan anggaran" save={save} command={command} cancel={cancel}
    confirmation="Kode, nama pusat biaya, tahun dan pagu sesuai dokumen anggaran yang disahkan.">
    <Text fontSize="sm" mb="4">Gunakan kode dan nama yang sama jika pusat biaya sudah ada. Setiap pusat biaya memiliki satu pagu per tahun.</Text>
    <Grid gap="4" templateColumns={gridColumns}>
      <TextField label="Kode pusat biaya" name="center_code" maxLength={64} required />
      <TextField label="Nama pusat biaya" name="center_name" maxLength={120} required />
      <Select label="Tahun anggaran" name="year" initial={String(year)}
        options={[year, year + 1].map(y => ({ value: String(y), label: String(y) }))} />
      <NumberField label="Pagu tahunan (Rp)" name="ceiling" value={ceiling} onChange={setCeiling} />
      <Evidence />
      <Datum label="Nilai pagu" value={preview(() => cost("1", ceiling))} />
    </Grid>
  </Form>;
}

export function RequestForm({ budget, command, cancel, saved }: Controls & { budget: Budget; saved: (id: string) => void }) {
  const [query, setQuery] = useState("");
  const [line, setLine] = useState<DraftLine | null>(null);
  async function save(data: FormData) {
    if (!line) throw new Error("Pilih barang aktif untuk permintaan ini.");
    const { body } = checkRequest(budget, line, Number(jakartaInput().slice(0, 4)));
    const result = await command.run<{ item: Requisition }>("requisitions", {
      ...body, request_number: documentCode(fv(data, "request_number")), reason: proof(fv(data, "reason")),
    }, "Permintaan tersimpan. Anggaran dicadangkan sesuai perkiraan biaya.");
    if (result) saved(result.item.id);
  }
  return <Form title="Ajukan permintaan pembelian" label="Ajukan & cadangkan anggaran"
    save={save} disabled={!line} command={command} cancel={cancel}
    confirmation="Kebutuhan, jumlah dan perkiraan harga sudah diperiksa. Cadangkan anggaran untuk barang ini.">
    <Grid gap="4" templateColumns={twoCols}>
      <Datum label={"Pusat biaya · " + budget.year} value={budget.center_code + " · " + budget.center_name} />
      <Datum label="Anggaran tersedia" value={formatIDR(budget.available)} />
      <TextField name="request_number" label="Nomor permintaan" maxLength={64} required />
      <TextField name="reason" label="Alasan kebutuhan" hint="10–200 karakter tanpa identitas pasien." required />
    </Grid>
    <Text fontSize="sm" my="4">Pilih satu barang per permintaan. Gunakan harga satuan dalam rupiah tanpa pemisah ribuan dan titik untuk maksimal empat angka desimal.</Text>
    {!line ? <Grid gap="4" templateColumns={twoCols}>
      <Field.Root><Field.Label>Cari kode atau nama barang</Field.Label>
        <Input maxLength={100} value={query} onChange={event => setQuery(event.target.value)} />
      </Field.Root>
      <Box minW="0"><ItemChoices key={query} query={query.trim()} rows={[]}
        add={item => setLine({ item, kind: "inventory", quantity: "1", unit_price: "" })} /></Box>
    </Grid> : <>
      <HStack mb="4" justify="space-between" flexWrap="wrap">
        <Text fontWeight="600" fontSize="sm">{line.item.code} · {line.item.name}</Text>
        <Button size="xs" type="button" variant="outline" onClick={() => setLine(null)}>Ganti barang</Button>
      </HStack>
      <Grid gap="4" templateColumns={gridColumns}>
        <Select name="kind" label="Tujuan" value={line.kind}
          options={[{ value: "inventory", label: destinations.inventory },
            ...(line.item.serial_tracked && line.item.kind === "consumable" ? [{ value: "asset", label: destinations.asset }] : [])]}
          onChange={kind => { if (kind === "inventory" || kind === "asset") setLine({ ...line, kind }); }} />
        <NumberField name="quantity" label={"Jumlah (" + line.item.base_unit + ")"} value={line.quantity}
          onChange={quantity => setLine({ ...line, quantity })} />
        <NumberField name="estimated_price" label="Perkiraan harga satuan (Rp)" value={line.unit_price}
          onChange={unit_price => setLine({ ...line, unit_price })} />
      </Grid>
      <Estimate limit={budget.available} quantity={line.quantity} price={line.unit_price} />
    </>}
  </Form>;
}

function Estimate({ limit, quantity, price, quote = false }: { limit: string; quantity: string; price: string; quote?: boolean }) {
  let total, balance;
  try { total = cost(quantity, price); balance = compareAmount(limit, total); }
  catch { return null; }
  return <Grid mt="4" p="4" borderRadius="lg" bg={balance.exceeds ? "#FEF3E2" : "brand.50"}
    templateColumns={twoCols} gap="3" aria-live="polite">
    <Datum label={quote ? "Total penawaran" : "Anggaran yang akan dicadangkan"} value={formatIDR(total)} />
    <Datum label={balance.exceeds ? quote ? "Di atas perkiraan, tidak dapat dipilih" : "Kekurangan anggaran"
      : quote ? "Selisih dari perkiraan" : "Sisa anggaran setelah pengajuan"} value={formatIDR(balance.difference)} />
  </Grid>;
}

function SupplierChoices({ row, query }: { row: Requisition; query: string }) {
  const list = useList<Supplier>("suppliers", "&q=" + encodeURIComponent(query));
  if (list.loading) return <Text fontSize="sm" role="status">Memuat pemasok…</Text>;
  if (list.error) return <Feedback error={list.error} />;
  const options = list.items.filter(item => !row.quotes?.some(quote => quote.supplier_id === item.id));
  return <>
    <Select name="supplier_id" label="Pemasok" options={options.map(item => ({ value: item.id, label: item.code + " · " + item.name }))} />
    {!options.length && <Text fontSize="sm" mt="2">Belum ada pilihan di halaman ini. Tambah pemasok di Pengadaan atau ubah pencarian.</Text>}
    {(list.offset > 0 || list.items.length === 20) && <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />}
  </>;
}

function QuoteFields({ row }: { row: Requisition }) {
  const [query, setQuery] = useState("");
  const [price, setPrice] = useState("");
  return <>
    <Grid templateColumns={twoCols} gap="4">
      <Field.Root><Field.Label>Cari kode atau nama pemasok</Field.Label>
        <Input value={query} maxLength={64} onChange={event => setQuery(event.target.value)} />
      </Field.Root>
      <Box minW="0"><SupplierChoices key={query} row={row} query={query.trim()} /></Box>
      <NumberField name="unit_price" label="Harga satuan penawaran (Rp)" value={price} onChange={setPrice} />
      <Evidence />
    </Grid>
    <Estimate quantity={row.quantity} price={price} limit={row.estimated_amount} quote />
  </>;
}

const actionInfo = {
  quotes: ["Catat penawaran", "Harga dan bukti sesuai penawaran asli pemasok.", "Penawaran tersimpan."],
  award: ["Pilih pemasok", "Seluruh penawaran sudah dibandingkan. Pemasok ini memenuhi kebutuhan dan anggaran.", "Pemasok terpilih. Petugas pengadaan dapat mengajukan PO."],
  decline: ["Tolak permintaan", "Tolak permintaan dan lepaskan anggarannya. Keputusan ini mengakhiri permintaan.", "Permintaan ditolak dan anggarannya dilepaskan."],
  order: ["Ajukan PO", "Pemasok, jumlah dan harga sesuai penawaran yang dipilih. PO akan diajukan untuk pemeriksaan.", "PO diajukan. Lanjutkan pemeriksaan di Pengadaan."],
};
export type PlanAction =
  | { kind: "quotes" | "decline"; row: Requisition }
  | { kind: "award" | "order"; row: Requisition; quote: SupplierQuote };

export function ActionForm({ action, command, cancel, saved }: Controls & { action: PlanAction; saved: () => void }) {
  const { kind, row } = action;
  const [label, confirmation, message] = actionInfo[kind];
  async function save(data: FormData) {
    let body;
    if (kind === "quotes") {
      const supplier_id = fv(data, "supplier_id"), unit_price = fv(data, "unit_price");
      if (!supplier_id) throw new Error("Pilih pemasok terlebih dahulu.");
      cost(row.quantity, unit_price);
      body = { supplier_id, unit_price, evidence_ref: proof(fv(data, "evidence_ref")) };
    } else if (kind === "order") {
      body = { po_number: documentCode(fv(data, "po_number")), evidence_ref: proof(fv(data, "evidence_ref")) };
    } else {
      const reason = proof(fv(data, "reason"));
      body = kind === "award" ? { reason, quote_id: action.quote.id } : { reason };
    }
    if (await command.run("requisitions/" + row.id + "/" + kind, { version: row.version, ...body }, message)) saved();
  }
  return <Form title={label + " · " + row.request_number} label={label} confirmation={confirmation}
    command={command} cancel={cancel} save={save}>
    <Grid templateColumns={gridColumns} gap="4" mb="5">
      <Datum label={row.center_code + " · " + row.year} value={row.item_code + " · " + row.item_name} />
      <Datum label={destinations[row.kind]} value={qty(row.quantity) + " " + row.base_unit} />
      <Datum label="Perkiraan biaya" value={formatIDR(row.estimated_amount)} />
      {"quote" in action && <>
        <Datum label="Pemasok" value={action.quote.supplier_code + " · " + action.quote.supplier_name} />
        <Datum label="Harga per satuan" value={formatIDR(action.quote.unit_price)} />
        <Datum label="Total penawaran" value={formatIDR(action.quote.amount)} />
        <Datum label="Bukti penawaran" value={action.quote.evidence_ref} />
      </>}
    </Grid>
    {kind === "quotes" && <QuoteFields row={row} />}
    {kind === "order" && <Grid templateColumns={twoCols} gap="4">
      <TextField label="Nomor PO" name="po_number" required maxLength={64} />
      <Evidence />
    </Grid>}
    {(kind === "award" || kind === "decline") && <Evidence decision />}
  </Form>;
}
