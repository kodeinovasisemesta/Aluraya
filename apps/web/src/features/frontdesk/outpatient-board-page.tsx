"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { Box, Button, Flex, Grid, HStack, Input, NativeSelect, Text } from "@chakra-ui/react";
import { CalendarClock, ChevronRight, FileCheck2, FileWarning, Search, Users } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { PatientAvatar } from "@/components/platform/patient-header";
import { usePrivacy } from "@/components/platform/privacy";
import { StatCard } from "@/components/platform/stat-card";
import { toneColors, type Tone } from "@/components/platform/status-badge";
import { useDeskClock, useDeskRead } from "./desk-read";
import { FrontdeskGate, FrontdeskNav, jakartaInput } from "./shared";
import { ageLabel, boardPageURL, boardQuery, boardTabs, dayHint, readBoardParams, cardHref, sepLabel, sexLabel, statusLabel, tabBookings, tabCount, visitLabel, type Board, type BoardBooking, type BoardParams, type BoardDoctor, type BoardTab, type StatusTone } from "./outpatient-board";

const clock = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
const statusTone: Record<StatusTone, Tone> = { waiting: "warning", arrived: "success", attention: "danger", closed: "neutral" };
const chip = (tone: Tone) => ({ bg: toneColors[tone].bg, color: toneColors[tone].fg });

function Chip({ children, bg = toneColors.neutral.bg, color = toneColors.neutral.fg }: { children: React.ReactNode; bg?: string; color?: string }) {
  return <Box as="span" display="inline-block" px="2" py="0.5" borderRadius="full" bg={bg} color={color} fontSize="11px" fontWeight="600" lineHeight="1.5">{children}</Box>;
}

function PatientCard({ booking, canCheckIn, from }: { booking: BoardBooking; canCheckIn: boolean; from: string }) {
  const { display } = usePrivacy();
  const status = statusLabel(booking.status), sep = sepLabel(booking), href = cardHref(booking, canCheckIn, from);
  const body = <Flex gap="2" align="stretch">
    <Box flex="1" minW="0" p="3">
      <Text fontSize="13px" fontWeight="650" overflowWrap="anywhere">{display(booking.patient_name)}</Text>
      <Text fontSize="11px" color="fg.muted" mt="0.5">{sexLabel(booking.sex)} · {ageLabel(booking.age)}</Text>
      <Text fontSize="11px" color="fg.muted">No. RM {booking.mrn || "—"}</Text>
      <HStack gap="1.5" mt="2" flexWrap="wrap">
        <Chip {...chip(booking.payer === "bpjs" ? "success" : "primary")}>{booking.payer === "bpjs" ? "BPJS" : booking.payer_name}</Chip>
        <Chip>{visitLabel(booking.visit)}</Chip>
        <Chip {...chip(statusTone[status.tone])}>{status.label}</Chip>
      </HStack>
      {sep && <Text fontSize="11px" mt="1.5" color={toneColors[booking.sep_reference ? "success" : "warning"].fg} overflowWrap="anywhere">{sep}</Text>}
    </Box>
    {href && <Flex align="center" justify="center" w="7" bg="brand.600" color="white" borderRightRadius="lg" flexShrink={0}><ChevronRight size={16} /></Flex>}
  </Flex>;
  const frame = { bg: "white", border: "1px solid #DAE1E7", borderRadius: "lg", overflow: "hidden" } as const;
  return href
    ? <Box asChild {...frame} _hover={{ borderColor: "brand.300", boxShadow: "0 4px 12px rgba(15,37,55,.08)" }}><Link href={href} aria-label={`${display(booking.patient_name)}: ${status.label}`} data-testid="board-card">{body}</Link></Box>
    : <Box {...frame} data-testid="board-card">{body}</Box>;
}

function DoctorColumn({ doctor, canCheckIn, from }: { doctor: BoardDoctor; canCheckIn: boolean; from: string }) {
  const [tab, setTab] = useState<BoardTab>("all");
  const rows = tabBookings(doctor, tab);
  return <Box as="section" aria-label={`Antrean ${doctor.name}`} data-testid="board-column" flex={{ base: "0 0 86vw", sm: "0 0 300px" }} scrollSnapAlign="start" bg="#F4F7F9" border="1px solid #DAE1E7" borderRadius="xl" p="3" minW="0">
    <HStack gap="3" bg="white" border="1px solid #DAE1E7" borderRadius="lg" p="3" mb="3" align="start">
      <PatientAvatar name={doctor.name} size={36} />
      <Box minW="0">
        <Text fontSize="13px" fontWeight="650" overflowWrap="anywhere">{doctor.name || "Dokter"}</Text>
        <Text fontSize="11px" color="fg.muted" overflowWrap="anywhere">{doctor.units.join(", ") || "—"}</Text>
        <Text fontSize="11px" color="fg.muted">{doctor.starts_at ? `${clock.format(new Date(doctor.starts_at))}–${clock.format(new Date(doctor.ends_at))} WIB · ` : ""}{doctor.counts.total}{doctor.quota ? `/${doctor.quota}` : ""} pasien</Text>
      </Box>
    </HStack>
    <Grid templateColumns="repeat(3, 1fr)" gap="1" mb="3" role="tablist" aria-label="Saring penjamin">
      {boardTabs.map(([key, label]) => <Button key={key} size="xs" role="tab" aria-selected={tab === key} variant={tab === key ? "solid" : "outline"} colorPalette="brand" bg={tab === key ? undefined : "white"} onClick={() => setTab(key)}>{label} ({tabCount(doctor, key)})</Button>)}
    </Grid>
    <Flex direction="column" gap="2">
      {rows.map(row => <PatientCard key={row.id} booking={row} canCheckIn={canCheckIn} from={from} />)}
      {!rows.length && <Flex direction="column" align="center" justify="center" gap="2" py="8" bg="white" border="1px dashed #CBD5DD" borderRadius="lg" color="fg.muted"><CalendarClock size={28} /><Text fontSize="12px">Belum ada antrean</Text></Flex>}
    </Flex>
  </Box>;
}

function BoardContent() {
  const session = useSession();
  const canCheckIn = session.permissions.includes("frontdesk.write") && session.permissions.includes("mpi.read");
  const today = jakartaInput(useDeskClock()).slice(0, 10);
  // Pilihan tersimpan di alamat halaman agar kembali dari check-in membuka papan yang sama.
  const router = useRouter(), search = useSearchParams();
  const { date: day, doctor, q } = readBoardParams(new URLSearchParams(search.toString()), today);
  const [text, setText] = useState(q);
  const update = (change: Partial<BoardParams>) => router.replace(boardPageURL({ date: day, doctor, q, ...change }, today), { scroll: false });
  const board = useDeskRead<Board>(boardQuery(day, doctor, q));
  const doctors = useDeskRead<Board>(boardQuery(day, "", ""));
  const summary = board.data?.summary, hint = board.error ? "Gagal memuat" : undefined;
  return <>
    <PageIntro title="Papan rawat jalan" description="Pasien rawat jalan per dokter untuk satu hari layanan: penjamin, referensi SEP dan status kedatangan." />
    <FrontdeskNav />
    <Flex as="form" gap="3" mb="5" flexWrap="wrap" align="end" onSubmit={event => { event.preventDefault(); update({ q: text.trim() }); }}>
      <Box><Text fontSize="11px" color="fg.muted" mb="1">Tanggal layanan</Text><Input type="date" size="sm" bg="white" value={day} onChange={event => event.target.value && update({ date: event.target.value })} aria-label="Tanggal layanan" /></Box>
      <Box minW={{ base: "100%", sm: "220px" }}><Text fontSize="11px" color="fg.muted" mb="1">Dokter</Text>
        <NativeSelect.Root size="sm"><NativeSelect.Field bg="white" value={doctor} onChange={event => update({ doctor: event.target.value })} aria-label="Dokter"><option value="">Semua dokter</option>{(doctors.data?.doctors ?? []).map(d => <option key={d.doctor_staff_id} value={d.doctor_staff_id}>{d.name}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Box>
      <Box flex="1" minW={{ base: "100%", sm: "220px" }}><Text fontSize="11px" color="fg.muted" mb="1">Cari pasien</Text>
        <HStack><Input size="sm" bg="white" value={text} onChange={event => setText(event.target.value)} placeholder="Nama atau No. RM (min. 2 huruf)" aria-label="Cari nama atau No. RM" maxLength={80} /><Button type="submit" size="sm" variant="outline" bg="white"><Search size={14} />Cari</Button>{q && <Button size="sm" variant="ghost" onClick={() => { setText(""); update({ q: "" }); }}>Hapus</Button>}</HStack></Box>
    </Flex>
    <Grid templateColumns={{ base: "1fr", md: "repeat(3, 1fr)" }} gap="3" mb="2">
      <StatCard icon={Users} label="Jumlah pasien BPJS" value={summary ? String(summary.bpjs) : undefined} loading={board.loading} hint={hint ?? dayHint(summary?.total ?? 0, day, today)} />
      <StatCard icon={FileCheck2} tone="success" label="Punya referensi SEP" value={summary ? String(summary.bpjs_with_sep_reference) : undefined} loading={board.loading} hint={hint ?? "Dicatat petugas"} />
      <StatCard icon={FileWarning} tone="danger" label="Belum punya referensi SEP" value={summary ? String(summary.bpjs_without_sep_reference) : undefined} loading={board.loading} hint={hint ?? "Pasien BPJS"} />
    </Grid>
    <Text fontSize="11px" color="fg.muted" mb="5">{board.data?.sep_note ?? "Referensi SEP dicatat petugas; belum ada koneksi VClaim BPJS."}</Text>
    {board.error && <Notice error>{board.error}</Notice>}
    {board.data && !board.data.doctors.length && <Notice>Belum ada jadwal praktik terbit atau booking pada tanggal ini.</Notice>}
    <Flex gap="3" overflowX="auto" pb="3" scrollSnapType="x mandatory" align="start" data-testid="board-columns">
      {(board.data?.doctors ?? []).map(d => <DoctorColumn key={d.doctor_staff_id} doctor={d} canCheckIn={canCheckIn} from={boardPageURL({ date: day, doctor, q }, "")} />)}
    </Flex>
  </>;
}

export function OutpatientBoardPage() { return <FrontdeskGate><BoardContent /></FrontdeskGate>; }
