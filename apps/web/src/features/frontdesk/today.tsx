"use client";

import Link from "next/link";
import { useState } from "react";
import { Box, Button, Flex, HStack, Table, Text } from "@chakra-ui/react";
import { CalendarDays, UserRoundPlus } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import type { Patient } from "@/features/mpi/types";
import { RegistrationIdentity } from "./registration-identity";
import { useDeskClock, useDeskRead } from "./desk-read";
import { FrontdeskGate, FrontdeskNav, jakartaInput, Pagination, SelectField, Status } from "./shared";
import type { Booking, ListResult } from "./types";

const scheduleTime = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
const displayDay = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", weekday: "long", day: "numeric", month: "long", year: "numeric" });

function TodayBookings({ date, canCheckIn, findBooking, closeSearch }: { date: string; canCheckIn: boolean; findBooking: boolean; closeSearch: () => void }) {
  const session = useSession();
  const [patient, setPatient] = useState<Patient | null>(null);
  const [status, setStatus] = useState("");
  const [offset, setOffset] = useState(0);
  const query = new URLSearchParams({ date, limit: "20", offset: String(offset), status });
  const worklist = useDeskRead<ListResult<Booking>>(
    `frontdesk/bookings${patient ? "/search" : ""}?${query}`,
    patient ? JSON.stringify({ patient_id: patient.id }) : undefined,
    patient ? session.csrf_token : undefined,
  );
  const items = worklist.data?.items ?? [];
  return <Box as="section" border="1px solid #DAE1E7" bg="white" borderRadius="xl" p={{ base: "4", md: "6" }}>
    <Flex align="end" justify="space-between" wrap="wrap" gap="4" mb="5">
      <Box><Text id="booking-hari-ini" tabIndex={-1} as="h2" fontSize="lg" fontWeight="600">Booking hari ini</Text>
        <Text color="fg.muted" fontSize="sm" mt="1">Pilih pasien yang datang untuk memeriksa identitas dan menerbitkan nomor antrean.</Text></Box>
      <HStack align="end" gap="2" wrap="wrap">
        <Box><SelectField name="status_booking_hari_ini" label="Status booking" emptyLabel="Semua status" key={status} initial={status}
          options={[{ value: "booked", label: "Dipesan" }, { value: "confirmed", label: "Dikonfirmasi" }, { value: "checked_in", label: "Sudah check-in" }, { value: "needs_reschedule", label: "Perlu jadwal ulang" }, { value: "cancelled", label: "Dibatalkan" }, { value: "no_show", label: "Tidak hadir" }]}
          onChange={value => { setStatus(value); setOffset(0); }} /></Box>
        <Button variant="outline" size="sm" onClick={worklist.reload} disabled={worklist.loading}>Muat ulang</Button>
      </HStack>
    </Flex>
    {findBooking && <Box mb="4">
      <RegistrationIdentity allowCreate={false} onSelect={value => { setPatient(value); setOffset(0); setStatus(""); closeSearch(); }} />
      <Button size="sm" variant="ghost" onClick={closeSearch}>Tutup pencarian</Button>
    </Box>}
    {patient && <HStack mb="4" flexWrap="wrap" gap="3">
      <Text fontSize="sm">Booking untuk <strong>{patient.name}</strong> · RM {patient.mrn}</Text>
      <Button size="xs" variant="outline" onClick={() => { setPatient(null); setOffset(0); }}>Tampilkan semua pasien</Button>
    </HStack>}
    {worklist.error && <Notice error>{worklist.error}</Notice>}
    {worklist.loading && <Text role="status">Memuat booking…</Text>}
    {worklist.data && !items.length && <Text color="fg.muted" py="4">{status ? "Tidak ada booking pada filter ini." : patient ? "Pasien ini belum memiliki booking pada halaman ini untuk hari ini." : "Belum ada booking pada halaman ini untuk hari ini."}</Text>}
    {items.length > 0 && <Table.Root size="sm" aria-label="Booking rawat jalan hari ini" tableLayout="fixed">
      <Table.Header><Table.Row>
        <Table.ColumnHeader>Pasien</Table.ColumnHeader>
        <Table.ColumnHeader display={{ base: "none", md: "table-cell" }}>Tujuan dan sesi</Table.ColumnHeader>
        <Table.ColumnHeader display={{ base: "none", md: "table-cell" }}>Status</Table.ColumnHeader>
        <Table.ColumnHeader textAlign="end" width={{ base: "36%", md: "22%" }}>Tindakan</Table.ColumnHeader>
      </Table.Row></Table.Header>
      <Table.Body>{items.map(row => {
        const plan = row.schedule_snapshot;
        const destination = [plan.unit_snapshot?.name ?? plan.name, plan.doctor_snapshot?.name, scheduleTime.format(new Date(plan.starts_at)) + " WIB"].filter(Boolean).join(" · ");
        const active = row.status === "booked" || row.status === "confirmed";
        return <Table.Row key={row.id}>
          <Table.Cell overflowWrap="anywhere"><Text fontWeight="600">{row.patient_snapshot.canonical.name}</Text><Text fontSize="xs">RM {row.patient_snapshot.canonical.mrn}</Text>
            <Box display={{ base: "block", md: "none" }} mt="2"><Text fontSize="xs" mb="1">{destination}</Text><Status value={row.status} /></Box>
          </Table.Cell>
          <Table.Cell display={{ base: "none", md: "table-cell" }}>{destination}</Table.Cell>
          <Table.Cell display={{ base: "none", md: "table-cell" }}><Status value={row.status} /></Table.Cell>
          <Table.Cell textAlign="end" px={{ base: "0", md: "3" }}>
            {row.encounter_id ? <Link prefetch={false} href={`/frontdesk/encounters/${row.encounter_id}/tiket`}><u>Lihat nomor antrean</u></Link>
              : active && canCheckIn ? <Button asChild size="sm" variant="outline" colorPalette="brand"><Link prefetch={false} href={`/frontdesk/bookings/${row.id}/check-in`}>Check-in</Link></Button>
              : <Text fontSize="xs" color="fg.muted">{row.status === "needs_reschedule" ? "Tinjau di Kelola booking" : "—"}</Text>}
          </Table.Cell>
        </Table.Row>;
      })}</Table.Body>
    </Table.Root>}
    {(offset > 0 || items.length >= 20) && <Pagination offset={offset} count={items.length} busy={worklist.loading} change={setOffset} />}
  </Box>;
}

function Desk() {
  const { permissions } = useSession();
  const canCheckIn = permissions.includes("frontdesk.write") && permissions.includes("mpi.read");
  const [findBooking, setFindBooking] = useState(false);
  const date = jakartaInput(useDeskClock()).slice(0, 10);
  return <>
    <Flex justify="space-between" align={{ base: "start", lg: "end" }} direction={{ base: "column", lg: "row" }} gap="5" mb="6">
      <Box><Text as="h1" fontFamily="Georgia, serif" fontSize={{ base: "30px", md: "36px" }} letterSpacing="-1px">Loket hari ini</Text>
        <HStack color="fg.muted" fontSize="sm" mt="1"><CalendarDays size={15} /><Text>{displayDay.format(new Date(date + "T12:00:00+07:00"))}</Text></HStack>
      </Box>
      <HStack gap="2" flexWrap="wrap">
        {canCheckIn && <Button asChild colorPalette="brand"><Link href="/frontdesk/daftar"><UserRoundPlus size={16} />Daftarkan pasien</Link></Button>}
        <Button asChild variant="outline"><a href="#booking-hari-ini" onClick={() => setFindBooking(permissions.includes("mpi.read"))}>{canCheckIn ? "Check-in booking" : "Lihat booking"}</a></Button>
      </HStack>
    </Flex>
    <FrontdeskNav />
    <TodayBookings key={date} date={date} canCheckIn={canCheckIn} findBooking={findBooking} closeSearch={() => setFindBooking(false)} />
  </>;
}

export function TodayDesk() { return <FrontdeskGate><Desk /></FrontdeskGate>; }
