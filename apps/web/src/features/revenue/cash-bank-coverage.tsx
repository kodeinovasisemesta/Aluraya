"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Box, Button, Grid, HStack, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { settlementInvoiceHref, settlementSourceHref } from "./finance-links";
import { errorMessage, Money, Panel, shortID } from "./shared";

type CoverageStatus = "unlinked" | "linked_this" | "linked_other" | "unsupported" | "source_inconsistent";
type CutoffRelation = "before" | "at_or_after" | "unknown";
type CoverageItem = {
  settlement_id: string;
  kind: string;
  payment_kind: "invoice" | "deposit" | null;
  amount: string;
  occurred_at: string;
  payment_id: string | null;
  invoice_id: string | null;
  source_id: string;
  status: CoverageStatus;
  cutoff_relation: CutoffRelation;
  binding_account_id: string | null;
  journal_id: string | null;
  journal_status: string | null;
};
type Position = {
  opening: string;
  receipts: string;
  refunds: string;
  linked_balance: string;
  approved_payroll_payments: string;
  applied_payroll_payments: string;
  approved_supplier_payments: string;
  applied_supplier_payments: string;
  posted: number;
  waiting: number;
  reversed: number;
  before_cutoff: number;
  unlinked: number;
  approved_fees: string;
  applied_fees: string;
};
type Coverage = {
  position: Position | null;
  cutoff: { id: string; cutoff_at: string; version: number } | null;
  summary: {
    total: number;
    unlinked: number;
    linked_this: number;
    linked_other: number;
    unsupported: number;
    source_inconsistent: number;
  };
  items: CoverageItem[];
  limit: number;
  offset: number;
  has_more: boolean;
  checked_at: string;
  coa_status: string;
};
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const labels: Record<CoverageStatus, string> = {
  unlinked: "Belum ditautkan",
  linked_this: "Tertaut ke kas ini",
  linked_other: "Tertaut ke kas lain",
  unsupported: "Jenis belum didukung",
  source_inconsistent: "Sumber tidak cocok"
};
const cutoffLabels: Record<CutoffRelation, string> = {
  before: "Sebelum cutoff",
  at_or_after: "Pada/setelah cutoff",
  unknown: "Belum diketahui"
};
const kindLabels: Record<string, string> = {
  payer_overpayment: "Titipan lebih bayar penjamin",
  payroll_payment: "Pembayaran gaji",
  supplier_payment: "Pembayaran pemasok",
  bank_receipt: "Transfer bank penjamin",
  cash_receipt: "Penerimaan invoice tunai",
  digital_receipt: "Penerimaan invoice digital",
  refund: "Refund tunai",
  deposit_receipt: "Penerimaan deposit",
  deposit_refund: "Refund deposit"
};
const journalLabels: Record<string, string> = {
  draft: "Draft",
  submitted: "Menunggu review",
  approved: "Menunggu pembukuan",
  posted: "Dibukukan",
  reversed: "Dibalik",
  withdraw_pending: "Penarikan menunggu review"
};

function LinkedPosition({ value, bank }: { value: Position; bank: boolean }) {
  const metrics = [
    ["Saldo awal", value.opening],
    ["Penerimaan", value.receipts],
    ["Refund", value.refunds],
    ["Pembayaran pemasok dibukukan", value.applied_supplier_payments],
    ...(bank
      ? [
          ["Gaji dibukukan", value.applied_payroll_payments],
          ["Biaya diperhitungkan", value.applied_fees]
        ]
      : []),
    ["Saldo tertaut", value.linked_balance]
  ];
  return (
    <Box as="section" mt="4" p="4" borderWidth="1px" borderRadius="lg" aria-label="Saldo tertaut">
      <Text fontSize="sm" fontWeight="semibold">
        Saldo dari transaksi tertaut
      </Text>
      <Grid
        mt="3"
        gap="4"
        templateColumns={{
          base: "1fr 1fr",
          md: "repeat(3, minmax(0, 1fr))",
          xl: bank ? "repeat(4, minmax(0, 1fr))" : "repeat(5, minmax(0, 1fr))"
        }}
      >
        {metrics.map(([label, amount]) => (
          <Box key={label} overflowWrap="anywhere">
            <Text fontSize="xs" color="fg.muted">
              {label}
            </Text>
            <Money value={amount} />
          </Box>
        ))}
      </Grid>
      <Text fontSize="sm" mt="3">
        Sejak batas waktu saldo awal, {value.posted} transaksi tertaut sudah dibukukan, {value.waiting} belum dibukukan
        dan {value.reversed} dibalik. Ada {value.unlinked} sumber dengan COA yang sama yang belum tertaut.
      </Text>
      <Text fontSize="xs" mt="2" color="fg.muted">
        Perhitungan mengikuti waktu kejadian sumber dan mencakup seluruh halaman. Sebanyak {value.before_cutoff}{" "}
        transaksi sebelum batas waktu dikecualikan. Saldo ini dapat berbeda dari buku besar dan saldo fisik.
      </Text>
      <Text fontSize="xs" mt="2">
        Pembayaran pemasok yang disetujui sejak batas waktu saldo awal berjumlah{" "}
        <Money value={value.approved_supplier_payments} />. Saldo tertaut berkurang setelah jurnal pembayaran dibukukan.
      </Text>
      {bank && (
        <Text fontSize="xs" mt="2">
          Pembayaran gaji disetujui sejak saldo awal · <Money value={value.approved_payroll_payments} />. Periksa jurnal
          pembayaran gaji yang belum dibukukan.
        </Text>
      )}
      {bank && (
        <Text fontSize="xs" mt="2">
          Biaya penyedia seluruh grup yang disetujui di rekening ini sebesar <Money value={value.approved_fees} />.{" "}
          Saldo tertaut hanya dikurangi biaya yang sudah dibukukan dan seluruh transaksi grupnya masuk perhitungan.
          Cocokkan dengan rekening koran.
        </Text>
      )}
    </Box>
  );
}

function wibTime(value: string): string {
  const date = new Date(value);
  const local = new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    dateStyle: "medium",
    timeStyle: "medium"
  }).format(date);
  const fraction = value.match(/\.(\d{1,6})(?:Z|[+-]\d\d:\d\d)$/i)?.[1];
  return `${local}${fraction && /[1-9]/.test(fraction) ? `.${fraction}` : ""} WIB`;
}

function validCoverage(value: Coverage, accountID: string, offset: number): boolean {
  if (
    !value ||
    !Array.isArray(value.items) ||
    !value.summary ||
    !Number.isInteger(value.limit) ||
    !Number.isInteger(value.offset) ||
    typeof value.has_more !== "boolean" ||
    !Number.isFinite(Date.parse(value.checked_at)) ||
    typeof value.coa_status !== "string"
  )
    return false;
  if (value.limit !== 20 || value.offset !== offset || value.items.length > 20) return false;
  const summary = value.summary;
  if (
    ![
      summary.total,
      summary.unlinked,
      summary.linked_this,
      summary.linked_other,
      summary.unsupported,
      summary.source_inconsistent
    ].every(n => Number.isSafeInteger(n) && n >= 0)
  )
    return false;
  if (
    summary.total !==
    summary.unlinked + summary.linked_this + summary.linked_other + summary.unsupported + summary.source_inconsistent
  )
    return false;
  if (
    value.cutoff !== null &&
    (!value.cutoff ||
      !uuid.test(value.cutoff.id) ||
      !Number.isInteger(value.cutoff.version) ||
      value.cutoff.version < 1 ||
      !Number.isFinite(Date.parse(value.cutoff.cutoff_at)))
  )
    return false;
  if (value.position) {
    const v = value.position;
    if (!value.cutoff || value.coa_status !== "active" || summary.source_inconsistent !== 0) return false;
    if (![v.posted, v.reversed, v.waiting, v.before_cutoff, v.unlinked].every(n => Number.isSafeInteger(n) && n >= 0))
      return false;
    if (v.posted + v.reversed + v.waiting + v.before_cutoff !== summary.linked_this) return false;
    if (
      ![
        v.opening,
        v.receipts,
        v.refunds,
        v.linked_balance,
        v.approved_fees,
        v.applied_fees,
        v.approved_supplier_payments,
        v.applied_supplier_payments,
        v.approved_payroll_payments,
        v.applied_payroll_payments
      ].every(n => typeof n === "string" && /^-?\d+(?:\.\d{1,4})?$/.test(n))
    )
      return false;
  }
  return value.items.every(
    row =>
      row &&
      uuid.test(row.settlement_id) &&
      typeof row.kind === "string" &&
      typeof row.amount === "string" &&
      /^(?:0|[1-9]\d*)(?:\.\d{1,4})?$/.test(row.amount) &&
      Number.isFinite(Date.parse(row.occurred_at)) &&
      typeof row.source_id === "string" &&
      Object.hasOwn(labels, row.status) &&
      Object.hasOwn(cutoffLabels, row.cutoff_relation) &&
      (row.binding_account_id === null || uuid.test(row.binding_account_id)) &&
      (row.invoice_id === null || uuid.test(row.invoice_id)) &&
      (row.journal_id === null || uuid.test(row.journal_id)) &&
      (value.cutoff === null ? row.cutoff_relation === "unknown" : row.cutoff_relation !== "unknown") &&
      (row.status !== "linked_this" || row.binding_account_id === accountID) &&
      (row.status !== "linked_other" || (!!row.binding_account_id && row.binding_account_id !== accountID))
  );
}

export function CashBankCoverage({
  accountID,
  accountKind,
  revision
}: {
  accountID: string;
  accountKind: "cash" | "bank";
  revision: number;
}) {
  const session = useSession();
  const bank = accountKind === "bank";
  const [status, setStatus] = useState(""),
    [relation, setRelation] = useState(""),
    [offset, setOffset] = useState(0),
    [refresh, setRefresh] = useState(0);
  const key = `${accountID}:${revision}:${status}:${relation}:${offset}:${refresh}`;
  const [result, setResult] = useState<{ key: string; data?: Coverage; error?: string }>({ key: "" });
  useEffect(() => {
    const controller = new AbortController();
    const params = new URLSearchParams({ limit: "20", offset: String(offset) });
    if (status) params.set("status", status);
    if (relation) params.set("cutoff_relation", relation);
    apiRequest<Coverage>(`finance/cash-bank-accounts/${accountID}/coverage?${params}`, { signal: controller.signal })
      .then(data => {
        if (!controller.signal.aborted)
          setResult(
            validCoverage(data, accountID, offset)
              ? { key, data }
              : { key, error: "Hasil pemeriksaan tidak lengkap atau tidak sesuai. Perbarui sebelum menindaklanjuti." }
          );
      })
      .catch(problem => {
        if (!controller.signal.aborted) setResult({ key, error: errorMessage(problem) });
      });
    return () => controller.abort();
  }, [accountID, status, relation, offset, key]);
  const loading = result.key !== key;
  const data = loading ? undefined : result.data;
  const rows = data?.items ?? [];
  return (
    <Panel title={bank ? "Pemeriksaan sumber bank" : "Pemeriksaan sumber kas"}>
      <Notice>
        {bank
          ? "Periksa transaksi digital, transfer penjamin dan pembayaran pemasok yang memakai COA bank yang sama di fasilitas ini. Cocokkan rekening dan waktu transaksi dengan bukti."
          : "Periksa transaksi tunai, termasuk pembayaran pemasok, yang memakai COA kas yang sama di fasilitas ini. Cocokkan kas dan bukti transaksi."}{" "}
        Hasil berlaku saat diperiksa. Verifikasi pembukuan dan rekonsiliasi tetap diperlukan. Sumber dengan COA atau
        metode lain tidak termasuk.
      </Notice>
      {loading ? (
        <Text role="status" py="4">
          Memeriksa sumber kas…
        </Text>
      ) : result.error ? (
        <Notice error>{result.error}</Notice>
      ) : (
        data && (
          <>
            {data.position && data.cutoff ? (
              <LinkedPosition value={data.position} bank={bank} />
            ) : (
              <Text fontSize="sm" mt="3">
                Saldo tertaut memerlukan COA aktif, sumber yang sesuai, dan batas waktu saldo awal yang sudah disetujui
                serta berlaku.
              </Text>
            )}
            <Text fontSize="sm" mt="4">
              Diperiksa {wibTime(data.checked_at)}. Status COA saat diperiksa:{" "}
              {data.coa_status === "active"
                ? "aktif"
                : data.coa_status === "retired"
                  ? "dinonaktifkan"
                  : data.coa_status}
              .{" "}
              {data.cutoff
                ? `Cutoff disetujui: ${wibTime(data.cutoff.cutoff_at)} · v${data.cutoff.version}. Waktu sebelum cutoff tidak membuktikan transaksi sudah tercakup dalam saldo awal.`
                : "Belum ada cutoff yang disetujui; hubungan waktu belum diketahui."}
            </Text>
            <Text fontSize="sm" mt="3">
              Seluruh sumber dalam cakupan saat diperiksa: <strong>{data.summary.total}</strong>. Belum ditautkan:{" "}
              <strong>{data.summary.unlinked}</strong>; tertaut ke {bank ? "rekening ini" : "kas ini"}:{" "}
              <strong>{data.summary.linked_this}</strong>; tertaut ke {bank ? "rekening lain" : "kas lain"}:{" "}
              <strong>{data.summary.linked_other}</strong>; jenis belum didukung:{" "}
              <strong>{data.summary.unsupported}</strong>; sumber tidak cocok:{" "}
              <strong>{data.summary.source_inconsistent}</strong>. Jumlah tidak dipengaruhi filter atau halaman.
            </Text>
          </>
        )
      )}
      <HStack flexWrap="wrap" gap="3" mt="4">
        <Box minW="200px">
          <Text fontSize="xs" mb="1">
            Status sumber
          </Text>
          <NativeSelect.Root size="sm">
            <NativeSelect.Field
              aria-label={bank ? "Filter status sumber bank" : "Filter status sumber kas"}
              value={status}
              onChange={event => {
                setOffset(0);
                setStatus(event.target.value);
              }}
            >
              <option value="">Semua status</option>
              {Object.entries(labels).map(([value, label]) => (
                <option key={value} value={value}>
                  {bank && value === "linked_this"
                    ? "Tertaut ke rekening ini"
                    : bank && value === "linked_other"
                      ? "Tertaut ke rekening lain"
                      : label}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
        </Box>
        <Box minW="200px">
          <Text fontSize="xs" mb="1">
            Terhadap cutoff
          </Text>
          <NativeSelect.Root size="sm">
            <NativeSelect.Field
              aria-label="Filter waktu terhadap cutoff"
              value={relation}
              onChange={event => {
                setOffset(0);
                setRelation(event.target.value);
              }}
            >
              <option value="">Semua waktu</option>
              {Object.entries(cutoffLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
        </Box>
        <Button size="sm" variant="outline" disabled={loading} alignSelf="end" onClick={() => setRefresh(v => v + 1)}>
          Perbarui pemeriksaan
        </Button>
      </HStack>
      {!loading &&
        data &&
        (rows.length === 0 ? (
          <Text fontSize="sm" py="4">
            Tidak ada sumber untuk filter pada halaman ini.
          </Text>
        ) : (
          <Box overflowX="auto" mt="4">
            <Table.Root size="sm">
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeader>Jenis / waktu</Table.ColumnHeader>
                  <Table.ColumnHeader>Terhadap cutoff</Table.ColumnHeader>
                  <Table.ColumnHeader>Nominal bruto</Table.ColumnHeader>
                  <Table.ColumnHeader>Status</Table.ColumnHeader>
                  <Table.ColumnHeader>Penelusuran</Table.ColumnHeader>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {rows.map(row => {
                  const invoiceHref = settlementInvoiceHref(row.invoice_id, session.permissions);
                  const journalHref = settlementSourceHref(row.settlement_id, session.permissions, row.journal_id);
                  return (
                    <Table.Row key={row.settlement_id}>
                      <Table.Cell>
                        {row.kind === "refund" && row.payment_kind === "deposit"
                          ? "Refund invoice dari deposit"
                          : bank && row.kind === "refund"
                            ? "Refund digital"
                            : bank && row.kind === "deposit_receipt"
                              ? "Penerimaan deposit digital"
                              : bank && row.kind === "deposit_refund"
                                ? "Refund deposit digital"
                                : (kindLabels[row.kind] ?? row.kind)}
                        <Text fontSize="xs" color="fg.muted">
                          {wibTime(row.occurred_at)}
                        </Text>
                      </Table.Cell>
                      <Table.Cell>{cutoffLabels[row.cutoff_relation]}</Table.Cell>
                      <Table.Cell>
                        <Money value={row.amount} />
                      </Table.Cell>
                      <Table.Cell>
                        {bank && row.status === "linked_this"
                          ? "Tertaut ke rekening ini"
                          : bank && row.status === "linked_other"
                            ? "Tertaut ke rekening lain"
                            : labels[row.status]}
                        {row.status === "linked_other" && (
                          <Text fontSize="xs" color="fg.muted">
                            {bank ? "Rekening" : "Kas"} {shortID(row.binding_account_id)}
                          </Text>
                        )}
                        {row.status === "unlinked" && (
                          <Text fontSize="xs" color="fg.muted">
                            {row.kind === "bank_receipt"
                              ? "Periksa referensi dan kuitansi di Riwayat transfer."
                              : bank
                                ? "Tentukan rekening berdasarkan bukti."
                                : "Tentukan kas tujuan berdasarkan bukti."}
                          </Text>
                        )}
                      </Table.Cell>
                      <Table.Cell>
                        <HStack flexWrap="wrap">
                          <Text fontSize="xs">Sumber {shortID(row.source_id)}</Text>
                          {invoiceHref && (
                            <Button asChild size="xs" variant="outline">
                              <Link href={invoiceHref}>Buka invoice</Link>
                            </Button>
                          )}
                          {journalHref && (
                            <Button asChild size="xs" variant="outline">
                              <Link href={journalHref}>Buka sumber Finance</Link>
                            </Button>
                          )}
                        </HStack>
                        {row.journal_id && (
                          <Text fontSize="xs" mt="1">
                            Jurnal:{" "}
                            {journalLabels[row.journal_status ?? ""] ?? row.journal_status ?? "status tidak tersedia"}
                          </Text>
                        )}
                        {row.status === "unlinked" &&
                          (row.kind === "cash_receipt" ||
                            row.kind === "digital_receipt" ||
                            row.kind === "deposit_receipt" ||
                            row.kind === "refund" ||
                            row.kind === "deposit_refund") && (
                            <Text fontSize="xs" mt="1">
                              Untuk menautkan, buka panel{" "}
                              {row.kind === "cash_receipt" ||
                              row.kind === "digital_receipt" ||
                              row.kind === "deposit_receipt"
                                ? "penerimaan"
                                : "refund"}{" "}
                              di bawah.
                            </Text>
                          )}
                      </Table.Cell>
                    </Table.Row>
                  );
                })}
              </Table.Body>
            </Table.Root>
          </Box>
        ))}
      <HStack mt="4">
        <Button
          size="sm"
          variant="outline"
          disabled={loading || offset === 0}
          onClick={() => setOffset(Math.max(0, offset - 20))}
        >
          Sebelumnya
        </Button>
        <Text fontSize="sm">Halaman {Math.floor(offset / 20) + 1}</Text>
        <Button
          size="sm"
          variant="outline"
          disabled={loading || !data?.has_more}
          onClick={() => setOffset(offset + 20)}
        >
          Berikutnya
        </Button>
      </HStack>
    </Panel>
  );
}
