"use client";

import Link from "next/link";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { ChiefComplaintPanel } from "@/features/frontdesk/chief-complaint";
import { apiRequest } from "@/lib/api/client";
import { AdministrativeEvidence } from "./bookings";
import { SnapshotIdentity } from "./identity";
import {
  Confirmation,
  Datum,
  errorMessage,
  formValue,
  FrontdeskGate,
  FrontdeskNav,
  Pagination,
  Panel,
  ReasonField,
  SelectField,
  shortID,
  Status,
  TextField,
  timeLabel,
  useIdempotency
} from "./shared";
import type { Encounter, ListResult, QueueTicket, Verification } from "./types";

import { PatientJourney } from "./patient-journey";
import { EncounterQueue } from "./encounter-queue";
import { useDeskRead } from "./desk-read";
import { VisitTimelinePanel } from "./visit-timeline";
import { VisitOverviewPanel, PartnerStatus, type VisitOverview } from "./visit-overview";
type EncounterResult = {
  item: Encounter;
  queue: QueueTicket[];
  verification_history: { id: string; verification: Verification; occurred_at: string }[];
};

function VerificationEditor({
  encounter,
  history,
  onDone
}: {
  encounter: Encounter;
  history: EncounterResult["verification_history"];
  onDone: () => void;
}) {
  const session = useSession(),
    [editing, setEditing] = useState(false),
    [status, setStatus] = useState(encounter.verification.status),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    key = useIdempotency();
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setError("");
    setBusy(true);
    try {
      const payload = {
        version: encounter.version,
        verification: {
          status: formValue(data, "verification_status"),
          source: formValue(data, "verification_source"),
          reference: formValue(data, "verification_reference"),
          reason: formValue(data, "verification_reason")
        }
      };
      if (["failed", "override"].includes(payload.verification.status) && payload.verification.reason.length < 10)
        throw new Error("Alasan kegagalan / override minimal 10 karakter.");
      await apiRequest(
        `frontdesk/encounters/${encounter.id}/verification`,
        {
          method: "POST",
          body: JSON.stringify({ ...payload, idempotency_key: key({ encounter: encounter.id, ...payload }) })
        },
        session.csrf_token
      );
      setEditing(false);
      await onDone();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Panel title="Tindak lanjut pemeriksaan penjamin">
      <Text fontSize="12px" color="fg.muted" mb="4">
        Hasil cek manual, kegagalan dan override dicatat dengan sumber/waktu serta histori. Adapter penjamin tetap belum
        dikonfigurasi; pencatatan ini tidak mengonfirmasi kepesertaan atau SEP melalui API.
      </Text>
      {session.permissions.includes("frontdesk.write") && encounter.administrative_status !== "cancelled" && (
        <Button size="sm" variant="outline" onClick={() => setEditing(value => !value)}>
          {editing ? "Tutup pemeriksaan" : "Catat tindak lanjut penjamin"}
        </Button>
      )}
      {error && <Notice error>{error}</Notice>}
      {editing && (
        <form onSubmit={save}>
          <Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4" mt="5">
            <SelectField
              name="verification_status"
              label="Hasil administratif terbaru"
              initial={status}
              required
              onChange={value => setStatus(value as Verification["status"])}
              options={[
                { value: "pending", label: "Menunggu pemeriksaan" },
                { value: "manual", label: "Bukti ditinjau manual" },
                { value: "failed", label: "Gagal / perlu tindak lanjut" },
                { value: "override", label: "Override administratif" }
              ]}
            />
            <TextField
              name="verification_source"
              label="Sumber pemeriksaan / override"
              initial={encounter.verification.source}
              required
            />
            <TextField
              name="verification_reference"
              label="Referensi bukti / SEP lokal"
              initial={encounter.verification.reference}
              required={status === "manual"}
            />
          </Grid>
          <Box mt="5">
            <ReasonField
              name="verification_reason"
              label="Alasan / tindak lanjut pemeriksaan"
              required={status === "failed" || status === "override"}
            />
          </Box>
          <Confirmation>
            Saya mencatat hasil administratif dari sumber yang ditelaah, tanpa menyatakan keberhasilan API mitra yang
            belum terhubung.
          </Confirmation>
          <Button type="submit" size="sm" colorPalette="brand" loading={busy}>
            Simpan tindak lanjut penjamin
          </Button>
        </form>
      )}
      {history.length > 0 && (
        <Box mt="5">
          <Text fontSize="13px" fontWeight="600" mb="3">
            Riwayat pemeriksaan
          </Text>
          {history.map(row => (
            <Box key={row.id} py="3" borderTop="1px solid #DAE2E7">
              <HStack justify="space-between" flexWrap="wrap">
                <Text fontSize="12px">
                  {
                    {
                      pending: "Menunggu pemeriksaan",
                      manual: "Bukti ditinjau manual",
                      failed: "Gagal / perlu tindak lanjut",
                      override: "Override administratif"
                    }[row.verification.status]
                  }
                </Text>
                <Text fontSize="11px" color="fg.muted">
                  {timeLabel(row.occurred_at)}
                </Text>
              </HStack>
              <Text fontSize="12px" mt="1">
                {row.verification.source} {row.verification.reference && `· ${row.verification.reference}`}
              </Text>
              <Text fontSize="12px" color="fg.muted" mt="1">
                {row.verification.reason}
              </Text>
            </Box>
          ))}
        </Box>
      )}
    </Panel>
  );
}

function EncounterTable({ items }: { items: Encounter[] }) {
  return (
    <Box overflowX="auto">
      <Table.Root size="sm">
        <Table.Header>
          <Table.Row>
            {["Pasien saat registrasi", "Sesi / dokter", "Terdaftar", "Status administratif", "Aksi"].map(label => (
              <Table.ColumnHeader key={label}>{label}</Table.ColumnHeader>
            ))}
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {items.map(row => (
            <Table.Row key={row.id}>
              <Table.Cell>
                <Text fontWeight="600">{row.patient_snapshot.canonical.name}</Text>
                <Text fontSize="11px" color="fg.muted">
                  MRN {row.patient_snapshot.canonical.mrn}
                </Text>
              </Table.Cell>
              <Table.Cell>
                {row.schedule_snapshot.name}
                <Text fontSize="11px" color="fg.muted">
                  {row.schedule_snapshot.doctor_snapshot?.name}
                </Text>
              </Table.Cell>
              <Table.Cell whiteSpace="nowrap">{timeLabel(row.registered_at)}</Table.Cell>
              <Table.Cell>
                <Status value={row.administrative_status} />
              </Table.Cell>
              <Table.Cell>
                <Button asChild size="xs" variant="outline">
                  <Link
                    href={
                      row.encounter_kind && row.encounter_kind !== "outpatient"
                        ? `/acute/episodes/${row.id}`
                        : `/frontdesk/encounters/${row.id}`
                    }
                  >
                    Buka kunjungan
                  </Link>
                </Button>
              </Table.Cell>
            </Table.Row>
          ))}
        </Table.Body>
      </Table.Root>
    </Box>
  );
}

function EncountersWorkspace() {
  const [items, setItems] = useState<Encounter[]>([]),
    [offset, setOffset] = useState(0),
    [status, setStatus] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const load = useCallback(
    () =>
      apiRequest<ListResult<Encounter>>(
        `frontdesk/encounters?limit=20&offset=${offset}${status ? `&status=${status}` : ""}`
      )
        .then(result => {
          setItems(result.items ?? []);
          setError("");
        })
        .catch(error => setError(errorMessage(error)))
        .finally(() => setBusy(false)),
    [offset, status]
  );
  useEffect(() => {
    void load();
  }, [load]);
  return (
    <>
      <PageIntro
        eyebrow="FRONTDESK / KUNJUNGAN RAWAT JALAN"
        title="Kunjungan yang terhubung dan terlacak."
        description="Worklist administratif dari check-in yang sah. Identitas dan jadwal saat registrasi tetap tersimpan; dokumentasi klinis dan tagihan mengikuti modul berikutnya."
        action={
          <Button size="sm" variant="outline" loading={busy} onClick={() => void load()}>
            Muat ulang kunjungan
          </Button>
        }
      />
      <FrontdeskNav />
      {error && <Notice error>{error}</Notice>}
      <Panel title="Worklist kunjungan">
        <Box maxW="300px" mb="5">
          <SelectField
            name="encounter_status"
            label="Status administratif kunjungan"
            emptyLabel="Semua status"
            options={[
              { value: "registered", label: "Terdaftar" },
              { value: "completed", label: "Selesai administratif" },
              { value: "cancelled", label: "Dibatalkan" }
            ]}
            onChange={value => {
              setOffset(0);
              setStatus(value);
            }}
          />
        </Box>
        <EncounterTable items={items} />
        {!busy && !items.length && (
          <Notice>Belum ada kunjungan pada halaman ini. Lakukan check-in melalui booking pasien yang benar.</Notice>
        )}
        <Pagination offset={offset} count={items.length} busy={busy} change={setOffset} />
      </Panel>
    </>
  );
}

function EncounterDetailWorkspace({ encounterID }: { encounterID: string }) {
  const session = useSession(),
    desk = session.permissions.includes("frontdesk.read");
  const summary = useDeskRead<VisitOverview>(`frontdesk/encounters/${encounterID}/summary`);
  const details = useDeskRead<EncounterResult>(desk ? `frontdesk/encounters/${encounterID}` : null);
  const result = details.data;
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [message, setMessage] = useState(""),
    [action, setAction] = useState<"completed" | "cancelled" | null>(null),
    key = useIdempotency();
  function load() {
    summary.reload();
    details.reload();
  }
  async function update(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!result || !action) return;
    const data = new FormData(event.currentTarget);
    setBusy(true);
    setError("");
    try {
      const payload = { version: result.item.version, status: action, reason: formValue(data, "reason") };
      await apiRequest(
        `frontdesk/encounters/${encounterID}/admin-status`,
        { method: "POST", body: JSON.stringify({ ...payload, idempotency_key: key({ encounterID, ...payload }) }) },
        session.csrf_token
      );
      setAction(null);
      setMessage("Status administratif diperbarui. Status klinis dan keuangan tetap dikelola terpisah.");
      await load();
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  const row = result?.item,
    queue = result?.queue ?? [],
    allFinished =
      queue.some(ticket => ticket.stage === "doctor" && ticket.status === "finished") &&
      queue.every(ticket => ticket.status === "finished");
  return (
    <>
      <PageIntro
        eyebrow="PELAYANAN / RAWAT JALAN"
        title="Ringkasan kunjungan"
        description="Identitas pasien mengikuti data saat check-in. Cocokkan nomor rekam medis dan tanggal lahir sebelum melanjutkan tugas."
        action={
          <Button size="sm" variant="outline" loading={busy || summary.loading || details.loading} onClick={load}>
            Muat ulang rincian
          </Button>
        }
      />
      {desk && <FrontdeskNav />}
      {summary.error && <Notice error>{summary.error}</Notice>}
      {summary.loading && (
        <Text role="status" fontSize="sm">
          Memuat ringkasan kunjungan…
        </Text>
      )}
      {summary.data && (
        <>
          <VisitOverviewPanel visit={summary.data} />
          <ChiefComplaintPanel encounterId={encounterID} />
          <PatientJourney visit={summary.data} queue={desk && row ? queue : undefined} />
          {summary.data.timeline && <VisitTimelinePanel timeline={summary.data.timeline} />}
          {error && <Notice error>{error}</Notice>}
          {message && <Notice>{message}</Notice>}
          {desk && details.error && <Notice error>{details.error}</Notice>}
          {desk && row && (
            <>
              <EncounterQueue encounterID={encounterID} tickets={queue} onRefresh={load} />
              <Panel title="Bukti pendaftaran">
                <SnapshotIdentity snapshot={row.patient_snapshot} title="Identitas saat check-in" />
                <Datum label="Sesi saat registrasi" value={row.schedule_snapshot.name} />
                <Box my="5">
                  <AdministrativeEvidence row={row} />
                </Box>
                <HStack gap="2" flexWrap="wrap">
                  {row.encounter_kind !== "emergency" && row.encounter_kind !== "inpatient" && (
                    <Button asChild size="xs">
                      <Link href={`/frontdesk/encounters/${encounterID}/cetak`}>Cetak bukti pendaftaran</Link>
                    </Button>
                  )}
                  {session.permissions.includes("mpi.read") && (
                    <Button asChild size="xs" variant="outline">
                      <Link href={`/patients/${row.original_patient_id}`}>Lihat identitas asal di MPI</Link>
                    </Button>
                  )}
                </HStack>
              </Panel>
              <VerificationEditor
                key={`${row.id}:${row.version}`}
                encounter={row}
                history={result?.verification_history ?? []}
                onDone={load}
              />
              {session.permissions.includes("frontdesk.write") && row.administrative_status === "registered" && (
                <Panel title="Penyelesaian administratif">
                  <Text fontSize="12px" color="fg.muted" mb="4">
                    Selesaikan setelah seluruh tahap antrean selesai. Pembatalan dibatasi keadaan awal sesuai validasi
                    server. Perubahan ini tidak membatalkan tindakan klinis, stok atau pembayaran.
                  </Text>
                  <HStack flexWrap="wrap">
                    <Button
                      size="sm"
                      colorPalette="brand"
                      disabled={!allFinished}
                      onClick={() => setAction("completed")}
                    >
                      Tinjau selesai administratif
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => setAction("cancelled")}>
                      Tinjau batal administratif
                    </Button>
                  </HStack>
                  {action && (
                    <form key={action} onSubmit={update}>
                      <Box mt="5">
                        <ReasonField
                          label={
                            action === "completed"
                              ? "Alasan penyelesaian administratif"
                              : "Alasan pembatalan administratif"
                          }
                        />
                      </Box>
                      <Confirmation>
                        Saya telah memeriksa kunjungan {shortID(row.id)}, pasien dan perjalanan antrean. Perubahan ini
                        hanya mengenai status administratif.
                      </Confirmation>
                      <HStack>
                        <Button type="submit" size="sm" colorPalette="brand" loading={busy}>
                          Konfirmasi {action === "completed" ? "selesai" : "batal"} administratif
                        </Button>
                        <Button size="sm" variant="ghost" onClick={() => setAction(null)}>
                          Batal
                        </Button>
                      </HStack>
                    </form>
                  )}
                </Panel>
              )}
            </>
          )}
          <PartnerStatus visit={summary.data} />
        </>
      )}
    </>
  );
}

function VisitsList({ patientId }: { patientId: string }) {
  const session = useSession(),
    [items, setItems] = useState<Encounter[]>([]),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const load = useCallback(
    () =>
      apiRequest<ListResult<Encounter>>(
        "frontdesk/encounters/search?limit=10&offset=0",
        { method: "POST", body: JSON.stringify({ patient_id: patientId }) },
        session.csrf_token
      )
        .then(result => {
          setItems(result.items ?? []);
          setError("");
        })
        .catch(error => setError(errorMessage(error)))
        .finally(() => setBusy(false)),
    [patientId, session.csrf_token]
  );
  useEffect(() => {
    void load();
  }, [load]);
  return (
    <Panel title="Kunjungan rawat jalan">
      <HStack justify="space-between" mb="4" flexWrap="wrap">
        <Text fontSize="12px" color="fg.muted">
          Sepuluh kunjungan terbaru untuk referensi pasien ini; identitas historis tetap tersimpan.
        </Text>
        <Button size="xs" variant="outline" loading={busy} onClick={() => void load()}>
          Muat ulang kunjungan pasien
        </Button>
      </HStack>
      {error && <Notice error>{error}</Notice>}
      <EncounterTable items={items} />
      {!busy && !error && !items.length && (
        <Text fontSize="12px" color="fg.muted">
          Belum ada kunjungan rawat jalan yang terdaftar.
        </Text>
      )}
    </Panel>
  );
}
export function FrontdeskEncounters() {
  return (
    <FrontdeskGate>
      <EncountersWorkspace />
    </FrontdeskGate>
  );
}
export function FrontdeskEncounterDetail({ encounterID }: { encounterID: string }) {
  return <EncounterDetailWorkspace key={encounterID} encounterID={encounterID} />;
}
export function PatientVisits({ patientId }: { patientId: string }) {
  const session = useSession();
  return session.permissions.includes("frontdesk.read") ? <VisitsList patientId={patientId} /> : null;
}
