"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { apiRequest } from "@/lib/api/client";
import { PatientSummary } from "./patient";
import { BillingPatientByMRN, type BillingPatientMatch } from "./patient-by-mrn";
import {
  Confirmation,
  Datum,
  Details,
  Evidence,
  Feedback,
  FormButtons,
  fv,
  Money,
  Pagination,
  Panel,
  shortID,
  sumMoney,
  TextField,
  useList,
  useMutation,
  useWorkspaceNavigation
} from "./shared";
import { identityContext, type Invoice, type Patient, type SourceCharge } from "./types";
import { eligibleForEncounter, todayJakarta, visitKindLabels, type ReadyVisit } from "./ready-rules";

type SourceContext = { patient: Patient; encounter_id: string };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

/** Invoice officer starts from an eligible owner source, without broad MPI access. */
export function InvoiceOfficerSources() {
  const router = useRouter(),
    navigation = useWorkspaceNavigation();
  const [context, setContext] = useState<SourceContext | null>(null),
    [selected, setSelected] = useState<Record<string, SourceCharge>>({});
  const [filter, setFilter] = useState<BillingPatientMatch | null>(null),
    [filterActive, setFilterActive] = useState(false);
  const [contextBusy, setContextBusy] = useState(false),
    [contextError, setContextError] = useState("");
  const contextRequest = useRef<AbortController | null>(null),
    sequence = useRef(0);
  const sources = useList<SourceCharge>(
    "revenue/billing/worklist",
    filter ? `&patient_id=${filter.patient.id}` : "",
    !context && (!filterActive || !!filter)
  );
  const related = useList<SourceCharge>(
    "revenue/billing/worklist",
    context ? `&patient_id=${context.patient.id}&encounter_id=${context.encounter_id}` : "",
    !!context
  );
  const ready = useList<ReadyVisit>("revenue/billing/ready-to-bill", "", !context);
  const [readyBusy, setReadyBusy] = useState("");
  const command = useMutation(() => {
    sources.reload();
    related.reload();
  }, true);
  const rows = Object.values(selected);

  useEffect(
    () => () => {
      sequence.current++;
      contextRequest.current?.abort();
    },
    []
  );

  // C2: buka draft dari kunjungan selesai dengan semua charge layak terpilih.
  async function draftFromVisit(visit: ReadyVisit) {
    if (readyBusy || contextBusy) return;
    setReadyBusy(visit.encounter_id);
    setContextError("");
    try {
      const list = await apiRequest<{ items: SourceCharge[] }>(
        `revenue/billing/worklist?limit=100&patient_id=${visit.original_patient_id}&encounter_id=${visit.encounter_id}`
      );
      const rows = eligibleForEncounter(list.items ?? [], visit.encounter_id);
      if (!rows.length)
        throw new Error(
          "Belum ada charge layak untuk kunjungan ini. Periksa layanan yang belum bertarif di daftar sumber."
        );
      await chooseContext(rows[0], rows);
    } catch (error) {
      setContextError(error instanceof Error ? error.message : "Sumber kunjungan belum dapat dimuat.");
    } finally {
      setReadyBusy("");
    }
  }

  async function chooseContext(row: SourceCharge, preselect: SourceCharge[] = [row]) {
    if (!(row.eligible ?? row.eligibility ?? false) || !uuid.test(row.id) || contextBusy) return;
    contextRequest.current?.abort();
    const controller = new AbortController(),
      request = ++sequence.current;
    contextRequest.current = controller;
    setContextBusy(true);
    setContextError("");
    try {
      const result = await apiRequest<{ item: SourceContext }>(`revenue/billing/invoice-sources/${row.id}/context`, {
        signal: controller.signal
      });
      if (controller.signal.aborted || sequence.current !== request) return;
      const next = result.item;
      if (
        !next?.patient ||
        !uuid.test(next.patient.id) ||
        !uuid.test(next.encounter_id) ||
        !next.patient.name ||
        !next.patient.mrn ||
        !Number.isSafeInteger(next.patient.version) ||
        next.patient.version < 1 ||
        row.source?.encounter_id?.toLowerCase() !== next.encounter_id.toLowerCase()
      )
        throw new Error("Konteks sumber berubah atau belum lengkap. Muat ulang sumber sebelum melanjutkan.");
      if (
        filter &&
        (filter.patient.id.toLowerCase() !== next.patient.id.toLowerCase() ||
          filter.patient.version !== next.patient.version)
      ) {
        setFilter(null);
        sources.setOffset(0);
        throw new Error("Identitas pasien berubah setelah pencarian. Cari ulang nomor RM sebelum melanjutkan.");
      }
      setContext(next);
      setSelected(Object.fromEntries(preselect.map(item => [item.id, item])));
      related.setOffset(0);
    } catch (error) {
      if (!controller.signal.aborted && sequence.current === request)
        setContextError(error instanceof Error ? error.message : "Konteks pasien belum tersedia.");
    } finally {
      if (!controller.signal.aborted && sequence.current === request) setContextBusy(false);
    }
  }

  function clearContext() {
    if (!navigation.canLeave()) return;
    contextRequest.current?.abort();
    sequence.current++;
    setContext(null);
    setSelected({});
    setContextError("");
    setFilter(null);
    setFilterActive(false);
    sources.setOffset(0);
    navigation.clearDirty();
    sources.reload();
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (
      !context ||
      !rows.length ||
      rows.some(row => row.source?.encounter_id?.toLowerCase() !== context.encounter_id.toLowerCase())
    ) {
      command.setError("Pilih sumber sah dari satu pasien dan kunjungan yang sama.");
      return;
    }
    const data = new FormData(event.currentTarget);
    const result = await command.run<{ item: Invoice }>(
      "revenue/billing/invoice-operations",
      {
        ...identityContext(context.patient),
        encounter_id: context.encounter_id,
        charge_ids: rows.map(row => row.id),
        package_group_ids: [],
        due_date: fv(data, "due_date"),
        reason: fv(data, "reason"),
        evidence_ref: fv(data, "evidence_ref")
      },
      "Draft invoice dibuat dari sumber layanan yang diperiksa."
    );
    if (result) router.push(`/billing/invoices/${result.item.id}`);
  }

  return (
    <>
      <Feedback error={contextError || command.error} message={command.message} />
      {!context && (
        <Panel title="Kunjungan selesai, siap ditagih">
          <Text fontSize="sm" color="fg.muted">
            Kunjungan rawat jalan, IGD dan rawat inap yang sudah selesai dalam 30 hari terakhir dan belum punya invoice.
            Klik Buat draft untuk memuat semua charge yang layak; Anda tetap mencocokkan identitas sebelum menyimpan.
          </Text>
          <Feedback error={ready.error} />
          {ready.loading ? (
            <Text role="status" mt="3" fontSize="sm">
              Memuat kunjungan…
            </Text>
          ) : !ready.items.length ? (
            <Text mt="3" fontSize="sm">
              Tidak ada kunjungan selesai yang menunggu invoice.
            </Text>
          ) : (
            ready.items.map(visit => (
              <HStack
                key={visit.encounter_id}
                justify="space-between"
                borderTopWidth="1px"
                py="3"
                gap="3"
                flexWrap="wrap"
                data-encounter-id={visit.encounter_id}
              >
                <Box>
                  <Text fontSize="sm" fontWeight="600">
                    {visit.patient_name || "Pasien"} · {visit.mrn || "—"}
                  </Text>
                  <Text fontSize="12px" color="fg.muted">
                    {visitKindLabels[visit.encounter_kind ?? ""] ?? "Kunjungan"} {shortID(visit.encounter_id)}{" "}
                    {visit.reviewed_at
                      ? " · tagihan rawat inap sudah diperiksa"
                      : ` · layanan ${visit.service_date || "—"}`}
                  </Text>
                </Box>
                <Button
                  size="sm"
                  loading={readyBusy === visit.encounter_id}
                  disabled={!!readyBusy || contextBusy}
                  onClick={() => {
                    void draftFromVisit(visit);
                  }}
                >
                  Buat draft
                </Button>
              </HStack>
            ))
          )}
        </Panel>
      )}
      {!context ? (
        <Panel title="Pilih sumber biaya untuk invoice">
          <Text fontSize="sm" color="fg.muted">
            Pilih sumber layanan yang layak untuk memuat identitas pasien dan kunjungan terbaru. Pemeriksaan ini tidak
            membuat invoice atau penerimaan uang.
          </Text>
          <BillingPatientByMRN
            mode="invoice"
            match={filter}
            onChange={(patient, active) => {
              contextRequest.current?.abort();
              sequence.current++;
              setContextBusy(false);
              setContextError("");
              setFilter(patient);
              setFilterActive(active);
              sources.setOffset(0);
            }}
          />
          <Button
            size="sm"
            variant="outline"
            mt="4"
            disabled={contextBusy || (filterActive && !filter)}
            loading={sources.loading}
            onClick={sources.reload}
          >
            Muat ulang sumber
          </Button>
          <Feedback error={sources.error} />
          {filterActive && !filter ? (
            <Text mt="4" fontSize="sm">
              Cari nomor RM untuk menampilkan sumber pasien, atau pilih Lihat semua.
            </Text>
          ) : sources.loading ? (
            <Text role="status" mt="4">
              Memuat sumber…
            </Text>
          ) : sources.error ? null : !sources.items.length ? (
            <Text mt="4" fontSize="sm">
              Tidak ada sumber biaya pada halaman ini.
            </Text>
          ) : (
            sources.items.map(row => (
              <Box key={row.id} borderTopWidth="1px" py="4" data-source-id={row.id}>
                <HStack justify="space-between" gap="3" flexWrap="wrap">
                  <Text fontSize="sm" fontWeight="600">
                    {row.price_snapshot?.service_snapshot?.name ?? row.price_snapshot?.service_code ?? shortID(row.id)}
                  </Text>
                  <Money value={row.net_amount} />
                </HStack>
                <Details>
                  <Datum
                    label="Identitas saat biaya dicatat (perlu cocokkan ulang)"
                    value={`${row.patient_snapshot?.canonical?.name ?? "—"} · ${row.patient_snapshot?.canonical?.mrn ?? "—"}`}
                  />
                  <Datum label="Sumber" value={`${row.source_domain} · ${row.source?.status ?? "—"}`} />
                  <Datum label="Kunjungan" value={shortID(row.source?.encounter_id)} />
                </Details>
                {row.problem && (
                  <Text fontSize="sm" color="red.700">
                    {row.problem}
                  </Text>
                )}
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  loading={contextBusy}
                  disabled={contextBusy || !(row.eligible ?? row.eligibility ?? false)}
                  onClick={() => {
                    void chooseContext(row);
                  }}
                >
                  Periksa konteks pasien
                </Button>
              </Box>
            ))
          )}
          {(!filterActive || !!filter) && (
            <Pagination
              offset={sources.offset}
              count={sources.items.length}
              hasMore={sources.hasMore}
              loading={sources.loading || contextBusy}
              change={sources.setOffset}
            />
          )}
        </Panel>
      ) : (
        <>
          <Panel title="Cocokkan identitas dan kunjungan">
            <PatientSummary patient={context.patient} />
            <Details>
              <Datum label="Kunjungan" value={shortID(context.encounter_id)} />
            </Details>
            <Text fontSize="sm" color="fg.muted">
              Identitas dimuat dari sumber saat dipilih. Periksa kembali nama, nomor RM dan pembeda pasien sebelum
              membuat invoice.
            </Text>
            <Button type="button" size="sm" variant="outline" mt="4" disabled={command.busy} onClick={clearContext}>
              Pilih sumber lain
            </Button>
          </Panel>
          <Panel title="Susun draft invoice">
            <Feedback error={related.error} />
            <form onSubmit={save}>
              <fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
                {related.loading ? (
                  <Text role="status">Memuat sumber kunjungan…</Text>
                ) : !related.items.length ? (
                  <Text fontSize="sm">Tidak ada sumber pada halaman ini. Periksa sumber sebelum melanjutkan.</Text>
                ) : (
                  related.items.map(row => (
                    <Box key={row.id} borderTopWidth="1px" py="4" data-source-id={row.id}>
                      <HStack align="start" gap="3">
                        <input
                          aria-label={`Pilih charge ${shortID(row.id)}`}
                          type="checkbox"
                          checked={!!selected[row.id]}
                          disabled={
                            !(row.eligible ?? row.eligibility ?? false) ||
                            row.source?.encounter_id?.toLowerCase() !== context.encounter_id.toLowerCase()
                          }
                          onChange={event =>
                            setSelected(current => {
                              const next = { ...current };
                              if (event.target.checked) next[row.id] = row;
                              else delete next[row.id];
                              return next;
                            })
                          }
                        />
                        <Box flex="1">
                          <HStack justify="space-between" flexWrap="wrap">
                            <Text fontSize="sm" fontWeight="600">
                              {row.price_snapshot?.service_snapshot?.name ??
                                row.price_snapshot?.service_code ??
                                shortID(row.id)}
                            </Text>
                            <Money value={row.net_amount} />
                          </HStack>
                          {row.problem && (
                            <Text fontSize="sm" color="red.700">
                              {row.problem}
                            </Text>
                          )}
                        </Box>
                      </HStack>
                    </Box>
                  ))
                )}
                <Pagination
                  offset={related.offset}
                  count={related.items.length}
                  hasMore={related.hasMore}
                  loading={related.loading || command.busy}
                  change={related.setOffset}
                />
                <Box bg="#EFF3F5" borderRadius="lg" p="4" my="5">
                  <Details>
                    <Datum label="Charge terpilih" value={rows.length} />
                    <Datum label="Total tampilan">
                      <Money value={sumMoney(rows.map(row => row.net_amount))} />
                    </Datum>
                  </Details>
                  {rows.map(row => (
                    <Button
                      key={row.id}
                      type="button"
                      size="xs"
                      variant="ghost"
                      onClick={() =>
                        setSelected(current => {
                          const next = { ...current };
                          delete next[row.id];
                          return next;
                        })
                      }
                    >
                      Lepas charge {shortID(row.id)}
                    </Button>
                  ))}
                </Box>
                <TextField name="due_date" label="Tanggal jatuh tempo" type="date" initial={todayJakarta()} required />
                <Evidence />
                <Confirmation>
                  Saya telah mencocokkan nama, nomor RM, pembeda pasien, kunjungan dan sumber layanan aktual.
                </Confirmation>
                <FormButtons
                  busy={command.busy}
                  disabled={!rows.length || related.loading || !!related.error}
                  cancel={clearContext}
                  label="Buat draft invoice"
                />
              </fieldset>
            </form>
          </Panel>
        </>
      )}
    </>
  );
}
