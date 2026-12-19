"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { Box, Button, Flex, HStack, Text } from "@chakra-ui/react";
import { Check, CircleAlert, Clock3, Minus, ReceiptText } from "lucide-react";
import { useSession } from "@/components/platform/shell";
import { diagnosticHref } from "@/features/diagnostics/navigation";
import { formatIDR } from "@/features/revenue/decimal";
import { settlementInvoiceHref, settlementReceiptHref } from "@/features/revenue/finance-links";
import { canDiagnostics } from "@/lib/diagnostic-access";
import { billingIndicator, careItemsIndicator, careItemsSummary, ledgerIndicator, orderIndicator, paymentIndicator, sourceHref,
  type Indicator, type JournalSource, type JourneyBilling, type JourneyCareItems, type JourneyFinance, type JourneyOrder } from "./journey";
import { canPrepareDemo } from "./daily-demo";
import { stageLabels } from "./queue-actions";
import { clinicalState, isEpisode } from "./visit-kind";
import { shortID, statusLabels, timeLabel } from "./shared";
import type { QueueTicket } from "./types";
import type { VisitOverview } from "./visit-overview";

const tones = {
  done: { icon: Check, bg: "brand.50", color: "brand.700" },
  waiting: { icon: Clock3, bg: "#fff5de", color: "#80531b" },
  attention: { icon: CircleAlert, bg: "#feeee4", color: "#933d18" },
  idle: { icon: Minus, bg: "#F1F2F4", color: "#55645e" },
};

function Step({ title, state, action, children }: {
  title: string; state: Indicator; action?: ReactNode; children?: ReactNode;
}) {
  const { icon: Icon, bg, color } = tones[state.tone];
  return <Box as="li" position="relative" pl="10" py="3" borderTop="1px solid #EAEEF0" overflowWrap="anywhere">
    <Flex aria-hidden position="absolute" left="0" top="3" boxSize="7" align="center" justify="center"
      borderRadius="full" color={color} bg={bg} outline="4px solid white"><Icon size={15} strokeWidth={2.5} /></Flex>
    <Flex align="center" justify="space-between" wrap="wrap" gap="2">
      <HStack gap="2" wrap="wrap">
        <Text as="h3" fontSize="sm" fontWeight="600">{title}</Text>
        <Text fontSize="xs" fontWeight="500" borderRadius="md" px="2" py="1" bg={bg} color={color}>{state.label}</Text>
      </HStack>
      {action}
    </Flex>
    {children && <Box fontSize="xs" color="fg.muted" mt="1" lineHeight="1.7">{children}</Box>}
  </Box>;
}

function Open({ href, children }: { href: string; children: ReactNode }) {
  return <Button size="xs" variant="outline" colorPalette="brand" asChild>
    <Link prefetch={false} href={href}>{children}</Link>
  </Button>;
}

function QueueStep({ tickets }: { tickets: QueueTicket[] }) {
  const active = tickets.find(ticket => !["finished", "cancelled"].includes(ticket.status));
  const done = ["registration", "clinic", "doctor"].every(stage => tickets.some(t => t.stage === stage && t.status === "finished"));
  const state: Indicator = active ? { tone: "waiting", label: `${stageLabels[active.stage]} · ${statusLabels[active.status] ?? active.status}` }
    : done ? { tone: "done", label: "Selesai" } : { tone: "attention", label: "Tinjau antrean" };
  return <Step title="Antrean" state={state} action={<Button size="xs" variant="outline" colorPalette="brand" asChild>
    <a href="#judul-antrean-kunjungan">Lihat antrean</a>
  </Button>} />;
}

function documentState(status: string): Indicator {
  if (status === "void" || status === "voided") return { tone: "idle", label: "Dibatalkan" };
  if (status === "empty") return { tone: "idle", label: "Belum ada" };
  if (status === "final" || status === "finalized") return { tone: "done", label: "Final" };
  return { tone: "waiting", label: status === "draft" ? "Draf" : (statusLabels[status] ?? status) };
}

const orderNames = { procedure: "Tindakan & konsultasi", lab: "Laboratorium", radiology: "Radiologi", pharmacy: "Farmasi" };

function OrderStep({ order }: { order: JourneyOrder }) {
  const { permissions } = useSession();
  const { kind, total, completed, cancelled } = order;
  const href = (kind === "lab" || kind === "radiology") && canDiagnostics(permissions, "read", kind)
    ? diagnosticHref(kind, completed === total - cancelled ? "cases" : "worklist")
    : kind === "pharmacy" && permissions.includes("pharmacy.dispensing.read") ? "/dispensing" : null;
  return <Step title={orderNames[kind]} state={orderIndicator(order)} action={
    href && total > cancelled + order.draft && <Open href={href}>Buka {orderNames[kind].toLowerCase()}</Open>
  }>
    {total > 0 && <Text>{completed} selesai dari {total} permintaan{cancelled > 0 && ` · ${cancelled} dibatalkan`}</Text>}
  </Step>;
}

// Nurse-recorded procedures and consumables (G6a, G6b). Prices stay in billing;
// this step only says whether each item already became a charge.
function CareItemsStep({ items, visitID, nurse }: { items: JourneyCareItems; visitID: string; nurse: boolean }) {
  const { permissions } = useSession();
  const pricing = permissions.includes("billing.procedure.charge");
  return <Step title="Tindakan & BHP perawat" state={careItemsIndicator(items)} action={
    nurse ? <Open href={`/care/encounters/${visitID}`}>Buka tindakan & BHP</Open>
      : pricing && items.unpriced > 0 && <Open href="/billing?tab=pending-procedures">Lengkapi biaya</Open>
  }>
    <Text>{careItemsSummary(items)}</Text>
    {items.items.length > 0 && <Box as="ul" listStyleType="none" mt="2">
      {items.items.map((item, index) => <Flex as="li" key={index} justify="space-between" wrap="wrap" gap="2" py="1" borderTopWidth={index ? "1px" : 0}>
        <Text color="fg">{item.kind === "consumable" ? "BHP" : "Tindakan"} · {item.name} · {item.quantity}{item.unit && ` ${item.unit}`}</Text>
        <HStack gap="2">
          {!item.priced && <Text color="#933d18" fontWeight="500">Tanpa tarif</Text>}
          <Text fontVariantNumeric="tabular-nums">{timeLabel(item.occurred_at)}</Text>
        </HStack>
      </Flex>)}
    </Box>}
    {items.items.length < items.procedures + items.consumables && <Text mt="1">Menampilkan {items.items.length} catatan terbaru.</Text>}
  </Step>;
}

const paymentLabels = {
  unpaid: "Belum dibayar", partial: "Dibayar sebagian", settled: "Tidak ada sisa tagihan",
  refund_due: "Tinjau pengembalian", not_issued: "Draf", void: "Dibatalkan",
};

function FinancialSteps({ billing }: { billing: JourneyBilling }) {
  const { permissions } = useSession();
  const { invoices, charge_count, pending_procedures_count, pending_care_count, unbilled_count } = billing;
  return <>
    <Step title="Billing" state={billingIndicator(billing)} action={<Open href="/billing">Billing & kasir</Open>}>
      <Text>{charge_count} biaya layanan · {invoices.length} invoice</Text>
      {pending_procedures_count > 0 && <Text color="#933d18">{pending_procedures_count} tindakan perlu ditinjau di menu Tindakan tertunda.</Text>}
      {!!pending_care_count && <Text color="#933d18">{pending_care_count} tindakan perawat atau BHP tanpa tarif. Lengkapi di Tindakan tertunda.</Text>}
      {unbilled_count > 0 && <Text color="#933d18">{unbilled_count} biaya belum masuk invoice. Periksa Sumber & paket.</Text>}
    </Step>
    <Step title="Pembayaran" state={paymentIndicator(invoices)}>
      {invoices.map(invoice => {
        const href = settlementInvoiceHref(invoice.id, permissions);
        return <Box key={invoice.id} mt="3" bg="#F6F8F9" p="3" borderRadius="md" fontVariantNumeric="tabular-nums">
          <Flex justify="space-between" align="center" wrap="wrap" gap="2">
            <Text fontWeight="600" color="brand.800">{invoice.number} · {formatIDR(invoice.net_amount)} · {paymentLabels[invoice.payment_status]}</Text>
            {href && <Open href={href + "?from=visit"}>Buka invoice</Open>}
          </Flex>
          {invoice.status === "issued" && <Text mt="1">Sisa pasien {formatIDR(invoice.patient_due)} · Sisa penjamin {formatIDR(invoice.payer_due)}</Text>}
          {invoice.receipts.map(receipt => {
            const receiptHref = settlementReceiptHref(receipt.id, permissions);
            return <HStack key={receipt.id} wrap="wrap" mt="2">
              {receiptHref && <a href={receiptHref} target="_blank" rel="noopener noreferrer">
                <HStack gap="1" color="brand.700"><ReceiptText size={14} aria-hidden /><u>Kuitansi {receipt.number}</u></HStack>
              </a>}
              <Text>{receipt.party === "payer" ? "Penjamin" : "Pasien"} · {receipt.method === "cash" ? "Tunai" : receipt.method === "digital" ? "Digital" : "Bank"} · {formatIDR(receipt.amount)}</Text>
            </HStack>;
          })}
        </Box>;
      })}
    </Step>
  </>;
}

const journalLabels = {
  none: "Belum ada jurnal", draft: "Draf", submitted: "Menunggu pemeriksa", approved: "Siap dibukukan",
  withdraw_pending: "Penarikan diajukan", posted: "Dibukukan", reversed: "Dibalik",
};

function SourceRow({ row }: { row: JournalSource }) {
  const { permissions } = useSession();
  const href = sourceHref(row, permissions);
  const status = row.reversal_id ? "reversed" : row.status;
  const action = row.journal_id ? "Buka jurnal" : permissions.includes("finance.write") ? "Siapkan jurnal" : "Lihat sumber";
  return <Flex align="center" justify="space-between" wrap="wrap" gap="2" py="2" borderTopWidth="1px">
    <Box>
      <Text color="brand.800" fontWeight="600">
        {row.source_kind === "intent" ? "Biaya" : "Penyelesaian"} {shortID(row.source_id)} · {journalLabels[status]}
      </Text>
      {row.entry_id && <Text>Entri {shortID(row.entry_id)}{row.reversal_id && ` · Pembalikan ${shortID(row.reversal_id)}`}</Text>}
      {row.total_dr && row.total_cr && <Text fontVariantNumeric="tabular-nums">Debit {formatIDR(row.total_dr)} · Kredit {formatIDR(row.total_cr)}</Text>}
    </Box>
    {href && <Open href={href}>{action}</Open>}
  </Flex>;
}

function LedgerSteps({ finance }: { finance: JourneyFinance }) {
  const { sources, cash_linked, cash_total } = finance;
  return <>
    <Step title="Kas & bank" state={!cash_total ? { tone: "idle", label: "Belum ada penerimaan langsung" }
      : { tone: cash_total === cash_linked ? "done" : "attention", label: `${cash_linked} dari ${cash_total} penerimaan tertaut` }}
      action={<Open href="/revenue/cash-bank">Buka kas & bank</Open>} />
    <Step title="Pembukuan" state={ledgerIndicator(sources)} action={<Open href="/revenue/accounting">Buka akuntansi</Open>}>
      {sources.length > 0 && <Box mt="3">{sources.map(source => <SourceRow key={source.source_kind + source.source_id} row={source} />)}</Box>}
    </Step>
  </>;
}

export function PatientJourney({ visit, queue }: { visit: VisitOverview; queue?: QueueTicket[] }) {
  const session = useSession();
  const { permissions } = session;
  const { care, clinical, emr, journey, invoice } = visit;
  const billing = permissions.includes("billing.read") && journey?.billing;
  const finance = permissions.includes("finance.read") && journey?.finance;
  const cancelled = visit.administrative.status === "cancelled";
  return <Box as="section" aria-labelledby="judul-perjalanan" bg="white" borderWidth="1px" borderColor="#DAE1E7"
    borderRadius="xl" p={{ base: "4", md: "6" }} mb="5">
    <Text as="h2" id="judul-perjalanan" fontSize="lg" fontWeight="600">Perjalanan pasien</Text>
    <Text fontSize="sm" color="fg.muted" mt="1" mb="4">Tahap yang tampil mengikuti akses Anda. Gunakan Muat ulang rincian untuk melihat perubahan dari unit lain.</Text>
    <Box as="ol" listStyleType="none" position="relative" _before={{ content: '""', position: "absolute", left: "14px", top: "5", bottom: "5", borderLeft: "1px solid #DAE1E7" }}>
      <Step title="Pendaftaran" state={cancelled ? { tone: "attention", label: "Dibatalkan" } : { tone: "done", label: isEpisode(visit.kind) ? "Terdaftar" : "Sudah check-in" }}>
        {timeLabel(visit.registered_at)}
      </Step>
      {queue && <QueueStep tickets={queue.filter(ticket => ticket.encounter_id === visit.id)} />}
      {!cancelled && !care && !emr && canPrepareDemo(session) &&
        <Step title="Asesmen dan pemeriksaan" state={{ tone: "idle", label: "Akses klinis" }}>
          Gunakan akun perawat yang bertugas untuk melihat asesmen dan akun dokter penanggung jawab untuk melihat SOAP dan tindakan.
        </Step>}
      {care && <Step title="Catatan keperawatan terakhir" state={documentState(care.status)}
        action={<Open href={`/care/encounters/${visit.id}`}>Buka asuhan keperawatan</Open>}>
        {care.updated_at && timeLabel(care.updated_at)}
      </Step>}
      {emr && <Step title="Dokumen RME terakhir" state={documentState(emr.status)}
        action={<Open href={`/emr/encounters/${visit.id}`}>Buka RME dokter</Open>}>
        {emr.updated_at && timeLabel(emr.updated_at)}
      </Step>}
      {journey?.orders?.map(row => <OrderStep key={row.kind} order={row} />)}
      {journey?.care_items && <CareItemsStep items={journey.care_items} visitID={visit.id} nurse={!!care} />}
      {clinical && <Step title={isEpisode(visit.kind) ? "Hasil akhir klinis" : "Status klinis"} state={clinicalState(visit.kind, clinical.status)}
        action={<Open href={`/emr/encounters/${visit.id}`}>{isEpisode(visit.kind) ? "Buka RME" : "Tinjau kunjungan"}</Open>}>
        {clinical.updated_at && timeLabel(clinical.updated_at)}
      </Step>}
      {billing ? <FinancialSteps billing={billing} /> : invoice && permissions.includes("billing.read") &&
        <Step title="Invoice terakhir diperbarui" state={invoice.status === "issued" ? { tone: "done", label: "Terbit" } : documentState(invoice.status)}
          action={invoice.id && <Open href={`/billing/invoices/${invoice.id}?from=visit`}>Buka invoice</Open>}>
          {invoice.updated_at && timeLabel(invoice.updated_at)}
        </Step>}
      {finance && <LedgerSteps finance={finance} />}
    </Box>
  </Box>;
}
