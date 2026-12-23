"use client";

import { useState } from "react";
import { Box, Button, Field, HStack, Input, Table, Text } from "@chakra-ui/react";
import { Download, Printer } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { PrintDocument, usePrintRecord } from "@/components/print/print-document";
import { useDeskClock, useDeskRead } from "./desk-read";
import { FrontdeskNav, jakartaInput, Panel, timeLabel } from "./shared";
import {
  rangeLabel,
  rangeProblem,
  reportCSV,
  reportQuery,
  type OutpatientReport,
  type ReportGroup
} from "./outpatient-report";
import { minutesLabel, pointLabels, waitLabels } from "./visit-times";

const number = { textAlign: "end", fontVariantNumeric: "tabular-nums" } as const;
const minutes = (value?: number) => (value === undefined ? "—" : minutesLabel(value));

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Box as="section" mb="6" breakInside="avoid">
      <Text as="h2" fontSize="14px" fontWeight="700" mb="2">
        {title}
      </Text>
      <Box overflowX="auto">{children}</Box>
    </Box>
  );
}

function GroupTable({ title, label, rows }: { title: string; label: string; rows: ReportGroup[] }) {
  return (
    <Section title={title}>
      <Table.Root size="sm" fontSize="12px" aria-label={title}>
        <Table.Header>
          <Table.Row>
            <Table.ColumnHeader px="1">{label}</Table.ColumnHeader>
            {["Booking", "Berkunjung", "Selesai dokter", "Batal", "Tidak hadir", "Belum check-in"].map(name => (
              <Table.ColumnHeader key={name} px="1" {...number}>
                {name}
              </Table.ColumnHeader>
            ))}
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {rows.map(row => (
            <Table.Row key={row.id || "umum"}>
              <Table.Cell px="1" minW="110px">
                {row.name || "Tanpa nama"}
              </Table.Cell>
              {[
                row.counts.bookings,
                row.counts.visits,
                row.counts.finished,
                row.counts.cancelled,
                row.counts.no_show,
                row.counts.not_come
              ].map((value, index) => (
                <Table.Cell key={index} px="1" {...number}>
                  {value}
                </Table.Cell>
              ))}
            </Table.Row>
          ))}
        </Table.Body>
      </Table.Root>
    </Section>
  );
}

function ReportBody({ report }: { report: OutpatientReport }) {
  const { totals } = report;
  return (
    <Box fontSize="12px" data-testid="outpatient-report">
      <Text mb="1">Tanggal layanan: {rangeLabel(report.from, report.to)}</Text>
      <Text mb="5">Disusun: {timeLabel(report.generated_at)}</Text>
      <Text mb="5" fontSize="13px">
        <strong>{totals.visits}</strong> kunjungan dari {totals.bookings} booking. {totals.finished} selesai diperiksa
        dokter, {totals.cancelled} dibatalkan, {totals.no_show} tidak hadir, {totals.not_come} belum check-in.
      </Text>
      <Section title="Lama tunggu">
        <Table.Root size="sm" fontSize="12px" aria-label="Lama tunggu">
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader px="1">Tahap</Table.ColumnHeader>
              {["Kunjungan", "Rata-rata", "Median", "Terlama", "Tidak tercatat", "Belum selesai"].map(name => (
                <Table.ColumnHeader key={name} px="1" {...number}>
                  {name}
                </Table.ColumnHeader>
              ))}
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {report.waits.map(wait => (
              <Table.Row key={wait.key}>
                <Table.Cell px="1" minW="110px">
                  {waitLabels[wait.key] ?? wait.key}
                </Table.Cell>
                {[
                  wait.count,
                  minutes(wait.average_minutes),
                  minutes(wait.median_minutes),
                  minutes(wait.longest_minutes),
                  wait.missing,
                  wait.pending
                ].map((value, index) => (
                  <Table.Cell key={index} px="1" whiteSpace="nowrap" {...number}>
                    {value}
                  </Table.Cell>
                ))}
              </Table.Row>
            ))}
          </Table.Body>
        </Table.Root>
      </Section>
      <Text mb="6">
        <strong>{totals.incomplete}</strong> dari {totals.visits} kunjungan waktunya tidak lengkap. Tahap yang tidak
        tercatat tidak ikut dihitung dalam rata-rata, median dan terlama.
      </Text>
      <GroupTable title="Per poli" label="Poli" rows={report.units} />
      <GroupTable title="Per dokter" label="Dokter" rows={report.doctors} />
      <GroupTable title="Per penjamin" label="Penjamin" rows={report.payers} />
    </Box>
  );
}

function download(report: OutpatientReport) {
  const url = URL.createObjectURL(
    new Blob([reportCSV(report, pointLabels, waitLabels)], { type: "text/csv;charset=utf-8" })
  );
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `laporan-rawat-jalan-${report.from}${report.to === report.from ? "" : `-sd-${report.to}`}.csv`;
  anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function ReportResult({ report }: { report: OutpatientReport }) {
  const session = useSession();
  const printing = usePrintRecord(
    `frontdesk/outpatient-report/prints?${reportQuery(report.from, report.to)}`,
    session.csrf_token
  );
  if (!report.totals.bookings) return <Notice>Tidak ada booking rawat jalan pada tanggal ini.</Notice>;
  return (
    <>
      <HStack justify="end" gap="2" mb="3" flexWrap="wrap">
        <Button size="sm" variant="outline" bg="white" onClick={() => download(report)}>
          <Download size={14} />
          Unduh CSV
        </Button>
        <Button size="sm" variant="outline" bg="white" loading={printing.busy} onClick={() => printing.print()}>
          <Printer size={14} />
          {printing.receipt ? "Cetak ulang" : "Cetak laporan"}
        </Button>
      </HStack>
      {printing.error && <Notice error>{printing.error}</Notice>}
      <PrintDocument title="Laporan harian rawat jalan" receipt={printing.receipt}>
        <ReportBody report={report} />
      </PrintDocument>
    </>
  );
}

function Report() {
  const today = jakartaInput(useDeskClock()).slice(0, 10);
  const [range, setRange] = useState({ from: today, to: today });
  const problem = rangeProblem(range.from, range.to, today);
  const report = useDeskRead<OutpatientReport>(
    problem ? null : `frontdesk/outpatient-report?${reportQuery(range.from, range.to)}`
  );
  const field = (key: "from" | "to", label: string) => (
    <Field.Root w={{ base: "full", sm: "190px" }}>
      <Field.Label>{label}</Field.Label>
      <Input
        type="date"
        bg="white"
        max={today}
        value={range[key]}
        onChange={event => setRange({ ...range, [key]: event.target.value })}
      />
    </Field.Root>
  );
  return (
    <>
      <PageIntro
        title="Laporan harian rawat jalan"
        description="Jumlah kunjungan per poli, dokter dan penjamin, serta lama tunggu setiap tahap."
      />
      <FrontdeskNav />
      <Panel>
        <HStack gap="4" align="end" flexWrap="wrap">
          {field("from", "Dari tanggal")}
          {field("to", "Sampai tanggal")}
          <Button
            variant="outline"
            onClick={report.reload}
            loading={report.loading}
            disabled={!!problem}
            w={{ base: "full", sm: "auto" }}
          >
            Muat ulang
          </Button>
        </HStack>
      </Panel>
      {(problem || report.error) && <Notice error>{problem || report.error}</Notice>}
      {report.loading && (
        <Text role="status" fontSize="sm">
          Menyusun laporan…
        </Text>
      )}
      {report.data && <ReportResult key={`${report.data.from}:${report.data.to}`} report={report.data} />}
    </>
  );
}

export function OutpatientReportPage() {
  const session = useSession();
  return session.permissions.includes("frontdesk.report") ? (
    <Report />
  ) : (
    <Notice>Laporan rawat jalan hanya untuk admin dan manajemen.</Notice>
  );
}
