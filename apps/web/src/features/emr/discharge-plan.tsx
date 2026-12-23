"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { PrintDocument, usePrintRecord } from "@/components/print/print-document";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { apiRequest } from "@/lib/api/client";
import { Datum } from "@/features/billing/shared";
import { dateLabel, medicationLine, prescriptionChoices, type DischargePlan } from "./discharge-plan-rules";
import type { DocumentResult, ListResult, Order } from "./types";

/** Isian rencana pulang di editor dokumen RME. */
export function DischargePlanFields({ encounterID, initial }: { encounterID: string; initial?: DischargePlan }) {
  const [orders, setOrders] = useState<Order[]>([]),
    [error, setError] = useState("");
  useEffect(() => {
    let current = true;
    apiRequest<ListResult<Order>>(`emr/encounters/${encounterID}/orders?limit=100&offset=0`)
      .then(r => {
        if (current) setOrders(prescriptionChoices(r.items ?? []));
      })
      .catch(e => {
        if (current) setError(e instanceof Error ? e.message : "Resep belum dapat dimuat.");
      });
    return () => {
      current = false;
    };
  }, [encounterID]);
  const chosen = new Set(initial?.medications.map(m => m.order_id));
  const field = {
    width: "100%",
    padding: "8px",
    border: "1px solid #CBD5DD",
    borderRadius: "6px",
    fontSize: "13px"
  } as const;
  return (
    <Box mt="5" p="4" bg="#F5F7F9" borderRadius="lg" data-testid="discharge-plan-fields">
      <Text fontWeight="600" fontSize="13px" mb="3">
        Rencana pulang
      </Text>
      {error && <Notice error>{error}</Notice>}
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4">
        <label>
          <Text fontSize="12px" mb="1">
            Tanggal rencana pulang
          </Text>
          <input type="date" name="plan_planned_date" defaultValue={initial?.planned_date} style={field} />
        </label>
        <span />
        <label>
          <Text fontSize="12px" mb="1">
            Tanggal kontrol (opsional)
          </Text>
          <input type="date" name="plan_control_date" defaultValue={initial?.control_date} style={field} />
        </label>
        <label>
          <Text fontSize="12px" mb="1">
            Kontrol ke poli / dokter
          </Text>
          <input name="plan_control_place" maxLength={200} defaultValue={initial?.control_place} style={field} />
        </label>
      </Grid>
      <label>
        <Text fontSize="12px" mt="4" mb="1">
          Edukasi pasien dan keluarga
        </Text>
        <textarea name="plan_education" rows={4} maxLength={4000} defaultValue={initial?.education} style={field} />
      </label>
      <label>
        <Text fontSize="12px" mt="4" mb="1">
          Catatan untuk pasien (opsional)
        </Text>
        <textarea
          name="plan_patient_notes"
          rows={3}
          maxLength={4000}
          defaultValue={initial?.patient_notes}
          style={field}
        />
      </label>
      <Text fontSize="12px" mt="4" mb="2">
        Obat pulang (resep yang sudah dikirim pada kunjungan ini)
      </Text>
      {!orders.length && (
        <Text fontSize="12px" color="fg.muted">
          Belum ada resep terkirim. Buat e-resep obat pulang di tab order bila perlu.
        </Text>
      )}
      {orders.map(order => (
        <Box as="label" key={order.id} display="flex" gap="2" alignItems="start" fontSize="12px" mb="2">
          <input type="checkbox" name="plan_medication" value={order.id} defaultChecked={chosen.has(order.id)} />
          <span>
            {medicationLine({
              order_id: order.id,
              code: order.code,
              instructions: order.instructions,
              prescription: order.prescription,
              drug: order.source_snapshot
            })}
          </span>
        </Box>
      ))}
    </Box>
  );
}

/** Tampilan rencana pulang pada dokumen tersimpan. */
export function DischargePlanView({ plan }: { plan: DischargePlan }) {
  return (
    <Box bg="#ECF0F3" p="4" borderRadius="lg" mb="5">
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="3">
        <Datum label="Rencana pulang" value={dateLabel(plan.planned_date)} />
        <Datum
          label="Kontrol"
          value={plan.control_date ? `${dateLabel(plan.control_date)} · ${plan.control_place}` : "—"}
        />
        <Datum label="Edukasi" value={plan.education} />
        {plan.patient_notes && <Datum label="Catatan pasien" value={plan.patient_notes} />}
      </Grid>
      {plan.medications.length > 0 && (
        <Box mt="3">
          <Text fontSize="12px" fontWeight="600">
            Obat pulang
          </Text>
          {plan.medications.map(m => (
            <Text key={m.order_id} fontSize="12px">
              • {medicationLine(m)}
            </Text>
          ))}
        </Box>
      )}
    </Box>
  );
}

/** Lembar rencana pulang untuk pasien, dengan nomor cetak (B1). */
export function DischargePlanPrint({ documentID }: { documentID: string }) {
  const session = useSession();
  const detail = useDeskRead<DocumentResult>(`emr/documents/${documentID}`);
  const printing = usePrintRecord(`emr/documents/${documentID}/prints`, session.csrf_token);
  const doc = detail.data?.item,
    plan = doc?.content.discharge_plan;
  const patient = doc?.patient_snapshot?.canonical;
  const ready = doc?.kind === "discharge_plan" && doc.status === "final" && plan;
  return (
    <>
      <PageIntro
        title="Cetak rencana pulang"
        description="Hanya rencana pulang yang sudah final yang dapat dicetak. Setiap cetak dan cetak ulang diberi nomor."
      />
      <HStack justify="space-between" mb="4" flexWrap="wrap" gap="2">
        {doc && (
          <Button asChild size="sm" variant="outline">
            <Link href={`/emr/encounters/${doc.encounter_id}`}>Kembali ke RME</Link>
          </Button>
        )}
        <Button size="sm" onClick={() => printing.print()} loading={printing.busy} disabled={!ready}>
          {printing.receipt ? "Cetak ulang" : "Cetak rencana pulang"}
        </Button>
      </HStack>
      {detail.error && <Notice error>{detail.error}</Notice>}
      {printing.error && <Notice error>{printing.error}</Notice>}
      {detail.loading && (
        <Text role="status" fontSize="sm">
          Memuat rencana pulang…
        </Text>
      )}
      {doc && !ready && <Notice>Dokumen ini bukan rencana pulang final.</Notice>}
      {ready && plan && (
        <PrintDocument title="Rencana Pulang Pasien" receipt={printing.receipt}>
          <Grid
            templateColumns={{ base: "max-content 1fr", sm: "max-content 1fr max-content 1fr" }}
            columnGap="5"
            rowGap="1.5"
            mb="5"
            fontSize="12px"
          >
            <Text color="#44525E">Nama pasien</Text>
            <Text fontWeight="600">{patient?.name ?? "—"}</Text>
            <Text color="#44525E">No. rekam medis</Text>
            <Text fontWeight="600">{patient?.mrn ?? "—"}</Text>
            <Text color="#44525E">Rencana pulang</Text>
            <Text fontWeight="600">{dateLabel(plan.planned_date)}</Text>
            <Text color="#44525E">Kontrol</Text>
            <Text fontWeight="600">
              {plan.control_date ? `${dateLabel(plan.control_date)} · ${plan.control_place}` : "—"}
            </Text>
          </Grid>
          <Text fontSize="13px" fontWeight="700" mb="1">
            Obat yang dibawa pulang
          </Text>
          {plan.medications.length ? (
            plan.medications.map((m, i) => (
              <Text key={m.order_id} fontSize="12px">
                {i + 1}. {medicationLine(m)}
              </Text>
            ))
          ) : (
            <Text fontSize="12px">Tidak ada obat pulang.</Text>
          )}
          <Text fontSize="13px" fontWeight="700" mt="4" mb="1">
            Edukasi
          </Text>
          <Text fontSize="12px" whiteSpace="pre-wrap">
            {plan.education}
          </Text>
          {plan.patient_notes && (
            <>
              <Text fontSize="13px" fontWeight="700" mt="4" mb="1">
                Catatan
              </Text>
              <Text fontSize="12px" whiteSpace="pre-wrap">
                {plan.patient_notes}
              </Text>
            </>
          )}
          <HStack justify="end" mt="8">
            <Box textAlign="center" minW="60mm">
              <Text fontSize="11px">Dokter penanggung jawab</Text>
              <Box h="12mm" />
              <Text fontSize="12px" fontWeight="700" borderTop="1px solid black" pt="1">
                {doc?.author_snapshot?.name ?? doc?.author_snapshot?.staff_name ?? "—"}
              </Text>
            </Box>
          </HStack>
        </PrintDocument>
      )}
    </>
  );
}
