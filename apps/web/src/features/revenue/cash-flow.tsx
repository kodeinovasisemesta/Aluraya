"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { useDetail, useList, timeLabel } from "@/features/billing/shared";
import { settlementSourceHref } from "./finance-links";
import { formatIDR } from "./decimal";
import { Money, Panel } from "./shared";
import { supplierDocumentHref } from "./supplier-document";

const pageSize = 20;
const flowSources = new Map([
  ["cash_receipt", "Penerimaan tunai"],
  ["digital_receipt", "Pembayaran digital"],
  ["bank_receipt", "Transfer penjamin"],
  ["deposit_receipt", "Penerimaan deposit"],
  ["refund", "Pengembalian pembayaran"],
  ["deposit_refund", "Pengembalian deposit"],
  ["provider_fee", "Biaya penyedia"],
  ["supplier_payment", "Pembayaran pemasok"],
  ["payroll_payment", "Pembayaran gaji"],
  ["payer_overpayment", "Titipan lebih bayar penjamin"]
]);
const ageLabels = new Map([
  ["current", "Belum lewat jatuh tempo"],
  ["1_30", "1–30 hari"],
  ["31_60", "31–60 hari"],
  ["61_90", "61–90 hari"],
  ["over_90", "Lebih dari 90 hari"]
]);

type Period = { id: string; code: string; name: string; status: string; start_date: string; end_date: string };
type Flow = { inflow: string; outflow: string; net: string };
type Report = {
  period: Period;
  checked_at: string;
  unposted_journals: number;
  document_count: number;
  transfer_count: number;
  unclassified_count: number;
  totals: Flow & { opening: string; closing: string };
  breakdown: (Flow & { activity: string; source_type: string; document_count: number })[];
  documents: {
    accounting_date: string;
    kind: "entry" | "reversal";
    entry_id: string;
    reversal_id: string | null;
    source_kind: string;
    source_id: string;
    source_type: string;
    journal_id: string;
    account_codes: string;
    net: string;
  }[];
};
type Aging = {
  as_of: string;
  checked_at: string;
  invoice_count: number;
  supplier_count: number;
  outstanding: string;
  overdue: string;
  reserved: string;
  buckets: { bucket: string; invoice_count: number; outstanding: string; reserved: string }[];
  invoices: {
    id: string;
    reference: string;
    supplier_code: string;
    supplier_name: string;
    invoice_date: string;
    due_date: string;
    overdue_days: number;
    amount: string;
    paid: string;
    credited: string;
    reserved: string;
    outstanding: string;
  }[];
};

function Summary({ values }: { values: [string, string][] }) {
  return (
    <Grid templateColumns={{ base: "1fr", md: "repeat(3, minmax(0, 1fr))" }} gap="3" my="4">
      {values.map(([label, value]) => (
        <Box key={label} bg="#F3F5F7" p="4" borderRadius="lg" minW="0">
          <Text fontSize="xs" color="#535D65">
            {label}
          </Text>
          <Text
            fontSize="lg"
            fontWeight="semibold"
            color="brand.800"
            mt="1"
            overflowWrap="anywhere"
            fontVariantNumeric="tabular-nums"
          >
            {formatIDR(value)}
          </Text>
        </Box>
      ))}
    </Grid>
  );
}

function Pager({ count, offset, change }: { count: number; offset: number; change: (next: number) => void }) {
  if (!offset && count <= pageSize) return null;
  return (
    <HStack justify="space-between" wrap="wrap" mt="3">
      <Button variant="outline" size="xs" disabled={offset === 0} onClick={() => change(offset - pageSize)}>
        Sebelumnya
      </Button>
      <Text fontSize="xs" color="fg.muted">
        {offset >= count ? "Halaman kosong" : `${offset + 1}–${Math.min(offset + pageSize, count)} dari ${count}`}
      </Text>
      <Button
        variant="outline"
        size="xs"
        disabled={offset + pageSize >= count}
        onClick={() => change(offset + pageSize)}
      >
        Berikutnya
      </Button>
    </HStack>
  );
}

function Amount({ value }: { value: string }) {
  return (
    <Table.Cell textAlign="end" whiteSpace="nowrap">
      <Money value={value} />
    </Table.Cell>
  );
}

function Flows({ row }: { row: Flow }) {
  return (
    <>
      <Amount value={row.inflow} />
      <Amount value={row.outflow} />
      <Amount value={row.net} />
    </>
  );
}

export function CashFlow() {
  const { permissions } = useSession();
  const periods = useList<Period>("finance/periods", "&status=reportable");
  const [id, select] = useState("");
  const [offset, page] = useState(0);
  const [version, refresh] = useState(0);
  const report = useDetail<{ item: Report }>(
    `finance/cash-flow?period_id=${id}&limit=${pageSize}&offset=${offset}`,
    version,
    !!id
  );
  const data = report.data?.item;
  function changeList(next: number) {
    select("");
    page(0);
    periods.setOffset(next);
  }
  return (
    <Panel title="Arus kas buku besar">
      <HStack align="end" gap="3" wrap="wrap">
        <Field.Root maxW="440px">
          <Field.Label>Periode akuntansi</Field.Label>
          <NativeSelect.Root disabled={periods.loading}>
            <NativeSelect.Field
              value={id}
              onChange={e => {
                select(e.target.value);
                page(0);
              }}
            >
              <option value="">Pilih periode laporan</option>
              {periods.items.map(p => (
                <option key={p.id} value={p.id}>
                  {p.code} · {p.name} ({p.start_date} – {p.end_date}){p.status === "closed" ? " · Ditutup" : ""}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
        </Field.Root>
        <Button
          size="sm"
          variant="outline"
          disabled={!id || report.loading}
          onClick={() => {
            page(0);
            refresh(v => v + 1);
          }}
        >
          Perbarui laporan
        </Button>
        {periods.offset > 0 && (
          <Button size="sm" variant="ghost" onClick={() => changeList(periods.offset - pageSize)}>
            Periode lebih baru
          </Button>
        )}
        {periods.items.length === pageSize && (
          <Button size="sm" variant="ghost" onClick={() => changeList(periods.offset + pageSize)}>
            Periode lebih lama
          </Button>
        )}
      </HStack>
      <Text color="fg.muted" my="4" fontSize="sm" lineHeight="1.65">
        Laporan ini mengikuti tanggal pembukuan kas dan bank, termasuk pembalikan pada periodenya. Pembayaran khusus
        aset masuk investasi. Faktur campuran aset dan persediaan tetap masuk total kas keluar dan menunggu pemisahan
        aktivitas. Saldo awal dihitung dari jurnal terdahulu. Saldo awal administratif dan mutasi rekening koran tidak
        ikut dijumlahkan.
      </Text>
      {(periods.error || report.error) && <Notice error>{periods.error || report.error}</Notice>}
      {periods.error && (
        <Button size="sm" variant="outline" onClick={periods.reload}>
          Muat ulang periode
        </Button>
      )}
      {!periods.error && !periods.loading && !periods.items.length && (
        <Notice>
          {periods.offset ? "Tidak ada periode yang lebih lama." : "Belum ada periode yang dibuka atau ditutup."}
        </Notice>
      )}
      {report.loading && <Text role="status">Memeriksa dokumen buku besar…</Text>}
      {data && data.period.id === id && (
        <>
          <Text fontSize="sm">
            {data.period.code} · {data.document_count} dokumen arus kas · {timeLabel(data.checked_at)}
          </Text>
          {data.unposted_journals > 0 && (
            <Notice>
              {data.unposted_journals} jurnal kas atau bank hingga akhir periode belum dibukukan. Periksa antrean
              jurnal.
            </Notice>
          )}
          {data.unclassified_count > 0 && (
            <Notice>
              {data.unclassified_count} dokumen belum diklasifikasikan. Nominalnya tetap masuk perubahan kas.
            </Notice>
          )}
          {data.transfer_count > 0 && (
            <Notice>{data.transfer_count} mutasi internal bersih nol dikeluarkan dari arus masuk dan keluar.</Notice>
          )}
          <Summary
            values={[
              ["Saldo awal buku besar", data.totals.opening],
              ["Perubahan kas bersih", data.totals.net],
              ["Saldo akhir buku besar", data.totals.closing]
            ]}
          />
          <Box overflowX="auto">
            <Table.Root size="sm" aria-label="Arus kas menurut sumber">
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeader minW="180px">Sumber</Table.ColumnHeader>
                  <Table.ColumnHeader textAlign="end">Dokumen</Table.ColumnHeader>
                  <Table.ColumnHeader textAlign="end">Masuk</Table.ColumnHeader>
                  <Table.ColumnHeader textAlign="end">Keluar</Table.ColumnHeader>
                  <Table.ColumnHeader textAlign="end">Bersih</Table.ColumnHeader>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {data.breakdown.map(row => (
                  <Table.Row key={row.activity + row.source_type}>
                    <Table.Cell>
                      {flowSources.get(row.source_type) ?? row.source_type}
                      <Text fontSize="xs" color="fg.muted">
                        {row.activity === "operating"
                          ? "Operasi"
                          : row.activity === "investing"
                            ? "Investasi"
                            : "Belum diklasifikasikan"}
                      </Text>
                    </Table.Cell>
                    <Table.Cell textAlign="end">{row.document_count}</Table.Cell>
                    <Flows row={row} />
                  </Table.Row>
                ))}
                <Table.Row bg="bg.subtle" fontWeight="semibold">
                  <Table.Cell>Total periode</Table.Cell>
                  <Table.Cell textAlign="end">{data.document_count}</Table.Cell>
                  <Flows row={data.totals} />
                </Table.Row>
              </Table.Body>
            </Table.Root>
          </Box>
          <Text fontSize="xs" color="fg.muted" mt="2">
            Klasifikasi operasi mencakup penerimaan layanan, deposit, pengembalian, biaya penyedia dan pembayaran
            pemasok. Investasi dan pendanaan belum memiliki klasifikasi khusus.
          </Text>
          {!data.document_count ? (
            <Notice>Tidak ada arus masuk atau keluar yang dibukukan dalam periode ini.</Notice>
          ) : (
            <>
              <Text as="h3" mt="6" mb="2" fontSize="sm" fontWeight="semibold">
                Rincian dokumen
              </Text>
              <Box overflowX="auto">
                <Table.Root size="sm" aria-label="Dokumen arus kas">
                  <Table.Header>
                    <Table.Row>
                      <Table.ColumnHeader>Tanggal</Table.ColumnHeader>
                      <Table.ColumnHeader minW="185px">Transaksi</Table.ColumnHeader>
                      <Table.ColumnHeader>Akun</Table.ColumnHeader>
                      <Table.ColumnHeader textAlign="end">Bersih</Table.ColumnHeader>
                      <Table.ColumnHeader>Jurnal</Table.ColumnHeader>
                    </Table.Row>
                  </Table.Header>
                  <Table.Body>
                    {data.documents.map(doc => {
                      const href =
                        doc.source_kind === "settlement"
                          ? settlementSourceHref(doc.source_id, permissions, doc.journal_id)
                          : null;
                      return (
                        <Table.Row key={doc.reversal_id ?? doc.entry_id}>
                          <Table.Cell whiteSpace="nowrap">{doc.accounting_date}</Table.Cell>
                          <Table.Cell>
                            {flowSources.get(doc.source_type) ?? doc.source_type}
                            <Text fontSize="xs" color="fg.muted" overflowWrap="anywhere">
                              {doc.kind === "reversal" ? "Pembalikan" : "Entri"} · {doc.reversal_id ?? doc.entry_id}
                            </Text>
                          </Table.Cell>
                          <Table.Cell>{doc.account_codes}</Table.Cell>
                          <Amount value={doc.net} />
                          <Table.Cell>
                            {href ? (
                              <Button asChild size="xs" variant="outline">
                                <Link href={href} prefetch={false}>
                                  Lihat jurnal
                                </Link>
                              </Button>
                            ) : (
                              doc.journal_id
                            )}
                          </Table.Cell>
                        </Table.Row>
                      );
                    })}
                  </Table.Body>
                </Table.Root>
              </Box>
            </>
          )}
          <Pager offset={offset} count={data.document_count} change={page} />
        </>
      )}
    </Panel>
  );
}

export function SupplierAging() {
  const [filters, apply] = useState({ asOf: "", code: "", version: 0 });
  const [offset, page] = useState(0);
  const params = new URLSearchParams({ limit: String(pageSize), offset: String(offset) });
  if (filters.asOf) params.set("as_of", filters.asOf);
  if (filters.code) params.set("supplier_code", filters.code);
  const report = useDetail<{ item: Aging }>(`finance/supplier-aging?${params}`, filters.version);
  const data = report.data?.item;
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    page(0);
    apply({
      asOf: String(values.get("as_of") ?? ""),
      code: String(values.get("supplier_code") ?? "").trim(),
      version: filters.version + 1
    });
  }
  return (
    <Panel title="Umur utang pemasok">
      <form
        onSubmit={submit}
        onReset={() => {
          page(0);
          apply({ asOf: "", code: "", version: filters.version + 1 });
        }}
      >
        <HStack align="end" gap="3" wrap="wrap">
          <Field.Root maxW="220px">
            <Field.Label>Tanggal laporan (WIB)</Field.Label>
            <Input type="date" name="as_of" min="1900-01-01" />
          </Field.Root>
          <Field.Root maxW="240px">
            <Field.Label>Kode pemasok</Field.Label>
            <Input name="supplier_code" maxLength={64} placeholder="Semua pemasok" />
          </Field.Root>
          <Button size="sm" colorPalette="brand" type="submit" loading={report.loading}>
            Tampilkan
          </Button>
          <Button size="sm" variant="outline" type="reset">
            Hari ini · semua
          </Button>
        </HStack>
      </form>
      <Text my="4" fontSize="sm" color="fg.muted" lineHeight="1.65">
        Kosongkan tanggal untuk hari ini. Saldo memakai faktur, pembayaran dan nota kredit yang sudah disetujui sampai
        tanggal laporan. Nilai yang ditahan mencakup pembayaran dalam pemeriksaan dan retur yang menunggu nota kredit.
        Tanggal jatuh tempo dihitung sebagai hari terakhir tanpa keterlambatan.
      </Text>
      {report.error && <Notice error>{report.error}</Notice>}
      {report.loading && <Text role="status">Menghitung saldo per faktur…</Text>}
      {data && (
        <>
          <Text fontSize="sm">
            {data.as_of} · {filters.code || "Semua pemasok"} · {data.supplier_count} pemasok · {data.invoice_count}{" "}
            faktur · {timeLabel(data.checked_at)}
          </Text>
          <Summary
            values={[
              ["Sisa utang", data.outstanding],
              ["Lewat jatuh tempo", data.overdue],
              ["Ditahan", data.reserved]
            ]}
          />
          {!data.invoice_count ? (
            <Notice>Tidak ada sisa utang untuk tanggal dan pemasok ini.</Notice>
          ) : (
            <>
              <Box overflowX="auto">
                <Table.Root size="sm" aria-label="Umur utang menurut jatuh tempo">
                  <Table.Header>
                    <Table.Row>
                      <Table.ColumnHeader minW="180px">Keterlambatan</Table.ColumnHeader>
                      <Table.ColumnHeader textAlign="end">Faktur</Table.ColumnHeader>
                      <Table.ColumnHeader textAlign="end">Ditahan</Table.ColumnHeader>
                      <Table.ColumnHeader textAlign="end">Sisa</Table.ColumnHeader>
                    </Table.Row>
                  </Table.Header>
                  <Table.Body>
                    {data.buckets.map(row => (
                      <Table.Row key={row.bucket}>
                        <Table.Cell>{ageLabels.get(row.bucket) ?? row.bucket}</Table.Cell>
                        <Table.Cell textAlign="end">{row.invoice_count}</Table.Cell>
                        <Amount value={row.reserved} />
                        <Amount value={row.outstanding} />
                      </Table.Row>
                    ))}
                  </Table.Body>
                </Table.Root>
              </Box>
              <Text as="h3" mt="6" mb="2" fontSize="sm" fontWeight="semibold">
                Faktur dengan sisa utang
              </Text>
              <Box overflowX="auto">
                <Table.Root size="sm" aria-label="Faktur pemasok yang belum lunas">
                  <Table.Header>
                    <Table.Row>
                      <Table.ColumnHeader minW="170px">Pemasok</Table.ColumnHeader>
                      <Table.ColumnHeader>Faktur</Table.ColumnHeader>
                      <Table.ColumnHeader minW="130px">Jatuh tempo</Table.ColumnHeader>
                      {["Nilai faktur", "Dibayar", "Nota kredit", "Ditahan", "Sisa"].map(label => (
                        <Table.ColumnHeader key={label} textAlign="end">
                          {label}
                        </Table.ColumnHeader>
                      ))}
                    </Table.Row>
                  </Table.Header>
                  <Table.Body>
                    {data.invoices.map(row => (
                      <Table.Row key={row.id}>
                        <Table.Cell>
                          {row.supplier_name}
                          <Text fontSize="xs" color="fg.muted">
                            {row.supplier_code}
                          </Text>
                        </Table.Cell>
                        <Table.Cell>
                          <Link
                            href={supplierDocumentHref(row.reference)}
                            prefetch={false}
                            style={{ textDecoration: "underline" }}
                          >
                            {row.reference}
                          </Link>
                          <Text fontSize="xs" color="fg.muted" whiteSpace="nowrap">
                            {row.invoice_date}
                          </Text>
                        </Table.Cell>
                        <Table.Cell>
                          {row.due_date}
                          {row.overdue_days > 0 && (
                            <Text fontSize="xs" color="#984119">
                              Terlambat {row.overdue_days} hari
                            </Text>
                          )}
                        </Table.Cell>
                        <Amount value={row.amount} />
                        <Amount value={row.paid} />
                        <Amount value={row.credited} />
                        <Amount value={row.reserved} />
                        <Amount value={row.outstanding} />
                      </Table.Row>
                    ))}
                  </Table.Body>
                </Table.Root>
              </Box>
              <Text fontSize="xs" mt="2" color="fg.muted">
                Pilih nomor faktur untuk mencari dokumen terkini di Utang pemasok. Cocokkan juga kode pemasok dan
                tanggal.
              </Text>
            </>
          )}
          <Pager offset={offset} count={data.invoice_count} change={page} />
        </>
      )}
    </Panel>
  );
}
