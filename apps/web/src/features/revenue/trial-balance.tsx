"use client";

import { useState } from "react";
import { Box, Button, Field, Grid, HStack, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { useDetail, useList } from "@/features/billing/shared";
import { Money, Panel, timeLabel } from "./shared";

type Period = { status: string; id: string; code: string; name: string; start_date: string; end_date: string };
const columns = [
  ["opening_dr", "Awal debit"], ["opening_cr", "Awal kredit"],
  ["total_dr", "Mutasi debit"], ["total_cr", "Mutasi kredit"],
  ["closing_dr", "Akhir debit"], ["closing_cr", "Akhir kredit"],
] as const;
type Values = Record<(typeof columns)[number][0], string>;
type Report = {
  period: Period; document_count: number; account_count: number; checked_at: string;
  balanced: boolean; unposted_journals: number;
  accounts: (Values & { account_id: string; account_code: string; account_name: string })[];
  totals: Values & Record<"assets" | "liabilities" | "equity" | "unclosed_income" | "revenue" | "expense" | "net_income", string>;
};
function Amounts({ row }: { row: Values }) {
  return <>{columns.map(([key]) => <Table.Cell key={key} textAlign="end"><Money value={row[key]} /></Table.Cell>)}</>;
}

export function TrialBalance() {
  const periods = useList<Period>("finance/periods", "&status=reportable");
  const [id, select] = useState("");
  const [offset, page] = useState(0);
  const [revision, refresh] = useState(0);
  const report = useDetail<{ item: Report }>(
    `finance/trial-balance?period_id=${id}&limit=20&offset=${offset}`, revision, !!id,
  );
  const data = report.data?.item;
  const totals = data?.totals;

  return <Panel title="Neraca saldo">
    <HStack gap="3" align="end" flexWrap="wrap">
      <Field.Root maxW="410px">
        <Field.Label>Periode akuntansi</Field.Label>
        <NativeSelect.Root disabled={periods.loading}>
          <NativeSelect.Field value={id} onChange={e => { page(0); select(e.target.value); }}>
            <option value="">Pilih periode</option>
            {periods.items.map(p => <option key={p.id} value={p.id}>{p.code} · {p.name}{p.status === "closed" ? " · Tertutup" : ""} ({p.start_date} – {p.end_date})</option>)}
          </NativeSelect.Field><NativeSelect.Indicator />
        </NativeSelect.Root>
      </Field.Root>
      <Button size="sm" variant="outline" disabled={!id || report.loading} onClick={() => refresh(v => v + 1)}>Perbarui laporan</Button>
      {(periods.offset > 0 || periods.items.length === 20) && <Button size="sm" variant="ghost" onClick={() => {
        select(""); page(0); periods.setOffset(periods.items.length < 20 ? 0 : periods.offset + 20);
      }}>{periods.items.length < 20 ? "Kembali ke awal" : "Periode lainnya"}</Button>}
    </HStack>
    <Text fontSize="sm" color="fg.muted" my="4">Saldo awal berasal dari pembukuan periode sebelumnya. Saldo awal administratif Kas & Bank dan transaksi yang belum dibukukan tidak ikut dihitung.</Text>
    {(periods.error || report.error) && <Notice error>{periods.error || report.error}</Notice>}
    {report.loading && <Text role="status">Memeriksa sumber dan mutasi akun…</Text>}
    {!periods.loading && !periods.error && !periods.items.length && !periods.offset && <Notice>Belum ada periode yang telah disetujui. Siapkan periode akuntansi terlebih dahulu.</Notice>}
    {data && totals && data.period.id === id && <>
      <Text fontSize="sm" mb="3">{data.period.code} · {data.document_count} entri dan pembalikan hingga {data.period.end_date} · {timeLabel(data.checked_at)}</Text>
      {data.unposted_journals > 0 && <Notice>{data.unposted_journals} jurnal hingga akhir periode belum dibukukan. Tinjau antrean jurnal sebelum menggunakan angka ini.</Notice>}
      {!data.document_count ? <Notice>Belum ada entri buku besar hingga akhir periode ini.</Notice> : <>
        <Box overflowX="auto" mt="4">
          <Table.Root size="sm" aria-label="Neraca saldo per akun">
            <Table.Header><Table.Row><Table.ColumnHeader>Akun</Table.ColumnHeader>
              {columns.map(([key, label]) => <Table.ColumnHeader key={key} textAlign="end" whiteSpace="nowrap">{label}</Table.ColumnHeader>)}
            </Table.Row></Table.Header>
            <Table.Body>
              {data.accounts.map(row => <Table.Row key={row.account_id}>
                <Table.Cell minW="180px"><Text fontWeight="medium">{row.account_code}</Text>{row.account_name}</Table.Cell>
                <Amounts row={row} />
              </Table.Row>)}
              <Table.Row fontWeight="semibold" bg="bg.subtle"><Table.Cell>Total semua akun</Table.Cell><Amounts row={totals} /></Table.Row>
            </Table.Body>
          </Table.Root>
        </Box>
        <HStack my="4" justify="space-between">
          <Button size="xs" disabled={offset === 0} variant="outline" onClick={() => page(offset - 20)}>Sebelumnya</Button>
          <Text fontSize="xs">{offset + 1}–{offset + data.accounts.length} dari {data.account_count} akun</Text>
          <Button size="xs" disabled={offset + 20 >= data.account_count} variant="outline" onClick={() => page(offset + 20)}>Berikutnya</Button>
        </HStack>
        <Grid gap="5" templateColumns={{ base: "1fr", lg: "1fr 1fr" }}>
          {[
            { title: "Laba rugi periode", lines: [["Pendapatan", totals.revenue], ["Beban", totals.expense], ["Laba / rugi", totals.net_income]] },
            { title: "Posisi akhir periode", lines: [["Aset", totals.assets], ["Liabilitas", totals.liabilities], ["Ekuitas tercatat", totals.equity], ["Hasil kumulatif sebelum alokasi", totals.unclosed_income]] },
          ].map(section => <Box key={section.title} p="4" borderWidth="1px" borderRadius="lg">
            <Text fontSize="sm" fontWeight="semibold" mb="3">{section.title}</Text>
            {section.lines.map(([label, value]) => <HStack key={label} justify="space-between" py="1" fontSize="sm"><Text>{label}</Text><Money value={value} /></HStack>)}
          </Box>)}
        </Grid>
      </>}
    </>}
  </Panel>;
}
