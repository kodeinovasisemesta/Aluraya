"use client";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { tariffReferences } from "@/features/revenue/base-tariff";
import { apiRequest } from "@/lib/api/client";
import { Policies } from "./policies";
import { PaymentBadge, StageTabs } from "@/features/platform/stage-tabs";
import { pharmacyStages, stageFilter } from "@/features/platform/stage-tabs-rules";
import {
  Confirmation,
  Datum,
  Details,
  DispensingActivity,
  DispensingDirty,
  Feedback,
  FormButtons,
  fv,
  type ListResult,
  messageOf,
  Panel,
  Pagination,
  remaining,
  Select,
  shortID,
  Status,
  timeLabel,
  useList,
  useMutation,
  useUnsaved
} from "./shared";
import {
  emptyReferences,
  orderContext,
  type Case,
  type Order,
  type Policy,
  type Reference,
  type References
} from "./types";

export function useReferences(revision = 0, enabled = true) {
  const [refs, setRefs] = useState<References>(emptyReferences),
    [loaded, setLoaded] = useState(-1),
    [error, setError] = useState("");
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController(),
      kinds = Object.keys(emptyReferences) as (keyof References)[];
    Promise.all(
      kinds.map(async kind => {
        const result = await apiRequest<ListResult<Reference>>(
          `pharmacy/dispensing/references?kind=${kind}&limit=100&offset=0`,
          { signal: controller.signal }
        );
        return [kind, kind === "tariff" ? tariffReferences(result) : (result.items ?? [])] as const;
      })
    )
      .then(rows => {
        if (!controller.signal.aborted) {
          setRefs(Object.fromEntries(rows) as References);
          setLoaded(revision);
          setError("");
        }
      })
      .catch(error => {
        if (!controller.signal.aborted) {
          setRefs(emptyReferences);
          setLoaded(revision);
          setError(messageOf(error));
        }
      });
    return () => controller.abort();
  }, [revision, enabled]);
  return {
    refs: enabled && loaded === revision ? refs : emptyReferences,
    loading: enabled && loaded !== revision,
    error: enabled ? error : ""
  };
}
function OrderSummary({ row }: { row: Order }) {
  return (
    <>
      <Details>
        <Datum
          label="Pasien / MRN"
          value={`${row.patient_snapshot?.canonical?.name ?? "Identitas belum tersedia"} · ${row.patient_snapshot?.canonical?.mrn ?? "—"}`}
        />
        <Datum
          label="Obat / jumlah resep"
          value={`${row.source_snapshot?.name ?? row.code} · ${row.quantity} ${row.prescription?.quantity_unit ?? ""}`}
        />
        <Datum
          label="Dosis / rute / frekuensi"
          value={`${row.prescription?.dose ?? "—"} ${row.prescription?.dose_unit ?? ""} · ${row.prescription?.route ?? "—"} · ${row.prescription?.frequency ?? "—"}`}
        />
        <Datum label="Durasi" value={row.prescription?.duration} />
        <Datum label="Kunjungan / versi" value={`${shortID(row.encounter_id)} · v${row.encounter_version}`} />
        <Datum label="Waktu resep" value={timeLabel(row.requested_at)} />
      </Details>
      {row.instructions && (
        <Text fontSize="12px" whiteSpace="pre-wrap" mb="4">
          {row.instructions}
        </Text>
      )}
    </>
  );
}
function Worklist() {
  const session = useSession(),
    router = useRouter(),
    list = useList<Order>("worklist"),
    policies = useList<Policy>("policies", "", 100),
    [selected, setSelected] = useState<Order | null>(null),
    command = useMutation(() => list.reload());
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    try {
      const data = new FormData(event.currentTarget);
      const result = await command.run<{ item: Case }>(
        "cases",
        { ...orderContext(selected), order_id: selected.id, policy_id: fv(data, "policy_id") },
        "Resep diterima untuk telaah farmasi."
      );
      if (result) {
        setSelected(null);
        router.push(`/dispensing/cases/${result.item.id}`);
      }
    } catch (error) {
      command.setError(messageOf(error));
    }
  }
  return (
    <>
      <Feedback error={command.error} message={command.message} />
      <Panel title="Resep menunggu telaah">
        <Button size="sm" variant="outline" onClick={list.reload} disabled={command.busy || !!selected}>
          Muat ulang worklist resep
        </Button>
        <Feedback error={list.error || policies.error} />
        {list.loading ? (
          <Text mt="4">Memuat resep…</Text>
        ) : !list.items.length ? (
          <Text mt="5" fontSize="12px" color="fg.muted">
            Belum ada resep menunggu pada halaman ini. Resep harus diajukan dokter melalui RME.
          </Text>
        ) : (
          list.items.map(row => (
            <Box key={row.id} borderTop="1px solid #DBE1E6" py="5" mt="4">
              <HStack justify="space-between" flexWrap="wrap">
                <Text fontWeight="600">
                  {row.code} · {row.source_snapshot?.name}
                </Text>
                <HStack gap="2">
                  <PaymentBadge value={row.payment_status} />
                  <Status value={row.source_snapshot?.control_class ?? "regular"} />
                </HStack>
              </HStack>
              <OrderSummary row={row} />
              <Button
                size="sm"
                colorPalette="brand"
                disabled={
                  !session.permissions.includes("pharmacy.dispensing.write") ||
                  command.busy ||
                  !!selected ||
                  !row.patient_snapshot?.canonical
                }
                onClick={() => {
                  command.clear();
                  setSelected(row);
                }}
              >
                Terima resep untuk telaah
              </Button>
            </Box>
          ))
        )}
        <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />
      </Panel>
      {selected && (
        <Panel title="Verifikasi penerimaan resep">
          <OrderSummary row={selected} />
          <form onSubmit={save}>
            <fieldset disabled={command.busy || policies.loading} style={{ border: 0, padding: 0, minWidth: 0 }}>
              <Select
                name="policy_id"
                label="Kebijakan farmasi aktif"
                options={policies.items
                  .filter(row => row.status === "active")
                  .map(row => ({ value: row.id, label: `${row.code} · ${row.name}` }))}
              />
              <Confirmation>
                Saya telah mencocokkan pasien/MRN, kunjungan dan resep ini. Penerimaan hanya membuka telaah; obat belum
                disiapkan, diserahkan atau diberikan kepada pasien.
              </Confirmation>
              <FormButtons busy={command.busy} label="Konfirmasi penerimaan resep" cancel={() => setSelected(null)} />
            </fieldset>
          </form>
        </Panel>
      )}
    </>
  );
}
function Cases() {
  const [stage, setStage] = useState("all"),
    [revision, setRevision] = useState(0),
    list = useList<Case>("cases", stageFilter(stage));
  return (
    <Panel title="Kasus pelayanan farmasi">
      <StageTabs
        label="Tahap pelayanan farmasi"
        countsPath="pharmacy/dispensing/case-counts"
        tabs={pharmacyStages}
        value={stage}
        onChange={key => {
          list.setOffset(0);
          setStage(key);
        }}
        revision={revision}
      />
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          list.reload();
          setRevision(v => v + 1);
        }}
      >
        Muat ulang kasus farmasi
      </Button>
      <Feedback error={list.error} />
      {list.loading ? (
        <Text mt="4">Memuat kasus…</Text>
      ) : !list.items.length ? (
        <Text mt="4" fontSize="12px" color="fg.muted">
          Belum ada kasus pada halaman ini.
        </Text>
      ) : (
        list.items.map(row => (
          <Box key={row.id} borderTop="1px solid #DBE1E6" py="5" mt="4">
            <HStack justify="space-between" flexWrap="wrap">
              <Box>
                <Text fontWeight="600">
                  {row.patient_snapshot?.canonical?.name} · {row.patient_snapshot?.canonical?.mrn}
                </Text>
                <Text fontSize="12px">{row.effective_plan?.code ?? row.order_snapshot?.code}</Text>
              </Box>
              <HStack gap="2">
                <PaymentBadge value={row.payment_status} />
                <Status value={row.status} />
              </HStack>
            </HStack>
            <Details>
              <Datum label="Jumlah disetujui" value={row.ordered_quantity} />
              <Datum label="Diserahkan kumulatif" value={row.committed_quantity} />
              <Datum label="Sisa otorisasi" value={remaining(row.ordered_quantity, row.committed_quantity)} />
              <Datum
                label="Retur terpisah"
                value={row.effective_plan?.components?.length ? "Tercatat per bahan / line" : row.returned_quantity}
              />
            </Details>
            <Button asChild size="sm" variant="outline">
              <Link href={`/dispensing/cases/${row.id}`}>Buka pelayanan farmasi</Link>
            </Button>
          </Box>
        ))
      )}
      <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />
    </Panel>
  );
}
type DispensingEntry = { initialTab: "worklist" | "cases" };
function Workspace({ initialTab }: DispensingEntry) {
  const [tab, setTab] = useState<string>(initialTab),
    [dirty, setDirty] = useState(false),
    [busy, setBusy] = useState(false),
    [revision, setRevision] = useState(0),
    refs = useReferences(revision),
    changed = () => {
      setDirty(false);
      setRevision(v => v + 1);
    };
  useUnsaved(dirty);
  function switchTab(next: string) {
    if (busy || next === tab) return;
    if (dirty && !window.confirm("Ada isian farmasi yang belum disimpan. Pindah tab dan abaikan isian ini?")) return;
    setDirty(false);
    setTab(next);
  }
  return (
    <DispensingActivity.Provider value={setBusy}>
      <DispensingDirty.Provider value={setDirty}>
        <PageIntro
          eyebrow="PHARMACY / PELAYANAN FARMASI"
          title="Dari resep yang ditelaah hingga serah obat yang terlacak."
          description="Telaah, klarifikasi, persiapan, batch dan bukti penyerahan mengikuti resep serta kewenangan petugas. Penyerahan obat tetap dibedakan dari pemberian obat kepada pasien."
          action={
            <Button variant="outline" size="sm" disabled={busy || dirty} onClick={changed}>
              Muat ulang referensi
            </Button>
          }
        />
        <HStack as="nav" aria-label="Modul pelayanan farmasi" gap="3" flexWrap="wrap" mb="6">
          {[
            ["worklist", "Resep menunggu"],
            ["cases", "Pelayanan farmasi"],
            ["policies", "Kebijakan farmasi"]
          ].map(([value, label]) => (
            <Button
              key={value}
              size="sm"
              colorPalette="brand"
              variant={tab === value ? "solid" : "outline"}
              disabled={busy}
              onClick={() => switchTab(value)}
            >
              {label}
            </Button>
          ))}
        </HStack>
        {refs.error && <Notice error>{refs.error}</Notice>}
        <Box
          onChangeCapture={event => {
            if (event.target instanceof HTMLElement && event.target.closest("form")) setDirty(true);
          }}
        >
          {tab === "worklist" && <Worklist />}
          {tab === "cases" && <Cases />}
          {tab === "policies" && <Policies refs={refs.refs} loading={refs.loading} changed={changed} />}
        </Box>
        <Text fontSize="11px" color="fg.muted" mt="6" lineHeight="1.8">
          Pilihan referensi memuat maksimal 100 entri. Tidak ada rekomendasi dosis atau interaksi otomatis. Retur tidak
          membuka ulang otorisasi resep dan tidak menghasilkan refund otomatis; dispensing belum merupakan eMAR.
        </Text>
      </DispensingDirty.Provider>
    </DispensingActivity.Provider>
  );
}
export function DispensingWorkspace({ initialTab }: DispensingEntry) {
  const session = useSession();
  return session.permissions.includes("pharmacy.dispensing.read") ? (
    <Workspace key={initialTab} initialTab={initialTab} />
  ) : (
    <Notice>
      Ruang teknis farmasi belum diberikan untuk akun ini. Dokter pengorder membuka klarifikasi dari kasus resep yang
      terkait melalui RME sesuai hubungan pelayanan.
    </Notice>
  );
}
