"use client";

import { useState, type ReactNode } from "react";
import { Button, Field, HStack, NativeSelect, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { PrintDocument, usePrintRecord } from "@/components/print/print-document";
import { useList } from "@/features/billing/shared";
import { Panel } from "./shared";
import type { ReportPeriod } from "./report-rules";

/** Pemilih periode yang sudah dibuka atau ditutup, dipakai semua laporan. */
export function useReportPeriod() {
  const periods = useList<ReportPeriod>("finance/periods", "&status=reportable");
  const [id, select] = useState("");
  const picker = (
    <>
      <Field.Root maxW="410px">
        <Field.Label>Periode akuntansi</Field.Label>
        <NativeSelect.Root disabled={periods.loading}>
          <NativeSelect.Field name="period_id" value={id} onChange={e => select(e.target.value)}>
            <option value="">Pilih periode</option>
            {periods.items.map(p => (
              <option key={p.id} value={p.id}>
                {p.code} · {p.name}
                {p.status === "closed" ? " · Tertutup" : ""} ({p.start_date} – {p.end_date})
              </option>
            ))}
          </NativeSelect.Field>
          <NativeSelect.Indicator />
        </NativeSelect.Root>
      </Field.Root>
      {(periods.offset > 0 || periods.items.length === 20) && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() => {
            select("");
            periods.setOffset(periods.items.length < 20 ? 0 : periods.offset + 20);
          }}
        >
          {periods.items.length < 20 ? "Kembali ke awal" : "Periode lainnya"}
        </Button>
      )}
    </>
  );
  const empty = !periods.loading && !periods.error && !periods.items.length && !periods.offset;
  return { id, picker, empty, error: periods.error };
}

export function UnpostedNotice({ count }: { count: number }) {
  return count > 0 ? (
    <Notice>
      {count} jurnal hingga akhir periode belum dibukukan dan belum termasuk di laporan ini. Tinjau Rekonsiliasi jurnal
      sebelum memakai angkanya.
    </Notice>
  ) : null;
}

/** Laporan A4: pratinjau di layar sama dengan yang dicetak, setiap cetak bernomor. */
export function ReportSheet({
  path,
  title,
  disabled,
  children
}: {
  path: string;
  title: string;
  disabled?: boolean;
  children: ReactNode;
}) {
  const session = useSession(),
    printing = usePrintRecord(`finance/reports/${path}/prints`, session.csrf_token);
  return (
    <>
      <HStack justify="end" mb="3">
        <Button
          size="sm"
          variant="outline"
          loading={printing.busy}
          disabled={disabled}
          onClick={() => printing.print()}
        >
          {printing.receipt ? "Cetak ulang" : `Cetak ${title.toLowerCase()}`}
        </Button>
      </HStack>
      {printing.error && <Notice error>{printing.error}</Notice>}
      <PrintDocument title={title} receipt={printing.receipt}>
        {children}
      </PrintDocument>
    </>
  );
}

export function ReportPanel({
  title,
  description,
  period,
  controls,
  loading,
  error,
  children
}: {
  title: string;
  description: string;
  period: ReturnType<typeof useReportPeriod>;
  controls?: ReactNode;
  loading: boolean;
  error: string;
  children: ReactNode;
}) {
  return (
    <Panel title={title}>
      <Text fontSize="sm" color="fg.muted" mb="4">
        {description}
      </Text>
      <HStack gap="3" align="end" flexWrap="wrap" mb="4">
        {period.picker}
        {controls}
      </HStack>
      {(period.error || error) && <Notice error>{period.error || error}</Notice>}
      {period.empty && (
        <Notice>Belum ada periode yang telah disetujui. Siapkan periode akuntansi terlebih dahulu.</Notice>
      )}
      {loading && (
        <Text role="status" fontSize="sm">
          Menyusun laporan…
        </Text>
      )}
      {children}
    </Panel>
  );
}
