"use client";

import { Fragment, useState, type ReactNode } from "react";
import { Box, Button, Field, HStack, Input, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { useDetail } from "@/features/billing/shared";
import { reportAmount } from "./decimal";
import { ReportPanel, ReportSheet, UnpostedNotice, useReportPeriod } from "./report-shell";
import { reportPart, reportSpan, sourceLabel, type ReportPeriod } from "./report-rules";
import { dayLabel, shortID, timeLabel } from "./shared";

const partSize = 1000;
type Account = { id: string; code: string; name: string; status?: string; normal_balance: string };
type Document = {
  accounting_date: string;
  kind: "entry" | "reversal";
  entry_id: string;
  reversal_id: string | null;
  journal_id: string;
  source_type: string;
};
type Report<Row, Totals> = {
  period: ReportPeriod;
  account?: Account;
  checked_at: string;
  unposted_journals: number;
  row_count: number;
  offset: number;
  totals: Totals;
  rows: Row[];
};
type LedgerRow = Document & { line_number: number; dr: string; cr: string; balance: string };
type JournalRow = Document & {
  total_dr: string;
  total_cr: string;
  lines: { line_number: number; account_code: string; account_name: string; dr: string; cr: string }[];
};
type Totals = { total_dr: string; total_cr: string };

const key = (row: Document & { line_number?: number }) =>
  `${row.kind}:${row.reversal_id ?? row.entry_id}:${row.line_number ?? 0}`;

/** Sisi yang kosong tidak ditulis "Rp 0" supaya debit dan kredit mudah dibaca. */
const side = (value: string) => (/^0(\.0+)?$/.test(value) ? "" : reportAmount(value));

function Amount({ children, bold }: { children: ReactNode; bold?: boolean }) {
  return (
    <Table.Cell
      textAlign="end"
      whiteSpace="nowrap"
      fontSize="11px"
      color="inherit"
      fontWeight={bold ? "700" : undefined}
    >
      {children}
    </Table.Cell>
  );
}

function Head({ columns, amounts }: { columns: string[]; amounts: string[] }) {
  return (
    <Table.Header>
      <Table.Row>
        {columns.map(label => (
          <Table.ColumnHeader key={label} fontSize="11px">
            {label}
          </Table.ColumnHeader>
        ))}
        {amounts.map(label => (
          <Table.ColumnHeader key={label} fontSize="11px" textAlign="end">
            {label}
          </Table.ColumnHeader>
        ))}
      </Table.Row>
    </Table.Header>
  );
}

function Footnote({ report, part }: { report: Report<unknown, unknown>; part: string | null }) {
  return (
    <Text mt="4" fontSize="11px">
      {part ? `${part}. Total mencakup seluruh periode. ` : ""}
      Dari jurnal yang sudah dibukukan, diperiksa {timeLabel(report.checked_at)}.
      {report.unposted_journals > 0 && ` ${report.unposted_journals} jurnal belum dibukukan dan tidak termasuk.`}
    </Text>
  );
}

function Parts({ offset, total, change }: { offset: number; total: number; change: (offset: number) => void }) {
  if (total <= partSize) return null;
  return (
    <HStack justify="space-between" mt="4" flexWrap="wrap">
      <Button size="sm" variant="outline" disabled={offset === 0} onClick={() => change(offset - partSize)}>
        Bagian sebelumnya
      </Button>
      <Button
        size="sm"
        variant="outline"
        disabled={offset + partSize >= total}
        onClick={() => change(offset + partSize)}
      >
        Bagian berikutnya
      </Button>
    </HStack>
  );
}

function AccountSelect({ value, change }: { value: string; change: (id: string) => void }) {
  const [input, setInput] = useState(""),
    [query, setQuery] = useState("");
  const list = useDetail<{ items: Account[] }>(`finance/accounts?limit=100&q=${encodeURIComponent(query)}`);
  const accounts = (list.data?.items ?? []).filter(a => a.status === "active" || a.status === "retired");
  return (
    <>
      <Field.Root maxW="340px">
        <Field.Label>Akun</Field.Label>
        <NativeSelect.Root disabled={list.loading}>
          <NativeSelect.Field name="account_id" value={value} onChange={e => change(e.target.value)}>
            <option value="">
              {list.loading ? "Memuat akun…" : accounts.length ? "Pilih akun" : "Akun tidak ditemukan"}
            </option>
            {accounts.map(a => (
              <option key={a.id} value={a.id}>
                {a.code} · {a.name}
                {a.status === "retired" ? " (nonaktif)" : ""}
              </option>
            ))}
          </NativeSelect.Field>
          <NativeSelect.Indicator />
        </NativeSelect.Root>
      </Field.Root>
      <form
        data-navigation-safe
        onSubmit={e => {
          e.preventDefault();
          change("");
          setQuery(input.trim());
        }}
      >
        <HStack align="end" gap="2">
          <Field.Root maxW="200px">
            <Field.Label>Cari akun</Field.Label>
            <Input value={input} maxLength={64} placeholder="Kode atau nama" onChange={e => setInput(e.target.value)} />
          </Field.Root>
          <Button type="submit" size="sm" variant="outline">
            Cari
          </Button>
        </HStack>
      </form>
      {list.error && <Notice error>{list.error}</Notice>}
      {list.data?.items.length === 100 && (
        <Text fontSize="xs" color="fg.muted">
          Hanya 100 akun pertama yang tampil. Persempit dengan pencarian.
        </Text>
      )}
    </>
  );
}

// H2: buku besar satu akun, dari saldo awal sampai saldo akhir periode.
export function AccountLedger() {
  const period = useReportPeriod(),
    [account, setAccount] = useState(""),
    [position, setPosition] = useState({ scope: "", offset: 0 });
  const scope = `${period.id}:${account}`,
    offset = position.scope === scope ? position.offset : 0,
    ready = !!period.id && !!account;
  const report = useDetail<{ item: Report<LedgerRow, Totals & { opening: string; closing: string }> }>(
    `finance/account-ledger?all=true&period_id=${period.id}&account_id=${account}&offset=${offset}`,
    0,
    ready
  );
  const data = report.data?.item,
    part = data ? reportPart(data.offset, data.rows.length, data.row_count) : null;
  return (
    <ReportPanel
      title="Buku besar per akun"
      description="Saldo awal, setiap mutasi dengan saldo berjalan, dan saldo akhir satu akun. Saldo mengikuti sisi normal akun: angka dalam kurung berarti saldo berada di sisi sebaliknya."
      period={period}
      controls={<AccountSelect value={account} change={setAccount} />}
      loading={report.loading}
      error={report.error}
    >
      {data?.account && (
        <>
          <UnpostedNotice count={data.unposted_journals} />
          <ReportSheet key={scope} path={`account-ledger/${data.account.id}`} title="Buku besar">
            <Text textAlign="center" fontSize="12px" mt="-4" mb="4">
              {data.account.code} · {data.account.name}
              <br />
              {reportSpan("range", data.period)} · {data.period.code}
            </Text>
            <Box overflowX="auto">
              <Table.Root size="sm" aria-label="Buku besar per akun">
                <Head columns={["Tanggal", "Uraian"]} amounts={["Debit", "Kredit", "Saldo"]} />
                <Table.Body>
                  <Table.Row fontWeight="700">
                    <Table.Cell colSpan={4} fontSize="11px" color="inherit">
                      Saldo awal
                    </Table.Cell>
                    <Amount>{reportAmount(data.totals.opening)}</Amount>
                  </Table.Row>
                  {data.rows.map(row => (
                    <Table.Row key={key(row)}>
                      <Table.Cell fontSize="11px" whiteSpace="nowrap" color="inherit">
                        {dayLabel(row.accounting_date)}
                      </Table.Cell>
                      <Table.Cell fontSize="11px" color="inherit">
                        {sourceLabel(row)} · {shortID(row.journal_id)}
                      </Table.Cell>
                      <Amount>{side(row.dr)}</Amount>
                      <Amount>{side(row.cr)}</Amount>
                      <Amount>{reportAmount(row.balance)}</Amount>
                    </Table.Row>
                  ))}
                  {!data.rows.length && (
                    <Table.Row>
                      <Table.Cell colSpan={5} fontSize="11px" color="inherit">
                        Tidak ada mutasi pada periode ini.
                      </Table.Cell>
                    </Table.Row>
                  )}
                  <Table.Row borderTopWidth="2px" borderColor="black">
                    <Table.Cell colSpan={2} fontSize="11px" fontWeight="700" color="inherit">
                      Saldo akhir
                    </Table.Cell>
                    <Amount bold>{reportAmount(data.totals.total_dr)}</Amount>
                    <Amount bold>{reportAmount(data.totals.total_cr)}</Amount>
                    <Amount bold>{reportAmount(data.totals.closing)}</Amount>
                  </Table.Row>
                </Table.Body>
              </Table.Root>
            </Box>
            <Footnote report={data} part={part} />
          </ReportSheet>
          <Parts offset={offset} total={data.row_count} change={next => setPosition({ scope, offset: next })} />
        </>
      )}
    </ReportPanel>
  );
}

// H2: semua jurnal satu periode, berurutan menurut tanggal pembukuan.
export function JournalReport() {
  const period = useReportPeriod(),
    [position, setPosition] = useState({ scope: "", offset: 0 });
  const offset = position.scope === period.id ? position.offset : 0;
  const report = useDetail<{ item: Report<JournalRow, Totals> }>(
    `finance/journal-report?all=true&period_id=${period.id}&offset=${offset}`,
    0,
    !!period.id
  );
  const data = report.data?.item,
    part = data ? reportPart(data.offset, data.rows.length, data.row_count) : null;
  return (
    <ReportPanel
      title="Laporan jurnal"
      description="Semua jurnal dan pembalikan yang sudah dibukukan dalam satu periode, berurutan menurut tanggal."
      period={period}
      loading={report.loading}
      error={report.error}
    >
      {data && (
        <>
          <UnpostedNotice count={data.unposted_journals} />
          {!data.row_count ? (
            <Notice>Tidak ada jurnal yang dibukukan pada periode ini.</Notice>
          ) : (
            <ReportSheet key={data.period.id} path={`journal-report/${data.period.id}`} title="Laporan jurnal">
              <Text textAlign="center" fontSize="12px" mt="-4" mb="4">
                {reportSpan("range", data.period)} · {data.period.code}
              </Text>
              <Box overflowX="auto">
                <Table.Root size="sm" aria-label="Laporan jurnal">
                  <Head columns={["Akun"]} amounts={["Debit", "Kredit"]} />
                  <Table.Body>
                    {data.rows.map(row => (
                      <Fragment key={key(row)}>
                        <Table.Row bg="#F3F5F7">
                          <Table.Cell colSpan={3} fontSize="11px" fontWeight="700" color="inherit">
                            {dayLabel(row.accounting_date)} · {sourceLabel(row)} · {shortID(row.journal_id)}
                          </Table.Cell>
                        </Table.Row>
                        {row.lines.map(line => (
                          <Table.Row key={line.line_number}>
                            <Table.Cell
                              fontSize="11px"
                              color="inherit"
                              ps={/^0(\.0+)?$/.test(line.dr) ? "8" : undefined}
                            >
                              {line.account_code} · {line.account_name}
                            </Table.Cell>
                            <Amount>{side(line.dr)}</Amount>
                            <Amount>{side(line.cr)}</Amount>
                          </Table.Row>
                        ))}
                      </Fragment>
                    ))}
                    <Table.Row borderTopWidth="2px" borderColor="black">
                      <Table.Cell fontSize="11px" fontWeight="700" color="inherit">
                        Jumlah {data.row_count} jurnal
                      </Table.Cell>
                      <Amount bold>{reportAmount(data.totals.total_dr)}</Amount>
                      <Amount bold>{reportAmount(data.totals.total_cr)}</Amount>
                    </Table.Row>
                  </Table.Body>
                </Table.Root>
              </Box>
              <Footnote report={data} part={part} />
            </ReportSheet>
          )}
          <Parts
            offset={offset}
            total={data.row_count}
            change={next => setPosition({ scope: period.id, offset: next })}
          />
        </>
      )}
    </ReportPanel>
  );
}
