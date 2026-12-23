"use client";

import Link from "next/link";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Table, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { CashMappings, FinanceSettlements } from "@/features/billing/finance";
import { useDetail, useList } from "@/features/billing/shared";
import { Accounts } from "./accounts";
import { Periods } from "./periods";
import { Journals, type JournalSource } from "./journals";
import { JournalSourceLink } from "./journal-source-link";
import { SourceJournalQueue } from "./source-journal-queue";
import { GLOwner } from "./gl-owner";
import { NativeLedger } from "./native-ledger";
import { ReversalProposals } from "./reversal-proposals";
import { BookClosing } from "./book-closing";
import { CashFlow, SupplierAging } from "./cash-flow";
import { FixedAssets } from "./fixed-assets";
import { TrialBalance } from "./trial-balance";
import { FinancialStatements } from "./financial-statements";
import { AccountLedger, JournalReport } from "./ledger-reports";
import { ReceivableAging } from "./receivable-aging";
import { FloorStock } from "./floor-stock";
import { Procurement } from "./procurement";
import { SupplierDocuments } from "./supplier-documents";
import { PayrollTreasury } from "./payroll-treasury";
import { InventoryValuations } from "./inventory-valuations";
import { NativeLedgerMovements } from "./native-ledger-movements";
import { FacilityReconciliation } from "./facility-reconciliation";
import { MappingCoaReview } from "./mapping-coa-review";
import { intentChargeHref } from "./finance-links";
import {
  Datum,
  errorMessage,
  Money,
  Pagination,
  Panel,
  FinanceGate,
  RevenueNav,
  shortID,
  stateLabels,
  TextField,
  timeLabel
} from "./shared";
import type { ListResult } from "./types";

type Mapping = {
  id: string;
  code: string;
  name: string;
  patient_ar_account: string;
  payer_ar_account: string;
  unbilled_revenue_account: string;
  effective_at: string;
  revision: number;
  version: number;
  status: string;
  created_by: string;
  last_edited_by: string;
  submitted_by?: string | null;
};
type Intent = {
  id: string;
  source_key: string;
  source_type: string;
  source_id: string;
  currency: string;
  status: string;
  patient_amount: string;
  payer_amount: string;
  net_amount: string;
  total_dr: string;
  total_cr: string;
  mapping_id: string;
  mapping_snapshot: Mapping;
  lines: { account_code: string; dimension: string; dr: string; cr: string }[];
  reversal_of_intent_id?: string | null;
  created_at: string;
};
const dimensionLabels: Record<string, string> = {
  patient_ar: "Piutang pasien",
  payer_ar: "Piutang penjamin",
  unbilled_revenue: "Pendapatan belum ditagihkan"
};

function localDate(value?: string) {
  if (!value) return "";
  const date = new Date(value);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

function MappingForm({ row, onDone, close }: { row?: Mapping; onDone: () => Promise<void>; close: () => void }) {
  const session = useSession(),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const data = new FormData(event.currentTarget),
      value = (key: string) => String(data.get(key) ?? "").trim();
    const accounts = [value("patient_ar_account"), value("payer_ar_account"), value("unbilled_revenue_account")];
    if (new Set(accounts.map(v => v.toUpperCase())).size !== 3) {
      setError("Akun piutang pasien, piutang penjamin dan pendapatan harus berbeda.");
      return;
    }
    const payload: Record<string, unknown> = {
      code: row?.code ?? value("code"),
      name: value("name"),
      patient_ar_account: accounts[0],
      payer_ar_account: accounts[1],
      unbilled_revenue_account: accounts[2]
    };
    if (value("effective_at")) payload.effective_at = new Date(value("effective_at")).toISOString();
    if (row) {
      payload.version = row.version;
      delete payload.code;
    }
    setBusy(true);
    try {
      await apiRequest(
        `finance/mappings${row ? `/${row.id}` : ""}`,
        { method: row ? "PATCH" : "POST", body: JSON.stringify(payload) },
        session.csrf_token
      );
      await onDone();
      close();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Panel title={row ? "Ubah draft mapping" : "Tambah mapping akun"}>
      <Text fontSize="12px" color="fg.muted" mb="4">
        Gunakan kode akun yang disahkan pemilik keuangan rumah sakit. Persetujuan mapping menggunakan reviewer berbeda.
      </Text>
      <form onSubmit={save}>
        <fieldset disabled={busy} style={{ border: 0, padding: 0, margin: 0 }}>
          <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4">
            <Field.Root required>
              <Field.Label>Kode mapping</Field.Label>
              <Input
                name="code"
                defaultValue={row?.code}
                readOnly={!!row}
                required
                maxLength={64}
                pattern="[A-Za-z0-9_.-]+"
              />
            </Field.Root>
            <TextField name="name" label="Nama mapping" initial={row?.name} required />
            <TextField
              name="patient_ar_account"
              label="Akun piutang pasien"
              initial={row?.patient_ar_account}
              required
              maxLength={64}
            />
            <TextField
              name="payer_ar_account"
              label="Akun piutang penjamin"
              initial={row?.payer_ar_account}
              required
              maxLength={64}
            />
            <TextField
              name="unbilled_revenue_account"
              label="Akun pendapatan belum ditagihkan"
              initial={row?.unbilled_revenue_account}
              required
              maxLength={64}
            />
            <Field.Root>
              <Field.Label>Efektif mulai (opsional)</Field.Label>
              <Input name="effective_at" type="datetime-local" defaultValue={localDate(row?.effective_at)} />
              <Field.HelperText>Kosong memakai waktu pembuatan. Aktivasi menunggu waktu efektif.</Field.HelperText>
            </Field.Root>
          </Grid>
          {error && <Notice error>{error}</Notice>}
          <HStack mt="5">
            <Button type="submit" size="sm" colorPalette="brand" loading={busy}>
              Simpan draft
            </Button>
            <Button size="sm" variant="ghost" onClick={close}>
              Batal
            </Button>
          </HStack>
        </fieldset>
      </form>
    </Panel>
  );
}

function MappingDetails({ row }: { row: Mapping }) {
  return (
    <Grid templateColumns={{ base: "1fr", md: "1fr 1fr", xl: "repeat(3, 1fr)" }} gap="5">
      <Datum label="Mapping" value={`${row.code} · ${row.name}`} />
      <Datum label="Revisi / versi" value={`r${row.revision} / v${row.version}`} />
      <Datum label="Status" value={stateLabels[row.status] ?? row.status} />
      <Datum label="Piutang pasien" value={row.patient_ar_account} />
      <Datum label="Piutang penjamin" value={row.payer_ar_account} />
      <Datum label="Pendapatan belum ditagihkan" value={row.unbilled_revenue_account} />
      <Datum label="Efektif mulai" value={timeLabel(row.effective_at)} />
    </Grid>
  );
}

function Mappings() {
  const session = useSession(),
    [rows, setRows] = useState<Mapping[]>([]),
    [offset, setOffset] = useState(0),
    [query, setQuery] = useState("");
  const [form, setForm] = useState<"new" | Mapping | null>(null),
    [detail, setDetail] = useState<Mapping | null>(null),
    [action, setAction] = useState<string | null>(null),
    [busy, setBusy] = useState(true),
    [error, setError] = useState(""),
    [message, setMessage] = useState("");
  const [inspectedAt, setInspectedAt] = useState(0);
  const load = useCallback(
    () =>
      apiRequest<ListResult<Mapping>>(`finance/mappings?limit=20&offset=${offset}&q=${encodeURIComponent(query)}`)
        .then(result => {
          setRows(result.items ?? []);
          setError("");
        })
        .catch(error => setError(errorMessage(error)))
        .finally(() => setBusy(false)),
    [offset, query]
  );
  useEffect(() => {
    void load();
  }, [load]);
  async function inspect(row: Mapping) {
    setBusy(true);
    setAction(null);
    setDetail(null);
    try {
      const result = await apiRequest<{ item: Mapping }>(`finance/mappings/${row.id}`);
      setDetail(result.item);
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  async function transition(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!detail || !action) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest(
        `finance/mappings/${detail.id}/${action}`,
        { method: "POST", body: JSON.stringify({ version: detail.version }) },
        session.csrf_token
      );
      setDetail(null);
      setAction(null);
      setMessage("Perubahan mapping dicatat beserta versinya.");
      await load();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  const self = detail && [detail.created_by, detail.last_edited_by, detail.submitted_by].includes(session.user.id),
    future = detail && new Date(detail.effective_at).getTime() > inspectedAt;
  return (
    <>
      <Panel title="Mapping akun berversi">
        <HStack justify="space-between" mb="5" flexWrap="wrap">
          <Text fontSize="12px" color="fg.muted">
            Satu mapping aktif dipakai untuk intent baru. Intent lama mempertahankan snapshot akun.
          </Text>
          {session.permissions.includes("finance.write") && (
            <Button
              size="sm"
              colorPalette="brand"
              onClick={() => {
                setForm("new");
                setDetail(null);
              }}
            >
              Tambah mapping
            </Button>
          )}
        </HStack>
        <form
          onSubmit={event => {
            event.preventDefault();
            setBusy(true);
            const next = String(new FormData(event.currentTarget).get("q") ?? "").trim();
            if (offset === 0 && next === query) void load();
            else {
              setOffset(0);
              setQuery(next);
            }
          }}
        >
          <HStack mb="4">
            <Input name="q" aria-label="Cari mapping" placeholder="Cari kode / nama mapping" maxW="360px" />
            <Button type="submit" size="sm" variant="outline">
              Cari
            </Button>
            <Button
              size="sm"
              variant="ghost"
              loading={busy}
              onClick={() => {
                setBusy(true);
                void load();
              }}
            >
              Muat ulang
            </Button>
          </HStack>
        </form>
        <Box overflowX="auto">
          <Table.Root size="sm">
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeader>Kode / nama</Table.ColumnHeader>
                <Table.ColumnHeader>Efektif mulai</Table.ColumnHeader>
                <Table.ColumnHeader>Status / revisi</Table.ColumnHeader>
                <Table.ColumnHeader>Aksi</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {rows.map(row => (
                <Table.Row key={row.id}>
                  <Table.Cell>
                    {row.code} · {row.name}
                  </Table.Cell>
                  <Table.Cell>{timeLabel(row.effective_at)}</Table.Cell>
                  <Table.Cell>
                    {stateLabels[row.status]} · r{row.revision}
                  </Table.Cell>
                  <Table.Cell>
                    <HStack flexWrap="wrap">
                      <Button
                        size="xs"
                        variant="outline"
                        disabled={busy}
                        onClick={() => {
                          setInspectedAt(Date.now());
                          void inspect(row);
                        }}
                      >
                        Detail / review
                      </Button>
                      {row.status === "draft" && session.permissions.includes("finance.write") && (
                        <Button size="xs" variant="outline" onClick={() => setForm(row)}>
                          Ubah draft
                        </Button>
                      )}
                    </HStack>
                  </Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
        </Box>
        {!rows.length && (
          <Text fontSize="12px" color="fg.muted" py="4">
            {busy ? "Memuat mapping…" : "Belum ada mapping."}
          </Text>
        )}
        <Pagination
          offset={offset}
          count={rows.length}
          busy={busy}
          change={next => {
            setOffset(next);
            setBusy(true);
            setDetail(null);
          }}
        />
      </Panel>
      {error && <Notice error>{error}</Notice>}
      {message && <Notice>{message}</Notice>}
      {form && (
        <MappingForm
          key={form === "new" ? "new" : `${form.id}:${form.version}`}
          row={form === "new" ? undefined : form}
          onDone={load}
          close={() => setForm(null)}
        />
      )}
      {detail && (
        <Panel title="Detail mapping">
          <MappingDetails row={detail} />
          <MappingCoaReview
            key={`${detail.id}:${detail.version}`}
            kind="ar"
            mappingID={detail.id}
            version={detail.version}
            disabled={busy}
          />
          {detail.status === "submitted" && self && (
            <Notice>Persetujuan memerlukan reviewer berbeda dari pembuat, editor dan pengaju.</Notice>
          )}
          {detail.status === "submitted" && future && (
            <Notice>Waktu efektif belum tercapai; persetujuan belum dapat diberikan.</Notice>
          )}
          <HStack mt="5" flexWrap="wrap">
            {detail.status === "draft" && session.permissions.includes("finance.write") && (
              <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => setAction("submit")}>
                Ajukan review
              </Button>
            )}
            {detail.status === "submitted" && session.permissions.includes("finance.review") && (
              <>
                <Button
                  size="sm"
                  colorPalette="brand"
                  disabled={busy || !!self || !!future}
                  onClick={() => setAction("approve")}
                >
                  Tinjau persetujuan
                </Button>
                <Button size="sm" variant="outline" disabled={busy || !!self} onClick={() => setAction("return")}>
                  Kembalikan
                </Button>
              </>
            )}
            {detail.status === "active" && session.permissions.includes("finance.write") && (
              <Button size="sm" variant="outline" disabled={busy} onClick={() => setAction("revisions")}>
                Buat revisi
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => setDetail(null)}>
              Tutup
            </Button>
          </HStack>
          {action && (
            <Box key={action} bg="#ECF0F3" p="4" borderRadius="lg" mt="5">
              <form onSubmit={transition}>
                <Box as="label" display="flex" gap="3" fontSize="12px" mb="4">
                  <input type="checkbox" required />
                  <span>
                    Saya telah memeriksa ketiga akun, waktu efektif dan dampak pada intent baru untuk versi{" "}
                    {detail.version}.
                  </span>
                </Box>
                <HStack>
                  <Button
                    type="submit"
                    size="sm"
                    colorPalette="brand"
                    loading={busy}
                    disabled={(action === "approve" && (!!self || !!future)) || (action === "return" && !!self)}
                  >
                    Konfirmasi{" "}
                    {action === "approve"
                      ? "persetujuan"
                      : action === "submit"
                        ? "pengajuan"
                        : action === "return"
                          ? "pengembalian"
                          : "revisi"}
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => setAction(null)}>
                    Batal
                  </Button>
                </HStack>
              </form>
            </Box>
          )}
        </Panel>
      )}
    </>
  );
}

function ChargeIntents({
  onPrepareJournal,
  onOpenJournal,
  initialID
}: {
  onPrepareJournal: (source: JournalSource) => void;
  onOpenJournal: (source: JournalSource, id: string) => void;
  initialID?: string;
}) {
  const session = useSession(),
    list = useList<Intent>("finance/intents"),
    [selectedID, setSelectedID] = useState(initialID ?? "");
  const detail = useDetail<{ item: Intent }>(`finance/intents/${selectedID}`, 0, !!selectedID);
  const row = detail.data?.item,
    href = row ? intentChargeHref(row.source_type, row.source_id, session.permissions) : null;
  return (
    <>
      <Panel title="Intent charge dan pembalikan">
        <Button
          size="sm"
          variant="outline"
          mb="4"
          loading={list.loading}
          onClick={() => {
            setSelectedID("");
            list.reload();
          }}
        >
          Muat ulang
        </Button>
        {list.error && <Notice error>{list.error}</Notice>}
        {list.loading ? (
          <Text fontSize="12px" color="fg.muted" py="4">
            Memuat intent…
          </Text>
        ) : !list.error && !list.items.length ? (
          <Text fontSize="12px" color="fg.muted" py="4">
            Belum ada intent pada halaman ini.
          </Text>
        ) : (
          <Box overflowX="auto">
            <Table.Root size="sm">
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeader>Waktu / sumber</Table.ColumnHeader>
                  <Table.ColumnHeader>Total debit</Table.ColumnHeader>
                  <Table.ColumnHeader>Total kredit</Table.ColumnHeader>
                  <Table.ColumnHeader>Status</Table.ColumnHeader>
                  <Table.ColumnHeader>Aksi</Table.ColumnHeader>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {list.items.map(item => (
                  <Table.Row key={item.id}>
                    <Table.Cell>
                      {timeLabel(item.created_at)}
                      <Text fontSize="11px" color="fg.muted">
                        {item.source_type} · {shortID(item.source_id)}
                      </Text>
                    </Table.Cell>
                    <Table.Cell>
                      <Money value={item.total_dr} />
                    </Table.Cell>
                    <Table.Cell>
                      <Money value={item.total_cr} />
                    </Table.Cell>
                    <Table.Cell>{item.status === "native_pending" ? "Sumber jurnal native" : item.status}</Table.Cell>
                    <Table.Cell>
                      <Button
                        size="xs"
                        variant="outline"
                        disabled={list.loading}
                        onClick={() => setSelectedID(item.id)}
                      >
                        Lihat intent
                      </Button>
                    </Table.Cell>
                  </Table.Row>
                ))}
              </Table.Body>
            </Table.Root>
          </Box>
        )}
        <Pagination
          offset={list.offset}
          count={list.items.length}
          busy={list.loading}
          change={next => {
            setSelectedID("");
            list.setOffset(next);
          }}
        />
      </Panel>
      {detail.error && <Notice error>{detail.error}</Notice>}
      {detail.loading && (
        <Text role="status" fontSize="12px">
          Memuat rincian intent…
        </Text>
      )}
      {row && (
        <Panel title="Rincian intent charge">
          <Grid templateColumns={{ base: "1fr", md: "1fr 1fr", xl: "repeat(3, 1fr)" }} gap="5">
            <Datum label="Status" value={row.status === "native_pending" ? "Sumber jurnal native" : row.status} />
            <Datum label="Kunci sumber" value={row.source_key} />
            <Datum label="Jenis sumber" value={row.source_type} />
            <Datum label="Dibuat" value={timeLabel(row.created_at)} />
            <Box>
              <Text fontSize="10px" color="fg.muted">
                Bagian pasien
              </Text>
              <Money value={row.patient_amount} />
            </Box>
            <Box>
              <Text fontSize="10px" color="fg.muted">
                Bagian penjamin
              </Text>
              <Money value={row.payer_amount} />
            </Box>
            <Box>
              <Text fontSize="10px" color="fg.muted">
                Neto sumber
              </Text>
              <Money value={row.net_amount} />
            </Box>
          </Grid>
          <Box mt="5">
            <MappingDetails row={row.mapping_snapshot} />
          </Box>
          <Box mt="5" overflowX="auto">
            <Table.Root size="sm">
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeader>Akun</Table.ColumnHeader>
                  <Table.ColumnHeader>Dimensi</Table.ColumnHeader>
                  <Table.ColumnHeader>Debit</Table.ColumnHeader>
                  <Table.ColumnHeader>Kredit</Table.ColumnHeader>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {row.lines.map((line, index) => (
                  <Table.Row key={index}>
                    <Table.Cell>{line.account_code}</Table.Cell>
                    <Table.Cell>{dimensionLabels[line.dimension] ?? line.dimension}</Table.Cell>
                    <Table.Cell>
                      <Money value={line.dr} />
                    </Table.Cell>
                    <Table.Cell>
                      <Money value={line.cr} />
                    </Table.Cell>
                  </Table.Row>
                ))}
              </Table.Body>
            </Table.Root>
          </Box>
          <HStack mt="4" flexWrap="wrap">
            <Text fontWeight="600" fontSize="13px">
              Total debit <Money value={row.total_dr} /> · kredit <Money value={row.total_cr} />
            </Text>
            {href && (
              <Button asChild size="sm" variant="outline">
                <Link href={href}>Lihat charge sumber</Link>
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => setSelectedID("")}>
              Tutup rincian
            </Button>
          </HStack>
          <JournalSourceLink
            key={`intent:${row.id}`}
            source={{ kind: "intent", id: row.id }}
            eligible={row.status === "native_pending"}
            onOpen={onOpenJournal}
            onPrepare={onPrepareJournal}
          />
          {row.total_dr !== row.total_cr && (
            <Notice error>Total debit dan kredit dari server berbeda. Periksa sumber pencatatan.</Notice>
          )}
        </Panel>
      )}
    </>
  );
}

function Intents({
  onPrepareJournal,
  onOpenJournal,
  initialSource
}: {
  onPrepareJournal: (source: JournalSource) => void;
  onOpenJournal: (source: JournalSource, id: string) => void;
  initialSource: JournalSource | null;
}) {
  const [kind, setKind] = useState<"charge" | "settlement">(
    initialSource?.kind === "settlement" ? "settlement" : "charge"
  );
  return (
    <>
      <Notice>
        Status sumber tetap tersimpan setelah pembukuan. Periksa jurnal terkait untuk melihat entri buku besar.
        Pengiriman ke ERP belum tersedia.
      </Notice>
      <HStack gap="3" flexWrap="wrap" mb="5" mt="4">
        <Button
          size="sm"
          colorPalette="brand"
          variant={kind === "charge" ? "solid" : "outline"}
          onClick={() => setKind("charge")}
        >
          Charge & pembalikan
        </Button>
        <Button
          size="sm"
          colorPalette="brand"
          variant={kind === "settlement" ? "solid" : "outline"}
          onClick={() => setKind("settlement")}
        >
          Penerimaan & koreksi
        </Button>
      </HStack>
      <Box display={kind === "charge" ? "block" : "none"}>
        <ChargeIntents
          initialID={initialSource?.kind === "intent" ? initialSource.id : undefined}
          onPrepareJournal={onPrepareJournal}
          onOpenJournal={onOpenJournal}
        />
      </Box>
      <Box display={kind === "settlement" ? "block" : "none"}>
        <FinanceSettlements
          initialID={initialSource?.kind === "settlement" ? initialSource.id : undefined}
          onPrepareJournal={id => onPrepareJournal({ kind: "settlement", id })}
          onOpenJournal={(id, journalID) => onOpenJournal({ kind: "settlement", id }, journalID)}
        />
      </Box>
    </>
  );
}

const accountingGroups = [
  [
    "Pengaturan",
    [
      ["accounts", "Daftar akun / COA"],
      ["periods", "Periode akuntansi"],
      ["mappings", "Mapping akun"],
      ["cash-mappings", "Mapping kas"],
      ["gl-owner", "Pemilik buku besar"]
    ]
  ],
  [
    "Pencatatan",
    [
      ["intents", "Antrean posting"],
      ["journals", "Jurnal draft"],
      ["reconciliation", "Rekonsiliasi jurnal"],
      ["native-ledger", "Buku besar native"],
      ["reversal-proposals", "Usulan pembalikan"],
      ["payroll", "Penggajian"]
    ]
  ],
  [
    "Persediaan & aset",
    [
      ["procurement", "Jejak pengadaan"],
      ["floor-stock", "Obat stok unit"],
      ["inventory-valuations", "Valuasi persediaan"],
      ["supplier-documents", "Utang pemasok"],
      ["fixed-assets", "Aset tetap"]
    ]
  ],
  [
    "Laporan",
    [
      ["native-ledger-movements", "Mutasi akun"],
      ["trial-balance", "Neraca saldo"],
      ["financial-statements", "Laba rugi & posisi keuangan"],
      ["account-ledger", "Buku besar per akun"],
      ["journal-report", "Laporan jurnal"],
      ["cash-flow", "Arus kas"],
      ["receivable-aging", "Umur piutang"],
      ["supplier-aging", "Umur utang"]
    ]
  ],
  [
    "Penutupan",
    [
      ["facility-reconciliation", "Rekonsiliasi fasilitas"],
      ["book-closing", "Tutup buku"]
    ]
  ]
] as const;
type AccountingTab = (typeof accountingGroups)[number][1][number][0];
function entryTab(key?: string): AccountingTab {
  for (const [, entries] of accountingGroups) {
    for (const [tab] of entries) if (tab === key) return tab;
  }
  return "mappings";
}

type TaskQueue = "none" | "submitted" | "approved";

function Accounting({
  initialTab,
  taskFilter,
  initialSource,
  initialJournalID,
  supplierReference,
  queueStatus,
  movementID,
  assetID,
  receiptID,
  statementID,
  payrollID
}: {
  initialSource: JournalSource | null;
  initialJournalID: string | null;
  supplierReference?: string;
  movementID?: string;
  assetID?: string;
  receiptID?: string;
  statementID?: string;
  payrollID?: string;
  queueStatus?: TaskQueue;
  initialTab?: string;
  taskFilter?: "submitted" | "due" | "corrections";
}) {
  const [tab, setTab] = useState<AccountingTab>(
      initialSource
        ? "journals"
        : queueStatus
          ? "reconciliation"
          : supplierReference !== undefined
            ? "supplier-documents"
            : entryTab(initialTab)
    ),
    [journalSource, setJournalSource] = useState<JournalSource | null>(initialSource),
    [journalID, setJournalID] = useState<string | null>(initialJournalID),
    [intentSource, setIntentSource] = useState<JournalSource | null>(null),
    [ledgerID, setLedgerID] = useState<string | null>(null),
    [proposalEntryID, setProposalEntryID] = useState<string | null>(null);
  const [accountDirty, setAccountDirty] = useState(false),
    [accountBusy, setAccountBusy] = useState(false);
  useEffect(() => {
    if (!accountDirty && !accountBusy) return;
    const unload = (event: BeforeUnloadEvent) => event.preventDefault();
    const click = (event: MouseEvent) => {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const link = event.target instanceof Element ? event.target.closest("a") : null;
      if (!link || link.target === "_blank" || link.hasAttribute("download") || link.href === location.href) return;
      if (
        accountBusy ||
        (accountDirty && !window.confirm("Ada isian akuntansi yang belum disimpan. Tinggalkan halaman?"))
      ) {
        event.preventDefault();
        event.stopPropagation();
      }
    };
    window.addEventListener("beforeunload", unload);
    document.addEventListener("click", click, true);
    return () => {
      window.removeEventListener("beforeunload", unload);
      document.removeEventListener("click", click, true);
    };
  }, [accountDirty, accountBusy]);
  function switchTab(
    next: AccountingTab,
    source: JournalSource | null = null,
    journal: string | null = null,
    entry: string | null = null
  ) {
    if (
      next === tab ||
      accountBusy ||
      (accountDirty && !window.confirm("Ada isian akuntansi yang belum disimpan. Abaikan dan pindah tampilan?"))
    )
      return;
    setAccountDirty(false);
    setJournalSource(next === "journals" ? source : null);
    setJournalID(next === "journals" ? journal : null);
    setIntentSource(next === "intents" ? source : null);
    setLedgerID(next === "native-ledger" ? entry : null);
    setProposalEntryID(next === "reversal-proposals" ? entry : null);
    setTab(next);
  }
  return (
    <>
      <PageIntro
        eyebrow="KEUANGAN / AKUNTANSI"
        title="Akuntansi"
        description="Telusuri sumber transaksi, periksa saldo, dan kelola periode pembukuan."
      />
      <RevenueNav />
      <Box
        as="nav"
        aria-label="Menu akuntansi"
        mb="6"
        bg="white"
        borderWidth="1px"
        borderRadius="xl"
        borderColor="#DAE1E7"
        px="4"
        py="1"
      >
        {accountingGroups.map(([group, entries], index) => (
          <Grid
            key={group}
            templateColumns={{ base: "minmax(0,1fr)", lg: "145px minmax(0,1fr)" }}
            alignItems="center"
            borderTopWidth={index ? "1px" : 0}
            borderColor="#E1E6EA"
            gap="1"
            py="1.5"
          >
            <Text fontSize="xs" fontWeight="600" color="fg.muted">
              {group}
            </Text>
            <HStack gap="1" wrap="wrap">
              {entries.map(([key, label]) => (
                <Button
                  key={key}
                  size="xs"
                  colorPalette="brand"
                  disabled={accountBusy}
                  aria-pressed={tab === key}
                  variant={tab === key ? "solid" : "ghost"}
                  onClick={() => switchTab(key)}
                >
                  {label}
                </Button>
              ))}
            </HStack>
          </Grid>
        ))}
      </Box>
      {tab === "book-closing" && (
        <BookClosing
          reviewQueue={initialTab === tab && taskFilter === "submitted"}
          onDirty={setAccountDirty}
          onBusy={setAccountBusy}
        />
      )}
      {tab === "fixed-assets" && (
        <FixedAssets
          assetID={initialTab === tab ? assetID : undefined}
          receiptID={initialTab === tab ? receiptID : undefined}
          initialFilter={initialTab === tab && taskFilter !== "corrections" ? taskFilter : undefined}
          onDirty={setAccountDirty}
          onBusy={setAccountBusy}
        />
      )}
      {tab === "cash-flow" && <CashFlow />}
      {tab === "supplier-aging" && <SupplierAging />}
      {tab === "accounts" && <Accounts onDirty={setAccountDirty} onBusy={setAccountBusy} />}
      {tab === "periods" && <Periods onDirty={setAccountDirty} onBusy={setAccountBusy} />}
      {tab === "mappings" && <Mappings />}
      {tab === "cash-mappings" && (
        <CashMappings onOpenAR={() => switchTab("mappings")} onDirty={setAccountDirty} onBusy={setAccountBusy} />
      )}
      {tab === "intents" && (
        <Intents
          initialSource={intentSource}
          onPrepareJournal={source => switchTab("journals", source)}
          onOpenJournal={(source, id) => switchTab("journals", source, id)}
        />
      )}
      {tab === "gl-owner" && <GLOwner onDirty={setAccountDirty} onBusy={setAccountBusy} />}
      {tab === "native-ledger" && (
        <NativeLedger
          initialID={ledgerID}
          onSource={source => switchTab("intents", source)}
          onJournal={(source, id) => switchTab("journals", source, id)}
          onPropose={id => switchTab("reversal-proposals", null, null, id)}
        />
      )}
      {tab === "reversal-proposals" && (
        <ReversalProposals
          initialEntryID={proposalEntryID}
          onEntry={id => switchTab("native-ledger", null, null, id)}
          onDirty={setAccountDirty}
          onBusy={setAccountBusy}
        />
      )}
      {tab === "native-ledger-movements" && (
        <NativeLedgerMovements onEntry={id => switchTab("native-ledger", null, null, id)} />
      )}
      {tab === "trial-balance" && <TrialBalance />}
      {tab === "financial-statements" && <FinancialStatements />}
      {tab === "account-ledger" && <AccountLedger />}
      {tab === "journal-report" && <JournalReport />}
      {tab === "receivable-aging" && <ReceivableAging />}
      {tab === "floor-stock" && <FloorStock onBusy={setAccountBusy} onDirty={setAccountDirty} />}
      {tab === "procurement" && (
        <Procurement
          receiptID={receiptID}
          onSource={id => switchTab("intents", { kind: "settlement", id })}
          onEntry={id => switchTab("native-ledger", null, null, id)}
        />
      )}
      {tab === "inventory-valuations" && (
        <InventoryValuations
          movementID={initialTab === tab ? movementID : undefined}
          corrections={initialTab === tab && taskFilter === "corrections"}
          receiptID={initialTab === tab ? receiptID : undefined}
          onBusy={setAccountBusy}
          onDirty={setAccountDirty}
          onSource={id => switchTab("intents", { kind: "settlement", id })}
        />
      )}
      {tab === "payroll" && (
        <PayrollTreasury
          statementID={initialTab === tab ? statementID : undefined}
          runID={initialTab === tab ? payrollID : undefined}
          onBusy={setAccountBusy}
          onDirty={setAccountDirty}
          onSource={id => switchTab("intents", { kind: "settlement", id })}
        />
      )}
      {tab === "supplier-documents" && (
        <SupplierDocuments
          statementID={initialTab === tab ? statementID : undefined}
          receiptID={initialTab === tab ? receiptID : undefined}
          reviewQueue={initialTab === tab && taskFilter === "submitted"}
          initialQuery={supplierReference}
          onBusy={setAccountBusy}
          onDirty={setAccountDirty}
          onSource={id => switchTab("intents", { kind: "settlement", id })}
        />
      )}
      {tab === "facility-reconciliation" && (
        <FacilityReconciliation
          onSource={source => switchTab("intents", source)}
          onJournal={id => switchTab("journals", null, id)}
          onEntry={id => switchTab("native-ledger", null, null, id)}
        />
      )}
      {tab === "reconciliation" && (
        <SourceJournalQueue
          initialStatus={queueStatus}
          onSource={source => switchTab("intents", source)}
          onJournal={(source, id) => switchTab("journals", source, id)}
        />
      )}
      {tab === "journals" && (
        <Journals
          onEntry={id => switchTab("native-ledger", null, null, id)}
          initialSource={journalSource}
          initialJournalID={journalID}
          onReturnSource={source => switchTab("intents", source)}
          onDirty={setAccountDirty}
          onBusy={setAccountBusy}
        />
      )}
    </>
  );
}
export function RevenueAccounting({
  initialTab,
  taskFilter,
  initialSource = null,
  initialJournalID = null,
  supplierReference,
  queueStatus,
  movementID,
  assetID,
  receiptID,
  statementID,
  payrollID
}: {
  initialSource?: JournalSource | null;
  initialJournalID?: string | null;
  supplierReference?: string;
  movementID?: string;
  assetID?: string;
  receiptID?: string;
  statementID?: string;
  payrollID?: string;
  queueStatus?: TaskQueue;
  initialTab?: string;
  taskFilter?: "submitted" | "due" | "corrections";
}) {
  return (
    <FinanceGate>
      <Accounting
        payrollID={payrollID}
        movementID={movementID}
        assetID={assetID}
        statementID={statementID}
        receiptID={receiptID}
        taskFilter={taskFilter}
        initialTab={initialTab}
        queueStatus={queueStatus}
        initialSource={initialSource}
        initialJournalID={initialJournalID}
        supplierReference={supplierReference}
      />
    </FinanceGate>
  );
}
