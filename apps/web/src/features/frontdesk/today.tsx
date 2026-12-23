"use client";

import Link from "next/link";
import { useState } from "react";
import { Box, Button, Flex, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { CalendarCheck, CalendarDays, CalendarX2, Clock3, UserCheck, UserRoundPlus } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { PatientAvatar } from "@/components/platform/patient-header";
import { usePrivacy } from "@/components/platform/privacy";
import { StatCard } from "@/components/platform/stat-card";
import { countLabel } from "@/lib/count";
import type { Patient } from "@/features/mpi/types";
import { DailyDemoPanel } from "./daily-demo-panel";
import { canPrepareDemo, type DemoRegistration } from "./daily-demo";
import { WalkInPage } from "./walk-in-page";
import { RegistrationIdentity } from "./registration-identity";
import { useDeskClock, useDeskRead } from "./desk-read";
import { ArriveButton, useArrive } from "./arrive";
import { canArrive, clockLabel } from "./visit-times";
import { FrontdeskGate, FrontdeskNav, jakartaInput, Pagination, SelectField, Status } from "./shared";
import type { Booking, ListResult } from "./types";

const scheduleTime = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
const displayDay = new Intl.DateTimeFormat("id-ID", {
  timeZone: "Asia/Jakarta",
  weekday: "long",
  day: "numeric",
  month: "long",
  year: "numeric"
});

function TodayBookings({
  date,
  canCheckIn,
  findBooking,
  closeSearch
}: {
  date: string;
  canCheckIn: boolean;
  findBooking: boolean;
  closeSearch: () => void;
}) {
  const session = useSession();
  const [patient, setPatient] = useState<Patient | null>(null);
  const [status, setStatus] = useState("");
  const [offset, setOffset] = useState(0);
  const query = new URLSearchParams({ date, limit: "20", offset: String(offset), status });
  const worklist = useDeskRead<ListResult<Booking>>(
    `frontdesk/bookings${patient ? "/search" : ""}?${query}`,
    patient ? JSON.stringify({ patient_id: patient.id }) : undefined,
    patient ? session.csrf_token : undefined
  );
  const items = worklist.data?.items ?? [];
  const { display } = usePrivacy();
  const arrival = useArrive();
  return (
    <Box
      as="section"
      border="1px solid"
      borderColor="border.line"
      bg="white"
      borderRadius="xl"
      p={{ base: "4", md: "5" }}
    >
      <Flex align="end" justify="space-between" wrap="wrap" gap="4" mb="5">
        <Box>
          <Text id="booking-hari-ini" tabIndex={-1} as="h2" fontSize="lg" fontWeight="600">
            Booking hari ini
          </Text>
          <Text color="fg.muted" fontSize="sm" mt="1">
            Tekan &quot;Pasien datang&quot; saat pasien tiba, lalu check-in untuk memeriksa identitas dan menerbitkan nomor
            antrean.
          </Text>
        </Box>
        <HStack align="end" gap="2" wrap="wrap">
          <Box>
            <SelectField
              name="status_booking_hari_ini"
              label="Status booking"
              emptyLabel="Semua status"
              key={status}
              initial={status}
              options={[
                { value: "booked", label: "Dipesan" },
                { value: "confirmed", label: "Dikonfirmasi" },
                { value: "checked_in", label: "Sudah check-in" },
                { value: "needs_reschedule", label: "Perlu jadwal ulang" },
                { value: "cancelled", label: "Dibatalkan" },
                { value: "no_show", label: "Tidak hadir" }
              ]}
              onChange={value => {
                setStatus(value);
                setOffset(0);
              }}
            />
          </Box>
          <Button variant="outline" size="sm" onClick={worklist.reload} disabled={worklist.loading}>
            Muat ulang
          </Button>
        </HStack>
      </Flex>
      {findBooking && (
        <Box mb="4">
          <RegistrationIdentity
            allowCreate={false}
            onSelect={value => {
              setPatient(value);
              setOffset(0);
              setStatus("");
              closeSearch();
            }}
          />
          <Button size="sm" variant="ghost" onClick={closeSearch}>
            Tutup pencarian
          </Button>
        </Box>
      )}
      {patient && (
        <HStack mb="4" flexWrap="wrap" gap="3">
          <Text fontSize="sm">
            Booking untuk <strong>{display(patient.name)}</strong> · RM {patient.mrn}
          </Text>
          <Button
            size="xs"
            variant="outline"
            onClick={() => {
              setPatient(null);
              setOffset(0);
            }}
          >
            Tampilkan semua pasien
          </Button>
        </HStack>
      )}
      {worklist.error && <Notice error>{worklist.error}</Notice>}
      {arrival.error && <Notice error>{arrival.error}</Notice>}
      {worklist.loading && <Text role="status">Memuat booking…</Text>}
      {worklist.data && !items.length && (
        <Text color="fg.muted" py="4">
          {status
            ? "Tidak ada booking pada filter ini."
            : patient
              ? "Pasien ini belum memiliki booking pada halaman ini untuk hari ini."
              : "Belum ada booking pada halaman ini untuk hari ini."}
        </Text>
      )}
      {items.length > 0 && (
        <Table.Root size="sm" aria-label="Booking rawat jalan hari ini" tableLayout="fixed">
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader>Pasien</Table.ColumnHeader>
              <Table.ColumnHeader display={{ base: "none", md: "table-cell" }}>Tujuan dan sesi</Table.ColumnHeader>
              <Table.ColumnHeader display={{ base: "none", md: "table-cell" }}>Status</Table.ColumnHeader>
              <Table.ColumnHeader textAlign="end" width={{ base: "36%", md: "22%" }}>
                Tindakan
              </Table.ColumnHeader>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {items.map(row => {
              const plan = row.schedule_snapshot;
              const destination = [
                plan.unit_snapshot?.name ?? plan.name,
                plan.doctor_snapshot?.name,
                scheduleTime.format(new Date(plan.starts_at)) + " WIB"
              ]
                .filter(Boolean)
                .join(" · ");
              const active = row.status === "booked" || row.status === "confirmed";
              return (
                <Table.Row key={row.id}>
                  <Table.Cell overflowWrap="anywhere">
                    <HStack gap="3" align="start">
                      <PatientAvatar name={row.patient_snapshot.canonical.name} size={34} />
                      <Box minW="0">
                        <Text fontWeight="600" fontSize="14px">
                          {display(row.patient_snapshot.canonical.name)}
                        </Text>
                        <Text fontSize="12px" color="fg.muted">
                          No. RM {row.patient_snapshot.canonical.mrn}
                        </Text>
                      </Box>
                    </HStack>
                    <Box display={{ base: "block", md: "none" }} mt="2">
                      <Text fontSize="xs" mb="1">
                        {destination}
                      </Text>
                      <Status value={row.status} />
                      {row.arrived_at && (
                        <Text fontSize="xs" mt="1">
                          Datang {clockLabel(row.arrived_at)} WIB
                        </Text>
                      )}
                    </Box>
                  </Table.Cell>
                  <Table.Cell display={{ base: "none", md: "table-cell" }}>{destination}</Table.Cell>
                  <Table.Cell display={{ base: "none", md: "table-cell" }}>
                    <Status value={row.status} />
                    {row.arrived_at && (
                      <Text fontSize="xs" color="fg.muted" mt="1">
                        Datang {clockLabel(row.arrived_at)} WIB
                      </Text>
                    )}
                  </Table.Cell>
                  <Table.Cell textAlign="end" px={{ base: "0", md: "3" }}>
                    {row.encounter_id ? (
                      <Flex direction="column" align="end" gap="2" overflowWrap="anywhere">
                        {session.permissions.includes("scope.read") && (
                          <Link prefetch={false} href={`/frontdesk/encounters/${row.encounter_id}`}>
                            <strong>Perjalanan pasien</strong>
                          </Link>
                        )}
                        <Link prefetch={false} href={`/frontdesk/encounters/${row.encounter_id}/tiket`}>
                          <u>Lihat nomor antrean</u>
                        </Link>
                      </Flex>
                    ) : active && canCheckIn ? (
                      <Flex direction="column" align="end" gap="2">
                        {canArrive(row, date, date, session.permissions) && (
                          <ArriveButton
                            busy={arrival.busy === row.id}
                            onClick={() => arrival.arrive(row, worklist.reload)}
                          />
                        )}
                        <Button asChild size="sm" variant="outline" colorPalette="brand">
                          <Link prefetch={false} href={`/frontdesk/bookings/${row.id}/check-in`}>
                            Check-in
                          </Link>
                        </Button>
                      </Flex>
                    ) : (
                      <Text fontSize="xs" color="fg.muted">
                        {row.status === "needs_reschedule" ? "Tinjau di Kelola booking" : "—"}
                      </Text>
                    )}
                  </Table.Cell>
                </Table.Row>
              );
            })}
          </Table.Body>
        </Table.Root>
      )}
      {(offset > 0 || items.length >= 20) && (
        <Pagination offset={offset} count={items.length} busy={worklist.loading} change={setOffset} />
      )}
    </Box>
  );
}

const LIMIT = 100;
function DeskStats({ date }: { date: string }) {
  const all = useDeskRead<ListResult<Booking>>(`frontdesk/bookings?date=${date}&limit=${LIMIT}&offset=0`);
  const items = all.data?.items ?? [],
    full = items.length >= LIMIT;
  const count = (match: (row: Booking) => boolean) =>
    all.error ? undefined : all.data ? `${items.filter(match).length}${full ? "+" : ""}` : undefined;
  const hint = all.error ? "Gagal memuat" : full ? `Dihitung dari ${LIMIT} booking pertama` : undefined;
  return (
    <Grid templateColumns="repeat(auto-fit, minmax(200px, 1fr))" gap="4" mb="5">
      <StatCard
        icon={CalendarCheck}
        label="Booking hari ini"
        value={all.error ? undefined : all.data ? countLabel(items.length, LIMIT) : undefined}
        loading={all.loading}
        hint={hint ?? "Semua status"}
      />
      <StatCard
        icon={Clock3}
        tone="warning"
        label="Belum check-in"
        value={count(row => row.status === "booked" || row.status === "confirmed")}
        loading={all.loading}
        hint={hint ?? "Dipesan atau dikonfirmasi"}
      />
      <StatCard
        icon={UserCheck}
        tone="success"
        label="Sudah check-in"
        value={count(row => row.status === "checked_in")}
        loading={all.loading}
        hint={hint ?? "Sudah mendapat nomor antrean"}
      />
      <StatCard
        icon={CalendarX2}
        tone="neutral"
        label="Tidak hadir atau batal"
        value={count(row => row.status === "no_show" || row.status === "cancelled")}
        loading={all.loading}
        hint={hint ?? "Tidak datang atau dibatalkan"}
      />
    </Grid>
  );
}

function Desk() {
  const session = useSession();
  const { permissions } = session;
  const [demo, setDemo] = useState<DemoRegistration>();
  const canCheckIn = permissions.includes("frontdesk.write") && permissions.includes("mpi.read");
  const [findBooking, setFindBooking] = useState(false);
  const date = jakartaInput(useDeskClock()).slice(0, 10);
  if (demo && canPrepareDemo(session)) return <WalkInPage demo={demo} cancelDemo={() => setDemo(undefined)} />;
  return (
    <>
      <PageIntro
        title="Loket hari ini"
        description={`${displayDay.format(new Date(date + "T12:00:00+07:00"))} · pilih pasien yang datang, periksa identitas, lalu terbitkan nomor antrean.`}
        action={
          <>
            <Button asChild size="sm" variant="outline" bg="white">
              <a href="#booking-hari-ini" onClick={() => setFindBooking(permissions.includes("mpi.read"))}>
                <CalendarDays size={15} />
                {canCheckIn ? "Check-in booking" : "Lihat booking"}
              </a>
            </Button>
            {canCheckIn && (
              <Button asChild size="sm" colorPalette="brand">
                <Link href="/frontdesk/daftar">
                  <UserRoundPlus size={16} />
                  Daftarkan pasien
                </Link>
              </Button>
            )}
          </>
        }
      />
      <FrontdeskNav />
      <DeskStats key={`stats-${date}`} date={date} />
      <DailyDemoPanel key={`demo-${date}`} date={date} register={setDemo} />
      <TodayBookings
        key={date}
        date={date}
        canCheckIn={canCheckIn}
        findBooking={findBooking}
        closeSearch={() => setFindBooking(false)}
      />
    </>
  );
}

export function TodayDesk() {
  return (
    <FrontdeskGate>
      <Desk />
    </FrontdeskGate>
  );
}
