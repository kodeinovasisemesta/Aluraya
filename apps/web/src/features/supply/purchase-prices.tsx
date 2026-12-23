"use client";

import { useState, type ReactNode } from "react";
import { Box, Button, Field, Flex, Grid, HStack, Input, Table, Text } from "@chakra-ui/react";
import { ArrowLeft, ArrowRight } from "lucide-react";
import { formatIDR } from "@/features/revenue/decimal";
import { qty } from "./purchase";
import { priceChange } from "./price-rules";
import { Datum, Feedback, Pagination, Panel, timeLabel, useList } from "./shared";

type ItemPrice = {
  item_id: string;
  item_code: string;
  item_name: string;
  base_unit: string;
  order_count: number;
  supplier_count: number;
  last_price: string;
  previous_price: string | null;
  change_percent: string | null;
  lowest_price: string;
  highest_price: string;
  po_id: string;
  po_number: string;
  supplier_code: string;
  supplier_name: string;
  approved_at: string;
};
type OrderPrice = {
  id: string;
  po_id: string;
  po_number: string;
  supplier_code: string;
  supplier_name: string;
  approved_at: string;
  quantity: string;
  unit_price: string;
  previous_price: string | null;
  change_percent: string | null;
};
type SupplierPrice = {
  supplier_id: string;
  supplier_code: string;
  supplier_name: string;
  order_count: number;
  last_price: string;
  lowest_price: string;
  highest_price: string;
  approved_at: string;
};
const summaryColumns = { base: "repeat(2,minmax(0,1fr))", lg: "repeat(4,minmax(0,1fr))" };

function Change({ percent }: { percent: string | null }) {
  const { direction, label } = priceChange(percent);
  return (
    <Text
      as="span"
      fontSize="xs"
      fontWeight="600"
      borderRadius="full"
      px="2"
      py="0.5"
      whiteSpace="nowrap"
      bg={direction === "up" ? "#FEF3E2" : direction === "down" ? "#E8F5EC" : "bg.muted"}
      color={direction === "up" ? "#92400E" : direction === "down" ? "#157A3A" : "fg.muted"}
    >
      {label}
    </Text>
  );
}

function Rows<T>({
  resource,
  filters,
  empty,
  children
}: {
  resource: string;
  filters?: string;
  empty: string;
  children: (items: T[]) => ReactNode;
}) {
  const list = useList<T>(resource, filters);
  if (list.loading)
    return (
      <Text role="status" fontSize="sm">
        Memuat harga…
      </Text>
    );
  if (list.error) return <Feedback error={list.error} />;
  return (
    <>
      {list.items.length ? (
        children(list.items)
      ) : (
        <Text color="fg.muted" fontSize="sm" py="4">
          {empty}
        </Text>
      )}
      {(list.offset > 0 || list.items.length === 20) && (
        <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />
      )}
    </>
  );
}

function ItemHistory({
  item,
  back,
  openOrder
}: {
  item: ItemPrice;
  back: () => void;
  openOrder: (id: string) => void;
}) {
  return (
    <>
      <Button size="sm" variant="ghost" mb="4" onClick={back}>
        <ArrowLeft /> Daftar barang
      </Button>
      <Panel title={`${item.item_code} · ${item.item_name}`}>
        <Grid templateColumns={summaryColumns} gap="4">
          <Datum label={`Harga terakhir per ${item.base_unit}`} value={formatIDR(item.last_price)} />
          <Datum label="Terendah" value={formatIDR(item.lowest_price)} />
          <Datum label="Tertinggi" value={formatIDR(item.highest_price)} />
          <Datum label="Pesanan / pemasok" value={`${item.order_count} / ${item.supplier_count}`} />
        </Grid>
      </Panel>
      <Panel title="Harga per pemasok">
        <Text fontSize="sm" color="fg.muted" mb="3">
          Diurutkan dari harga terakhir yang paling rendah.
        </Text>
        <Rows<SupplierPrice> resource={`purchase-prices/${item.item_id}/suppliers`} empty="Belum ada pemasok.">
          {rows =>
            rows.map(row => (
              <Box key={row.supplier_id} borderTopWidth="1px" py="3">
                <Text fontWeight="600" fontSize="sm" mb="2">
                  {row.supplier_code} · {row.supplier_name}
                </Text>
                <Grid templateColumns={summaryColumns} gap="3">
                  <Datum label={`Terakhir · ${timeLabel(row.approved_at)}`} value={formatIDR(row.last_price)} />
                  <Datum label="Terendah" value={formatIDR(row.lowest_price)} />
                  <Datum label="Tertinggi" value={formatIDR(row.highest_price)} />
                  <Datum label="Jumlah pesanan" value={row.order_count} />
                </Grid>
              </Box>
            ))
          }
        </Rows>
      </Panel>
      <Panel title="Riwayat pesanan">
        <Rows<OrderPrice> resource={`purchase-prices/${item.item_id}/orders`} empty="Belum ada pesanan yang disetujui.">
          {rows => (
            <Box overflowX="auto">
              <Table.Root size="sm" aria-label="Riwayat harga per pesanan">
                <Table.Header>
                  <Table.Row>
                    <Table.ColumnHeader>Pesanan</Table.ColumnHeader>
                    <Table.ColumnHeader>Pemasok</Table.ColumnHeader>
                    <Table.ColumnHeader textAlign="end">Jumlah</Table.ColumnHeader>
                    <Table.ColumnHeader textAlign="end">Harga satuan</Table.ColumnHeader>
                    <Table.ColumnHeader>Perubahan</Table.ColumnHeader>
                  </Table.Row>
                </Table.Header>
                <Table.Body>
                  {rows.map(row => (
                    <Table.Row key={row.id}>
                      <Table.Cell whiteSpace="nowrap">
                        <Button size="xs" variant="plain" px="0" onClick={() => openOrder(row.po_id)}>
                          {row.po_number}
                        </Button>
                        <Text fontSize="xs" color="fg.muted">
                          {timeLabel(row.approved_at)}
                        </Text>
                      </Table.Cell>
                      <Table.Cell minW="120px">
                        {row.supplier_code} · {row.supplier_name}
                      </Table.Cell>
                      <Table.Cell textAlign="end" whiteSpace="nowrap">
                        {qty(row.quantity)} {item.base_unit}
                      </Table.Cell>
                      <Table.Cell textAlign="end" whiteSpace="nowrap">
                        {formatIDR(row.unit_price)}
                      </Table.Cell>
                      <Table.Cell>
                        <Change percent={row.change_percent} />
                      </Table.Cell>
                    </Table.Row>
                  ))}
                </Table.Body>
              </Table.Root>
            </Box>
          )}
        </Rows>
      </Panel>
    </>
  );
}

// H4: riwayat harga beli per barang dan pemasok dari pesanan yang disetujui.
export function PurchasePrices({ openOrder }: { openOrder: (id: string) => void }) {
  const [input, setInput] = useState(""),
    [query, setQuery] = useState(""),
    [item, setItem] = useState<ItemPrice | null>(null);
  if (item) return <ItemHistory item={item} back={() => setItem(null)} openOrder={openOrder} />;
  return (
    <Panel title="Riwayat harga pembelian">
      <Text fontSize="sm" color="fg.muted" mb="4">
        Harga dari pesanan pembelian yang sudah disetujui, per satuan dasar barang. Pesanan yang dibatalkan sebelum
        barang diterima tidak dihitung.
      </Text>
      <form
        data-navigation-safe
        onSubmit={event => {
          event.preventDefault();
          event.stopPropagation();
          setQuery(input.trim());
        }}
      >
        <HStack align="end" gap="2" mb="4">
          <Field.Root maxW="360px">
            <Field.Label>Cari barang atau pemasok</Field.Label>
            <Input type="search" maxLength={64} value={input} onChange={event => setInput(event.target.value)} />
          </Field.Root>
          <Button type="submit" size="sm" variant="outline">
            Cari
          </Button>
        </HStack>
      </form>
      <Rows<ItemPrice>
        key={query}
        resource="purchase-prices"
        filters={`&q=${encodeURIComponent(query)}`}
        empty={query ? "Tidak ada barang yang cocok." : "Belum ada pesanan pembelian yang disetujui."}
      >
        {rows =>
          rows.map(row => (
            <Box key={row.item_id} borderTopWidth="1px" py="4">
              <Flex justify="space-between" align="start" gap="3" mb="3" flexWrap="wrap">
                <Box minW="0">
                  <Text fontWeight="600" fontSize="sm">
                    {row.item_code} · {row.item_name}
                  </Text>
                  <Text fontSize="xs" color="fg.muted" mt="1">
                    {row.po_number} · {row.supplier_name} · {timeLabel(row.approved_at)}
                  </Text>
                </Box>
                <HStack>
                  <Change percent={row.change_percent} />
                  <Button
                    size="sm"
                    variant="outline"
                    aria-label={`Riwayat harga ${row.item_code}`}
                    onClick={() => setItem(row)}
                  >
                    Riwayat <ArrowRight />
                  </Button>
                </HStack>
              </Flex>
              <Grid templateColumns={summaryColumns} gap="3">
                <Datum label={`Harga terakhir per ${row.base_unit}`} value={formatIDR(row.last_price)} />
                <Datum label="Sebelumnya" value={row.previous_price ? formatIDR(row.previous_price) : "—"} />
                <Datum label="Terendah" value={formatIDR(row.lowest_price)} />
                <Datum label="Tertinggi" value={formatIDR(row.highest_price)} />
              </Grid>
            </Box>
          ))
        }
      </Rows>
    </Panel>
  );
}
