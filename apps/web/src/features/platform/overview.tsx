"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Box, Button, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { ArrowRight, CalendarCheck, Check, Clock3, RefreshCw, Siren, TriangleAlert } from "lucide-react";
import { navigationFor, useHydrated, useSession } from "@/components/platform/shell";
import { SectionCard } from "@/components/platform/section-card";
import { StatCard } from "@/components/platform/stat-card";
import { StatusBadge } from "@/components/platform/status-badge";
import { apiRequest } from "@/lib/api/client";
import { countLabel } from "@/lib/count";
import { roleLabel } from "@/lib/role-navigation";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { triageSummary } from "@/features/episodes/triage-summary";
import { TaskDashboard } from "./task-panel";
import { dashboardCards } from "./dashboard-cards";

const hints: Record<string, string> = {
  "/patients": "Cari, daftarkan dan koreksi identitas pasien",
  "/frontdesk": "Jadwal dokter, booking, check-in dan antrean",
  "/acute": "Registrasi IGD, triase dan permintaan rawat inap",
  "/beds": "Ketersediaan bed, admisi dan transfer",
  "/emr": "Catatan dokter, order, e-resep dan hasil",
  "/care": "Pasien unit Anda, asuhan, handover dan eMAR",
  "/diagnostics?kind=lab": "Order, spesimen dan hasil laboratorium",
  "/diagnostics?kind=radiology": "Order, jadwal dan laporan radiologi",
  "/dispensing": "Telaah resep, persiapan dan serah obat",
  "/supply": "Stok, batch, mutasi dan gudang",
  "/billing": "Tagihan, pembayaran, deposit dan kasir",
  "/claims": "Berkas klaim dan casemix",
  "/revenue": "Tarif, paket dan kontrak penjamin",
  "/revenue/accounting": "Jurnal, COA dan periode",
  "/revenue/cash-bank": "Kas, bank dan rekonsiliasi",
  "/quality": "Lapor insiden dan pantau mutu",
  "/governance": "SOP, protokol dan template klinis",
  "/masters": "Unit, kamar, katalog dan formularium",
  "/people": "Data staf, SIP/STR dan kewenangan klinis",
  "/access": "Akun pengguna dan role",
  "/audit": "Jejak aktivitas pengguna",
  "/files": "Berkas dan dokumen terlindungi",
  "/outbox": "Antrean pengiriman ke sistem luar",
  "/pilot": "Kesiapan uji coba dan go-live",
  "/modules": "Peta pengembangan modul",
};

const LIMIT = 100;
type Page<T> = { items?: T[] };
type BoardPage = { items?: { id: string }[]; triage?: Record<string, { level_code: string }> };

function greeting(date: Date) {
  const hour = Number(date.toLocaleString("en-US", { timeZone: "Asia/Jakarta", hour: "numeric", hour12: false }));
  return hour < 11 ? "Selamat pagi" : hour < 15 ? "Selamat siang" : hour < 19 ? "Selamat sore" : "Selamat malam";
}
const wibDay = (date: Date) => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit" }).format(date);

function TodayStats({ permissions }: { permissions: string[] }) {
  const cards = dashboardCards(permissions), [day, setDay] = useState<string | null>(null);
  useEffect(() => { const t = setTimeout(() => setDay(wibDay(new Date())), 0); return () => clearTimeout(t); }, []);
  const front = day && cards.includes("bookings"), acute = cards.includes("acute");
  const bookings = useDeskRead<Page<unknown>>(front ? `frontdesk/bookings?date=${day}&limit=${LIMIT}&offset=0` : null);
  const queue = useDeskRead<Page<unknown>>(front ? `frontdesk/queue?date=${day}&limit=${LIMIT}&offset=0&status=waiting` : null);
  const board = useDeskRead<BoardPage>(acute ? `frontdesk/episodes?limit=${LIMIT}&offset=0&kind=emergency&status=active` : null);
  if (!cards.length) return null;
  const value = (read: { data?: Page<unknown>; error?: string }) => read.error ? undefined : read.data ? countLabel(read.data.items?.length ?? 0, LIMIT) : undefined;
  const boardItems = board.data?.items ?? [], untriaged = board.data ? triageSummary(boardItems, board.data.triage).untriaged : 0;
  return <Grid templateColumns="repeat(auto-fit, minmax(220px, 1fr))" gap="4" mb="6">
    {cards.includes("bookings") && <StatCard icon={CalendarCheck} label="Booking rawat jalan hari ini" value={value(bookings)} loading={!day || bookings.loading} hint={bookings.error ? "Gagal memuat" : "Semua status booking"} href="/frontdesk" />}
    {cards.includes("queue") && <StatCard icon={Clock3} label="Antrean menunggu" value={value(queue)} loading={!day || queue.loading} hint={queue.error ? "Gagal memuat" : "Belum dipanggil petugas"} href="/frontdesk/queue" />}
    {acute && <StatCard icon={Siren} tone="danger" label="Pasien IGD aktif" value={value(board)} loading={board.loading} hint={board.error ? "Gagal memuat" : "Sedang ditangani di IGD"} href="/acute" />}
    {cards.includes("untriaged") && <StatCard icon={TriangleAlert} tone={untriaged ? "warning" : "success"} label="IGD belum triase" value={board.error ? undefined : board.data ? String(untriaged) : undefined} loading={board.loading} hint={board.error ? "Gagal memuat" : boardItems.length >= LIMIT ? `Dari ${LIMIT} pasien pertama` : untriaged ? "Segera lakukan triase" : "Semua pasien sudah ditriase"} href="/acute" />}
  </Grid>;
}

export function Overview({ initialReady }: { initialReady: boolean }) {
  const session = useSession();
  const [ready, setReady] = useState(initialReady), [checking, setChecking] = useState(false);
  const hydrated = useHydrated();
  const [date] = useState(() => new Date());
  const hello = hydrated ? greeting(date) : "";
  const today = hydrated ? date.toLocaleDateString("id-ID", { timeZone: "Asia/Jakarta", weekday: "long", day: "numeric", month: "long", year: "numeric" }) : "";
  const admin = session.permissions.includes("identity.users.read");
  const sections = navigationFor(session).map(section => ({ ...section, items: section.items.filter(item => item.href !== "/workspace" && item.href !== "/security") })).filter(section => section.items.length);
  async function refresh() {
    setChecking(true);
    try { await apiRequest("system/status"); setReady(true); } catch { setReady(false); }
    finally { setChecking(false); }
  }
  const name = session.user.name || session.user.email;
  return <>
    <Flex justify="space-between" align={{ base: "start", md: "center" }} direction={{ base: "column", md: "row" }} gap="4" mb="6">
      <Box>
        <Text as="h1" fontSize={{ base: "22px", md: "26px" }} fontWeight="700" letterSpacing="-.5px" lineHeight="1.2" textWrap="balance">{hello ? `${hello}, ${name}` : name}</Text>
        <Text fontSize="14px" color="fg.muted" mt="1.5">{session.user.role_name || roleLabel(session.user.role)}{today && ` · ${today}`}</Text>
      </Box>
      {admin && <Button variant="outline" bg="white" size="sm" loading={checking} onClick={refresh}><RefreshCw size={14} />Periksa koneksi</Button>}
    </Flex>
    <TodayStats permissions={session.permissions} />
    <TaskDashboard />
    <Grid templateColumns={{ base: "1fr", xl: admin ? "minmax(0,1fr) 340px" : "1fr" }} gap="5" alignItems="start">
      <Box minW="0">
        {sections.map(section => <SectionCard key={section.key} title={section.title}>
          <Grid templateColumns={{ base: "1fr", sm: "repeat(2, minmax(0,1fr))", "2xl": "repeat(3, minmax(0,1fr))" }} gap="1">
            {section.items.map(({ href, label, icon: Icon }) => <Box asChild key={href} display="flex" gap="3" alignItems="center" p="3" borderRadius="lg" transition="background .15s" _hover={{ bg: "brand.50", "& .go": { opacity: 1, transform: "translateX(0)" } }}>
              <Link href={href}>
                <Box flexShrink="0" display="inline-flex" color="brand.700" p="2.5" bg="brand.50" borderRadius="lg"><Icon size={19} strokeWidth={1.8} aria-hidden /></Box>
                <Box flex="1" minW="0"><Text fontSize="14px" fontWeight="600">{label}</Text><Text fontSize="12px" color="fg.muted" mt="0.5" lineClamp={1}>{hints[href] ?? ""}</Text></Box>
                <Box className="go" color="brand.600" opacity="0" transform="translateX(-4px)" transition="opacity .15s, transform .15s"><ArrowRight size={16} aria-hidden /></Box>
              </Link>
            </Box>)}
          </Grid>
        </SectionCard>)}
      </Box>
      {admin && <SectionCard title="Status sistem" action={<StatusBadge tone={ready ? "success" : "danger"}>{ready ? "Normal" : "Perlu dicek"}</StatusBadge>}>
        {[["API dan database", ready ? "Terhubung" : "Perlu pemeriksaan"], ["Lingkungan", "Development"], ["Autentikasi dua langkah", session.local_demo_password_only ? "Tidak digunakan di sesi demo" : session.user.mfa_enabled ? "Aktif" : "Belum aktif"]].map(([label, value]) => <Flex key={label} justify="space-between" gap="3" py="2.5" borderBottom="1px solid" borderColor="border.line" _last={{ borderBottom: 0 }}><Text color="fg.muted" fontSize="13px">{label}</Text><Text fontSize="13px" fontWeight="600">{value}</Text></Flex>)}
      </SectionCard>}
    </Grid>
    <HStack gap="2" color="fg.muted" fontSize="12px" mt="2"><Check size={14} aria-hidden /><Text>Data development sintetis, tanpa data pasien nyata</Text></HStack>
  </>;
}
