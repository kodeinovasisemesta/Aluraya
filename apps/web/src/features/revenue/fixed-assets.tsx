"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { Confirmation, Datum, Feedback, FormButtons, Money, Pagination, Panel, Select,
  TextField, messageOf, timeLabel, useDetail } from "@/features/billing/shared";
import { apiRequest } from "@/lib/api/client";
import { DemoVerificationNotice } from "./shared";
import { AccountPicker } from "./finance-account-picker";
import { settlementSourceHref } from "./finance-links";
import { journalStatuses } from "./inventory-valuation";
import { assetAccounts, assetLabels, assetPurchaseFields, canDepreciate, firstDepreciation, purchasedAssetAccounts,
  reviewLabels, type Asset, type AssetPurchase } from "./fixed-asset";

const endpoint = "finance/fixed-assets";
const columns = { base: "minmax(0, 1fr)", md: "repeat(2,minmax(0,1fr))" };
const filters = Object.entries({
  purchases: "Penerimaan PO tanpa kartu", register: "Daftar aset", due: "Penyusutan jatuh tempo", submitted: "Menunggu pemeriksaan",
  unposted: "Disetujui · belum dibukukan", depreciation: "Riwayat penyusutan", returned: "Dikembalikan",
}).map(([value, label]) => ({ value, label }));

type Props = { onBusy: (busy: boolean) => void; onDirty: (dirty: boolean) => void };
type Page = { items: Asset[]; has_more: boolean; summary: {
  count: number; cost: string; book_value: string; depreciated: string; due: number;
} };
type Result = { item: Asset; replayed: boolean };
type Edit = { action: "open" } | { action: "purchase"; receipt: AssetPurchase } | { action: "depreciate" | "approve" | "return"; row: Asset };
const labels = { purchase: "Ajukan aset dari PO", open: "Ajukan saldo awal aset", depreciate: "Ajukan penyusutan", approve: "Setujui dokumen", return: "Kembalikan dokumen" };

function assetLabel(row: Asset) {
  return row.receipt_id && row.kind === "asset_opening" ? "Pembelian aset" : assetLabels[row.kind];
}

function PurchaseDetails({ row }: { row: AssetPurchase }) {
  return <Grid templateColumns={columns} gap="3" fontSize="sm" overflowWrap="anywhere">
    <Datum label="Pesanan · Penerimaan" value={row.po_number + " · " + row.receipt_number} />
    <Datum label="Pemasok" value={row.supplier_code + " · " + row.supplier_name} />
    <Datum label="Barang" value={row.item_code + " · " + row.item_name} />
    <Datum label="Nomor seri · Lokasi" value={row.serial_number + " · " + row.location_code} />
    <Datum label="Tanggal perolehan (WIB)" value={row.accounting_date} />
    <Datum label="Nilai perolehan"><Money value={row.amount} /></Datum>
  </Grid>;
}

function Document({ row }: { row: Asset }) {
  return <Grid templateColumns={columns} mt="3" gap="3" fontSize="sm" overflowWrap="anywhere">
    <Datum label="Aset" value={row.code + " · " + row.name} />
    <Datum label={assetLabel(row) + " · " + row.accounting_date}><Money value={row.amount} /></Datum>
    {row.receipt_id && <>
      <Datum label="Pesanan · Penerimaan" value={row.po_number + " · " + row.receipt_number} />
      <Datum label="Pemasok" value={row.supplier_code} />
      <Datum label="Nomor seri · Lokasi" value={row.serial_number + " · " + row.location_code} />
      <Datum label="ID penerimaan" value={row.receipt_id} />
    </>}
    <Datum label={row.receipt_id ? "Nilai perolehan" : "Saldo awal"}><Money value={row.cost} /></Datum>
    <Datum label={"Nilai sisa · " + row.life_months + " bulan"}><Money value={row.residual} /></Datum>
    <Datum label={row.receipt_id ? "Akun perolehan" : "Akun saldo awal"} value={"Debit " + row.asset_account + " · Kredit " + row.opening_account} />
    <Datum label="Akun penyusutan" value={"Debit " + row.expense_account + " · Kredit " + row.accumulated_account} />
    <Datum label={"Bukti · " + timeLabel(row.created_at)} value={row.evidence_ref} />
    {row.review_ref && row.reviewed_at && <Datum label={"Pemeriksaan · " + timeLabel(row.reviewed_at)} value={row.review_ref} />}
    <Datum label="ID dokumen" value={row.id} />
  </Grid>;
}

function AssetForm({ edit, close, saved, onBusy, onDirty }: Props & {
  edit: Edit; close: () => void; saved: (result: Result) => void;
}) {
  const session = useSession();
  const receipt = edit.action === "purchase" ? edit.receipt : undefined;
  const accounts = receipt ? purchasedAssetAccounts : assetAccounts;
  const [draft, setDraft] = useState({ code: "", name: receipt?.item_name ?? "", accounting_date: receipt?.accounting_date ?? "",
    cost: receipt?.amount ?? "", residual: "0", life_months: "",
    asset_account: "", opening_account: "", accumulated_account: "", expense_account: "", evidence_ref: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const sending = useRef(false);
  const previous = useRef<{ signature: string; key: string } | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { heading.current?.focus(); }, []);
  const review = edit.action === "approve" || edit.action === "return";
  const estimate = firstDepreciation(draft.cost, draft.residual, draft.life_months);
  function update(field: keyof typeof draft, value: string) {
    onDirty(true);
    setDraft(old => ({ ...old, [field]: value }));
    setError("");
  }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (sending.current) return;
    sending.current = true; setBusy(true); onBusy(true); setError("");
    try {
      let path = endpoint;
      let body;
      const evidence = draft.evidence_ref.trim();
      if (evidence.length < 10) throw new Error("Masukkan referensi sepanjang 10–200 karakter.");
      if (edit.action === "open" || edit.action === "purchase") {
        if (!estimate) throw new Error("Periksa nilai aset, nilai sisa dan masa manfaat. Gunakan titik untuk pecahan, tanpa pemisah ribuan.");
        if (Object.keys(assetAccounts).some(key => !draft[key as keyof typeof assetAccounts])) throw new Error("Pilih keempat akun.");
        body = { ...draft, ...(receipt && assetPurchaseFields(receipt)), kind: "asset_opening",
          life_months: Number(draft.life_months), evidence_ref: evidence };
      } else if (edit.action === "depreciate") {
        if (!canDepreciate(edit.row)) throw new Error("Periksa jadwal penyusutan terbaru.");
        body = { kind: "asset_depreciation", asset_id: edit.row.id, accounting_date: edit.row.next_due,
          amount: edit.row.next_amount, evidence_ref: evidence };
      } else {
        path += "/" + edit.row.id + "/" + edit.action;
        body = { version: edit.row.version, review_ref: evidence };
      }
      const signature = JSON.stringify(body);
      if (previous.current?.signature !== signature) previous.current = { signature, key: crypto.randomUUID() };
      const result = await apiRequest<Result>(path, {
        method: "POST", body: JSON.stringify({ ...body, request_key: previous.current.key }),
      }, session.csrf_token);
      if (!result.item?.id || !Object.hasOwn(reviewLabels, result.item.status) ||
        (receipt && result.item.receipt_id !== receipt.receipt_id) || (review && result.item.id !== edit.row.id)) throw new Error("Periksa daftar dokumen sebelum mengulangi pengajuan.");
      saved(result);
    } catch (cause) {
      setError(messageOf(cause));
    } finally {
      sending.current = false; setBusy(false); onBusy(false);
    }
  }
  return <form onSubmit={save}>
    <fieldset disabled={busy} style={{ border: 0, minWidth: 0, padding: 0 }}>
      <Box as="h3" ref={heading} tabIndex={-1} fontWeight="semibold" mb="3">{labels[edit.action]}</Box>
      {edit.action === "open" || edit.action === "purchase" ? <>
        {receipt ? <Box bg="bg.subtle" p="4" borderRadius="lg" mb="4">
          <PurchaseDetails row={receipt} />
          <Text fontSize="sm" mt="4">Tanggal dan nilai mengikuti penerimaan. Setelah disetujui, sumber jurnal mendebit aset tetap dan mengkredit penampung pembelian. Gunakan akun penampung yang sama untuk faktur pemasok.</Text>
        </Box> : <Text fontSize="sm" mb="4">Gunakan sekali untuk aset awal yang belum dicatat pada buku besar Aluraya.
          Masukkan nilai buku awal dan sisa masa manfaat. Penyusutan pertama mengikuti tanggal saldo awal,
          lalu tanggal satu setiap bulan.</Text>}
        <Grid templateColumns={columns} gap="4">
          <TextField name="code" label="Kode aset" value={draft.code} required maxLength={64} onChange={v => update("code", v)} />
          <TextField name="name" label="Nama aset" value={draft.name} required maxLength={150} onChange={v => update("name", v)} />
          {!receipt && <TextField type="date" name="accounting_date" label="Tanggal saldo awal" value={draft.accounting_date}
            required onChange={v => update("accounting_date", v)} />}
          <Field.Root required><Field.Label>{receipt ? "Masa manfaat (bulan)" : "Sisa masa manfaat (bulan)"}</Field.Label>
            <Input type="number" min={1} max={600} name="life_months" required value={draft.life_months}
              onChange={e => update("life_months", e.target.value)} />
          </Field.Root>
          {!receipt && <TextField name="cost" label="Saldo awal (Rp)" required value={draft.cost} onChange={v => update("cost", v)}
            hint="Tanpa pemisah ribuan, misalnya 1200000." />}
          <TextField name="residual" label="Nilai sisa (Rp)" required value={draft.residual} onChange={v => update("residual", v)}
            hint="Nilai akhir aset setelah penyusutan." />
        </Grid>
        <Box p="3" my="4" borderRadius="lg" bg="bg.subtle" fontSize="sm" aria-live="polite">
          Penyusutan garis lurus bulan pertama · <Money value={estimate} />
        </Box>
        <Grid templateColumns={columns} gap="3">
          {(Object.keys(assetAccounts) as (keyof typeof assetAccounts)[]).map(key =>
            <AccountPicker key={key} rule={accounts[key]} label={accounts[key].label.toLowerCase()}
              value={{ code: draft[key] }} choose={account => update(key, account.code)} />)}
        </Grid>
      </> : <>
        <Document row={edit.row} />
        {edit.action === "depreciate" && <Box p="4" bg="bg.subtle" borderRadius="lg" mt="4">
          <Text fontSize="sm">Penyusutan ke-{edit.row.posted_count + 1} · {edit.row.next_due}</Text>
          <Text fontWeight="semibold"><Money value={edit.row.next_amount} /></Text>
          <Text fontSize="sm">Nilai buku saat ini · <Money value={edit.row.book_value} /></Text>
        </Box>}
        {edit.action === "approve" && <Text fontSize="sm" mt="4">Persetujuan mengunci dokumen dan menerbitkan sumber jurnal.
          Jurnal masih harus ditinjau dan dibukukan. Pembatalan dokumen yang disetujui belum tersedia.</Text>}
      </>}
      <Field.Root required mt="4">
        <Field.Label>{review ? edit.action === "return" ? "Alasan pengembalian" : "Referensi pemeriksaan" : "Referensi bukti"}</Field.Label>
        <Input name={review ? "review_ref" : "evidence_ref"} autoComplete="off" required minLength={10} maxLength={200}
          value={draft.evidence_ref} onChange={e => update("evidence_ref", e.target.value)} />
        <Field.HelperText>10–200 karakter. Hindari data pasien dan kredensial.</Field.HelperText>
      </Field.Root>
      <Confirmation key={JSON.stringify(draft)}>Saya telah memeriksa identitas aset, bukti, tanggal, nilai dan akun terkait.</Confirmation>
      <Feedback error={error} />
      <FormButtons busy={busy} label={labels[edit.action]} cancel={close} />
    </fieldset>
  </form>;
}

const equipmentStatus: Record<string, string> = {
  available: "Laik pakai", overdue: "Jatuh tempo", planned: "Pekerjaan terjadwal",
  working: "Sedang dikerjakan", review: "Menunggu pemeriksaan", damaged: "Tidak laik",
};

export function FixedAssets({ onBusy, onDirty, initialFilter, receiptID, assetID }: Props & { initialFilter?: "due" | "submitted"; receiptID?: string; assetID?: string }) {
  const session = useSession();
  const [edit, setEdit] = useState<Edit | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [card, setCard] = useState(assetID ?? "");
  const [focused, setFocused] = useState(receiptID ?? "");
  const [filter, setFilter] = useState<string>(focused ? "purchases" : card ? "register" : initialFilter ?? "");
  const [query, setQuery] = useState("");
  const [input, setInput] = useState("");
  const [offset, setOffset] = useState(0);
  const [revision, setRevision] = useState(0);
  const purchasing = filter === "purchases";
  const suffix = "&q=" + encodeURIComponent(query) + "&limit=20&offset=" + offset +
    (card ? "&asset_id=" + encodeURIComponent(card) : "") + (focused ? "&receipt_id=" + encodeURIComponent(focused) : "");
  const purchases = useDetail<{ items: AssetPurchase[]; has_more: boolean; summary: Page["summary"] }>(
    endpoint + "?filter=purchases" + suffix, revision, !edit && purchasing);
  // A direct link may outlive the claim. Show the existing card and its review actions in that case.
  const hasCard = !!focused && purchasing && purchases.data?.items.length === 0;
  const documents = useDetail<Page>(endpoint + "?filter=" + (hasCard ? "register" : filter) + suffix, revision,
    !edit && (!purchasing || hasCard));
  const list = purchasing && !hasCard ? purchases : documents;
  const summary = list.data?.summary;
  const rows = documents.data?.items ?? [];
  const receipts = purchases.data?.items ?? [];
  const count = rows.length + receipts.length;
  const verified = session.user.mfa_enabled && !session.local_demo_password_only && session.permissions.includes("finance.read");
  const canWrite = verified && session.permissions.includes("finance.write");
  const canReview = verified && session.permissions.includes("finance.review");
  function close() { setEdit(null); onDirty(false); }
  function reload(next = 0) { setOffset(next); setResult(null); setRevision(v => v + 1); }
  function selectFilter(value: string) {
    setCard(""); setFocused(""); setQuery(""); setInput(""); setFilter(value); reload();
  }
  function source(row: Asset) {
    const href = settlementSourceHref(row.settlement_id, session.permissions);
    return row.status === "approved" && href && <Button asChild size="xs" variant="outline">
      <Link href={href}>Buka sumber jurnal</Link></Button>;
  }
  return <Panel title="Aset tetap dan penyusutan">
    {edit ? <AssetForm edit={edit} onBusy={onBusy} onDirty={onDirty} close={close}
      saved={data => { close(); reload(); setResult(data);
        if (edit.action === "purchase") {
          setInput(""); setQuery(""); setFocused(edit.receipt.receipt_id);
        }
      }} /> : <>
      <HStack align="start" justify="space-between" mb="4" gap="3" wrap="wrap">
        <Text color="fg.muted" fontSize="sm" maxW="68ch">
          {purchasing
            ? "Cocokkan penerimaan dengan pesanan dan nomor seri sebelum mengajukan kartu aset."
            : "Nilai buku mengikuti jurnal yang telah dibukukan. Gunakan Penerimaan PO untuk pembelian baru."}
        </Text>
        <HStack wrap="wrap">
          {purchasing ? <Button size="sm" variant="outline" onClick={() => selectFilter("register")}>Lihat daftar aset</Button> :
            <Button colorPalette="brand" size="sm" onClick={() => selectFilter("purchases")}>Penerimaan PO</Button>}
          {canWrite && !purchasing && <Button variant="outline" size="sm" onClick={() => setEdit({ action: "open" })}>Tambah aset awal</Button>}
        </HStack>
      </HStack>
      {session.local_demo_password_only ? <DemoVerificationNotice /> : !session.user.mfa_enabled &&
        <Notice>Aktifkan autentikasi dua langkah untuk mengajukan atau memeriksa aset.</Notice>}
      {result && <HStack role="status" mb="4" wrap="wrap" fontSize="sm">
        <Text>{result.replayed ? "Hasil sebelumnya" : "Tersimpan"} · {result.item.code} · {reviewLabels[result.item.status]}</Text>
        {source(result.item)}
      </HStack>}
      {summary && <Grid templateColumns={{ base: "repeat(2,minmax(0,1fr))", lg: "repeat(5,minmax(0,1fr))" }}
        gap="4" bg="bg.subtle" borderRadius="lg" p="4" mb="5">
        <Datum label="Aset dibukukan" value={summary.count} />
        <Datum label="Nilai perolehan dan saldo awal"><Money value={summary.cost} /></Datum>
        <Datum label="Akumulasi penyusutan"><Money value={summary.depreciated} /></Datum>
        <Datum label="Nilai buku"><Money value={summary.book_value} /></Datum>
        <Datum label="Jatuh tempo" value={summary.due} />
      </Grid>}
      {card ? <HStack wrap="wrap" mb="4">
        <Text fontSize="sm">Aset dari register IPSRS</Text>
        <Button size="sm" variant="outline" onClick={() => selectFilter("register")}>Semua aset</Button>
        <Button size="sm" variant="outline" onClick={() => { setFilter(filter === "register" ? "depreciation" : "register"); reload(); }}>
          {filter === "register" ? "Riwayat penyusutan" : "Kartu aset"}
        </Button>
      </HStack> : focused ? <HStack wrap="wrap" mb="4">
        <Text fontSize="sm">Penerimaan PO terpilih</Text>
        <Button size="sm" variant="outline" onClick={() => selectFilter("purchases")}>Semua penerimaan tanpa kartu</Button>
        <Button size="sm" variant="outline" onClick={() => reload()}>Muat ulang</Button>
      </HStack> : <Grid templateColumns={{ base: "minmax(0,1fr)", md: "1fr 1.4fr auto" }} alignItems="end" gap="3" mb="4">
        <Select name="filter" label="Tampilkan" value={filter} empty="Semua dokumen" required={false} options={filters} onChange={selectFilter} />
        <form id="asset-search" onSubmit={event => { event.preventDefault(); setQuery(input.trim()); reload(); }}>
          <TextField label={purchasing ? "Cari PO, pemasok, barang atau seri" : "Cari kode, nama aset, PO atau seri"} name="q" maxLength={120} value={input} onChange={setInput} />
        </form>
        <Button size="sm" type="submit" form="asset-search" variant="outline">Cari / muat ulang</Button>
      </Grid>}
      {list.error && <Notice error>{list.error}</Notice>}
      {list.loading ? <Text role="status" fontSize="sm">Memuat data aset…</Text> :
        !list.error && !count && <Text fontSize="sm" py="5" color="fg.muted">{focused ? "Penerimaan aset tidak ditemukan." :
          purchasing ? "Tidak ada penerimaan PO yang memerlukan kartu aset." : "Tidak ada dokumen aset yang sesuai."}</Text>}
      {receipts.map(row => <Box key={row.receipt_id} borderTopWidth="1px" py="4">
        <PurchaseDetails row={row} />
        {canWrite && <Button mt="3" colorPalette="brand" size="sm"
          onClick={() => setEdit({ action: "purchase", receipt: row })}>Buat kartu aset</Button>}
      </Box>)}
      {rows.map(row => <Box key={row.id} borderTopWidth="1px" py="4" fontSize="sm" overflowWrap="anywhere">
        <Grid gap="3" templateColumns={{ base: "minmax(0,1fr)", lg: "1.35fr 1fr 1fr" }}>
          <Box>
            <Text fontWeight="semibold">{row.code} · {row.name}</Text>
            <Text fontSize="xs" color="fg.muted">{row.installment ? "Penyusutan ke-" + row.installment : assetLabel(row)} · {row.accounting_date}</Text>
            {row.receipt_id && <Text fontSize="xs">PO {row.po_number} · Seri {row.serial_number}</Text>}
            {row.equipment_id && <>
              <Text fontSize="xs">IPSRS · {row.equipment_status === "available" && !row.equipment_available ? "Tidak tersedia" : equipmentStatus[row.equipment_status ?? ""] ?? "Periksa kondisi"} · {row.equipment_location}</Text>
              {!row.receipt_id && <Text fontSize="xs">Seri {row.serial_number}</Text>}
              <Text fontSize="xs" color="fg.muted">Pemeliharaan {row.maintenance_due} · Kalibrasi {row.calibration_due}</Text>
            </>}
            <Text><Money value={row.amount} /></Text>
          </Box>
          <Box>
            <Text fontWeight="medium">{reviewLabels[row.status]}</Text>
            {row.status === "approved" && <Text fontSize="xs">{journalStatuses[row.journal_status as keyof typeof journalStatuses] || "Belum dibuatkan jurnal"}</Text>}
            {row.status === "submitted" && row.mine && <Text fontSize="xs">Perlu pemeriksa lain.</Text>}
          </Box>
          {row.book_value && <Box>
            <Text>Nilai buku · <Money value={row.book_value} /></Text>
            <Text fontSize="xs" color="fg.muted">{row.posted_count} dari {row.life_months} bulan dibukukan</Text>
            {row.next_due ? <Text color={row.due ? "brand.700" : "fg.muted"}>{row.next_due} · <Money value={row.next_amount} /></Text> :
              <Text fontSize="xs">{row.posted_count === row.life_months ? "Penyusutan selesai" : "Penyusutan sedang diproses"}</Text>}
          </Box>}
        </Grid>
        <HStack mt="3" wrap="wrap">
          {session.permissions.includes("supply.read") && session.permissions.includes("supply.equipment.read") &&
            (row.equipment_id || (row.kind === "asset_opening" && row.status === "approved" && session.permissions.includes("supply.equipment.write"))) &&
            <Button size="xs" variant="outline" asChild>
              <Link href={"/supply?tab=equipment&" + (row.equipment_id ? "equipment=" + row.equipment_id : "asset=" + row.id)}>
                {row.equipment_id ? "Buka alat IPSRS" : "Daftarkan ke IPSRS"}
              </Link>
            </Button>}
          {canWrite && canDepreciate(row) && <Button size="xs" colorPalette="brand" onClick={() => setEdit({ action: "depreciate", row })}>Ajukan penyusutan</Button>}
          {canReview && row.status === "submitted" && !row.mine && <>
            <Button size="xs" colorPalette="brand" onClick={() => setEdit({ action: "approve", row })}>Tinjau dan setujui</Button>
            <Button size="xs" variant="outline" onClick={() => setEdit({ action: "return", row })}>Kembalikan</Button>
          </>}
          {source(row)}
          {row.receipt_id && row.status === "approved" && <Button asChild size="xs" variant="outline">
            <Link href={"/revenue/accounting?tab=procurement&receipt=" + encodeURIComponent(row.receipt_id)}>Telusuri pengadaan</Link>
          </Button>}
        </HStack>
        <Box as="details" mt="3"><summary style={{ cursor: "pointer" }}>Detail dan bukti</summary><Document row={row} /></Box>
      </Box>)}
      {(offset > 0 || list.data?.has_more) && <Pagination offset={offset} change={reload} count={count} loading={list.loading} hasMore={list.data?.has_more} />}
    </>}
  </Panel>;
}
