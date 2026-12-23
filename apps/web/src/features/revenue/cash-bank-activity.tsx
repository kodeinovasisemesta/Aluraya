"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Box, Button, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { settlementInvoiceHref, settlementSourceHref } from "./finance-links";
import { errorMessage, Money, Panel, shortID, timeLabel } from "./shared";

type Activity = {
  binding_id: string;
  kind:
    | "payer_overpayment"
    | "payroll_payment"
    | "supplier_payment"
    | "bank_receipt"
    | "cash_receipt"
    | "digital_receipt"
    | "refund"
    | "deposit_receipt"
    | "deposit_refund";
  payment_kind: "invoice" | "deposit" | null;
  settlement_id: string;
  payment_id: string | null;
  source_id: string;
  invoice_id: string | null;
  amount: string;
  occurred_at: string;
  bound_at: string;
  journal_id: string | null;
  journal_status: string | null;
  cutoff_relation: "before" | "at_or_after" | null;
};
type Page = {
  items: Activity[];
  limit: number;
  offset: number;
  cutoff: { id: string; cutoff_at: string; version: number } | null;
};
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const labels: Record<string, string> = {
  draft: "Draft",
  submitted: "Menunggu review",
  approved: "Menunggu pembukuan",
  posted: "Dibukukan",
  reversed: "Dibalik",
  withdraw_pending: "Penarikan menunggu review"
};

function cutoffLabel(value: string): string {
  const date = new Date(value);
  const formatted = new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    dateStyle: "medium",
    timeStyle: "medium"
  }).format(date);
  const fraction = value.match(/\.(\d{1,6})(?:Z|[+-]\d\d:\d\d)$/i)?.[1];
  return `${formatted}${fraction && /[1-9]/.test(fraction) ? `.${fraction}` : ""} WIB`;
}

export function CashBankActivity({
  accountID,
  accountKind,
  revision
}: {
  accountID: string;
  accountKind: "cash" | "bank";
  revision: number;
}) {
  const session = useSession();
  const [offset, setOffset] = useState(0),
    [refresh, setRefresh] = useState(0);
  const key = `${accountID}:${offset}:${revision}:${refresh}`;
  const [result, setResult] = useState<{ key: string; data?: Page; error?: string }>({ key: "" });
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<Page>(`finance/cash-bank-accounts/${accountID}/activity?limit=20&offset=${offset}`, {
      signal: controller.signal
    })
      .then(data => {
        if (!controller.signal.aborted) setResult({ key, data });
      })
      .catch(problem => {
        if (!controller.signal.aborted) setResult({ key, error: errorMessage(problem) });
      });
    return () => controller.abort();
  }, [accountID, offset, key]);
  const loading = result.key !== key;
  const rows = loading ? [] : (result.data?.items ?? []);
  const cutoff = result.data?.cutoff;
  const validCutoff =
    !!cutoff &&
    uuid.test(cutoff.id) &&
    Number.isInteger(cutoff.version) &&
    cutoff.version > 0 &&
    Number.isFinite(Date.parse(cutoff.cutoff_at));
  return (
    <Panel title="Pergerakan tertaut (belum lengkap)">
      <Notice>
        {accountKind === "bank"
          ? "Kaitan aktif mencakup transaksi digital, transfer penjamin per invoice serta pembayaran gaji dan pemasok melalui bank. Waktu kejadian mengikuti konfirmasi penyedia, waktu penerimaan transfer atau pembayaran yang dicatat. Periksa bukti mutasi dan status pembukuan secara terpisah."
          : "Kaitan aktif mencakup penerimaan invoice, deposit, refund dan pembayaran pemasok tunai."}{" "}
        Daftar mencerminkan keadaan saat diperiksa dan dapat berubah. Kaitan yang dibatalkan tetap tercatat di riwayat.
      </Notice>
      {!loading && !result.error && (
        <Text mt="3" fontSize="sm">
          {validCutoff && cutoff
            ? `Cutoff disetujui: ${cutoffLabel(cutoff.cutoff_at)} · v${cutoff.version}.`
            : result.data?.cutoff === null
              ? "Belum ada cutoff yang disetujui; waktu kejadian belum diklasifikasikan."
              : "Status cutoff tidak dapat dipastikan; perbarui daftar."}{" "}
          Sebelum cutoff tidak berarti telah tercakup saldo awal.
        </Text>
      )}
      <HStack mt="4">
        <Button size="sm" variant="outline" disabled={loading} onClick={() => setRefresh(v => v + 1)}>
          Perbarui pergerakan
        </Button>
      </HStack>
      {loading ? (
        <Text role="status" py="4">
          Memuat pergerakan tertaut…
        </Text>
      ) : result.error ? (
        <Notice error>{result.error}</Notice>
      ) : !rows.length ? (
        <Text fontSize="sm" py="4">
          Belum ada pergerakan tertaut pada halaman ini.
        </Text>
      ) : (
        <Box overflowX="auto" mt="4">
          <Table.Root size="sm">
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeader>Jenis / waktu kejadian</Table.ColumnHeader>
                <Table.ColumnHeader>Terhadap cutoff</Table.ColumnHeader>
                <Table.ColumnHeader>Nominal</Table.ColumnHeader>
                <Table.ColumnHeader>Kaitan dicatat</Table.ColumnHeader>
                <Table.ColumnHeader>Jurnal</Table.ColumnHeader>
                <Table.ColumnHeader>Sumber</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {rows.map(row => {
                const invoiceHref = settlementInvoiceHref(row.invoice_id, session.permissions);
                const journalHref = settlementSourceHref(row.settlement_id, session.permissions, row.journal_id);
                return (
                  <Table.Row key={row.settlement_id}>
                    <Table.Cell>
                      {row.kind === "payer_overpayment"
                        ? "Titipan lebih bayar penjamin"
                        : row.kind === "payroll_payment"
                          ? "Pembayaran gaji"
                          : row.kind === "supplier_payment"
                            ? "Pembayaran pemasok"
                            : row.kind === "bank_receipt"
                              ? "Transfer bank penjamin"
                              : row.kind === "cash_receipt"
                                ? "Penerimaan tunai tertaut"
                                : row.kind === "digital_receipt"
                                  ? "Penerimaan digital tertaut"
                                  : row.kind === "deposit_receipt"
                                    ? accountKind === "bank"
                                      ? "Deposit digital tertaut"
                                      : "Deposit tunai tertaut"
                                    : row.kind === "refund"
                                      ? row.payment_kind === "deposit"
                                        ? "Refund invoice dari deposit tertaut"
                                        : row.payment_kind === "invoice"
                                          ? "Refund tertaut"
                                          : "Sumber refund tidak diketahui"
                                      : row.kind === "deposit_refund"
                                        ? "Refund deposit tertaut"
                                        : "Jenis tidak diketahui"}
                      <Text fontSize="xs" color="fg.muted">
                        {timeLabel(row.occurred_at)}
                      </Text>
                    </Table.Cell>
                    <Table.Cell>
                      {validCutoff && row.cutoff_relation === "before"
                        ? "Sebelum cutoff"
                        : validCutoff && row.cutoff_relation === "at_or_after"
                          ? "Pada/setelah cutoff"
                          : "Belum diklasifikasikan"}
                    </Table.Cell>
                    <Table.Cell>
                      <Money value={row.amount} />
                    </Table.Cell>
                    <Table.Cell>{timeLabel(row.bound_at)}</Table.Cell>
                    <Table.Cell>
                      {row.journal_id
                        ? (labels[row.journal_status ?? ""] ?? row.journal_status ?? "Status tidak tersedia")
                        : "Belum ada jurnal aktif"}
                    </Table.Cell>
                    <Table.Cell>
                      <HStack flexWrap="wrap">
                        <Text fontSize="xs">{shortID(row.source_id)}</Text>
                        {invoiceHref && (
                          <Button asChild size="xs" variant="outline">
                            <Link href={invoiceHref}>Buka invoice</Link>
                          </Button>
                        )}
                        {journalHref && (
                          <Button asChild size="xs" variant="outline">
                            <Link href={journalHref}>Buka sumber jurnal</Link>
                          </Button>
                        )}
                      </HStack>
                    </Table.Cell>
                  </Table.Row>
                );
              })}
            </Table.Body>
          </Table.Root>
        </Box>
      )}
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
          disabled={loading || rows.length < 20}
          onClick={() => setOffset(offset + 20)}
        >
          Berikutnya
        </Button>
      </HStack>
    </Panel>
  );
}
