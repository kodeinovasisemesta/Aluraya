"use client";

import { useState, type FormEvent } from "react";
import Link from "next/link";
import { Badge, Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { ArrowRight, Plus, RefreshCw } from "lucide-react";
import { useSession } from "@/components/platform/shell";
import { formatIDR } from "@/features/revenue/decimal";
import { compareAmount, cost, documentCode, procurementAccess, proof, qty, stockLimits, type Budget, type Requisition } from "./purchase";
import { Evidence, NumberField } from "./purchase-forms";
import {
  Confirmation, Datum, Feedback, FormButtons, fv, gridColumns, jakartaInput, messageOf,
  Pagination, Panel, quantity, Select, TextField, timeLabel, useList, useMutation,
} from "./shared";
import type { Item, Location } from "./types";

type Rule = {
  id: string; version: number; item_id: string; item_code: string; item_name: string; base_unit: string; serial_tracked: boolean;
  location_id: string; location_code: string; location_name: string; minimum: string; target: string;
  active: boolean; enabled: boolean; available: string; excluded: string; in_transit: string;
  outstanding: string; projected: string; suggested: string; evidence_ref: string; updated_at: string;
};
type Action = { kind: "rule"; row?: Rule } | { kind: "request"; row: Rule };
type Command = ReturnType<typeof useMutation>;
type Props = { refresh: () => void; initialID?: string; initialFilter?: string };
const two = { base: "1fr", md: "repeat(2, minmax(0, 1fr))" };
const filters = [
  ["", "Semua aturan"], ["low", "Perlu diisi"], ["incoming", "Ada pasokan masuk"], ["inactive", "Tidak aktif"],
] as const;

// Changing a reference page explicitly clears the previous selection.
function Choices<T extends { id: string }>({ path, name, label, describe, choose, query = "" }: {
  path: string; name: string; label: string; describe: (row: T) => string | undefined;
  choose: (row?: T) => void; query?: string;
}) {
  const list = useList<T>(path, "&q=" + encodeURIComponent(query));
  const options = list.items.flatMap(row => {
    const text = describe(row);
    return text ? [{ value: row.id, label: text }] : [];
  });
  return <Box minW="0">
    <Select key={list.offset} name={name} label={label} options={options} disabled={list.loading || !!list.error}
      onChange={id => choose(list.items.find(row => row.id === id))} />
    <Feedback error={list.error} />
    {!list.loading && !options.length && <Text fontSize="xs">Belum ada pilihan aktif pada halaman ini.</Text>}
    {(list.offset > 0 || list.items.length === 20) && <Pagination offset={list.offset} count={list.items.length}
      loading={list.loading} change={page => { choose(); list.setOffset(page); }} />}
  </Box>;
}

function RuleFields({ row }: { row?: Rule }) {
  const [item, setItem] = useState<Item>();
  const [query, setQuery] = useState("");
  const [minimum, setMinimum] = useState(row?.minimum ?? "");
  const [target, setTarget] = useState(row?.target ?? "");
  const unit = row?.base_unit ?? item?.base_unit ?? "satuan dasar";
  return <>
    <Text mb="4" fontSize="sm">Jika proyeksi stok sama dengan atau di bawah minimum, sistem menyarankan jumlah untuk mencapai target.</Text>
    {!row && <Grid gap="4" templateColumns={gridColumns} mb="4">
      <Field.Root><Field.Label>Cari barang</Field.Label><Input maxLength={100} value={query} placeholder="Kode atau nama"
        onChange={e => { setQuery(e.target.value); setItem(undefined); }} /></Field.Root>
      <Choices<Item> key={query} path="items" name="item_id" label="Barang" query={query}
        choose={setItem} describe={v => v.active ? v.code + " · " + v.name : undefined} />
      <Choices<Location> path="locations" name="location_id" label="Lokasi tujuan" choose={() => {}}
        describe={v => v.active ? v.code + " · " + v.name : undefined} />
    </Grid>}
    <input type="hidden" name="serial_tracked" value={String(row?.serial_tracked ?? item?.serial_tracked ?? false)} />
    <Grid gap="4" templateColumns={two}>
      <NumberField label={"Stok minimum (" + unit + ")"} name="minimum" value={minimum} onChange={setMinimum} />
      <NumberField label={"Target stok (" + unit + ")"} name="target" value={target} onChange={setTarget} />
      {row && <Select label="Status aturan" name="active" initial={String(row.active)} options={[
        { value: "true", label: "Aktif" }, { value: "false", label: "Nonaktif" },
      ]} />}
      <Evidence />
    </Grid>
  </>;
}

function RequestFields({ row }: { row: Rule }) {
  const [budget, setBudget] = useState<Budget>();
  const [price, setPrice] = useState("");
  const year = Number(jakartaInput().slice(0, 4));
  let estimate = "—", warning = "";
  if (price.trim()) {
    try {
      const total = cost(row.suggested, price.trim());
      estimate = formatIDR(total);
      if (budget) {
        const { exceeds, difference } = compareAmount(budget.available, total);
        if (exceeds) warning = "Perkiraan biaya melampaui sisa pagu sebesar " + formatIDR(difference) + ".";
      }
    } catch (error) { warning = messageOf(error); }
  }
  return <>
    <Text fontSize="sm" mb="4">Periksa permintaan dan PO lain yang belum terikat ke lokasi tujuan sebelum mencadangkan anggaran.</Text>
    <Grid gap="4" templateColumns={two}>
      <Choices<Budget> path="budgets" name="budget_id" label={"Pusat biaya · " + year}
        describe={v => v.year === year ? v.center_code + " · " + v.center_name : undefined} choose={setBudget} />
      <Datum label="Sisa pagu" value={budget ? formatIDR(budget.available) : "Pilih pusat biaya"} />
      <TextField name="request_number" label="Nomor permintaan" required maxLength={64} />
      <TextField name="reason" label="Alasan kebutuhan" hint="10–200 karakter tanpa identitas pasien." required />
      <NumberField name="estimated_price" label="Perkiraan harga satuan (Rp)" value={price} onChange={setPrice} />
      <Datum label={"Perkiraan biaya · " + qty(row.suggested) + " " + row.base_unit} value={estimate} />
    </Grid>
    {warning && <Text role="status" color="fg.error" fontSize="sm" mt="3">{warning}</Text>}
  </>;
}

function Editor({ action, command, close, saved }: {
  action: Action; command: Command; close: () => void; saved: (request?: Requisition) => void;
}) {
  const { row } = action;
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const value = (name: string) => fv(data, name);
    try {
      if (action.kind === "rule") {
        const result = await command.run("reorder-rules", {
          item_id: row?.item_id ?? value("item_id"), location_id: row?.location_id ?? value("location_id"),
          version: row?.version ?? 0, ...stockLimits(value("minimum"), value("target"), value("serial_tracked") === "true"),
          active: !row || value("active") === "true", evidence_ref: proof(value("evidence_ref")),
        }, "Aturan stok minimum tersimpan.");
        if (result) saved();
      } else {
        const rule = action.row;
        const price = quantity(value("estimated_price"));
        cost(rule.suggested, price);
        const result = await command.run<{ item: Requisition }>("requisitions", {
          budget_id: value("budget_id"), kind: "inventory", item_id: rule.item_id,
          reorder_rule_id: rule.id, reorder_version: rule.version, quantity: rule.suggested,
          estimated_price: price, request_number: documentCode(value("request_number")), reason: proof(value("reason")),
        }, "Permintaan diajukan dan biaya perkiraan dicadangkan.");
        if (result) saved(result.item);
      }
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title={action.kind === "request" ? "Ajukan pengisian stok" : row ? "Ubah aturan stok minimum" : "Aturan stok minimum baru"}>
    {row && <Text mb="3" fontWeight="medium">{row.item_code} · {row.item_name} → {row.location_code} · {row.location_name}</Text>}
    <form onSubmit={submit}>
      <fieldset disabled={command.busy} style={{ minWidth: 0, padding: 0, border: 0 }}>
        {action.kind === "rule" ? <RuleFields row={row} /> : <RequestFields row={action.row} />}
        <Confirmation>{action.kind === "rule" ? "Saya telah memeriksa batas stok, lokasi dan bukti penetapan." :
          "Saya telah memeriksa jumlah, lokasi, pesanan terbuka dan anggaran untuk permintaan ini."}</Confirmation>
        <Feedback error={command.error} />
        <FormButtons label={action.kind === "rule" ? "Simpan aturan" : "Ajukan & cadangkan anggaran"}
          busy={command.busy} cancel={close} />
      </fieldset>
    </form>
  </Panel>;
}

function RuleList({ params, edit }: { params: string; edit: (action: Action) => void }) {
  const { permissions } = useSession();
  const list = useList<Rule>("reorder-rules", params);
  if (list.loading) return <Text role="status" fontSize="sm">Menghitung kebutuhan…</Text>;
  if (list.error) return <Feedback error={list.error} />;
  return <>
    {!list.items.length && <Text fontSize="sm" color="fg.muted">Belum ada aturan yang cocok. Pemeriksa gudang dapat menetapkan minimum dan target per barang dan lokasi.</Text>}
    {list.items.map(row => {
      const low = row.enabled && /[1-9]/.test(row.suggested);
      const incoming = /[1-9]/.test(row.in_transit + row.outstanding);
      return <Box as="article" key={row.id} borderTopWidth="1px" py="5" fontSize="sm" overflowWrap="anywhere">
        <HStack wrap="wrap" justify="space-between" gap="3">
          <Box><Text fontWeight="semibold">{row.item_code} · {row.item_name}</Text>
            <Text color="fg.muted">{row.location_code} · {row.location_name} · {row.base_unit}</Text>
          </Box>
          <Badge colorPalette={low ? "orange" : row.enabled ? incoming ? "blue" : "green" : "gray"}>
            {low ? "Usulan " + qty(row.suggested) + " " + row.base_unit : row.enabled ? incoming ? "Proyeksi cukup" : "Stok cukup" : row.active ? "Periksa barang atau lokasi" : "Nonaktif"}
          </Badge>
        </HStack>
        <Grid templateColumns={{ base: "repeat(2,minmax(0,1fr))", xl: "repeat(6,minmax(0,1fr))" }} gap="3" my="4">
          <Datum label="Siap pakai" value={qty(row.available)} />
          <Datum label="Tidak diperhitungkan" value={qty(row.excluded)} />
          <Datum label="Dalam perjalanan" value={qty(row.in_transit)} />
          <Datum label="Sisa pengajuan / PO" value={qty(row.outstanding)} />
          <Datum label="Proyeksi stok" value={qty(row.projected)} />
          <Datum label="Minimum / target" value={qty(row.minimum) + " / " + qty(row.target)} />
        </Grid>
        <HStack wrap="wrap" justify="space-between">
          <Text fontSize="xs" color="fg.muted">Aturan v{row.version} · {timeLabel(row.updated_at)} · {row.evidence_ref}</Text>
          <HStack wrap="wrap">
            {permissions.includes("supply.review") && <Button size="xs" variant="outline" onClick={() => edit({ kind: "rule", row })}>Ubah aturan</Button>}
            {low && procurementAccess(permissions).write && <Button size="xs" colorPalette="brand" onClick={() => edit({ kind: "request", row })}>Ajukan pengisian <ArrowRight /></Button>}
          </HStack>
        </HStack>
      </Box>;
    })}
    {(list.offset > 0 || list.items.length === 20) && <Pagination count={list.items.length} offset={list.offset} loading={list.loading} change={list.setOffset} />}
  </>;
}

export function ReorderWorkspace({ refresh, initialID, initialFilter }: Props) {
  const { permissions } = useSession();
  const [status, setStatus] = useState(initialFilter === "low" ? "low" : "");
  const [focus, setFocus] = useState(initialID ?? "");
  const [search, setSearch] = useState("");
  const [action, setAction] = useState<Action | null>(null);
  const [request, setRequest] = useState<Requisition>();
  const [revision, reload] = useState(0);
  const command = useMutation(refresh);
  function show(next: Action | null) { command.clear(); setAction(next); setRequest(undefined); }
  if (action) return <Editor action={action} command={command} close={() => show(null)}
    saved={row => { setAction(null); setRequest(row); reload(n => n + 1); }} />;
  const params = focus ? "&id=" + focus : "&status=" + status + "&q=" + encodeURIComponent(search.trim());
  return <Panel>
    <HStack wrap="wrap" justify="space-between" mb="3">
      <Text as="h2" fontSize="lg" fontWeight="semibold">Kebutuhan per lokasi</Text>
      <HStack wrap="wrap">
        <Button size="xs" variant="outline" onClick={() => reload(n => n + 1)}><RefreshCw /> Muat ulang</Button>
        {permissions.includes("supply.review") && <Button size="sm" colorPalette="brand" onClick={() => show({ kind: "rule" })}><Plus /> Tambah aturan</Button>}
      </HStack>
    </HStack>
    <Text fontSize="sm" color="fg.muted" mb="4">Proyeksi mencakup stok siap pakai, kiriman layak dan sisa pengajuan pembelian dari aturan ini. Stok reservasi, karantina, recall dan kedaluwarsa dikecualikan.</Text>
    <Feedback error={command.error} message={command.message} />
    {request && <Button asChild size="sm" variant="outline" mb="4">
      <Link href={"/supply?tab=planning&request=" + request.id}>Lanjutkan permintaan {request.request_number} <ArrowRight /></Link>
    </Button>}
    <HStack wrap="wrap" gap="2" mb="4">
      {filters.map(([key,label]) => <Button key={key} size="xs" variant={!focus && key === status ? "solid" : "outline"}
        aria-pressed={!focus && key === status} onClick={() => { setFocus(""); setStatus(key); }}>{label}</Button>)}
      {!focus && <Input ml="auto" maxW="300px" size="sm" placeholder="Kode, nama barang atau lokasi" value={search}
        aria-label="Cari aturan stok minimum" maxLength={100} onChange={e => setSearch(e.target.value)} />}
    </HStack>
    <RuleList key={params + ":" + revision} params={params} edit={show} />
  </Panel>;
}
