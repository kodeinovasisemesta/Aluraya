"use client";

import { useState } from "react";
import { Box, Button, HStack, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { useDetail } from "@/features/billing/shared";
import { ReportPanel, ReportSheet, UnpostedNotice, useReportPeriod } from "./report-shell";
import { reportAmount } from "./decimal";
import { incomeLabel, reportSpan, type AmountPair, type ReportPeriod } from "./report-rules";
import { timeLabel } from "./shared";

type Line = AmountPair & { account_id: string; account_code: string; account_name: string };
type Statement = {
  period: ReportPeriod;
  previous_period: ReportPeriod | null;
  checked_at: string;
  document_count: number;
  unposted_journals: number;
  revenue: Line[];
  expense: Line[];
  assets: Line[];
  liabilities: Line[];
  equity: Line[];
  totals: Record<
    | "revenue"
    | "expense"
    | "net_income"
    | "assets"
    | "liabilities"
    | "earlier_income"
    | "equity"
    | "liabilities_and_equity",
    AmountPair
  >;
};
const views = [
  ["income-statement", "Laba rugi"],
  ["balance-sheet", "Posisi keuangan"]
] as const;
type View = (typeof views)[number][0];

function Amounts({ pair, compare }: { pair: AmountPair; compare: boolean }) {
  return (
    <>
      <Table.Cell textAlign="end" whiteSpace="nowrap" fontSize="12px" color="inherit">
        {reportAmount(pair.current)}
      </Table.Cell>
      {compare && (
        <Table.Cell textAlign="end" whiteSpace="nowrap" fontSize="12px" color="inherit">
          {reportAmount(pair.previous)}
        </Table.Cell>
      )}
    </>
  );
}

function Section({
  title,
  lines,
  total,
  totalLabel,
  compare
}: {
  title: string;
  lines: Pick<Line, "account_code" | "account_name" | "current" | "previous">[];
  total: AmountPair;
  totalLabel: string;
  compare: boolean;
}) {
  return (
    <>
      <Table.Row bg="#F3F5F7">
        <Table.Cell colSpan={compare ? 3 : 2} fontSize="12px" fontWeight="700" color="inherit">
          {title}
        </Table.Cell>
      </Table.Row>
      {lines.map(line => (
        <Table.Row key={`${line.account_code}:${line.account_name}`}>
          <Table.Cell fontSize="12px" color="inherit">
            {[line.account_code, line.account_name].filter(Boolean).join(" · ")}
          </Table.Cell>
          <Amounts pair={line} compare={compare} />
        </Table.Row>
      ))}
      <Table.Row fontWeight="700">
        <Table.Cell fontSize="12px" color="inherit">
          {totalLabel}
        </Table.Cell>
        <Amounts pair={total} compare={compare} />
      </Table.Row>
    </>
  );
}

function Sheet({ view, data }: { view: View; data: Statement }) {
  const income = view === "income-statement",
    span = income ? "range" : "date",
    compare = !!data.previous_period,
    totals = data.totals;
  const equity = [
    ...data.equity,
    { account_code: "", account_name: "Hasil periode sebelumnya, belum dialokasikan", ...totals.earlier_income },
    { account_code: "", account_name: "Hasil periode berjalan", ...totals.net_income }
  ];
  return (
    <>
      <Text textAlign="center" fontSize="12px" mt="-4" mb="4">
        {reportSpan(span, data.period)} · {data.period.code}
      </Text>
      <Box overflowX="auto">
        <Table.Root size="sm" aria-label={income ? "Laba rugi" : "Posisi keuangan"}>
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader fontSize="11px">Akun</Table.ColumnHeader>
              <Table.ColumnHeader fontSize="11px" textAlign="end">
                {data.period.code}
              </Table.ColumnHeader>
              {data.previous_period && (
                <Table.ColumnHeader fontSize="11px" textAlign="end">
                  {data.previous_period.code}
                </Table.ColumnHeader>
              )}
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {income ? (
              <>
                <Section
                  title="Pendapatan"
                  lines={data.revenue}
                  total={totals.revenue}
                  totalLabel="Jumlah pendapatan"
                  compare={compare}
                />
                <Section
                  title="Beban"
                  lines={data.expense}
                  total={totals.expense}
                  totalLabel="Jumlah beban"
                  compare={compare}
                />
                <Table.Row fontWeight="700" borderTopWidth="2px" borderColor="black">
                  <Table.Cell fontSize="13px" color="inherit">
                    {incomeLabel(totals.net_income.current)}
                  </Table.Cell>
                  <Amounts pair={totals.net_income} compare={compare} />
                </Table.Row>
              </>
            ) : (
              <>
                <Section
                  title="Aset"
                  lines={data.assets}
                  total={totals.assets}
                  totalLabel="Jumlah aset"
                  compare={compare}
                />
                <Section
                  title="Liabilitas"
                  lines={data.liabilities}
                  total={totals.liabilities}
                  totalLabel="Jumlah liabilitas"
                  compare={compare}
                />
                <Section
                  title="Ekuitas"
                  lines={equity}
                  total={totals.equity}
                  totalLabel="Jumlah ekuitas"
                  compare={compare}
                />
                <Table.Row fontWeight="700" borderTopWidth="2px" borderColor="black">
                  <Table.Cell fontSize="13px" color="inherit">
                    Jumlah liabilitas dan ekuitas
                  </Table.Cell>
                  <Amounts pair={totals.liabilities_and_equity} compare={compare} />
                </Table.Row>
              </>
            )}
          </Table.Body>
        </Table.Root>
      </Box>
      <Text mt="4" fontSize="11px">
        Dari {data.document_count} entri dan pembalikan yang sudah dibukukan, diperiksa {timeLabel(data.checked_at)}.
        {data.unposted_journals > 0 && ` ${data.unposted_journals} jurnal belum dibukukan dan tidak termasuk.`} Akun
        dikelompokkan menurut kategori akun.
      </Text>
    </>
  );
}

// H1: laba rugi dan posisi keuangan per akun dari jurnal yang sudah dibukukan.
export function FinancialStatements() {
  const period = useReportPeriod(),
    [view, setView] = useState<View>("income-statement"),
    [revision, refresh] = useState(0);
  const report = useDetail<{ item: Statement }>(
    `finance/financial-statements?period_id=${period.id}`,
    revision,
    !!period.id
  );
  const data = report.data?.item;
  return (
    <ReportPanel
      title="Laba rugi dan posisi keuangan"
      description="Disusun dari jurnal yang sudah dibukukan, dengan periode sebelumnya sebagai pembanding. Totalnya sama dengan Neraca saldo."
      period={period}
      controls={
        <Button size="sm" variant="outline" disabled={!period.id || report.loading} onClick={() => refresh(v => v + 1)}>
          Perbarui laporan
        </Button>
      }
      loading={report.loading}
      error={report.error}
    >
      {data && (
        <>
          <UnpostedNotice count={data.unposted_journals} />
          <HStack gap="2" my="4" flexWrap="wrap">
            {views.map(([key, label]) => (
              <Button
                key={key}
                size="sm"
                colorPalette="brand"
                variant={view === key ? "solid" : "outline"}
                aria-pressed={view === key}
                onClick={() => setView(key)}
              >
                {label}
              </Button>
            ))}
          </HStack>
          {data.document_count ? (
            <ReportSheet
              key={`${view}:${data.period.id}`}
              path={`${view}/${data.period.id}`}
              title={view === "income-statement" ? "Laporan laba rugi" : "Laporan posisi keuangan"}
            >
              <Sheet view={view} data={data} />
            </ReportSheet>
          ) : (
            <Notice>Belum ada entri buku besar hingga akhir periode ini.</Notice>
          )}
        </>
      )}
    </ReportPanel>
  );
}
