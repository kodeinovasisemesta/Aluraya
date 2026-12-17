"use client";
import { useState } from "react";
import { Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { ModuleLinks, WorkspaceState } from "./shared";
import { InvoiceList, PackageGroups, Sources } from "./sources";
import { Deposits, Payments, Shifts } from "./cashier";
import { Adjustments, Reconciliation, Refunds } from "./oversight";
import { FinanceSettings } from "./finance";
import { PendingProcedures } from "./pending-procedures";
import { PharmacyReturns } from "./pharmacy-returns";
import { InvoiceOfficerSources } from "./invoice-officer-sources";
type BillingEntry = { initialTab: "sources" | "pending-procedures" | "invoices" };

function Workspace({ initialTab }: BillingEntry) {
  const session = useSession();
  const allowed = initialTab === "sources"
    ? session.permissions.includes("billing.write") || session.permissions.includes("billing.invoice.write")
    : initialTab === "pending-procedures" && session.permissions.includes("billing.procedure.charge");
   const readonlyViewer = ["billing_viewer", "billing_return_maker", "billing_return_reviewer", "billing_cashier", "billing_shift_reviewer", "billing_invoice_officer", "billing_invoice_void_reviewer"].includes(session.user.role); const [tab, setTab] = useState<string>(allowed ? initialTab : "invoices"); return <WorkspaceState>{state => <><PageIntro eyebrow="REVENUE / BILLING DAN KASIR" title="Dari layanan yang tercatat menuju tagihan dan uang yang terlacak." description="Susun invoice dari charge aktual, pisahkan kewajiban pasien dan penjamin, lalu catat penerimaan, kredit serta pengembalian dengan sumber dan reviewer yang jelas." /><ModuleLinks /><HStack as="nav" aria-label="Modul billing dan kasir" gap="3" flexWrap="wrap" mb="6">{[["sources", "Sumber & paket"], ["pending-procedures", "Tindakan tertunda"], ["invoices", "Invoice & piutang"], ["packages", "Review paket"], ["shifts", "Shift kas"], ["payments", "Pembayaran"], ["deposits", "Deposit"], ["returns", "Retur farmasi"], ["adjustments", "Review koreksi"], ["refunds", "Refund"], ["reconciliation", "Rekonsiliasi"], ["finance", "Finance"]].filter(([value]) => {
    if (value === "pending-procedures") return session.permissions.includes("billing.procedure.charge");
    if (value === "finance") return session.permissions.includes("finance.read");
    return !readonlyViewer || (session.user.role === "billing_invoice_officer" ? ["sources", "invoices"].includes(value) : session.user.role === "billing_invoice_void_reviewer" ? ["invoices", "adjustments"].includes(value) : ["billing_cashier", "billing_shift_reviewer"].includes(session.user.role) ? ["invoices", "shifts", "payments"].includes(value) : ["invoices", "returns", "adjustments"].includes(value));
  }).map(([value, label]) => <Button key={value} size="sm" colorPalette="brand" variant={tab === value ? "solid" : "outline"} disabled={state.busy} onClick={() => { if (state.canLeave()) { state.clearDirty(); setTab(value); } }}>{label}</Button>)}</HStack>{tab === "sources" && (session.user.role === "billing_invoice_officer" ? <InvoiceOfficerSources /> : <Sources />)}{tab === "pending-procedures" && <PendingProcedures />}{tab === "invoices" && <InvoiceList />}{tab === "packages" && <PackageGroups />}{tab === "shifts" && <Shifts />}{tab === "payments" && <Payments />}{tab === "deposits" && <Deposits />}{tab === "returns" && <PharmacyReturns onReview={() => { if (state.canLeave()) { state.clearDirty(); setTab("adjustments"); } }} />}{tab === "adjustments" && <Adjustments />}{tab === "refunds" && <Refunds />}{tab === "reconciliation" && <Reconciliation />}{tab === "finance" && <FinanceSettings />}<Text fontSize="11px" color="fg.muted" lineHeight="1.8" mt="6">Nominal ditampilkan dalam rupiah. Setiap penerimaan, aplikasi deposit, kredit dan refund memiliki jejak terpisah. Provider digital harus terkonfigurasi dan memberi bukti sah; pending/unknown tetap direkonsiliasi. Koreksi dan refund menjaga sumber receipt, sedangkan status pulang klinis dimiliki layanan.</Text></>}</WorkspaceState>; }
export function BillingWorkspace(props: BillingEntry) { return useSession().permissions.includes("billing.read") ? <Workspace {...props} /> : <Notice>Akses billing dan kasir belum diberikan untuk akun ini.</Notice>; }
