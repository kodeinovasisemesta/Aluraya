"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Badge, Box, Button, chakra, Flex, Grid, HStack, Table, Text } from "@chakra-ui/react";
import { RefreshCw } from "lucide-react";
import { apiRequest } from "@/lib/api/client";
import { usePrivacy } from "@/components/platform/privacy";
import { useSession } from "@/components/platform/shell";
import { Feedback, Pagination } from "@/features/billing/shared";
import { AcuteStatus, episodeBase } from "./shared";
import type { Episode } from "./types";
import { TRIAGE_CODES, triageSummary } from "./triage-summary";
import { TakeOverForm } from "./doctor-duty";
import { canTakeOver, takeDelegatedNote } from "./doctor-duty-rules";
import { ConsultationInbox } from "./consultations";

type Triage = { level_code: string; at: string; by_nurse: boolean };
type BoardResult = { items: Episode[]; has_more?: boolean; triage?: Record<string, Triage> };

// Warna kategori triase: ATS 1–2 merah, 3 kuning, 4–5 hijau, hitam = meninggal.
const triageStyle: Record<string, { label: string; bg: string; fg: string }> = {
  ATS1: { label: "1 · Resusitasi", bg: "#b42318", fg: "white" },
  ATS2: { label: "2 · Emergensi", bg: "#e5484d", fg: "white" },
  ATS3: { label: "3 · Urgen", bg: "#f5c542", fg: "#3d2c00" },
  ATS4: { label: "4 · Semi-urgen", bg: "#4caf6a", fg: "white" },
  ATS5: { label: "5 · Tidak urgen", bg: "#8bc79a", fg: "#123d1f" },
  HITAM: { label: "Hitam", bg: "#1f2321", fg: "white" },
  MERAH: { label: "Merah", bg: "#e5484d", fg: "white" },
  KUNING: { label: "Kuning", bg: "#f5c542", fg: "#3d2c00" },
  HIJAU: { label: "Hijau", bg: "#4caf6a", fg: "white" }
};
const rank = (code?: string) =>
  ["ATS1", "ATS2", "MERAH", "ATS3", "KUNING", "ATS4", "HIJAU", "ATS5", "HITAM"].indexOf(code ?? "") + 1 || 99;

function TriageBadge({ triage }: { triage?: Triage }) {
  if (!triage)
    return (
      <Text as="span" fontSize="12px" color="#B45309" fontWeight="600">
        Belum triase
      </Text>
    );
  const style = triageStyle[triage.level_code] ?? { label: triage.level_code, bg: "#E4E9EC", fg: "#2B343B" };
  return (
    <Box
      as="span"
      display="inline-flex"
      alignItems="center"
      gap="1.5"
      px="2.5"
      py="1"
      borderRadius="md"
      bg={style.bg}
      color={style.fg}
      fontSize="12px"
      fontWeight="700"
      whiteSpace="nowrap"
      title={triage.by_nurse ? "Triase oleh perawat" : "Triase oleh dokter"}
    >
      {style.label}
      {triage.by_nurse && (
        <Text as="span" fontWeight="500" opacity=".85">
          · Ns
        </Text>
      )}
    </Box>
  );
}

function duration(from: string, now: number) {
  const minutes = Math.max(0, Math.floor((now - new Date(from).getTime()) / 60000));
  return { minutes, text: minutes < 60 ? `${minutes} mnt` : `${Math.floor(minutes / 60)} j ${minutes % 60} mnt` };
}

const kinds = [
  ["", "Semua"],
  ["emergency", "IGD"],
  ["inpatient", "Rawat inap"]
];
const statuses = [
  ["", "Semua status"],
  ["active", "Aktif"],
  ["waiting", "Menunggu admisi"],
  ["exited", "Sudah keluar"],
  ["cancelled", "Dibatalkan"]
];

function Chip({ active, onClick, children }: { active: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <chakra.button
      type="button"
      onClick={onClick}
      px="3"
      py="1.5"
      borderRadius="full"
      fontSize="13px"
      fontWeight={active ? "600" : "500"}
      border="1px solid"
      borderColor={active ? "brand.600" : "#D6DCE1"}
      bg={active ? "brand.600" : "white"}
      color={active ? "white" : "#3F464B"}
      _hover={{ borderColor: "brand.500" }}
    >
      {children}
    </chakra.button>
  );
}

/** Papan pasien IGD & rawat inap: kategori triase berwarna, lama di layanan, DPJP, status. */
export function EpisodeBoard() {
  const { display } = usePrivacy();
  const session = useSession();
  const [takeOver, setTakeOver] = useState<Episode | null>(null),
    [taken, setTaken] = useState<Episode | null>(null);
  const [delegated, setDelegated] = useState<string | null>(null);
  // Session storage exists only in the browser; read the one-time note after
  // hydration so the server and client render the same board first.
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setDelegated(takeDelegatedNote(window.sessionStorage));
  }, []);
  const [triageFilter, setTriageFilter] = useState<string | null>(null);
  const [query, setQuery] = useState({ kind: "emergency", status: "active", offset: 0 });
  const { kind, status, offset } = query;
  const [now, setNow] = useState(() => Date.now()),
    [revision, setRevision] = useState(0);
  const [snapshot, setSnapshot] = useState<{
    query: typeof query;
    revision: number;
    data: BoardResult | null;
    error: string;
  } | null>(null);
  // Keep rows visible during background refreshes, never across filter or page changes.
  const current = snapshot?.query === query ? snapshot : null;
  const data = current?.data,
    error = current?.error,
    loading = current?.revision !== revision;
  const reload = useCallback(() => setRevision(v => v + 1), []);
  useEffect(() => {
    const controller = new AbortController();
    const { kind, status, offset } = query;
    apiRequest<BoardResult>(
      `${episodeBase}?limit=50&offset=${offset}${kind ? `&kind=${kind}` : ""}${status ? `&status=${status}` : ""}`,
      { signal: controller.signal }
    )
      .then(result => {
        if (controller.signal.aborted) return;
        setSnapshot({ query, revision, data: result, error: "" });
        setNow(Date.now());
      })
      .catch(e => {
        if (controller.signal.aborted) return;
        const error = e instanceof Error ? e.message : "Daftar episode belum dapat dimuat.";
        setSnapshot(previous => ({ query, revision, data: previous?.query === query ? previous.data : null, error }));
      });
    return () => controller.abort();
  }, [query, revision]);
  useEffect(() => {
    const tick = setInterval(() => setNow(Date.now()), 30000),
      refresh = setInterval(reload, 60000);
    return () => {
      clearInterval(tick);
      clearInterval(refresh);
    };
  }, [reload]);
  const sorted = [...(data?.items ?? [])].sort((a, b) =>
    a.kind === "emergency" && b.kind === "emergency"
      ? rank(data?.triage?.[a.id]?.level_code) - rank(data?.triage?.[b.id]?.level_code) ||
        a.registered_at.localeCompare(b.registered_at)
      : 0
  );
  const emergency = sorted.filter(item => item.kind === "emergency"),
    summary = triageSummary(emergency, data?.triage);
  const items = triageFilter
    ? sorted.filter(
        item =>
          item.kind === "emergency" &&
          (triageFilter === "none"
            ? !data?.triage?.[item.id]
            : triageFilter === "other"
              ? !!data?.triage?.[item.id] &&
                !(TRIAGE_CODES as readonly string[]).includes(data.triage[item.id].level_code)
              : data?.triage?.[item.id]?.level_code === triageFilter)
      )
    : sorted;
  const untriaged = sorted.filter(
    item => item.kind === "emergency" && item.status === "active" && !data?.triage?.[item.id]
  ).length;
  const strip = emergency.length
    ? [
        ...TRIAGE_CODES.filter(code => code.startsWith("ATS") || summary.counts[code] > 0).map(code => ({
          key: code as string,
          label: triageStyle[code].label,
          bg: triageStyle[code].bg,
          fg: triageStyle[code].fg,
          count: summary.counts[code]
        })),
        { key: "none", label: "Belum triase", bg: "#FEF3E2", fg: "#B45309", count: summary.untriaged },
        ...(summary.other
          ? [{ key: "other", label: "Lainnya", bg: "#EEF2F5", fg: "#4A5866", count: summary.other }]
          : [])
      ]
    : [];
  return (
    <>
      {session.permissions.includes("episodes.clinical") && session.user.role === "clinician" && <ConsultationInbox />}
      {takeOver && (
        <TakeOverForm
          key={takeOver.id + takeOver.version}
          item={takeOver}
          done={() => {
            setTaken(takeOver);
            setTakeOver(null);
            reload();
          }}
          cancel={() => setTakeOver(null)}
        />
      )}
      {delegated && !takeOver && (
        <HStack
          bg="brand.50"
          border="1px solid"
          borderColor="brand.200"
          borderRadius="lg"
          p="3"
          mb="4"
          justify="space-between"
          flexWrap="wrap"
          role="status"
        >
          <Text fontSize="13px">{delegated} Anda tidak lagi menjadi dokter penanggung jawabnya.</Text>
          <Button size="xs" variant="ghost" onClick={() => setDelegated(null)}>
            Tutup
          </Button>
        </HStack>
      )}
      {taken && !takeOver && (
        <HStack
          bg="brand.50"
          border="1px solid"
          borderColor="brand.200"
          borderRadius="lg"
          p="3"
          mb="4"
          justify="space-between"
          flexWrap="wrap"
          role="status"
        >
          <Text fontSize="13px">
            {taken.patient_snapshot?.canonical?.name ? display(taken.patient_snapshot.canonical.name) : "Pasien"}{" "}
            sekarang menjadi tanggung jawab Anda.
          </Text>
          <Button asChild size="xs" colorPalette="brand">
            <Link href={`/acute/episodes/${taken.id}`}>Buka episode</Link>
          </Button>
        </HStack>
      )}
      {strip.length > 0 && (
        <Grid
          templateColumns="repeat(auto-fill, minmax(150px, 1fr))"
          gap="3"
          mb="4"
          role="group"
          aria-label="Ringkasan kategori triase"
        >
          {strip.map(card => {
            const active = triageFilter === card.key;
            return (
              <chakra.button
                key={card.key}
                type="button"
                aria-pressed={active}
                onClick={() => setTriageFilter(active ? null : card.key)}
                textAlign="left"
                bg="white"
                border="1px solid"
                borderColor={active ? "brand.600" : "border.line"}
                boxShadow={active ? "0 0 0 1px #0077A8" : "none"}
                borderRadius="xl"
                p="3.5"
                transition="border-color .15s"
                _hover={{ borderColor: "brand.300" }}
              >
                <HStack gap="2" mb="1.5">
                  <Box
                    w="12px"
                    h="12px"
                    borderRadius="sm"
                    bg={card.bg}
                    border="1px solid rgba(15,37,55,.15)"
                    flexShrink="0"
                  />
                  <Text fontSize="12px" color="fg.muted" fontWeight="600" truncate>
                    {card.label}
                  </Text>
                </HStack>
                <Text fontSize="24px" fontWeight="700" lineHeight="1.1" style={{ fontVariantNumeric: "tabular-nums" }}>
                  {card.count}
                </Text>
              </chakra.button>
            );
          })}
        </Grid>
      )}
      {triageFilter && (
        <HStack mb="3" gap="2">
          <Text fontSize="13px" color="fg.muted">
            Menampilkan satu kategori triase.
          </Text>
          <Button size="xs" variant="ghost" colorPalette="brand" onClick={() => setTriageFilter(null)}>
            Tampilkan semua
          </Button>
        </HStack>
      )}
      <Box bg="white" border="1px solid" borderColor="border.line" borderRadius="xl" p={{ base: "4", md: "5" }}>
        <Flex justify="space-between" align="center" gap="3" flexWrap="wrap" mb="4">
          <HStack gap="2" flexWrap="wrap">
            {kinds.map(([value, label]) => (
              <Chip
                key={value}
                active={kind === value}
                onClick={() => {
                  setTriageFilter(null);
                  if (kind !== value || offset) setQuery({ ...query, offset: 0, kind: value });
                }}
              >
                {label}
              </Chip>
            ))}
            <Box w="1px" h="22px" bg="#DBE1E6" mx="1" />
            {statuses.map(([value, label]) => (
              <Chip
                key={value}
                active={status === value}
                onClick={() => {
                  setTriageFilter(null);
                  if (status !== value || offset) setQuery({ ...query, offset: 0, status: value });
                }}
              >
                {label}
              </Chip>
            ))}
          </HStack>
          <HStack gap="3">
            {untriaged > 0 && (
              <Badge colorPalette="orange" variant="solid" size="md">
                {untriaged} pasien belum triase
              </Badge>
            )}
            <Button size="sm" variant="outline" onClick={reload} loading={loading}>
              <RefreshCw size={14} />
              Muat ulang
            </Button>
          </HStack>
        </Flex>
        <Feedback error={error} />
        <Box overflowX="auto">
          <Table.Root size="sm" interactive>
            <Table.Header>
              <Table.Row bg="#F3F5F7">
                <Table.ColumnHeader w="150px">Triase</Table.ColumnHeader>
                <Table.ColumnHeader>Pasien</Table.ColumnHeader>
                <Table.ColumnHeader>Jenis</Table.ColumnHeader>
                <Table.ColumnHeader>Lama di layanan</Table.ColumnHeader>
                <Table.ColumnHeader>Dokter penanggung jawab</Table.ColumnHeader>
                <Table.ColumnHeader>Status / hasil</Table.ColumnHeader>
                <Table.ColumnHeader textAlign="right">Aksi</Table.ColumnHeader>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {items.map(item => {
                const patient = item.patient_snapshot?.canonical,
                  stay = duration(item.registered_at, now),
                  open = item.status === "active" || item.status === "waiting";
                const longStay = open && item.kind === "emergency" && stay.minutes >= 360;
                return (
                  <Table.Row key={item.id} data-record-id={item.id}>
                    <Table.Cell>
                      {item.kind === "emergency" ? (
                        <TriageBadge triage={data?.triage?.[item.id]} />
                      ) : (
                        <Text fontSize="12px" color="#838B91">
                          —
                        </Text>
                      )}
                    </Table.Cell>
                    <Table.Cell>
                      <Text fontWeight="600" fontSize="14px">
                        {patient?.name ? display(patient.name) : "Pasien"}
                      </Text>
                      <Text fontSize="12px" color="#6C747A">
                        {patient?.mrn ?? "—"}
                      </Text>
                    </Table.Cell>
                    <Table.Cell>
                      <AcuteStatus value={item.kind} />
                    </Table.Cell>
                    <Table.Cell>
                      <Text
                        fontSize="14px"
                        fontWeight={longStay ? "700" : "500"}
                        color={longStay ? (stay.minutes >= 480 ? "#b42318" : "#b45309") : "inherit"}
                      >
                        {open ? stay.text : "—"}
                      </Text>
                      <Text fontSize="11px" color="#838B91">
                        masuk{" "}
                        {new Date(item.registered_at).toLocaleString("id-ID", {
                          timeZone: "Asia/Jakarta",
                          day: "numeric",
                          month: "short",
                          hour: "2-digit",
                          minute: "2-digit"
                        })}{" "}
                        WIB
                      </Text>
                    </Table.Cell>
                    <Table.Cell fontSize="13px">
                      <Text fontWeight={item.doctor_user_id === session.user.id ? "600" : "400"}>
                        {item.doctor_snapshot?.name ?? "—"}
                      </Text>
                      {item.doctor_user_id === session.user.id && item.status === "active" && (
                        <Text fontSize="11px" color="brand.700">
                          Pasien Anda
                        </Text>
                      )}
                    </Table.Cell>
                    <Table.Cell>
                      <HStack gap="1.5" flexWrap="wrap">
                        <AcuteStatus value={item.status} />
                        {item.clinical_outcome !== "pending" && <AcuteStatus value={item.clinical_outcome} />}
                      </HStack>
                    </Table.Cell>
                    <Table.Cell textAlign="right">
                      {canTakeOver(item, session.user.id, session.permissions) &&
                      session.user.role !== "admin" &&
                      !session.permissions.includes("episodes.triage") ? (
                        <Button size="xs" colorPalette="brand" variant="outline" onClick={() => setTakeOver(item)}>
                          Ambil alih
                        </Button>
                      ) : (
                        <Button asChild size="xs" colorPalette="brand" variant={open ? "solid" : "outline"}>
                          <Link href={`/acute/episodes/${item.id}`}>Buka</Link>
                        </Button>
                      )}
                    </Table.Cell>
                  </Table.Row>
                );
              })}
              {!loading && !error && !items.length && (
                <Table.Row>
                  <Table.Cell colSpan={7} textAlign="center" py="10" color="#838B91">
                    Tidak ada pasien pada filter ini.
                  </Table.Cell>
                </Table.Row>
              )}
            </Table.Body>
          </Table.Root>
        </Box>
        <Text fontSize="11px" color="#838B91" mt="3">
          Urut menurut kategori triase lalu waktu masuk. Diperbarui otomatis tiap menit. Lama di IGD ≥ 6 jam ditandai
          oranye, ≥ 8 jam merah.
        </Text>
        <Pagination
          offset={offset}
          count={sorted.length}
          hasMore={data?.has_more}
          loading={loading}
          change={offset => setQuery({ ...query, offset })}
        />
      </Box>
    </>
  );
}
