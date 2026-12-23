"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { Box, Button, Flex, Grid, HStack, Input, Menu, NativeSelect, Portal, Text } from "@chakra-ui/react";
import { CalendarClock, ChevronRight, FileCheck2, FileWarning, Search, Users } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { PatientAvatar } from "@/components/platform/patient-header";
import { usePrivacy } from "@/components/platform/privacy";
import { StatCard } from "@/components/platform/stat-card";
import { toneColors, type Tone } from "@/components/platform/status-badge";
import { apiRequest } from "@/lib/api/client";
import { useArrive } from "./arrive";
import { useDeskClock, useDeskRead } from "./desk-read";
import { clockLabel, minutesLabel } from "./visit-times";
import { errorMessage, FrontdeskGate, FrontdeskNav, jakartaInput, useIdempotency } from "./shared";
import {
  ageLabel,
  boardComplaintText,
  boardPageURL,
  boardQuery,
  boardTabs,
  cardActions,
  dayHint,
  dutyLabel,
  journeySteps,
  journeySummary,
  readBoardParams,
  cardHref,
  sepLabel,
  sexLabel,
  statusLabel,
  tabBookings,
  tabCount,
  visitLabel,
  waitLabel,
  waitMinutes,
  type Board,
  type BoardBooking,
  type BoardWait,
  type BoardParams,
  type BoardDoctor,
  type BoardTab,
  type BoardMode,
  type StageState,
  type StatusTone
} from "./outpatient-board";

const clock = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
const statusTone: Record<StatusTone, Tone> = {
  waiting: "warning",
  arrived: "success",
  attention: "danger",
  closed: "neutral"
};
const chip = (tone: Tone) => ({ bg: toneColors[tone].bg, color: toneColors[tone].fg });

function Chip({
  children,
  bg = toneColors.neutral.bg,
  color = toneColors.neutral.fg
}: {
  children: React.ReactNode;
  bg?: string;
  color?: string;
}) {
  return (
    <Box
      as="span"
      display="inline-block"
      px="2"
      py="0.5"
      borderRadius="full"
      bg={bg}
      color={color}
      fontSize="11px"
      fontWeight="600"
      lineHeight="1.5"
    >
      {children}
    </Box>
  );
}

const stageTone: Record<StageState, Tone> = { done: "success", pending: "warning", none: "neutral" };

// A2. Jejak tahap kunjungan; warna dan teks bersama, bukan warna saja.
function JourneyTrail({ booking }: { booking: BoardBooking }) {
  const steps = journeySteps(booking);
  return (
    <Flex
      gap="1"
      mt="2"
      flexWrap="wrap"
      aria-label={`Perjalanan: ${journeySummary(steps)}`}
      data-testid="board-journey"
    >
      {steps.map(step => (
        <HStack
          key={step.key}
          gap="1"
          px="1.5"
          py="0.5"
          borderRadius="md"
          bg={step.state === "none" ? "transparent" : toneColors[stageTone[step.state]].bg}
          color={step.state === "none" ? "fg.subtle" : toneColors[stageTone[step.state]].fg}
          fontSize="10px"
          fontWeight={step.state === "none" ? "500" : "650"}
          data-state={step.state}
        >
          <Box
            as="span"
            w="1.5"
            h="1.5"
            borderRadius="full"
            bg="currentColor"
            opacity={step.state === "none" ? 0.4 : 1}
          />
          {step.label}
        </HStack>
      ))}
    </Flex>
  );
}

// I3. Lama tunggu saat ini. Angka saja: batas "terlalu lama" belum ditetapkan RS.
function WaitLine({ wait }: { wait: BoardWait }) {
  const now = useDeskClock();
  return (
    <Text fontSize="12px" mt="2" data-testid="board-wait" fontVariantNumeric="tabular-nums">
      <Box as="span" fontWeight="650">
        {waitLabel(wait)} {minutesLabel(waitMinutes(wait.since, now))}
      </Box>{" "}
      <Box as="span" color="fg.muted">
        sejak {clockLabel(wait.since)}
      </Box>
    </Text>
  );
}

type CardProps = {
  booking: BoardBooking;
  canCheckIn: boolean;
  from: string;
  permissions: readonly string[];
  call: (b: BoardBooking) => void;
  arrive: (b: BoardBooking) => void;
  today: boolean;
  calling: boolean;
  mode: BoardMode;
};

function PatientCard({ booking, canCheckIn, from, permissions, call, arrive, today, calling, mode }: CardProps) {
  const { display } = usePrivacy();
  const status = statusLabel(booking.status, !!booking.arrived_at),
    sep = sepLabel(booking),
    href = cardHref(booking, canCheckIn, from, mode);
  const actions = cardActions(booking, permissions, from, mode, today);
  const name = display(booking.patient_name);
  const body = (
    <Box p="3">
      <Text fontSize="13px" fontWeight="650" overflowWrap="anywhere">
        {name}
      </Text>
      <Text fontSize="11px" color="fg.muted" mt="0.5">
        {sexLabel(booking.sex)} · {ageLabel(booking.age)}
      </Text>
      <Text fontSize="11px" color="fg.muted">
        No. RM {booking.mrn || "—"}
        {booking.queue ? ` · Antrean ${booking.queue.number}` : ""}
      </Text>
      <HStack gap="1.5" mt="2" flexWrap="wrap">
        <Chip {...chip(booking.payer === "bpjs" ? "success" : "primary")}>
          {booking.payer === "bpjs" ? "BPJS" : booking.payer_name}
        </Chip>
        <Chip>{visitLabel(booking.visit)}</Chip>
        <Chip {...chip(statusTone[status.tone])}>{status.label}</Chip>
      </HStack>
      {booking.complaint && (
        <Text fontSize="11px" mt="1.5" overflowWrap="anywhere" data-testid="board-complaint">
          <Box as="span" fontWeight="650">
            Keluhan:
          </Box>{" "}
          {boardComplaintText(booking.complaint)}
        </Text>
      )}
      {sep && (
        <Text
          fontSize="11px"
          mt="1.5"
          color={toneColors[booking.sep_reference ? "success" : "warning"].fg}
          overflowWrap="anywhere"
        >
          {sep}
        </Text>
      )}
      {booking.wait && <WaitLine wait={booking.wait} />}
      <JourneyTrail booking={booking} />
    </Box>
  );
  return (
    <Flex
      bg="white"
      border="1px solid #DAE1E7"
      borderRadius="lg"
      overflow="hidden"
      align="stretch"
      data-testid="board-card"
      _hover={href ? { borderColor: "brand.300", boxShadow: "0 4px 12px rgba(15,37,55,.08)" } : undefined}
    >
      <Box flex="1" minW="0">
        {href ? (
          <Link href={href} aria-label={`${name}: ${status.label}`} style={{ display: "block" }}>
            {body}
          </Link>
        ) : (
          body
        )}
      </Box>
      {actions.length > 0 && (
        <Menu.Root positioning={{ placement: "right-start" }}>
          <Menu.Trigger asChild>
            <Button
              aria-label={`Aksi untuk ${name}`}
              data-testid="board-card-menu"
              h="auto"
              minW="7"
              w="7"
              px="0"
              borderRadius="0"
              bg="brand.600"
              color="white"
              _hover={{ bg: "brand.700" }}
              loading={calling}
            >
              <ChevronRight size={16} />
            </Button>
          </Menu.Trigger>
          <Portal>
            <Menu.Positioner>
              <Menu.Content minW="200px">
                {actions.map(action =>
                  action.href ? (
                    <Menu.Item key={action.key} value={action.key} asChild>
                      <Link href={action.href}>{action.label}</Link>
                    </Menu.Item>
                  ) : (
                    <Menu.Item
                      key={action.key}
                      value={action.key}
                      onSelect={() => (action.key === "arrive" ? arrive(booking) : call(booking))}
                    >
                      {action.label}
                    </Menu.Item>
                  )
                )}
              </Menu.Content>
            </Menu.Positioner>
          </Portal>
        </Menu.Root>
      )}
    </Flex>
  );
}

function DoctorColumn({
  doctor,
  canCheckIn,
  from,
  permissions,
  call,
  arrive,
  today,
  calling,
  mode
}: {
  doctor: BoardDoctor;
  canCheckIn: boolean;
  from: string;
  permissions: readonly string[];
  call: (b: BoardBooking) => void;
  arrive: (b: BoardBooking) => void;
  today: boolean;
  calling: string;
  mode: BoardMode;
}) {
  const [tab, setTab] = useState<BoardTab>("all");
  const rows = tabBookings(doctor, tab);
  return (
    <Box
      as="section"
      aria-label={`Antrean ${doctor.name}`}
      data-testid="board-column"
      flex={{ base: "0 0 86vw", sm: "0 0 300px" }}
      scrollSnapAlign="start"
      bg="#F4F7F9"
      border="1px solid #DAE1E7"
      borderRadius="xl"
      p="3"
      minW="0"
    >
      <HStack gap="3" bg="white" border="1px solid #DAE1E7" borderRadius="lg" p="3" mb="3" align="start">
        <PatientAvatar name={doctor.name} size={36} />
        <Box minW="0">
          <Text fontSize="13px" fontWeight="650" overflowWrap="anywhere">
            {doctor.name || "Dokter"}
          </Text>
          <Text fontSize="11px" color="fg.muted" overflowWrap="anywhere">
            {doctor.units.join(", ") || "—"}
          </Text>
          <Text fontSize="11px" color="fg.muted">
            {doctor.starts_at
              ? `${clock.format(new Date(doctor.starts_at))}–${clock.format(new Date(doctor.ends_at))} WIB · `
              : ""}
            {doctor.counts.total}
            {doctor.quota ? `/${doctor.quota}` : ""} pasien
          </Text>
        </Box>
      </HStack>
      <Grid templateColumns="repeat(3, 1fr)" gap="1" mb="3" role="tablist" aria-label="Saring penjamin">
        {boardTabs.map(([key, label]) => (
          <Button
            key={key}
            size="xs"
            role="tab"
            aria-selected={tab === key}
            variant={tab === key ? "solid" : "outline"}
            colorPalette="brand"
            bg={tab === key ? undefined : "white"}
            onClick={() => setTab(key)}
          >
            {label} ({tabCount(doctor, key)})
          </Button>
        ))}
      </Grid>
      <Flex direction="column" gap="2">
        {rows.map(row => (
          <PatientCard
            key={row.id}
            booking={row}
            canCheckIn={canCheckIn}
            from={from}
            permissions={permissions}
            call={call}
            arrive={arrive}
            today={today}
            calling={calling === row.id}
            mode={mode}
          />
        ))}
        {!rows.length && (
          <Flex
            direction="column"
            align="center"
            justify="center"
            gap="2"
            py="8"
            bg="white"
            border="1px dashed #CBD5DD"
            borderRadius="lg"
            color="fg.muted"
          >
            <CalendarClock size={28} />
            <Text fontSize="12px">Belum ada antrean</Text>
          </Flex>
        )}
      </Flex>
    </Box>
  );
}

function BoardContent({ mode }: { mode: BoardMode }) {
  const session = useSession();
  const nurse = mode === "nurse";
  const canCheckIn =
    !nurse && session.permissions.includes("frontdesk.write") && session.permissions.includes("mpi.read");
  const today = jakartaInput(useDeskClock()).slice(0, 10);
  // Pilihan tersimpan di alamat halaman agar kembali dari check-in membuka papan yang sama.
  const router = useRouter(),
    search = useSearchParams();
  const { date: day, doctor, q } = readBoardParams(new URLSearchParams(search.toString()), today);
  const [text, setText] = useState(q);
  const update = (change: Partial<BoardParams>) =>
    router.replace(boardPageURL({ date: day, doctor, q, ...change }, today, mode), { scroll: false });
  const board = useDeskRead<Board>(boardQuery(day, doctor, q, mode));
  const doctors = useDeskRead<Board>(boardQuery(day, "", "", mode));
  const summary = board.data?.summary,
    hint = board.error ? "Gagal memuat" : undefined;
  const idempotencyKey = useIdempotency();
  const [calling, setCalling] = useState(""),
    [callError, setCallError] = useState(""),
    [called, setCalled] = useState("");
  const arrival = useArrive();
  const arrive = (b: BoardBooking) => {
    setCalled("");
    setCallError("");
    void arrival.arrive(b, board.reload);
  };
  // A1. Memanggil antrean dari papan memakai aturan antrean yang sama (versi tiket, idempoten).
  async function call(b: BoardBooking) {
    if (!b.queue || calling) return;
    const payload = { version: b.queue.version, reason: "" };
    setCalling(b.id);
    setCallError("");
    setCalled("");
    try {
      await apiRequest(
        `frontdesk/queue/${b.queue.ticket_id}/call`,
        {
          method: "POST",
          body: JSON.stringify({
            ...payload,
            idempotency_key: idempotencyKey({ ticket: b.queue.ticket_id, action: "call", ...payload })
          })
        },
        session.csrf_token
      );
      setCalled(`Antrean ${b.queue.number} dipanggil.`);
      board.reload();
    } catch (error) {
      setCallError(errorMessage(error));
      board.reload();
    } finally {
      setCalling("");
    }
  }
  return (
    <>
      {nurse ? (
        <PageIntro
          title="Papan perawat rawat jalan"
          description="Pasien rawat jalan per dokter di unit tempat Anda bertugas, untuk satu hari layanan."
        />
      ) : (
        <PageIntro
          title="Papan rawat jalan"
          description="Pasien rawat jalan per dokter untuk satu hari layanan: penjamin, referensi SEP dan status kedatangan."
        />
      )}
      {nurse ? (
        board.data && (
          <Box mb="4" data-testid="board-duty">
            <Notice>{dutyLabel(board.data.duty_units)}</Notice>
          </Box>
        )
      ) : (
        <FrontdeskNav />
      )}
      <Flex
        as="form"
        gap="3"
        mb="5"
        flexWrap="wrap"
        align="end"
        onSubmit={event => {
          event.preventDefault();
          update({ q: text.trim() });
        }}
      >
        <Box>
          <Text fontSize="11px" color="fg.muted" mb="1">
            Tanggal layanan
          </Text>
          <Input
            type="date"
            size="sm"
            bg="white"
            value={day}
            onChange={event => event.target.value && update({ date: event.target.value })}
            aria-label="Tanggal layanan"
          />
        </Box>
        <Box minW={{ base: "100%", sm: "220px" }}>
          <Text fontSize="11px" color="fg.muted" mb="1">
            Dokter
          </Text>
          <NativeSelect.Root size="sm">
            <NativeSelect.Field
              bg="white"
              value={doctor}
              onChange={event => update({ doctor: event.target.value })}
              aria-label="Dokter"
            >
              <option value="">Semua dokter</option>
              {(doctors.data?.doctors ?? []).map(d => (
                <option key={d.doctor_staff_id} value={d.doctor_staff_id}>
                  {d.name}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
        </Box>
        <Box flex="1" minW={{ base: "100%", sm: "220px" }}>
          <Text fontSize="11px" color="fg.muted" mb="1">
            Cari pasien
          </Text>
          <HStack>
            <Input
              size="sm"
              bg="white"
              value={text}
              onChange={event => setText(event.target.value)}
              placeholder="Nama atau No. RM (min. 2 huruf)"
              aria-label="Cari nama atau No. RM"
              maxLength={80}
            />
            <Button type="submit" size="sm" variant="outline" bg="white">
              <Search size={14} />
              Cari
            </Button>
            {q && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  setText("");
                  update({ q: "" });
                }}
              >
                Hapus
              </Button>
            )}
          </HStack>
        </Box>
      </Flex>
      <Grid templateColumns={{ base: "1fr", md: "repeat(3, 1fr)" }} gap="3" mb="2">
        <StatCard
          icon={Users}
          label="Jumlah pasien BPJS"
          value={summary ? String(summary.bpjs) : undefined}
          loading={board.loading}
          hint={hint ?? dayHint(summary?.total ?? 0, day, today)}
        />
        <StatCard
          icon={FileCheck2}
          tone="success"
          label="Punya referensi SEP"
          value={summary ? String(summary.bpjs_with_sep_reference) : undefined}
          loading={board.loading}
          hint={hint ?? "Dicatat petugas"}
        />
        <StatCard
          icon={FileWarning}
          tone="danger"
          label="Belum punya referensi SEP"
          value={summary ? String(summary.bpjs_without_sep_reference) : undefined}
          loading={board.loading}
          hint={hint ?? "Pasien BPJS"}
        />
      </Grid>
      <Text fontSize="11px" color="fg.muted" mb="5">
        {board.data?.sep_note ?? "Referensi SEP dicatat petugas; belum ada koneksi VClaim BPJS."}
      </Text>
      {board.error && <Notice error>{board.error}</Notice>}
      {callError && <Notice error>{callError}</Notice>}
      {arrival.error && <Notice error>{arrival.error}</Notice>}
      {called && <Notice>{called}</Notice>}
      {board.data && !board.data.doctors.length && !(nurse && !board.data.duty_units?.length) && (
        <Notice>Belum ada jadwal praktik terbit atau booking pada tanggal ini.</Notice>
      )}
      <Flex gap="3" overflowX="auto" pb="3" scrollSnapType="x mandatory" align="start" data-testid="board-columns">
        {(board.data?.doctors ?? []).map(d => (
          <DoctorColumn
            key={d.doctor_staff_id}
            doctor={d}
            canCheckIn={canCheckIn}
            from={boardPageURL({ date: day, doctor, q }, "", mode)}
            permissions={session.permissions}
            call={call}
            arrive={arrive}
            today={day === today}
            calling={calling || arrival.busy}
            mode={mode}
          />
        ))}
      </Flex>
    </>
  );
}

export function OutpatientBoardPage() {
  return (
    <FrontdeskGate>
      <BoardContent mode="desk" />
    </FrontdeskGate>
  );
}

// A3. Papan perawat: server membatasi isinya pada unit dengan penugasan aktif.
export function NurseBoardPage() {
  const session = useSession();
  return session.permissions.includes("care.read") ? (
    <BoardContent mode="nurse" />
  ) : (
    <Notice>Papan perawat memerlukan akses keperawatan.</Notice>
  );
}
