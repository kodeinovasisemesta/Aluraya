"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, NativeSelect, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { IHSPatientPanel } from "@/features/mpi/ihs-panel";
import type { Patient } from "@/features/mpi/types";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import { RegistrationIdentity } from "./registration-identity";
import { emptyCoverage, payerLabels, referralLabels, RegistrationCoverage, verificationLabels } from "./registration-coverage";
import { openSchedules, patientBookings, sameService, serviceDay } from "./registration-data";
import { Confirmation, dateLabel, Datum, errorMessage, Panel, Status, timeLabel, useIdempotency } from "./shared";
import type { DemoRegistration } from "./daily-demo";
import type { Booking, Schedule } from "./types";

type Props = { demo?: DemoRegistration; onBooked: (booking: Booking) => void; onCancel: () => void };
const stepNames = ["Identitas", "Layanan", "Penjamin", "Periksa"];

function Steps({ current }: { current: number }) {
  return <HStack as="ol" aria-label="Tahap pendaftaran" listStyleType="none" gap={{ base: "2", md: "5" }} p="0" m="0" flexWrap="wrap">
    {stepNames.map((label, index) => <Box as="li" key={label} aria-current={index === current ? "step" : undefined}
      color={index === current ? "brand.800" : "fg.muted"} fontWeight={index === current ? "700" : "400"} fontSize="sm">
      {index + 1}. {label}
    </Box>)}
  </HStack>;
}

function ExistingBookings({ bookings, onBooked }: { bookings: Booking[]; onBooked: Props["onBooked"] }) {
  if (!bookings.length) return null;
  return <Panel title="Booking pasien hari ini">
    {bookings.map(row => <HStack key={row.id} justify="space-between" align="center" py="2" gap="4" flexWrap="wrap">
      <Box><Text fontWeight="600">{row.schedule_snapshot.name}</Text>
        <Text fontSize="sm" color="fg.muted">{row.schedule_snapshot.doctor_snapshot?.name} · {timeLabel(row.schedule_snapshot.starts_at)}</Text>
        <Status value={row.status} />
      </Box>
      {row.status === "needs_reschedule" ? <Button asChild size="sm" variant="outline"><Link href="/frontdesk/bookings">Kelola jadwal ulang</Link></Button>
        : <Button size="sm" colorPalette="brand" onClick={() => onBooked(row)}>{row.status === "checked_in" ? "Lihat nomor antrean" : "Gunakan booking ini"}</Button>}
    </HStack>)}
  </Panel>;
}

function PatientRegistration({ patient, changePatient, onBooked, onCancel, demo }: Props & { patient: Patient; changePatient: () => void }) {
  const session = useSession();
  const [step, setStep] = useState(1);
  const [date, setDate] = useState(() => serviceDay());
  const [availability, setAvailability] = useState<{ schedules: Schedule[]; bookings: Booking[] } | null>(null);
  const [revision, setRevision] = useState(0);
  const [scheduleID, setScheduleID] = useState(demo?.scheduleID ?? "");
  const [coverage, setCoverage] = useState(emptyCoverage);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const saving = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const bookingKey = useIdempotency();
  const schedule = availability?.schedules.find(row => row.id === scheduleID);
  const existing = schedule && availability?.bookings.find(row => sameService(row, schedule));

  useEffect(() => { heading.current?.focus(); }, [step]);
  useEffect(() => {
    const controller = new AbortController();
    Promise.all([
      openSchedules(date, controller.signal),
      patientBookings(patient.id, date, session.csrf_token, controller.signal)
    ]).then(([schedules, bookings]) => {
      if (!controller.signal.aborted) setAvailability({
        schedules: demo ? schedules.filter(row => row.id === demo.scheduleID) : schedules, bookings
      });
    }).catch(cause => { if (!controller.signal.aborted) setError(errorMessage(cause)); });
    return () => controller.abort();
  }, [patient.id, date, session.csrf_token, revision, demo]);

  useEffect(() => {
    const unload = (event: BeforeUnloadEvent) => event.preventDefault();
    const link = (event: MouseEvent) => {
      if (event.button !== 0 || event.defaultPrevented || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const target = event.target instanceof Element ? event.target.closest("a") : null;
      if (!target || target.target === "_blank" || target.hasAttribute("download") || target.href === location.href) return;
      if (saving.current || !window.confirm("Tinggalkan form pendaftaran pasien ini?")) {
        event.preventDefault(); event.stopPropagation();
      }
    };
    window.addEventListener("beforeunload", unload);
    document.addEventListener("click", link, true);
    return () => { window.removeEventListener("beforeunload", unload); document.removeEventListener("click", link, true); };
  }, []);

  function reload() { setDate(serviceDay()); setScheduleID(demo?.scheduleID ?? ""); setAvailability(null); setError(""); setRevision(v => v + 1); }
  function showExisting(rows: Booking[], chosen: Schedule) {
    if (!rows.some(row => sameService(row, chosen))) return false;
    setAvailability(current => current && { ...current, bookings: rows });
    setError("Sudah ada booking untuk pasien, poli dan dokter ini pada hari yang sama. Periksa booking yang tercatat.");
    setStep(1); return true;
  }
  async function save(event: FormEvent) {
    event.preventDefault();
    if (saving.current || !schedule || !availability) return;
    if (serviceDay() !== date || Date.parse(schedule.ends_at) <= Date.now()) {
      setStep(1); setScheduleID(""); reload(); setError("Sesi pilihan sudah berakhir atau hari pelayanan telah berganti. Pilih kembali sesi yang tersedia."); return;
    }
    saving.current = true; setBusy(true); setError("");
    try {
      const rows = await patientBookings(patient.id, date, session.csrf_token);
      if (showExisting(rows, schedule)) return;
      const payload = {
        patient_id: patient.id, expected_patient_version: patient.version, identity_confirmed: true,
        schedule_id: schedule.id, guarantor_id: coverage.guarantorID || undefined,
        contract_id: coverage.contractID || undefined, service_class_id: coverage.classID || undefined,
        verification: coverage.verification, referral: coverage.referral, priority: "normal"
      };
      const result = await apiRequest<{ item: Booking }>("frontdesk/bookings", {
        method: "POST", body: JSON.stringify({ ...payload, idempotency_key: bookingKey(payload) })
      }, session.csrf_token);
      onBooked(result.item);
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        try { if (showExisting(await patientBookings(patient.id, date, session.csrf_token), schedule)) return; }
        catch { /* Keep the original booking error when the follow-up read fails. */ }
      }
      setError(errorMessage(cause));
    } finally { saving.current = false; setBusy(false); }
  }

  return <>
    <Steps current={step} />
    <Box my="4" borderWidth="1px" rounded="lg" bg="white" p="4">
      <HStack justify="space-between" gap="3" flexWrap="wrap">
        <Box minW="0"><Text fontWeight="700" overflowWrap="anywhere">{patient.name}</Text>
          <Text fontSize="sm" color="fg.muted">No. RM {patient.mrn} · Lahir {dateLabel(patient.birth_date)}</Text></Box>
        <Button size="xs" variant="outline" disabled={busy} onClick={() => {
          if (!scheduleID || window.confirm("Ganti pasien dan kosongkan pilihan layanan serta penjamin?")) changePatient();
        }}>Ganti pasien</Button>
      </HStack>
    </Box>
    <Text as="h2" ref={heading} tabIndex={-1} fontSize="xl" fontWeight="600" mb="3">{stepNames[step]}</Text>
    {error && <Notice error>{error}</Notice>}
    {step === 1 && <>
      <IHSPatientPanel patient={patient} atDesk />
      <ExistingBookings bookings={availability?.bookings ?? []} onBooked={onBooked} />
      <Panel title="Pilih layanan rawat jalan">
        {!availability && !error && <Text role="status">Memuat sesi dan booking pasien…</Text>}
        {availability && <Field.Root required>
          <Field.Label htmlFor="reg-schedule">Sesi poli hari ini</Field.Label>
          <NativeSelect.Root><NativeSelect.Field id="reg-schedule" name="schedule_id" value={scheduleID} onChange={event => { setScheduleID(event.target.value); setError(""); }}>
            <option value="">Pilih poli dan dokter</option>
            {availability.schedules.map(row => <option key={row.id} value={row.id}>
              {row.unit_snapshot?.name ?? row.name} · {row.doctor_snapshot?.name} · {timeLabel(row.starts_at)} · {row.name}
            </option>)}
          </NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root>
        </Field.Root>}
        {availability && !availability.schedules.length && <Notice>
          Belum ada sesi poli yang masih tersedia hari ini. Periksa atau publikasikan sesi, lalu pilih Muat ulang jadwal.{" "}
          <Link href="/frontdesk/schedules" target="_blank" rel="noopener noreferrer"><u>Buka Jadwal & cuti di tab baru</u></Link>
        </Notice>}
        {existing && <Notice>Pasien sudah terdaftar untuk poli dan dokter ini. Gunakan booking yang tercatat di atas.</Notice>}
        <HStack mt="5" gap="3" flexWrap="wrap">
          <Button size="sm" colorPalette="brand" disabled={!schedule || !!existing} onClick={() => { setError(""); setStep(2); }}>Lanjut ke penjamin</Button>
          <Button size="sm" variant="outline" onClick={reload}>Muat ulang jadwal</Button>
        </HStack>
      </Panel>
    </>}
    {step === 2 && <RegistrationCoverage value={coverage} change={setCoverage} date={date}
      back={() => setStep(1)} next={() => { setError(""); setStep(3); }} />}
    {step === 3 && schedule && <Panel title="Periksa pendaftaran rawat jalan">
      <Grid templateColumns={{ base: "1fr", md: "repeat(2, minmax(0, 1fr))" }} gap="4">
        <Datum label="Poli / dokter" value={[schedule.unit_snapshot?.name, schedule.doctor_snapshot?.name].filter(Boolean).join(" · ")} />
        <Datum label="Sesi" value={schedule.name + " · " + timeLabel(schedule.starts_at)} />
        <Datum label="Penjamin" value={[payerLabels[coverage.kind], coverage.guarantorName, coverage.contractName].filter(Boolean).join(" · ")} />
        {coverage.className && <Datum label="Kelas layanan" value={coverage.className} />}
        <Datum label="Rujukan" value={[referralLabels[coverage.referral.kind], coverage.referral.source, coverage.referral.reference].filter(Boolean).join(" · ")} />
        {coverage.kind !== "self_pay" && <>
          <Datum label="Pemeriksaan administratif" value={[verificationLabels[coverage.verification.status], coverage.verification.source, coverage.verification.reference].filter(Boolean).join(" · ")} />
          {coverage.verification.reason && <Datum label="Tindak lanjut" value={coverage.verification.reason} />}
        </>}
      </Grid>
      <form onSubmit={save}>
        <Confirmation>Saya telah mencocokkan dua pengenal pasien, sesi poli, dan penjamin sebelum menyimpan booking.</Confirmation>
        <HStack gap="3" flexWrap="wrap">
          <Button type="button" variant="outline" disabled={busy} onClick={() => { setError(""); setStep(2); }}>Kembali ke penjamin</Button>
          <Button type="submit" colorPalette="brand" loading={busy}>Simpan booking dan lanjut ke check-in</Button>
        </HStack>
      </form>
    </Panel>}
    <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => {
      if (window.confirm("Tutup pendaftaran pasien ini dan kembali ke loket?")) onCancel();
    }}>Batalkan pendaftaran</Button>
  </>;
}

export function Registration({ onBooked, onCancel, demo }: Props) {
  const session = useSession();
  const [patient, setPatient] = useState<Patient | null>(null);
  if (!session.permissions.includes("frontdesk.write") || !session.permissions.includes("mpi.read")) {
    return <Notice>Akses pendaftaran dan baca identitas pasien diperlukan.</Notice>;
  }
  if (demo && demo.date !== serviceDay()) return <Notice>Hari pelayanan sudah berganti. <Link href="/frontdesk" onClick={onCancel}><u>Siapkan ulang demo di loket</u></Link>.</Notice>;
  if (patient) return <PatientRegistration demo={demo} key={patient.id} patient={patient} onBooked={onBooked} onCancel={onCancel} changePatient={() => setPatient(null)} />;
  return <>
    <Box mb="5"><Steps current={0} /></Box>
    <RegistrationIdentity demoMRN={demo?.mrn} allowCreate={!demo} onSelect={setPatient} onCancel={onCancel} />
  </>;
}
