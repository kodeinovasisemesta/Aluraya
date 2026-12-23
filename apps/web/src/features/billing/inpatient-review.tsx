"use client";

import { useState } from "react";
import { Box, Button, HStack, NativeSelect, Table, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Feedback, Money, Panel, shortID, timeLabel, useDetail } from "./shared";
import { canMarkReviewed, categoryLabels, chargeName, groupCharges, reviewStatus } from "./inpatient-review-rules";
import type { SourceCharge } from "./types";

type InpatientBill = {
  encounter_id: string;
  original_patient_id: string;
  patient_name: string;
  mrn: string;
  registered_at: string;
  review_current: boolean;
  reviewed_at?: string;
  reviewed_total?: string;
  reviewed_count?: number;
};
type Review = {
  items: SourceCharge[];
  review: { reviewed_at: string; net_total: string; charge_count: number; note: string } | null;
  review_current: boolean;
};
type PendingVisit = {
  id: string;
  code: string;
  name: string;
  occurred_at: string;
  doctor?: { name?: string };
  version: number;
  tariffs: { id: string; name: string; price: string }[];
  problem?: string;
};

const key = () => crypto.randomUUID();

/** Daftar pasien rawat inap yang sedang dirawat dan status pemeriksaan tagihannya. */
export function InpatientBills() {
  const [revision, setRevision] = useState(0),
    [open, setOpen] = useState<InpatientBill | null>(null);
  const list = useDetail<{ items: InpatientBill[] }>("revenue/billing/inpatient-bills", revision);
  if (open)
    return (
      <InpatientReview
        bill={open}
        close={() => {
          setOpen(null);
          setRevision(v => v + 1);
        }}
      />
    );
  return (
    <Panel title="Tagihan rawat inap berjalan">
      <Text fontSize="12px" color="fg.muted" mb="4">
        Periksa biaya pasien yang masih dirawat sebelum pulang. Setelah ditandai diperiksa, kunjungan muncul di daftar
        &quot;siap ditagih&quot; pada tab Sumber; tanda gugur bila ada biaya baru.
      </Text>
      <Feedback error={list.error} />
      {list.loading && !list.data && <Text fontSize="12px">Memuat pasien rawat inap…</Text>}
      {list.data && !list.data.items.length && (
        <Text fontSize="12px">Tidak ada pasien rawat inap yang sedang dirawat.</Text>
      )}
      {list.data?.items.map(row => (
        <HStack
          key={row.encounter_id}
          justify="space-between"
          borderTopWidth="1px"
          py="3"
          flexWrap="wrap"
          gap="2"
          data-record-id={row.encounter_id}
        >
          <Box>
            <Text fontSize="sm" fontWeight="600">
              {row.patient_name || "Pasien"} · {row.mrn || "—"}
            </Text>
            <Text fontSize="12px" color="fg.muted">
              Masuk {timeLabel(row.registered_at)} · {reviewStatus(row, row.review_current)}
              {row.reviewed_total ? ` · Rp${Number(row.reviewed_total).toLocaleString("id-ID")}` : ""}
            </Text>
          </Box>
          <Button
            size="xs"
            colorPalette="brand"
            variant={row.review_current ? "outline" : "solid"}
            onClick={() => setOpen(row)}
          >
            Periksa tagihan
          </Button>
        </HStack>
      ))}
    </Panel>
  );
}

function InpatientReview({ bill, close }: { bill: InpatientBill; close: () => void }) {
  const session = useSession(),
    canCharge = session.permissions.includes("billing.procedure.charge"),
    canReview = session.permissions.includes("billing.invoice.write");
  const [revision, setRevision] = useState(0),
    [busy, setBusy] = useState(""),
    [error, setError] = useState(""),
    [message, setMessage] = useState("");
  const review = useDetail<Review>(`revenue/billing/episode-reviews?encounter_id=${bill.encounter_id}`, revision);
  const visits = useDetail<{ items: PendingVisit[] }>(
    `emr/visits/pending?encounter_id=${bill.encounter_id}`,
    revision,
    canCharge
  );
  const items = review.data?.items ?? [],
    grouped = groupCharges(items),
    pending = visits.data?.items ?? [];
  async function run(label: string, path: string, body: unknown, done: string) {
    setBusy(label);
    setError("");
    setMessage("");
    try {
      await apiRequest(path, { method: "POST", body: JSON.stringify(body) }, session.csrf_token);
      setMessage(done);
      setRevision(v => v + 1);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Permintaan gagal.");
    } finally {
      setBusy("");
    }
  }
  return (
    <Panel title={`Tagihan rawat inap · ${bill.patient_name || "Pasien"} · ${bill.mrn || "—"}`}>
      <HStack justify="space-between" flexWrap="wrap" mb="3">
        <Text fontSize="12px" color="fg.muted">
          Kunjungan {shortID(bill.encounter_id)} ·{" "}
          {reviewStatus(review.data?.review, review.data?.review_current ?? false)}
        </Text>
        <Button size="xs" variant="ghost" onClick={close}>
          Kembali ke daftar
        </Button>
      </HStack>
      <Feedback error={review.error || visits.error || error} message={message} />
      {review.loading && !review.data && <Text fontSize="12px">Memuat biaya…</Text>}
      {pending.length > 0 && (
        <Box mb="5" p="3" border="1px solid #E5C07B" borderRadius="lg" bg="#FFF8E6">
          <Text fontWeight="600" fontSize="13px" mb="2">
            Visite belum bertarif ({pending.length})
          </Text>
          {pending.map(v => (
            <PendingVisitRow
              key={v.id}
              visit={v}
              busy={busy === v.id}
              save={tariff =>
                run(
                  v.id,
                  `emr/visits/${v.id}/charge`,
                  { idempotency_key: key(), version: v.version, tariff_id: tariff },
                  "Tarif visite ditetapkan."
                )
              }
            />
          ))}
        </Box>
      )}
      {items.length === 0 && review.data && (
        <Text fontSize="12px" mb="3">
          Belum ada biaya yang menunggu invoice untuk kunjungan ini.
        </Text>
      )}
      {grouped.groups.map(group => (
        <Box key={group.category} mb="4">
          <HStack justify="space-between">
            <Text fontWeight="600" fontSize="13px">
              {categoryLabels[group.category]} ({group.items.length})
            </Text>
            <Money value={group.total} />
          </HStack>
          <Box overflowX="auto">
            <Table.Root size="sm">
              <Table.Body>
                {group.items.map(item => {
                  const c = item as SourceCharge;
                  return (
                    <Table.Row key={c.id}>
                      <Table.Cell>
                        {chargeName(c)}
                        <Text fontSize="11px" color="fg.muted">
                          {timeLabel(c.created_at)}
                        </Text>
                      </Table.Cell>
                      <Table.Cell>{Number(c.quantity)}</Table.Cell>
                      <Table.Cell
                        textAlign="end"
                        whiteSpace="nowrap"
                        css={{ "& *": { overflowWrap: "normal", wordBreak: "normal" } }}
                      >
                        <Money value={c.net_amount} />
                      </Table.Cell>
                      <Table.Cell>
                        {c.eligible === false ? (
                          <Text color="red.600" fontSize="11px">
                            {c.problem || "Belum layak"}
                          </Text>
                        ) : null}
                      </Table.Cell>
                    </Table.Row>
                  );
                })}
              </Table.Body>
            </Table.Root>
          </Box>
        </Box>
      ))}
      {items.length > 0 && (
        <HStack justify="space-between" borderTopWidth="2px" pt="3" mb="4">
          <Text fontWeight="700">Total</Text>
          <Money value={grouped.total} />
        </HStack>
      )}
      {canReview && (
        <Button
          size="sm"
          colorPalette="brand"
          loading={busy === "review"}
          disabled={!canMarkReviewed(items, pending.length) || (review.data?.review_current ?? false)}
          onClick={() =>
            run(
              "review",
              "revenue/billing/episode-reviews",
              { encounter_id: bill.encounter_id, charge_ids: items.map(c => c.id), note: "", idempotency_key: key() },
              "Tagihan ditandai sudah diperiksa. Kunjungan masuk daftar siap ditagih."
            )
          }
        >
          {review.data?.review_current ? "Sudah diperiksa" : "Tandai sudah diperiksa"}
        </Button>
      )}
      {canReview && !canMarkReviewed(items, pending.length) && items.length > 0 && (
        <Text fontSize="11px" color="fg.muted" mt="2">
          Selesaikan visite tanpa tarif dan biaya yang belum layak sebelum menandai diperiksa.
        </Text>
      )}
    </Panel>
  );
}

function PendingVisitRow({
  visit,
  busy,
  save
}: {
  visit: PendingVisit;
  busy: boolean;
  save: (tariff: string) => void;
}) {
  const [tariff, setTariff] = useState("");
  return (
    <HStack justify="space-between" flexWrap="wrap" gap="2" py="2" borderTopWidth="1px">
      <Box>
        <Text fontSize="12px" fontWeight="600">
          {visit.name} ({visit.code})
        </Text>
        <Text fontSize="11px" color="fg.muted">
          {visit.doctor?.name ?? "Dokter"} · {timeLabel(visit.occurred_at)}
          {visit.problem ? ` · ${visit.problem}` : ""}
        </Text>
      </Box>
      {visit.tariffs.length > 0 && (
        <HStack gap="2">
          <NativeSelect.Root size="xs" width="220px">
            <NativeSelect.Field
              aria-label={`Tarif ${visit.code}`}
              value={tariff}
              onChange={e => setTariff(e.target.value)}
            >
              <option value="">Pilih tarif…</option>
              {visit.tariffs.map(t => (
                <option key={t.id} value={t.id}>
                  {t.name} · Rp{Number(t.price).toLocaleString("id-ID")}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
          <Button size="xs" loading={busy} disabled={!tariff} onClick={() => save(tariff)}>
            Tetapkan
          </Button>
        </HStack>
      )}
    </HStack>
  );
}
