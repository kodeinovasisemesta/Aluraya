"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Badge, Box, Button, chakra, Flex, HStack, Table, Text } from "@chakra-ui/react";
import { RefreshCw } from "lucide-react";
import { apiRequest } from "@/lib/api/client";
import { Feedback, Pagination } from "@/features/billing/shared";
import { AcuteStatus, episodeBase } from "./shared";
import type { Episode } from "./types";

type Triage = { level_code: string; at: string; by_nurse: boolean };
type BoardResult = { items: Episode[]; has_more?: boolean; triage?: Record<string, Triage> };

// Warna kategori triase: ATS 1–2 merah, 3 kuning, 4–5 hijau, hitam = meninggal.
const triageStyle: Record<string, { label: string; bg: string; fg: string }> = {
  ATS1: { label: "1 · Resusitasi", bg: "#b42318", fg: "white" }, ATS2: { label: "2 · Emergensi", bg: "#e5484d", fg: "white" },
  ATS3: { label: "3 · Urgen", bg: "#f5c542", fg: "#3d2c00" }, ATS4: { label: "4 · Semi-urgen", bg: "#4caf6a", fg: "white" },
  ATS5: { label: "5 · Tidak urgen", bg: "#8bc79a", fg: "#123d1f" }, HITAM: { label: "Hitam", bg: "#1f2321", fg: "white" },
  MERAH: { label: "Merah", bg: "#e5484d", fg: "white" }, KUNING: { label: "Kuning", bg: "#f5c542", fg: "#3d2c00" }, HIJAU: { label: "Hijau", bg: "#4caf6a", fg: "white" },
};
const rank = (code?: string) => ["ATS1", "ATS2", "MERAH", "ATS3", "KUNING", "ATS4", "HIJAU", "ATS5", "HITAM"].indexOf(code ?? "") + 1 || 99;

function TriageBadge({ triage }: { triage?: Triage }) {
  if (!triage) return <Text as="span" fontSize="12px" color="#B45309" fontWeight="600">Belum triase</Text>;
  const style = triageStyle[triage.level_code] ?? { label: triage.level_code, bg: "#E4E9EC", fg: "#2B343B" };
  return <Box as="span" display="inline-flex" alignItems="center" gap="1.5" px="2.5" py="1" borderRadius="md" bg={style.bg} color={style.fg} fontSize="12px" fontWeight="700" whiteSpace="nowrap" title={triage.by_nurse ? "Triase oleh perawat" : "Triase oleh dokter"}>{style.label}{triage.by_nurse && <Text as="span" fontWeight="500" opacity=".85">· Ns</Text>}</Box>;
}

function duration(from: string, now: number) {
  const minutes = Math.max(0, Math.floor((now - new Date(from).getTime()) / 60000));
  return { minutes, text: minutes < 60 ? `${minutes} mnt` : `${Math.floor(minutes / 60)} j ${minutes % 60} mnt` };
}

const kinds = [["", "Semua"], ["emergency", "IGD"], ["inpatient", "Rawat inap"]];
const statuses = [["", "Semua status"], ["active", "Aktif"], ["waiting", "Menunggu admisi"], ["exited", "Sudah keluar"], ["cancelled", "Dibatalkan"]];

function Chip({ active, onClick, children }: { active: boolean; onClick: () => void; children: React.ReactNode }) {
  return <chakra.button type="button" onClick={onClick} px="3" py="1.5" borderRadius="full" fontSize="13px" fontWeight={active ? "600" : "500"} border="1px solid" borderColor={active ? "brand.600" : "#D6DCE1"} bg={active ? "brand.700" : "white"} color={active ? "white" : "#3F464B"} _hover={{ borderColor: "brand.500" }}>{children}</chakra.button>;
}

/** Papan pasien IGD & rawat inap: kategori triase berwarna, lama di layanan, DPJP, status. */
export function EpisodeBoard() {
  const [kind, setKind] = useState("emergency"), [status, setStatus] = useState("active"), [offset, setOffset] = useState(0);
  const [data, setData] = useState<BoardResult | null>(null), [loading, setLoading] = useState(true), [error, setError] = useState(""), [now, setNow] = useState(() => Date.now()), [revision, setRevision] = useState(0);
  const reload = useCallback(() => setRevision(v => v + 1), []);
  useEffect(() => {
    const controller = new AbortController(); setLoading(true);
    apiRequest<BoardResult>(`${episodeBase}?limit=50&offset=${offset}${kind ? `&kind=${kind}` : ""}${status ? `&status=${status}` : ""}`, { signal: controller.signal })
      .then(result => { setData(result); setError(""); setNow(Date.now()); })
      .catch(e => { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : "Daftar episode belum dapat dimuat."); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [kind, status, offset, revision]);
  useEffect(() => { const tick = setInterval(() => setNow(Date.now()), 30000), refresh = setInterval(reload, 60000); return () => { clearInterval(tick); clearInterval(refresh); }; }, [reload]);
  const items = [...(data?.items ?? [])].sort((a, b) => a.kind === "emergency" && b.kind === "emergency" ? rank(data?.triage?.[a.id]?.level_code) - rank(data?.triage?.[b.id]?.level_code) || a.registered_at.localeCompare(b.registered_at) : 0);
  const untriaged = items.filter(item => item.kind === "emergency" && item.status === "active" && !data?.triage?.[item.id]).length;
  return <Box bg="white" border="1px solid #DBE1E6" borderRadius="xl" p={{ base: "4", md: "5" }}>
    <Flex justify="space-between" align="center" gap="3" flexWrap="wrap" mb="4">
      <HStack gap="2" flexWrap="wrap">{kinds.map(([value, label]) => <Chip key={value} active={kind === value} onClick={() => { setOffset(0); setKind(value); }}>{label}</Chip>)}<Box w="1px" h="22px" bg="#DBE1E6" mx="1" />{statuses.map(([value, label]) => <Chip key={value} active={status === value} onClick={() => { setOffset(0); setStatus(value); }}>{label}</Chip>)}</HStack>
      <HStack gap="3">{untriaged > 0 && <Badge colorPalette="orange" variant="solid" size="md">{untriaged} pasien belum triase</Badge>}<Button size="sm" variant="outline" onClick={reload} loading={loading}><RefreshCw size={14} />Muat ulang</Button></HStack>
    </Flex>
    <Feedback error={error} />
    <Box overflowX="auto"><Table.Root size="sm" interactive>
      <Table.Header><Table.Row bg="#F3F5F7">
        <Table.ColumnHeader w="150px">Triase</Table.ColumnHeader><Table.ColumnHeader>Pasien</Table.ColumnHeader><Table.ColumnHeader>Jenis</Table.ColumnHeader><Table.ColumnHeader>Lama di layanan</Table.ColumnHeader><Table.ColumnHeader>Dokter penanggung jawab</Table.ColumnHeader><Table.ColumnHeader>Status / hasil</Table.ColumnHeader><Table.ColumnHeader textAlign="right">Aksi</Table.ColumnHeader>
      </Table.Row></Table.Header>
      <Table.Body>
        {items.map(item => {
          const patient = item.patient_snapshot?.canonical, stay = duration(item.registered_at, now), open = item.status === "active" || item.status === "waiting";
          const longStay = open && item.kind === "emergency" && stay.minutes >= 360;
          return <Table.Row key={item.id} data-record-id={item.id}>
            <Table.Cell>{item.kind === "emergency" ? <TriageBadge triage={data?.triage?.[item.id]} /> : <Text fontSize="12px" color="#838B91">—</Text>}</Table.Cell>
            <Table.Cell><Text fontWeight="600" fontSize="14px">{patient?.name ?? "Pasien"}</Text><Text fontSize="12px" color="#6C747A">{patient?.mrn ?? "—"}</Text></Table.Cell>
            <Table.Cell><AcuteStatus value={item.kind} /></Table.Cell>
            <Table.Cell><Text fontSize="14px" fontWeight={longStay ? "700" : "500"} color={longStay ? (stay.minutes >= 480 ? "#b42318" : "#b45309") : "inherit"}>{open ? stay.text : "—"}</Text><Text fontSize="11px" color="#838B91">masuk {new Date(item.registered_at).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })} WIB</Text></Table.Cell>
            <Table.Cell fontSize="13px">{item.doctor_snapshot?.name ?? "—"}</Table.Cell>
            <Table.Cell><HStack gap="1.5" flexWrap="wrap"><AcuteStatus value={item.status} />{item.clinical_outcome !== "pending" && <AcuteStatus value={item.clinical_outcome} />}</HStack></Table.Cell>
            <Table.Cell textAlign="right"><Button asChild size="xs" colorPalette="brand" variant={open ? "solid" : "outline"}><Link href={`/acute/episodes/${item.id}`}>Buka</Link></Button></Table.Cell>
          </Table.Row>;
        })}
        {!loading && !items.length && <Table.Row><Table.Cell colSpan={7} textAlign="center" py="10" color="#838B91">Tidak ada pasien pada filter ini.</Table.Cell></Table.Row>}
      </Table.Body>
    </Table.Root></Box>
    <Text fontSize="11px" color="#838B91" mt="3">Urut menurut kategori triase lalu waktu masuk. Diperbarui otomatis tiap menit. Lama di IGD ≥ 6 jam ditandai oranye, ≥ 8 jam merah.</Text>
    <Pagination offset={offset} count={items.length} hasMore={data?.has_more} loading={loading} change={setOffset} />
  </Box>;
}
