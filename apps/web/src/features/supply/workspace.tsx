"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Batches } from "./batches";
import { ReorderWorkspace } from "./reorder-workspace";
import { WarehouseWorkspace } from "./warehouse-workspace";
import { stockAccess, type WarehouseKind } from "./warehouse";
import { equipmentAccess } from "./equipment";
import { EquipmentWorkspace } from "./equipment-workspace";
import { Ledger } from "./ledger";
import { Masters } from "./masters";
import { Planning } from "./planning";
import { Procurement } from "./procurement";
import { PurchasePrices } from "./purchase-prices";
import { orderID, procurementAccess } from "./purchase";
import { Reservations } from "./reservations";
import { Balances, StockTransactions, type StockAction } from "./stock";
import { emptyReferences, messageOf, shortID, SupplyActivity, SupplyDirty } from "./shared";
import type { Balance, Batch, Item, ListResult, Location, Reference, ReferenceData } from "./types";

type Tab =
  | WarehouseKind
  | "balances"
  | "equipment"
  | "planning"
  | "procurement"
  | "prices"
  | "transactions"
  | "reservations"
  | "reorder"
  | "masters"
  | "batches"
  | "ledger";
const tabs: [Tab, string][] = [
  ["balances", "Saldo stok"],
  ["reorder", "Stok minimum"],
  ["planning", "Anggaran & permintaan"],
  ["procurement", "Pengadaan"],
  ["prices", "Riwayat harga"],
  ["equipment", "Aset & IPSRS"],
  ["transactions", "Penerimaan"],
  ["transfers", "Transfer antarunit"],
  ["reservations", "Reservasi"],
  ["counts", "Stok opname"],
  ["batches", "Batch & recall"],
  ["disposals", "Pemusnahan"],
  ["masters", "Item & lokasi"],
  ["ledger", "Ledger & rekonsiliasi"]
];
const targetKeys: Partial<Record<Tab, string>> = {
  equipment: "equipment",
  planning: "request",
  procurement: "po",
  reorder: "rule",
  transfers: "transfer",
  counts: "count",
  disposals: "disposal"
};

function Workspace() {
  const params = useSearchParams();
  // Task links can open a different record while Supply is already mounted.
  return <SupplyPage key={params.toString()} params={params} />;
}

function SupplyPage({ params }: { params: ReturnType<typeof useSearchParams> }) {
  const session = useSession();
  const procurement = procurementAccess(session.permissions).read;
  const equipment = equipmentAccess(session.permissions).read;
  const opening = params.get("tab");
  const { write, reorder } = stockAccess(session.permissions);
  const visible = tabs.filter(([key]) => {
    if (key === "equipment") return equipment;
    if (key === "transactions") return write;
    if (key === "reorder") return reorder;
    if (key === "procurement" || key === "planning" || key === "prices") return procurement;
    return true;
  });
  const home = equipment && !procurement && !reorder ? "equipment" : "balances";
  const [tab, setTab] = useState<Tab>(visible.find(([key]) => key === opening)?.[0] ?? home);
  const [target, setTarget] = useState(() => orderID(params.get(targetKeys[tab] ?? "")));
  const [landing, setLanding] = useState<null | { asset: string; filter: string; batch: string }>(() => ({
    asset: orderID(params.get("asset")),
    filter: params.get("filter") ?? "",
    batch: orderID(params.get("batch"))
  }));
  const showStockRefs = !["equipment", "transfers", "counts", "disposals", "reorder", "prices"].includes(tab);
  const [refs, setRefs] = useState<ReferenceData>(emptyReferences);
  const [refsLoading, setRefsLoading] = useState(true);
  const [refsError, setRefsError] = useState("");
  const [revision, setRevision] = useState(0);
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [initial, setInitial] = useState<Balance | null>(null);
  const refresh = useCallback(() => {
    setRevision(value => value + 1);
    setDirty(false);
  }, [setDirty, setRevision]);
  useEffect(() => {
    if (!showStockRefs) return;
    const controller = new AbortController();
    const get = <T,>(resource: string) =>
      apiRequest<ListResult<T>>(`supply/${resource}${resource.includes("?") ? "&" : "?"}limit=100&offset=0`, {
        signal: controller.signal
      });
    Promise.all([
      get<Item>("items"),
      get<Location>("locations"),
      get<Batch>("batches"),
      get<Reference>("references?kind=drug"),
      get<Reference>("references?kind=warehouse")
    ])
      .then(([items, locations, batches, drugs, warehouses]) => {
        if (!controller.signal.aborted) {
          setRefs({
            items: items.items ?? [],
            locations: locations.items ?? [],
            batches: batches.items ?? [],
            drugs: drugs.items ?? [],
            warehouses: warehouses.items ?? []
          });
          setRefsLoading(false);
          setRefsError("");
        }
      })
      .catch(error => {
        if (!controller.signal.aborted) {
          setRefsLoading(false);
          setRefsError(messageOf(error));
        }
      });
    return () => {
      controller.abort();
    };
  }, [revision, showStockRefs]);
  useEffect(() => {
    if (!dirty) return;
    const unload = (event: BeforeUnloadEvent) => event.preventDefault();
    const click = (event: MouseEvent) => {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const anchor = event.target instanceof Element ? event.target.closest("a") : null;
      if (!anchor || anchor.target === "_blank" || anchor.hasAttribute("download") || anchor.href === location.href)
        return;
      if (!window.confirm("Ada isian persediaan yang belum disimpan. Tinggalkan halaman dan abaikan isian ini?")) {
        event.preventDefault();
        event.stopPropagation();
      }
    };
    window.addEventListener("beforeunload", unload);
    document.addEventListener("click", click, true);
    return () => {
      window.removeEventListener("beforeunload", unload);
      document.removeEventListener("click", click, true);
    };
  }, [dirty]);
  function switchTab(next: Tab, initialID = "") {
    if (next === tab || busy) return;
    if (dirty && !window.confirm("Ada isian persediaan yang belum disimpan. Pindah tab dan abaikan isian ini?")) return;
    setDirty(false);
    setInitial(null);
    setLanding(null);
    setTarget(initialID);
    setTab(next);
  }
  function navigate(action: StockAction, balance: Balance) {
    if (busy || !write) return;
    const targetTab: Record<StockAction, Tab> = {
      receipt: "transactions",
      transfer: "transfers",
      count: "counts",
      reservation: "reservations",
      disposal: "disposals"
    };
    setInitial(balance);
    setLanding(null);
    setTarget("");
    setTab(targetTab[action]);
    setDirty(false);
  }
  return (
    <SupplyDirty.Provider value={setDirty}>
      <SupplyActivity.Provider value={setBusy}>
        {tab === "equipment" ? (
          <PageIntro
            title="Aset & IPSRS"
            description="Pantau kelayakan alat, jadwal pemeliharaan, kalibrasi dan bukti pengujian sebelum alat digunakan kembali."
          />
        ) : (
          <PageIntro
            eyebrow="SUPPLY / PERSEDIAAN"
            title="Setiap barang, asal dan saldonya jelas."
            description="Telusuri stok fisik, reservasi, kelayakan batch dan bukti setiap mutasi barang."
            action={
              showStockRefs && (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy || dirty}
                  onClick={() => {
                    setRefsLoading(true);
                    refresh();
                  }}
                >
                  Muat ulang referensi
                </Button>
              )
            }
          />
        )}
        <HStack mb="5" gap="3" flexWrap="wrap">
          <Text fontSize="11px" color="fg.muted">
            Fasilitas {shortID(session.user.facility_id)}
          </Text>
          <Text fontSize="11px" color="fg.muted">
            {session.user.name || session.user.email}
          </Text>
          {busy && (
            <Text fontSize="11px" color="brand.700">
              Menyimpan transaksi…
            </Text>
          )}
        </HStack>
        {showStockRefs && refsError && <Notice error>{refsError}</Notice>}
        {showStockRefs && refsLoading && (
          <Text fontSize="12px" color="fg.muted" mb="4">
            Memuat referensi item, batch, lokasi dan pemilik master…
          </Text>
        )}
        <HStack as="nav" aria-label="Modul persediaan" gap="2" flexWrap="wrap" mb="6">
          {visible.map(([key, label]) => (
            <Button
              key={key}
              size="sm"
              colorPalette="brand"
              variant={tab === key ? "solid" : "outline"}
              aria-current={tab === key ? "page" : undefined}
              disabled={busy}
              onClick={() => switchTab(key)}
            >
              {label}
            </Button>
          ))}
        </HStack>
        <Box
          onChangeCapture={event => {
            const target = event.target;
            if (target instanceof HTMLElement && target.closest("form")) setDirty(true);
          }}
        >
          {equipment && tab === "equipment" && (
            <EquipmentWorkspace
              initialID={target}
              assetID={landing?.asset}
              initialFilter={landing?.filter}
              refresh={refresh}
            />
          )}
          {procurement && tab === "planning" && (
            <Planning initialRequest={target} refresh={refresh} openOrder={id => switchTab("procurement", id)} />
          )}
          {procurement && tab === "procurement" && (
            <Procurement initialOrder={target} refresh={refresh} openRequest={id => switchTab("planning", id)} />
          )}
          {procurement && tab === "prices" && <PurchasePrices openOrder={id => switchTab("procurement", id)} />}
          {tab === "balances" && <Balances refs={refs} navigate={navigate} />}
          {reorder && tab === "reorder" && (
            <ReorderWorkspace initialID={target} initialFilter={landing?.filter} refresh={refresh} />
          )}
          {write && tab === "transactions" && <StockTransactions refs={refs} initial={initial} refresh={refresh} />}
          {tab === "reservations" && (
            <Reservations refs={refs} initial={initial} initialBatch={landing?.batch} refresh={refresh} />
          )}
          {(tab === "transfers" || tab === "counts" || tab === "disposals") && (
            <WarehouseWorkspace
              key={tab}
              kind={tab}
              initial={initial}
              initialID={target}
              initialBatch={landing?.batch}
              initialFilter={landing?.filter}
              refresh={refresh}
            />
          )}
          {tab === "masters" && <Masters refs={refs} refsLoading={refsLoading} refresh={refresh} />}
          {tab === "batches" && (
            <Batches refs={refs} refsLoading={refsLoading} initialFilter={landing?.filter} refresh={refresh} />
          )}
          {tab === "ledger" && <Ledger refs={refs} initialBatch={landing?.batch} />}
        </Box>
        {showStockRefs && (
          <Text fontSize="11px" color="fg.muted" mt="6" lineHeight="1.8">
            Pilihan referensi memuat maksimal 100 entri per pemuatan. Daftar transaksi memiliki halaman tersendiri.{" "}
            {procurement
              ? "Untuk pembelian dengan PO, catat penerimaan sekali di Pengadaan."
              : "Serahkan penerimaan PO kepada petugas pengadaan."}
            {write && " Gunakan Penerimaan untuk barang di luar PO."} Finance memeriksa nilai barang atau aset sebelum
            pembukuan.
          </Text>
        )}
      </SupplyActivity.Provider>
    </SupplyDirty.Provider>
  );
}
export function SupplyWorkspace() {
  const session = useSession();
  return session.permissions.includes("supply.read") ? (
    <Suspense fallback={<Text>Memuat persediaan…</Text>}>
      <Workspace />
    </Suspense>
  ) : (
    <Notice>Akses persediaan belum diberikan untuk akun ini.</Notice>
  );
}
