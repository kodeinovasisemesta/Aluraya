"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { IHSPatientPanel } from "@/features/mpi/ihs-panel";
import type { PatientResult } from "@/features/mpi/types";
import { apiRequest } from "@/lib/api/client";
import { useDeskClock, useDeskRead } from "./desk-read";
import { boardBackHref } from "./outpatient-board";
import { ComplaintPicker } from "./chief-complaint";
import { complaintPayload, emptyComplaint, type ComplaintDraft } from "./chief-complaint-rules";
import {
  dateLabel,
  Datum,
  errorMessage,
  FrontdeskGate,
  jakartaInput,
  Panel,
  Status,
  timeLabel,
  useIdempotency
} from "./shared";
import type { Booking, Encounter } from "./types";

function CheckIn({ bookingID }: { bookingID: string }) {
  const router = useRouter();
  const boardBack = boardBackHref(useSearchParams().get("kembali"));
  const { csrf_token } = useSession();
  const key = useIdempotency();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [consent, setConsent] = useState("");
  const [complaint, setComplaint] = useState<ComplaintDraft>(emptyComplaint);
  const inFlight = useRef<AbortController | null>(null);
  useEffect(() => () => inFlight.current?.abort(), []);
  const bookingPath = `frontdesk/bookings/${bookingID}`;
  const booking = useDeskRead<{ item: Booking }>(bookingPath);
  const row = booking.data?.item;
  const active = row?.status === "booked" || row?.status === "confirmed";
  const identity = useDeskRead<PatientResult>(row && active ? `mpi/patients/${row.original_patient_id}` : null);
  const patient = identity.data?.canonical_patient;
  const token = row && patient ? [row.id, row.version, patient.id, patient.version].join(":") : "";
  const reviewed = !!token && consent === token;
  const storedIdentity = row?.patient_snapshot.canonical;
  const clock = useDeskClock();
  const sessionOpen =
    row &&
    jakartaInput(row.schedule_snapshot.starts_at).slice(0, 10) === jakartaInput(clock).slice(0, 10) &&
    Date.parse(row.schedule_snapshot.ends_at) > Date.parse(clock);

  function refresh() {
    setError("");
    setConsent("");
    booking.reload();
    identity.reload();
  }

  async function checkIn(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current || !row || !patient || !active || !reviewed) return;
    const controller = new AbortController();
    inFlight.current = controller;
    setBusy(true);
    setError("");
    const payload = {
      version: row.version,
      patient_id: patient.id,
      expected_patient_version: patient.version,
      identity_confirmed: true,
      chief_complaint: complaintPayload(complaint)
    };
    let navigating = false;
    try {
      const result = await apiRequest<{ item: Encounter }>(
        bookingPath + "/check-in",
        {
          method: "POST",
          signal: controller.signal,
          body: JSON.stringify({ ...payload, idempotency_key: key({ booking: bookingID, ...payload }) })
        },
        csrf_token
      );
      if (!controller.signal.aborted) {
        navigating = true;
        router.replace(`/frontdesk/encounters/${result.item.id}/tiket`);
      }
    } catch (problem) {
      if (controller.signal.aborted) return;
      // A committed check-in can outlive the response or be completed at a second desk.
      try {
        const latest = await apiRequest<{ item: Booking }>(bookingPath, { signal: controller.signal });
        if (!controller.signal.aborted && latest.item.encounter_id) {
          navigating = true;
          router.replace(`/frontdesk/encounters/${latest.item.encounter_id}/tiket`);
          return;
        }
      } catch {
        /* The operator can retry the same command when connectivity returns. */
      }
      if (!controller.signal.aborted) {
        setError(errorMessage(problem));
        setConsent("");
        booking.reload();
        identity.reload();
      }
    } finally {
      if (!navigating && !controller.signal.aborted) {
        inFlight.current = null;
        setBusy(false);
      }
    }
  }

  return (
    <>
      <Text as="h1" fontSize={{ base: "2xl", md: "3xl" }} fontWeight="700" letterSpacing="-.4px" mb="5">
        Check-in rawat jalan
      </Text>
      <Box maxW="760px">
        {(booking.loading || identity.loading) && (
          <Text role="status" mb="4">
            Memuat booking dan identitas pasien…
          </Text>
        )}
        {(error || booking.error || identity.error) && (
          <Notice error>{error || booking.error || identity.error}</Notice>
        )}
        {row && (
          <Panel title="Booking yang dipilih">
            <Grid templateColumns={{ base: "1fr", sm: "1fr 1fr" }} gap="4">
              <Datum
                label="Pasien saat booking"
                value={row.patient_snapshot.canonical.name + " · RM " + row.patient_snapshot.canonical.mrn}
              />
              <Datum
                label="Poli dan dokter"
                value={[
                  row.schedule_snapshot.unit_snapshot?.name ?? row.schedule_snapshot.name,
                  row.schedule_snapshot.doctor_snapshot?.name
                ]
                  .filter(Boolean)
                  .join(" · ")}
              />
              <Datum label="Mulai sesi" value={timeLabel(row.schedule_snapshot.starts_at)} />
              <Datum label="Penjamin" value={row.coverage_snapshot.guarantor?.name ?? "Pasien umum"} />
              <Box>
                <Text fontSize="xs" mb="1">
                  Status booking
                </Text>
                <Status value={row.status} />
              </Box>
            </Grid>
          </Panel>
        )}
        {row?.encounter_id ? (
          <Panel title="Booking sudah check-in">
            <Button asChild colorPalette="brand">
              <Link href={`/frontdesk/encounters/${row.encounter_id}/tiket`}>Lihat nomor antrean</Link>
            </Button>
          </Panel>
        ) : row && !active ? (
          <Notice>Booking ini belum dapat di-check-in. Tinjau statusnya di Kelola booking.</Notice>
        ) : row && !sessionOpen ? (
          <Notice>Check-in tersedia pada tanggal jadwal sebelum sesi berakhir.</Notice>
        ) : (
          row &&
          patient && (
            <Panel title="Cocokkan identitas pasien">
              {storedIdentity && (storedIdentity.id !== patient.id || storedIdentity.version !== patient.version) && (
                <Notice>Identitas MPI berubah sejak booking. Periksa kembali pasien sesuai data terbaru.</Notice>
              )}
              <Grid templateColumns={{ base: "1fr", sm: "repeat(3, 1fr)" }} gap="4" mb="5">
                <Datum label="Nama di MPI" value={patient.name} />
                <Datum label="Nomor RM" value={patient.mrn} />
                <Datum label="Tanggal lahir" value={dateLabel(patient.birth_date)} />
              </Grid>
              <IHSPatientPanel patient={patient} atDesk />
              <form method="post" onSubmit={checkIn}>
                <Box mb="5">
                  <ComplaintPicker value={complaint} onChange={setComplaint} disabled={busy} />
                </Box>
                <Box as="label" display="flex" gap="3" alignItems="start" fontSize="sm" mb="5">
                  <input
                    type="checkbox"
                    required
                    checked={reviewed}
                    disabled={busy}
                    onChange={e => setConsent(e.target.checked ? token : "")}
                  />
                  <span>Saya telah mencocokkan dua pengenal pasien dengan data MPI dan booking ini.</span>
                </Box>
                <Button type="submit" colorPalette="brand" disabled={!reviewed || busy} loading={busy}>
                  Konfirmasi check-in
                </Button>
              </form>
            </Panel>
          )
        )}
        <HStack flexWrap="wrap">
          {boardBack && (
            <Button asChild variant="outline" size="sm">
              <Link href={boardBack}>Kembali ke papan</Link>
            </Button>
          )}
          <Button asChild variant={boardBack ? "ghost" : "outline"} size="sm">
            <Link href="/frontdesk">Kembali ke loket</Link>
          </Button>
          <Button size="sm" variant="ghost" disabled={booking.loading || identity.loading || busy} onClick={refresh}>
            Periksa ulang data
          </Button>
        </HStack>
      </Box>
    </>
  );
}

export function DeskCheckIn({ bookingID }: { bookingID: string }) {
  return (
    <FrontdeskGate permission="frontdesk.write">
      <FrontdeskGate permission="mpi.read">
        <CheckIn bookingID={bookingID} />
      </FrontdeskGate>
    </FrontdeskGate>
  );
}
