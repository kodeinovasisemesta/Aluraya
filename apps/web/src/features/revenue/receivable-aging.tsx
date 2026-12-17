"use client";

import { useState } from "react";
import { Box, Button, HStack, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { useDetail } from "@/features/billing/shared";
import { dayLabel, Money, Panel } from "./shared";

type Bucket = { bucket: string; invoices: number; patient_due: string; payer_due: string; total_due: string };
type Aging = { as_of: string; buckets: Bucket[]; total: Bucket };
const labels: Record<string, string> = {
  current: "Belum jatuh tempo atau hari ini", "1_30": "1–30 hari", "31_60": "31–60 hari",
  "61_90": "61–90 hari", over_90: "Lebih dari 90 hari", total: "Total piutang",
};

export function ReceivableAging() {
  const [revision, setRevision] = useState(0);
  const { data, loading, error } = useDetail<Aging>("finance/receivable-aging", revision);
  return <Panel title="Umur piutang">
    <HStack justify="space-between" gap="3" flexWrap="wrap">
      <Text fontSize="sm" color="fg.muted">Saldo invoice terbit yang masih harus dibayar, dihitung dari tanggal jatuh tempo{data ? ` per ${dayLabel(data.as_of)} WIB` : ""}.</Text>
      <Button size="sm" variant="outline" disabled={loading} onClick={() => setRevision(value => value + 1)}>Perbarui saldo</Button>
    </HStack>
    {loading && <Text mt="4" role="status">Menghitung piutang…</Text>}
    {error && <Notice error>{error}</Notice>}
    {data && (data.total.invoices === 0 ? <Text mt="4" fontSize="sm">Tidak ada sisa piutang di fasilitas ini.</Text> :
      <Box overflowX="auto" mt="5">
        <Table.Root size="sm" minW="680px" aria-label="Umur piutang berdasarkan jatuh tempo">
          <Table.Header><Table.Row>
            <Table.ColumnHeader>Keterlambatan</Table.ColumnHeader>
            {["Invoice", "Pasien", "Penjamin", "Total"].map(label => <Table.ColumnHeader key={label} textAlign="end">{label}</Table.ColumnHeader>)}
          </Table.Row></Table.Header>
          <Table.Body>
            {[...data.buckets, data.total].map(row => <Table.Row key={row.bucket} fontWeight={row.bucket === "total" ? "semibold" : "normal"}>
              <Table.Cell>{labels[row.bucket]}</Table.Cell>
              <Table.Cell textAlign="end">{row.invoices}</Table.Cell>
              <Table.Cell textAlign="end"><Money value={row.patient_due} /></Table.Cell>
              <Table.Cell textAlign="end"><Money value={row.payer_due} /></Table.Cell>
              <Table.Cell textAlign="end"><Money value={row.total_due} /></Table.Cell>
            </Table.Row>)}
          </Table.Body>
        </Table.Root>
      </Box>)}
    <Text mt="4" fontSize="xs" lineHeight="1.7" color="fg.muted">Saldo Billing memperhitungkan alokasi pembayaran dan deposit, kredit atau diskon yang disetujui, serta pengembalian dana terkonfirmasi. Satu invoice dihitung sekali meski pasien dan penjamin sama-sama memiliki sisa tagihan.</Text>
  </Panel>;
}
