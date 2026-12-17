"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { Confirmation, Datum, Feedback, FormButtons, Money, Pagination, Panel, Select, messageOf, shortID, timeLabel, useDetail } from "@/features/billing/shared";
import { DemoVerificationNotice } from "./shared";
import { apiRequest } from "@/lib/api/client";
import { settlementSourceHref } from "./finance-links";
import { AccountPicker } from "./finance-account-picker";
import { accountRules, availableDecisions, journalLabel, movementLabels, needsAcquisitionValue, stockQuantity, valuationInput, valuationStatuses,
  type Decision, type Valuation } from "./inventory-valuation";

const endpoint = "finance/inventory-valuations";
const actionLabels = { submit: "Ajukan valuasi", approve: "Setujui", return: "Kembalikan" };
const formLabels = { submit: "Ajukan valuasi", approve: "Konfirmasi persetujuan", return: "Konfirmasi pengembalian" };
const evidenceLabels = { submit: "Referensi bukti", approve: "Referensi pemeriksaan", return: "Alasan pengembalian" };
const filters = Object.entries({ ...valuationStatuses, corrections: "Opname & pemusnahan belum disetujui", unposted: "Disetujui · belum dibukukan", all: "Semua status" }).map(([value, label]) => ({ value, label }));
const columns = { base: "1fr", md: "repeat(2, minmax(0, 1fr))" };
type Summary = {
  batch_count: number; unvalued_count: number; inventory_value: string; net_cogs: string; unit_expense: string;
  posted_inventory_value: string; unposted_count: number; unposted_corrections: number; inventory_difference: string;
};
type Page = { items: Valuation[]; has_more: boolean; summary: Summary };
type Revision = Pick<Valuation, "version" | "status" | "amount" | "inventory_account" | "offset_account" | "evidence_ref" | "review_ref"> & {
  submitted_at: string; reviewed_at?: string;
};
type Edit = { row: Valuation; action: Decision };
type Parent = { onBusy: (value: boolean) => void; onDirty: (value: boolean) => void };
type Selected = { code: string; name?: string };

function Overview({ summary }: { summary: Summary }) {
  return <Box bg="bg.subtle" borderRadius="lg" p="4" mb="5">
    <Grid templateColumns={{ base: "1fr 1fr", lg: "repeat(4, minmax(0, 1fr))" }} gap="4">
      <Datum label="Nilai persediaan disetujui"><Money value={summary.inventory_value} /></Datum>
      <Datum label="Nilai persediaan dibukukan"><Money value={summary.posted_inventory_value} /></Datum>
      <Datum label="Selisih valuasi dan pembukuan"><Money value={summary.inventory_difference} /></Datum>
      <Datum label="Sumber belum dibukukan" value={summary.unposted_count + summary.unposted_corrections} />
      <Datum label="HPP setelah retur"><Money value={summary.net_cogs} /></Datum>
      <Datum label="Beban unit"><Money value={summary.unit_expense} /></Datum>
      <Datum label="Jumlah batch" value={summary.batch_count} />
      <Datum label="Mutasi belum dinilai" value={summary.unvalued_count} />
    </Grid>
    {summary.unposted_corrections > 0 && <Text fontSize="sm" mt="3">
      Ada {summary.unposted_corrections} koreksi harga yang belum dibukukan. Periksa di Utang pemasok.
    </Text>}
    <Text fontSize="xs" color="fg.muted" mt="3">Ringkasan mencakup seluruh periode di fasilitas ini. HPP dan beban unit mengikuti valuasi disetujui.
      Selisih dihitung dari nilai disetujui dikurangi nilai yang dibukukan dari sumber persediaan dan koreksi harga. Jurnal lain dikecualikan. Filter hanya memengaruhi daftar mutasi.</Text>
  </Box>;
}

function JournalPair({ incoming, inventory, offset, amount }: {
  incoming: boolean; inventory?: string; offset?: string; amount?: string;
}) {
  if (!inventory || !offset || !amount || !/^\d{1,16}(?:\.\d{1,4})?$/.test(amount)) return null;
  return <Box bg="bg.subtle" p="3" borderRadius="md" fontSize="sm" overflowWrap="anywhere">
    {/[1-9]/.test(amount) ? <>Debit {incoming ? inventory : offset} · Kredit {incoming ? offset : inventory} · <Money value={amount} /></>
      : "Nilai nol. Tidak ada sumber jurnal untuk mutasi ini."}
  </Box>;
}

function Movement({ row, detail = false }: { row: Valuation; detail?: boolean }) {
  return <Box minW="0" fontSize="sm" overflowWrap="anywhere">
    <Text fontWeight="semibold">{row.item_name} · {row.item_code}</Text>
    {row.count_id && <Text color="brand.700">Opname · sistem {stockQuantity(row.count_expected ?? "0")} · fisik {stockQuantity(row.count_actual ?? "0")}</Text>}
    {row.disposal_id && <Text color="brand.700">Berita acara · {row.disposal_number}</Text>}
    {row.po_number && <Text color="brand.700">{row.po_number} · {row.receipt_number} · {row.supplier_name}</Text>}
    <Text>{row.return_reference ? "Retur pembelian " + row.return_reference : movementLabels[row.kind]} · {stockQuantity(row.delta)} {row.base_unit}</Text>
    <Text color="fg.muted" fontSize="xs">Batch {row.batch_code} · {row.location_code} · {timeLabel(row.occurred_at)}</Text>
    <Text color="fg.muted" fontSize="xs">Mutasi {detail ? row.movement_id : shortID(row.movement_id)}</Text>
    {row.issue_movement_id && <Text fontSize="xs">Pengeluaran asal {detail ? row.issue_movement_id : shortID(row.issue_movement_id)}</Text>}
  </Box>;
}

function History({ row }: { row: Valuation }) {
  const history = useDetail<{ items: Revision[] }>(endpoint + "/" + row.movement_id + "/history");
  return <Box mt="3" pl="3" borderLeftWidth="2px" overflowWrap="anywhere">
    {history.loading && <Text role="status">Memuat riwayat…</Text>}
    {history.error && <Notice error>{history.error}</Notice>}
    {history.data?.items.map(entry => <Box key={entry.version} py="2" fontSize="sm">
      <Text fontWeight="medium">Versi {entry.version} · {valuationStatuses[entry.status]} · {timeLabel(entry.reviewed_at || entry.submitted_at)}</Text>
      <Text>Usulan {entry.evidence_ref}</Text>
      {entry.review_ref && <Text>Telaah {entry.review_ref}</Text>}
      <JournalPair incoming={!row.delta.startsWith("-")} inventory={entry.inventory_account} offset={entry.offset_account} amount={entry.amount} />
    </Box>)}
    {history.data?.items.length === 0 && <Text>Riwayat keputusan belum tersedia.</Text>}
  </Box>;
}

function ValuationForm({ edit: { row, action }, onBusy, onDirty, close, completed }: Parent & {
  edit: Edit; close: () => void; completed: (item: Valuation, replayed: boolean) => void;
}) {
  const session = useSession();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [total, setTotal] = useState(row.purchase_amount || row.amount || "");
  const [inventory, setInventory] = useState<Selected>({ code: row.inventory_account || "" });
  const [offset, setOffset] = useState<Selected>({ code: row.offset_account || "" });
  const [evidence, setEvidence] = useState("");
  const sending = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { heading.current?.focus(); }, []);
  const previous = useRef<{ signature: string; key: string } | null>(null);
  const submit = action === "submit";
  const manual = needsAcquisitionValue(row);
  const fields = { amount: total, inventory: inventory.code, offset: offset.code, evidence };
  const signature = JSON.stringify(fields);
  const allowed = availableDecisions(row, session.permissions, (session.user.mfa_enabled && !session.local_demo_password_only)).includes(action);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (sending.current || !allowed) return;
    sending.current = true;
    setBusy(true);
    onBusy(true);
    setError("");
    try {
      const body = valuationInput(row, action, fields);
      const fingerprint = JSON.stringify(body);
      if (previous.current?.signature !== fingerprint) previous.current = { signature: fingerprint, key: crypto.randomUUID() };
      const result = await apiRequest<{ item: Valuation; replayed: boolean }>(endpoint + "/" + row.movement_id + "/" + action,
        { method: "POST", body: JSON.stringify({ ...body, request_key: previous.current.key }) }, session.csrf_token);
      if (result.item?.movement_id !== row.movement_id || !Object.hasOwn(valuationStatuses, result.item.status)) {
        throw new Error("Status mutasi belum dapat dipastikan. Periksa daftar atau ulangi dengan isian yang sama.");
      }
      completed(result.item, result.replayed);
    } catch (cause) { setError(messageOf(cause)); }
    finally { sending.current = false; setBusy(false); onBusy(false); }
  }
  return <form onSubmit={save} onChange={() => onDirty(true)}>
    <fieldset disabled={busy} style={{ border: 0, minWidth: 0, padding: 0 }}>
      <Box as="h3" fontWeight="semibold" mb="3" ref={heading} tabIndex={-1}>{actionLabels[action]} · {accountRules[row.offset_dimension].label}</Box>
      <Movement row={row} detail />
      {row.evidence_ref && <Text mt="3" fontSize="sm" overflowWrap="anywhere">Bukti usulan · {row.evidence_ref}</Text>}
      {row.status === "returned" && <Text mt="2" fontSize="sm" overflowWrap="anywhere">Alasan pengembalian · {row.review_ref}</Text>}
      <Box my="4">
        {manual && submit ? <Field.Root required maxW="md">
          <Field.Label>Nilai perolehan total (Rp)</Field.Label>
          <Input autoComplete="off" name="amount" inputMode="decimal" value={total} required maxLength={21}
            onChange={event => setTotal(event.target.value)} />
          <Field.HelperText>Isi total untuk {stockQuantity(row.delta)} {row.base_unit} tanpa pemisah ribuan. Gunakan titik untuk maksimal empat angka desimal.</Field.HelperText>
        </Field.Root> : <>
          <Datum label="Nilai mutasi"><Money value={row.purchase_amount ?? row.amount} /></Datum>
          {row.count_id && <Text color="brand.700">Opname · sistem {stockQuantity(row.count_expected ?? "0")} · fisik {stockQuantity(row.count_actual ?? "0")}</Text>}
    {row.disposal_id && <Text color="brand.700">Berita acara · {row.disposal_number}</Text>}
    {row.po_number && <Text fontSize="xs">Harga PO <Money value={row.unit_price} /> × {stockQuantity(row.delta)} {row.base_unit} diterima</Text>}
          {!manual && !row.po_number && <Text fontSize="xs" color="fg.muted">{row.return_reference
            ? "Biaya barang keluar sesuai nilai retur. Akun penampung mengikuti faktur pemasok." : row.kind === "return"
            ? "Retur mengikuti biaya pengeluaran asal." : "Nilai mengikuti biaya rata-rata tertimbang batch saat stok keluar."}</Text>}
        </>}
      </Box>
      {submit && <Grid templateColumns={columns} gap="3" mb="4">
        <AccountPicker rule={accountRules.inventory} label="akun persediaan" value={inventory} locked={row.inventory_locked || row.kind === "return"}
          choose={account => { setInventory(account); onDirty(true); }} />
        <AccountPicker rule={accountRules[row.offset_dimension]} label="akun lawan" value={offset} locked={row.kind === "return" || row.source_domain === "supply.purchase_return"}
          choose={account => { setOffset(account); onDirty(true); }} />
      </Grid>}
      {!row.inventory_locked && action !== "return" && <Text fontSize="sm" mb="3">
        Setelah disetujui, akun persediaan ini akan digunakan untuk seluruh mutasi batch, termasuk saat stok habis lalu terisi kembali.
      </Text>}
      <JournalPair incoming={!row.delta.startsWith("-")} inventory={inventory.code} offset={offset.code} amount={total} />
      <Field.Root required mt="4">
        <Field.Label>{evidenceLabels[action]}</Field.Label>
        <Input name={submit ? "evidence_ref" : "review_ref"} autoComplete="off" required minLength={10} maxLength={200}
          value={evidence} onChange={event => setEvidence(event.target.value)} />
        <Field.HelperText>10–200 karakter. Gunakan referensi internal tanpa identitas pasien atau catatan medis.</Field.HelperText>
      </Field.Root>
      <Confirmation key={signature}>Saya telah memeriksa mutasi, nilai dan akun yang terkait dengan keputusan ini.</Confirmation>
      {error && <Notice error>{error} Periksa daftar mutasi jika data berubah. Pengulangan tanpa perubahan menggunakan kunci yang sama.</Notice>}
      <FormButtons busy={busy} label={formLabels[action]} disabled={!allowed} cancel={close} />
    </fieldset>
  </form>;
}

export function InventoryValuations({ onBusy, onDirty, onSource, receiptID, movementID, corrections }: Parent & { receiptID?: string; movementID?: string; corrections?: boolean; onSource: (id: string) => void }) {
  const session = useSession();
  const [status, setStatus] = useState(receiptID || movementID ? "all" : corrections ? "corrections" : "");
  const [search, setSearch] = useState("");
  const [q, setQ] = useState("");
  const [offset, setOffset] = useState(0);
  const [revision, setRevision] = useState(0);
  const [edit, setEdit] = useState<Edit | null>(null);
  const [historyID, setHistoryID] = useState("");
  const [result, setResult] = useState<{ item: Valuation; replayed: boolean } | null>(null);
  const list = useDetail<Page>(`${endpoint}?status=${status || "open"}&q=${encodeURIComponent(q)}&limit=20&offset=${offset}${receiptID ? "&receipt_id=" + receiptID : movementID ? "&movement_id=" + movementID : ""}`, revision);
  const rows = list.data?.items ?? [];
  function reload(nextOffset = 0) {
    setHistoryID(""); setResult(null); setOffset(nextOffset); setRevision(value => value + 1);
  }
  function close() { setEdit(null); onDirty(false); }
  function sourceButton(row: Valuation) {
    const id = row.settlement_id;
    return row.status === "approved" && id && settlementSourceHref(id, session.permissions) ?
      <Button type="button" size="xs" variant="outline" onClick={() => onSource(id)}>Buka sumber jurnal</Button> : null;
  }
  return <Panel title="Valuasi persediaan">
    {movementID && <HStack mb="4" wrap="wrap">
      <Text fontSize="sm">Mutasi stok terpilih</Text>
      <Button size="xs" variant="outline" asChild><Link href="/revenue/accounting?tab=inventory-valuations">Semua mutasi</Link></Button>
    </HStack>}
    {receiptID && <HStack mb="4" wrap="wrap">
      <Button size="xs" variant="outline" asChild><Link href={"/revenue/accounting?tab=procurement&receipt=" + receiptID}>Kembali ke jejak pengadaan</Link></Button>
      <Button size="xs" variant="ghost" asChild><Link href="/revenue/accounting?tab=inventory-valuations">Semua mutasi</Link></Button>
    </HStack>}
    {edit ? <ValuationForm edit={edit} onDirty={onDirty} onBusy={onBusy} close={close} completed={(item, replayed) => {
      close(); reload(); setResult({ item, replayed });
    }} /> : <>
      <Text fontSize="sm" mb="4" color="fg.muted">
        Nilai stok dihitung dengan rata-rata bergerak per batch sesuai urutan pencatatan.
        Transfer antarlokasi tidak mengubah nilai total fasilitas. Persetujuan tidak membukukan jurnal atau menagih pasien secara otomatis.
      </Text>
      {result && <Box mb="4" role="status" overflowWrap="anywhere">
        <Text fontSize="sm" mb="2">{result.replayed ? "Hasil sebelumnya" : "Tersimpan"} · {result.item.item_code} · {result.item.batch_code} · {valuationStatuses[result.item.status]}</Text>
        {result.item.status === "approved" && <Text fontSize="sm" mb="2">{journalLabel(result.item)}</Text>}
        {sourceButton(result.item)}
      </Box>}
      {list.data?.summary && <Overview summary={list.data.summary} />}
      <form onSubmit={event => { event.preventDefault(); setQ(search.trim()); reload(); }}>
        <HStack gap="3" mb="4" align="end" flexWrap="wrap">
          <Box flex="1" minW="195px">
            <Select name="status" label="Status valuasi" value={status} required={false} empty="Semua yang belum disetujui"
              options={filters} onChange={value => { setStatus(value); reload(); }} />
          </Box>
          <Box flex="1" minW="175px"><Field.Root><Field.Label>Barang, batch, PO atau penerimaan</Field.Label>
            <Input type="search" maxLength={64} value={search} onChange={event => setSearch(event.target.value)} />
          </Field.Root></Box>
          <Button type="submit" loading={list.loading} size="sm" colorPalette="brand">Cari</Button>
          <Button type="button" variant="outline" size="sm" disabled={list.loading}
            onClick={() => { setSearch(""); setQ(""); setStatus(""); reload(); }}>Atur ulang</Button>
        </HStack>
      </form>
      <Feedback error={list.error} />
      {session.local_demo_password_only ? <DemoVerificationNotice /> : !session.user.mfa_enabled && <Notice>Aktifkan autentikasi dua langkah untuk mengajukan dan meninjau valuasi.</Notice>}
      {list.loading && <Text role="status">Memuat mutasi persediaan…</Text>}
      {!list.loading && !list.error && !rows.length && <Text fontSize="sm">Tidak ada mutasi yang sesuai pada halaman ini.</Text>}
      {rows.map(row => <Box key={row.movement_id} py="4" borderTopWidth="1px">
        <Grid templateColumns={{ base: "1fr", lg: "minmax(0, 1.3fr) minmax(0, 1fr) minmax(0, 1fr)" }} gap="3" fontSize="sm">
          <Movement row={row} />
          <Box overflowWrap="anywhere">
            <Text fontWeight="medium">{accountRules[row.offset_dimension]?.label || "Akun lawan belum ditentukan"}</Text>
            {row.effective_amount && row.effective_amount !== row.amount ? <>
              <Money value={row.effective_amount} />
              <Text fontSize="xs" color="fg.muted">Nilai awal <Money value={row.amount} /> · Riwayat koreksi di Utang pemasok</Text>
            </> : <Money value={row.purchase_amount ?? row.amount} />}
            {row.quantity_after && row.value_after && <Text color="fg.muted" fontSize="xs">
              {row.status === "approved" ? "Sisa batch" : "Proyeksi sisa batch"} · {stockQuantity(row.quantity_after)} {row.base_unit} · <Money value={row.value_after} />
            </Text>}
            {session.permissions.includes("supply.read") && (row.count_id || row.disposal_id) && <Button asChild size="xs" variant="outline" my="1">
              <Link href={row.count_id ? "/supply?tab=counts&count=" + row.count_id : "/supply?tab=disposals&disposal=" + row.disposal_id}>Lihat bukti gudang</Link>
            </Button>}
            {row.evidence_ref && <Text fontSize="xs">Bukti · {row.evidence_ref}</Text>}
            {row.review_ref && <Text fontSize="xs">Telaah · {row.review_ref}</Text>}
          </Box>
          <Box>
            <Text fontWeight="medium" mb="2">{valuationStatuses[row.status]}</Text>
            {row.status === "approved" && <Text fontSize="xs" mb="2">{journalLabel(row)}</Text>}
            {row.blocked_reason && <Text fontSize="xs">{row.blocked_reason}</Text>}
            {row.status === "submitted" && row.mine && <Text fontSize="xs">Perlu pemeriksa lain.</Text>}
            <HStack gap="2" flexWrap="wrap">
              {availableDecisions(row, session.permissions, (session.user.mfa_enabled && !session.local_demo_password_only)).map(action =>
                <Button key={action} size="xs" variant={action === "return" ? "outline" : "solid"} colorPalette="brand"
                  onClick={() => { setResult(null); setEdit({ row, action }); }}>{actionLabels[action]}</Button>)}
              {sourceButton(row)}
              {row.version > 0 && <Button type="button" size="xs" variant="ghost" aria-expanded={historyID === row.movement_id}
                onClick={() => setHistoryID(historyID === row.movement_id ? "" : row.movement_id)}>
                {historyID === row.movement_id ? "Tutup riwayat" : "Riwayat"}
              </Button>}
            </HStack>
          </Box>
        </Grid>
        {historyID === row.movement_id && <History row={row} />}
      </Box>)}
      <Pagination count={rows.length} offset={offset} hasMore={list.data?.has_more} change={reload} loading={list.loading} />
    </>}
  </Panel>;
}
