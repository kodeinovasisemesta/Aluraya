"use client";

import { useState } from "react";
import { Box, Button, Field, HStack, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { useDetail } from "@/features/billing/shared";
import { choosable, type Receivable } from "./receivable-choices";
import type { Aging } from "./receivable-aging";
import { dayLabel, Money } from "./shared";

const pageSize = 20;
const claims: Record<string, string> = {
  none: "Belum ada klaim",
  accepted: "Klaim disetujui",
  unconfirmed: "Klaim belum disetujui",
  stale: "Klaim perlu dicocokkan ulang",
  paid: "Klaim sudah dibayar"
};

export function PayerSelect({ value, change }: { value: string; change: (code: string) => void }) {
  const { data, loading, error } = useDetail<Aging>("finance/receivable-aging");
  const payers = (data?.guarantors ?? []).filter(row => row.code && row.kind !== "self_pay");
  return (
    <Field.Root required>
      <Field.Label>Penjamin</Field.Label>
      <NativeSelect.Root disabled={loading}>
        <NativeSelect.Field
          name="guarantor_code"
          aria-required
          value={value}
          onChange={event => change(event.target.value)}
        >
          <option value="">
            {loading ? "Memuat…" : payers.length ? "Pilih penjamin…" : "Tidak ada piutang penjamin"}
          </option>
          {payers.map(row => (
            <option key={row.code} value={row.code}>
              {row.code} · {row.name} · {row.invoices} invoice
            </option>
          ))}
        </NativeSelect.Field>
        <NativeSelect.Indicator />
      </NativeSelect.Root>
      {error && <Notice error>{error}</Notice>}
    </Field.Root>
  );
}

export function ReceivablePicker({
  payer,
  selected,
  toggle
}: {
  payer: string;
  selected: string[];
  toggle: (row: Receivable) => void;
}) {
  const [offset, setOffset] = useState(0);
  const { data, loading, error } = useDetail<{ items: Receivable[]; has_more: boolean }>(
    `finance/payer-receivables?guarantor_code=${encodeURIComponent(payer)}&limit=${pageSize}&offset=${offset}`
  );
  if (loading)
    return (
      <Text role="status" fontSize="sm">
        Memuat piutang penjamin…
      </Text>
    );
  if (error) return <Notice error>{error}</Notice>;
  if (!data?.items.length) return <Text fontSize="sm">Tidak ada piutang di halaman ini.</Text>;
  return (
    <Box mb="4">
      <Box overflowX="auto">
        <Table.Root size="sm" aria-label="Piutang penjamin">
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader>Invoice</Table.ColumnHeader>
              <Table.ColumnHeader>Jatuh tempo</Table.ColumnHeader>
              <Table.ColumnHeader textAlign="end">Sisa tagihan</Table.ColumnHeader>
              <Table.ColumnHeader textAlign="end">Dapat dialokasikan</Table.ColumnHeader>
              <Table.ColumnHeader>Klaim</Table.ColumnHeader>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {data.items.map(row => {
              const checked = selected.includes(row.invoice_number),
                blocked = !checked && (choosable(row) === null || selected.length >= 50);
              return (
                <Table.Row key={row.invoice_number}>
                  <Table.Cell whiteSpace="nowrap">
                    <HStack as="label" gap="2">
                      <input type="checkbox" checked={checked} disabled={blocked} onChange={() => toggle(row)} />
                      <span>{row.invoice_number}</span>
                    </HStack>
                  </Table.Cell>
                  <Table.Cell whiteSpace="nowrap">
                    {dayLabel(row.due_date)}
                    {row.days_overdue > 0 && (
                      <Text fontSize="xs" color="orange.800">
                        lewat {row.days_overdue} hari
                      </Text>
                    )}
                  </Table.Cell>
                  <Table.Cell textAlign="end">
                    <Money value={row.due} />
                  </Table.Cell>
                  <Table.Cell textAlign="end">
                    <Money value={row.suggested} />
                  </Table.Cell>
                  <Table.Cell minW="120px">{claims[row.claim_status] ?? "Periksa klaim"}</Table.Cell>
                </Table.Row>
              );
            })}
          </Table.Body>
        </Table.Root>
      </Box>
      {(offset > 0 || data.has_more) && (
        <HStack my="3" flexWrap="wrap">
          <Button
            type="button"
            variant="ghost"
            size="xs"
            disabled={!offset}
            onClick={() => setOffset(offset - pageSize)}
          >
            Sebelumnya
          </Button>
          <Text fontSize="xs">Halaman {offset / pageSize + 1}</Text>
          <Button
            type="button"
            variant="ghost"
            size="xs"
            disabled={!data.has_more}
            onClick={() => setOffset(offset + pageSize)}
          >
            Berikutnya
          </Button>
        </HStack>
      )}
      <Text mt="2" fontSize="xs" color="fg.muted">
        Invoice yang diklaim, termasuk BPJS, dapat dicentang setelah klaimnya disetujui.
      </Text>
    </Box>
  );
}
