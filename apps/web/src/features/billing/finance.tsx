"use client";
import { assetSourceLabel } from "@/features/revenue/fixed-asset";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { JournalSourceLink } from "@/features/revenue/journal-source-link";
import { useEffect, useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import {
  Confirmation,
  Datum,
  Details,
  Feedback,
  FormButtons,
  fv,
  jakartaInput,
  Money,
  Pagination,
  Panel,
  shortID,
  Status,
  TextField,
  timeLabel,
  useDetail,
  useList,
  useMutation,
  useWorkspaceNavigation,
  utcInput
} from "./shared";
import { supplierKinds } from "@/features/revenue/supplier-document";
import { settlementInvoiceHref } from "@/features/revenue/finance-links";
import { MappingCoaReview } from "@/features/revenue/mapping-coa-review";

type CashMapping = {
  id: string;
  code: string;
  name: string;
  cash_account: string;
  bank_account: string;
  deposit_liability_account: string;
  discount_account: string;
  effective_at: string;
  status: string;
  version: number;
  revision: number;
  created_by: string;
  last_edited_by: string;
  submitted_by?: string | null;
};
type Settlement = {
  id: string;
  kind: string;
  method: string;
  party: string;
  amount: string;
  patient_amount: string;
  payer_amount: string;
  invoice_id?: string | null;
  payment_id?: string | null;
  source_id: string;
  source_key: string;
  status: string;
  total_dr: string;
  total_cr: string;
  mapping_snapshot: {
    cash?: CashMapping;
    ar?: { patient_ar_account: string; payer_ar_account: string };
    [key: string]: unknown;
  };
  lines: { account_code: string; dimension: string; dr: string; cr: string }[];
  occurred_at: string;
  created_at: string;
};
function localTime(value: string) {
  return new Date(new Date(value).getTime() + 7 * 60 * 60 * 1000).toISOString().slice(0, -1);
}
export function CashMappings({
  onOpenAR,
  onDirty,
  onBusy
}: {
  onOpenAR?: () => void;
  onDirty?: (dirty: boolean) => void;
  onBusy?: (busy: boolean) => void;
} = {}) {
  const session = useSession(),
    list = useList<CashMapping>("finance/cash-mappings"),
    [form, setForm] = useState<{ row?: CashMapping } | null>(null),
    [selected, setSelected] = useState<CashMapping | null>(null),
    command = useMutation(list.reload);
  const canWrite = session.permissions.includes("finance.write");
  const canReview = session.permissions.includes("finance.review");
  const self =
    !!selected && [selected.created_by, selected.last_edited_by, selected.submitted_by].includes(session.user.id);
  useEffect(() => {
    onDirty?.(!!form);
  }, [form, onDirty]);
  useEffect(() => {
    onBusy?.(command.busy);
  }, [command.busy, onBusy]);
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      const row = form?.row,
        input = {
          name: fv(data, "name"),
          cash_account: fv(data, "cash_account"),
          bank_account: fv(data, "bank_account"),
          deposit_liability_account: fv(data, "deposit_liability_account"),
          discount_account: fv(data, "discount_account"),
          effective_at: utcInput(fv(data, "effective_at")),
          ...(row ? { version: row.version } : { code: fv(data, "code") })
        },
        result = await command.run<{ item: CashMapping }>(
          row ? `finance/cash-mappings/${row.id}` : "finance/cash-mappings",
          input,
          "Draft mapping kas tersimpan; approval diperlukan sebelum transaksi menggunakannya.",
          row ? "PATCH" : "POST",
          false
        );
      if (result) {
        setForm(null);
        setSelected(result.item);
      }
    } catch (error) {
      command.setError(error instanceof Error ? error.message : "Mapping belum sah.");
    }
  }
  async function action(row: CashMapping, name: string) {
    const result = await command.run<{ item: CashMapping }>(
      `finance/cash-mappings/${row.id}/${name}`,
      { version: row.version },
      "Tahap mapping kas tercatat.",
      "POST",
      false
    );
    if (result) {
      setSelected(result.item);
      if (name === "revisions") setForm({ row: result.item });
    }
  }
  return (
    <>
      <Feedback error={command.error || list.error} message={command.message} />
      <Panel title="Mapping kas, bank dan deposit">
        <Text fontSize="12px" lineHeight="1.8" color="fg.muted" mb="4">
          Penerimaan, pemakaian deposit, kredit dan refund memerlukan mapping piutang serta mapping kas aktif. Pastikan
          setiap kode sesuai dengan akun COA yang disetujui.
        </Text>
        <HStack gap="3" flexWrap="wrap">
          {canWrite && (
            <Button
              size="sm"
              colorPalette="brand"
              disabled={!!form || command.busy}
              onClick={() => {
                setSelected(null);
                setForm({});
                command.clear();
              }}
            >
              Buat mapping kas
            </Button>
          )}
          {onOpenAR ? (
            <Button size="sm" variant="outline" disabled={command.busy} onClick={onOpenAR}>
              Periksa mapping AR
            </Button>
          ) : (
            <Button asChild size="sm" variant="outline">
              <Link href="/revenue/accounting">Periksa mapping AR</Link>
            </Button>
          )}
          <Button size="sm" variant="outline" disabled={!!form || command.busy} onClick={list.reload}>
            Muat ulang mapping kas
          </Button>
        </HStack>
        {list.loading ? (
          <Text mt="4">Memuat mapping…</Text>
        ) : (
          list.items.map(row => (
            <Box key={row.id} borderTop="1px solid #DBE1E6" py="4" mt="4">
              <HStack justify="space-between" flexWrap="wrap">
                <Text fontWeight="600">
                  {row.code} · {row.name}
                </Text>
                <Status value={row.status} />
              </HStack>
              <Details>
                <Datum label="Versi" value={`r${row.revision} · v${row.version}`} />
                <Datum label="Efektif" value={timeLabel(row.effective_at)} />
              </Details>
              <Button size="sm" variant="outline" disabled={!!form || command.busy} onClick={() => setSelected(row)}>
                Telaah mapping kas
              </Button>
            </Box>
          ))
        )}
        {!list.loading && !list.items.length && (
          <Text fontSize="12px" mt="4">
            Belum ada mapping kas pada halaman ini.
          </Text>
        )}
        <Pagination
          offset={list.offset}
          count={list.items.length}
          loading={list.loading || !!form || command.busy}
          change={list.setOffset}
          hasMore={list.hasMore}
        />
      </Panel>
      {form && (
        <Panel title={form.row ? "Edit draft mapping kas" : "Draft mapping kas"}>
          <form onSubmit={save}>
            <fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
              <Details>
                {form.row ? (
                  <Datum label="Kode / versi" value={`${form.row.code} · v${form.row.version}`} />
                ) : (
                  <TextField name="code" label="Kode mapping" required maxLength={64} />
                )}
                <TextField name="name" label="Nama mapping" initial={form.row?.name} required />
                <TextField
                  name="cash_account"
                  label="Kode akun kas"
                  initial={form.row?.cash_account}
                  required
                  maxLength={64}
                />
                <TextField
                  name="bank_account"
                  label="Kode akun bank"
                  initial={form.row?.bank_account}
                  required
                  maxLength={64}
                />
                <TextField
                  name="deposit_liability_account"
                  label="Kode akun kewajiban deposit"
                  initial={form.row?.deposit_liability_account}
                  required
                  maxLength={64}
                />
                <TextField
                  name="discount_account"
                  label="Kode akun diskon / kredit"
                  initial={form.row?.discount_account}
                  required
                  maxLength={64}
                />
                <TextField
                  name="effective_at"
                  label="Mulai berlaku (WIB)"
                  type="datetime-local"
                  initial={form.row ? localTime(form.row.effective_at) : jakartaInput()}
                  required
                />
              </Details>
              <Confirmation>
                Saya mencatat kode akun dan waktu efektif dari sumber Finance yang disahkan. Mapping harus ditelaah
                pihak berbeda sebelum aktif.
              </Confirmation>
              <FormButtons busy={command.busy} label="Simpan draft mapping" cancel={() => setForm(null)} />
            </fieldset>
          </form>
        </Panel>
      )}
      {selected && !form && (
        <Panel title={`Mapping ${selected.code}`}>
          <Details>
            <Datum label="Kas" value={selected.cash_account} />
            <Datum label="Bank" value={selected.bank_account} />
            <Datum label="Kewajiban deposit" value={selected.deposit_liability_account} />
            <Datum label="Diskon / kredit" value={selected.discount_account} />
            <Datum label="Efektif" value={timeLabel(selected.effective_at)} />
            <Datum label="Status">
              <Status value={selected.status} />
            </Datum>
          </Details>
          <MappingCoaReview
            key={`${selected.id}:${selected.version}`}
            kind="cash"
            mappingID={selected.id}
            version={selected.version}
            disabled={command.busy}
          />
          <HStack gap="3" flexWrap="wrap">
            {selected.status === "draft" && canWrite && (
              <>
                <Button size="sm" variant="outline" disabled={command.busy} onClick={() => setForm({ row: selected })}>
                  Edit draft mapping
                </Button>
                <Button
                  size="sm"
                  colorPalette="brand"
                  disabled={command.busy}
                  onClick={() => action(selected, "submit")}
                >
                  Ajukan mapping kas
                </Button>
              </>
            )}
            {selected.status === "submitted" && canReview && (
              <>
                <Button
                  size="sm"
                  colorPalette="brand"
                  disabled={command.busy || self}
                  onClick={() => action(selected, "approve")}
                >
                  Setujui mapping sebagai reviewer
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={command.busy || self}
                  onClick={() => action(selected, "return")}
                >
                  Kembalikan
                </Button>
              </>
            )}
            {canWrite && ["active", "retired"].includes(selected.status) && (
              <Button size="sm" variant="outline" disabled={command.busy} onClick={() => action(selected, "revisions")}>
                Buat draft revisi mapping
              </Button>
            )}
            <Button size="sm" variant="ghost" disabled={command.busy} onClick={() => setSelected(null)}>
              Tutup mapping
            </Button>
          </HStack>
        </Panel>
      )}
    </>
  );
}
function settlementLabel(row: Settlement) {
  if (row.kind === "payroll_accrual") return "Beban dan utang gaji";
  if (row.kind === "payroll_payment") return "Pembayaran gaji";
  if (row.kind === "asset_opening" || row.kind === "asset_depreciation") return assetSourceLabel(row.kind, row.lines);
  if (Object.hasOwn(supplierKinds, row.kind)) return supplierKinds[row.kind as keyof typeof supplierKinds];
  if (row.kind === "provider_fee") return "Biaya provider · Grup bank";
  if (row.kind === "payer_overpayment") return "Titipan lebih bayar penjamin";
  if (row.kind === "bank_receipt") return "Penerimaan transfer bank penjamin";
  if (row.kind === "inventory_cost") {
    const labels: Record<string, string> = {
      opening: "Saldo awal persediaan",
      receipt: "Penerimaan persediaan",
      issue: row.mapping_snapshot.offset_dimension === "cogs" ? "HPP penyerahan farmasi" : "Beban pemakaian unit",
      return: row.mapping_snapshot.offset_dimension === "cogs" ? "Retur penyerahan farmasi" : "Retur pemakaian unit",
      adjustment:
        row.mapping_snapshot.source_domain === "supply.purchase_return" ? "Retur pembelian" : "Selisih stok opname",
      destruction: "Beban pemusnahan stok"
    };
    return labels[String(row.mapping_snapshot.movement_kind)] ?? "Valuasi persediaan";
  }
  return `${row.kind} · ${row.method}`;
}

function settlementOrigin(row: Settlement) {
  if (row.kind === "payroll_accrual" || row.kind === "payroll_payment") {
    const { run_id, accounting_date, statement_id } = row.mapping_snapshot;
    return (
      <>
        <Datum label="Dokumen penggajian" value={shortID(row.source_id)} />
        {typeof accounting_date === "string" && <Datum label="Tanggal akuntansi" value={accounting_date} />}
        {typeof statement_id === "string" && <Datum label="Mutasi keluar bank" value={shortID(statement_id)} />}
        {typeof run_id === "string" && (
          <Button asChild variant="outline" size="sm">
            <Link href={"/revenue/accounting?tab=payroll&run=" + encodeURIComponent(run_id)}>Buka penggajian</Link>
          </Button>
        )}
      </>
    );
  }
  if (row.kind === "asset_opening" || row.kind === "asset_depreciation") {
    const doc = row.mapping_snapshot;
    return (
      <>
        <Datum label="Dokumen aset" value={row.source_id} />
        {typeof doc.receipt_id === "string" && <Datum label="ID penerimaan PO" value={doc.receipt_id} />}
        {typeof doc.code === "string" && <Datum label="Kode aset" value={doc.code} />}
        {typeof doc.accounting_date === "string" && <Datum label="Tanggal akuntansi" value={doc.accounting_date} />}
        {row.kind === "asset_depreciation" && typeof doc.installment === "number" && (
          <Datum label="Penyusutan ke" value={String(doc.installment)} />
        )}
      </>
    );
  }
  if (Object.hasOwn(supplierKinds, row.kind)) {
    const snapshot = row.mapping_snapshot;
    return (
      <>
        <Datum label="Dokumen pemasok" value={row.source_id} />
        {typeof snapshot.reference === "string" && <Datum label="Nomor bukti" value={snapshot.reference} />}
        {snapshot.supplier_code && typeof snapshot.supplier_code === "string" ? (
          <Datum label="Pemasok" value={[snapshot.supplier_code, snapshot.supplier_name].filter(Boolean).join(" · ")} />
        ) : null}
        {Array.isArray(snapshot.movement_ids) && snapshot.movement_ids.length > 0 && (
          <Datum label="Mutasi penerimaan" value={snapshot.movement_ids.join("\n")} />
        )}
        {row.kind === "price_correction" && (
          <>
            <Datum label="Nilai semula">
              <Money value={String(snapshot.previous_amount)} />
            </Datum>
            <Datum label="Nilai setelah koreksi">
              <Money value={String(snapshot.corrected_amount)} />
            </Datum>
          </>
        )}
        {typeof snapshot.return_id === "string" && <Datum label="Retur pembelian" value={snapshot.return_id} />}
        {typeof snapshot.invoice_id === "string" && <Datum label="Faktur pemasok" value={snapshot.invoice_id} />}
        {typeof snapshot.cash_account_id === "string" && (
          <Datum label="Kas atau rekening" value={snapshot.cash_account_id} />
        )}
        {typeof snapshot.statement_id === "string" && (
          <Datum label="Mutasi keluar bank" value={snapshot.statement_id} />
        )}
      </>
    );
  }
  if (row.kind === "payer_overpayment") {
    const { guarantor_code, overpayment_account } = row.mapping_snapshot;
    return (
      <>
        <Datum label="Transfer penjamin" value={shortID(row.source_id)} />
        {typeof guarantor_code === "string" && <Datum label="Penjamin" value={guarantor_code} />}
        {typeof overpayment_account === "string" && <Datum label="Akun titipan" value={overpayment_account} />}
      </>
    );
  }
  if (row.kind === "provider_fee") return <Datum label="Grup bank" value={shortID(row.source_id)} />;
  if (row.kind === "inventory_cost") {
    const snapshot = row.mapping_snapshot;
    return (
      <>
        <Datum label="Mutasi stok" value={row.source_id} />
        <Datum label="Batch" value={shortID(String(snapshot.batch_id))} />
        <Datum label="Perubahan jumlah" value={String(snapshot.delta)} />
        {typeof snapshot.issue_movement_id === "string" && (
          <Datum label="Mutasi keluar asal" value={snapshot.issue_movement_id} />
        )}
      </>
    );
  }
  return (
    <>
      <Datum label="Invoice" value={shortID(row.invoice_id)} />
      <Datum label="Pembayaran" value={shortID(row.payment_id)} />
    </>
  );
}

export function FinanceSettlements({
  onPrepareJournal,
  onOpenJournal,
  initialID
}: {
  onPrepareJournal?: (id: string) => void;
  onOpenJournal?: (id: string, journalID: string) => void;
  initialID?: string;
} = {}) {
  const router = useRouter(),
    session = useSession(),
    list = useList<Settlement>("finance/settlements"),
    [selectedID, setSelectedID] = useState(initialID ?? ""),
    detail = useDetail<{ item: Settlement }>(`finance/settlements/${selectedID}`, 0, !!selectedID);
  return (
    <>
      <Panel title="Penerimaan, persediaan, utang pemasok, biaya dan koreksi">
        <Button
          size="sm"
          variant="outline"
          loading={list.loading}
          onClick={() => {
            setSelectedID("");
            list.reload();
          }}
        >
          Muat ulang intent Finance
        </Button>
        <Feedback error={list.error || detail.error} />
        {list.loading ? (
          <Text mt="4">Memuat intent…</Text>
        ) : (
          list.items.map(row => (
            <Box key={row.id} py="4" mt="4" borderTop="1px solid #DBE1E6">
              <HStack justify="space-between" flexWrap="wrap">
                <Text fontWeight="600">{settlementLabel(row)}</Text>
                <Status value={row.status} />
              </HStack>
              <Details>
                <Datum label="Jumlah">
                  <Money value={row.amount} />
                </Datum>
                <Datum label="DR / CR" value={`${row.total_dr} / ${row.total_cr}`} />
                <Datum label="Sumber" value={shortID(row.source_id)} />
              </Details>
              <Button size="sm" variant="outline" onClick={() => setSelectedID(row.id)}>
                Periksa baris intent
              </Button>
            </Box>
          ))
        )}
        {!list.loading && !list.error && !list.items.length && (
          <Text fontSize="12px" mt="4">
            Belum ada intent pada halaman ini.
          </Text>
        )}
        <Pagination
          offset={list.offset}
          count={list.items.length}
          loading={list.loading}
          change={next => {
            setSelectedID("");
            list.setOffset(next);
          }}
          hasMore={list.hasMore}
        />
      </Panel>
      {detail.loading && (
        <Text mt="4" fontSize="12px" role="status">
          Memuat rincian intent…
        </Text>
      )}
      {detail.data && (
        <Panel title="Baris akun dan sumber intent">
          <Details>
            <Datum label="Status">
              <Status value={detail.data.item.status} />
            </Datum>
            <Datum label="Jenis" value={settlementLabel(detail.data.item)} />
            <Datum label="Sumber" value={detail.data.item.source_key} />
            <Datum label="Waktu aktual" value={timeLabel(detail.data.item.occurred_at)} />
            {settlementOrigin(detail.data.item)}
            <Datum label="Jumlah">
              <Money value={detail.data.item.amount} />
            </Datum>
          </Details>
          {detail.data.item.lines.map((row, index) => (
            <Box key={index} py="3" borderTop="1px solid #DBE1E6">
              <Details>
                <Datum label="Akun / dimensi" value={`${row.account_code} / ${row.dimension}`} />
                <Datum label="Debit">
                  <Money value={row.dr} />
                </Datum>
                <Datum label="Kredit">
                  <Money value={row.cr} />
                </Datum>
              </Details>
            </Box>
          ))}
          {settlementInvoiceHref(detail.data.item.invoice_id, session.permissions) && (
            <Button asChild size="sm" variant="outline" mr="3">
              <Link href={settlementInvoiceHref(detail.data.item.invoice_id, session.permissions)!}>
                Lihat invoice sumber
              </Link>
            </Button>
          )}
          <JournalSourceLink
            key={`settlement:${detail.data.item.id}`}
            source={{ kind: "settlement", id: detail.data.item.id }}
            eligible={detail.data.item.status === "native_pending"}
            onOpen={
              onOpenJournal
                ? (source, journalID) => onOpenJournal(source.id, journalID)
                : session.permissions.includes("finance.read")
                  ? (source, journalID) =>
                      router.push(
                        `/revenue/accounting?source_kind=settlement&source_id=${encodeURIComponent(source.id)}&journal_id=${encodeURIComponent(journalID)}`
                      )
                  : undefined
            }
            onPrepare={
              onPrepareJournal
                ? source => onPrepareJournal(source.id)
                : session.permissions.includes("finance.read")
                  ? source =>
                      router.push(
                        `/revenue/accounting?source_kind=settlement&source_id=${encodeURIComponent(source.id)}`
                      )
                  : undefined
            }
          />
          <Button size="sm" variant="ghost" onClick={() => setSelectedID("")}>
            Tutup rincian intent
          </Button>
          <Text fontSize="11px" color="fg.muted" mt="4">
            Status sumber tetap tersimpan setelah pembukuan. Periksa jurnal terkait di menu Akuntansi.
          </Text>
        </Panel>
      )}
    </>
  );
}
export function FinanceSettings() {
  const session = useSession(),
    navigation = useWorkspaceNavigation(),
    [tab, setTab] = useState("mapping");
  if (!session.permissions.includes("finance.read"))
    return <Notice>Akses Finance belum diberikan untuk akun ini.</Notice>;
  return (
    <>
      <HStack gap="3" flexWrap="wrap" mb="5">
        <Button
          size="sm"
          variant={tab === "mapping" ? "solid" : "outline"}
          colorPalette="brand"
          disabled={navigation.busy}
          onClick={() => {
            if (navigation.canLeave()) {
              navigation.clearDirty();
              setTab("mapping");
            }
          }}
        >
          Mapping kas
        </Button>
        <Button
          size="sm"
          variant={tab === "intents" ? "solid" : "outline"}
          colorPalette="brand"
          disabled={navigation.busy}
          onClick={() => {
            if (navigation.canLeave()) {
              navigation.clearDirty();
              setTab("intents");
            }
          }}
        >
          Intent Finance
        </Button>
      </HStack>
      {tab === "mapping" ? <CashMappings /> : <FinanceSettlements />}
    </>
  );
}
