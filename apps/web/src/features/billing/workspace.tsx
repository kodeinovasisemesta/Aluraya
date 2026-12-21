"use client";
import { useState } from "react";
import { Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { billingAccess, type BillingTab } from "./access";
import { ModuleLinks, WorkspaceState } from "./shared";
import { InvoiceList, PackageGroups, Sources } from "./sources";
import { Deposits, Payments, Shifts } from "./cashier";
import { Adjustments, Reconciliation, Refunds } from "./oversight";
import { FinanceSettings } from "./finance";
import { PaymentMethodsPanel } from "./payment-methods";
import { PendingProcedures } from "./pending-procedures";
import { InpatientBills } from "./inpatient-review";
import { PendingCareItems } from "./pending-care-items";
import { PharmacyReturns } from "./pharmacy-returns";
import { InvoiceOfficerSources } from "./invoice-officer-sources";
type BillingEntry = { initialTab: "sources" | "pending-procedures" | "invoices" };

function Workspace({ initialTab }: BillingEntry) {
  const session = useSession();
  const { visible, invoiceOfficer, cashierLookup } = billingAccess(session.user.role, session.permissions);
  const [selected, setTab] = useState<BillingTab>(initialTab);
  const tab = visible.some(([value]) => value === selected) ? selected : "invoices";
  return (
    <WorkspaceState>
      {state => (
        <>
          <PageIntro
            eyebrow="REVENUE / BILLING DAN KASIR"
            title="Dari layanan yang tercatat menuju tagihan dan uang yang terlacak."
            description="Susun invoice dari charge aktual, pisahkan kewajiban pasien dan penjamin, lalu catat penerimaan, kredit serta pengembalian dengan sumber dan reviewer yang jelas."
          />
          <ModuleLinks />
          <HStack as="nav" aria-label="Modul billing dan kasir" gap="3" flexWrap="wrap" mb="6">
            {visible.map(([value, label]) => (
              <Button
                key={value}
                size="sm"
                colorPalette="brand"
                variant={tab === value ? "solid" : "outline"}
                disabled={state.busy}
                onClick={() => {
                  if (state.canLeave()) {
                    state.clearDirty();
                    setTab(value);
                  }
                }}
              >
                {label}
              </Button>
            ))}
          </HStack>
          {tab === "sources" && (invoiceOfficer ? <InvoiceOfficerSources /> : <Sources />)}
          {tab === "pending-procedures" && (
            <>
              <PendingProcedures />
              <PendingCareItems />
            </>
          )}
          {tab === "invoices" && <InvoiceList cashier={cashierLookup} />}
          {tab === "inpatient" && <InpatientBills />}
          {tab === "packages" && <PackageGroups />}
          {tab === "shifts" && <Shifts />}
          {tab === "payments" && <Payments />}
          {tab === "deposits" && <Deposits />}
          {tab === "returns" && (
            <PharmacyReturns
              onReview={() => {
                if (state.canLeave()) {
                  state.clearDirty();
                  setTab("adjustments");
                }
              }}
            />
          )}
          {tab === "adjustments" && <Adjustments />}
          {tab === "refunds" && <Refunds />}
          {tab === "reconciliation" && <Reconciliation />}
          {tab === "finance" && (
            <>
              <FinanceSettings />
              <PaymentMethodsPanel />
            </>
          )}
          <Text fontSize="11px" color="fg.muted" lineHeight="1.8" mt="6">
            Nominal ditampilkan dalam rupiah. Setiap penerimaan, aplikasi deposit, kredit dan refund memiliki jejak
            terpisah. Provider digital harus terkonfigurasi dan memberi bukti sah; pending/unknown tetap direkonsiliasi.
            Koreksi dan refund menjaga sumber receipt, sedangkan status pulang klinis dimiliki layanan.
          </Text>
        </>
      )}
    </WorkspaceState>
  );
}

export function BillingWorkspace(props: BillingEntry) {
  return useSession().permissions.includes("billing.read") ? (
    <Workspace {...props} />
  ) : (
    <Notice>Akses billing dan kasir belum diberikan untuk akun ini.</Notice>
  );
}
