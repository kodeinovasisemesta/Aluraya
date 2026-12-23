"use client";

import { createContext, useContext, useEffect, useRef, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Box, chakra, CloseButton, Drawer, Flex, HStack, IconButton, Portal, Text, VStack } from "@chakra-ui/react";
import {
  Activity,
  ArrowLeft,
  BedDouble,
  CircleAlert,
  Info,
  BookOpen,
  Boxes,
  Building2,
  CalendarDays,
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  ClipboardList,
  ContactRound,
  FileCheck2,
  FileLock2,
  Fingerprint,
  FlaskConical,
  HeartPulse,
  Landmark,
  LayoutDashboard,
  LogOut,
  Pill,
  ReceiptText,
  ScanLine,
  Search,
  ShieldCheck,
  Siren,
  UserCheck,
  UsersRound,
  Wallet,
  Workflow
} from "lucide-react";
import { ApiError, type Session } from "@/lib/api/types";
import { apiRequest } from "@/lib/api/client";
import { TaskProvider } from "@/features/platform/task-feed";
import { TaskBell } from "@/features/platform/task-panel";
import { isBillingRole, isFinanceRole, isSupplyRole, roleLabel } from "@/lib/role-navigation";
import { PrivacyProvider, usePrivacy } from "./privacy";

const SessionContext = createContext<Session | null>(null);
export function useSession() {
  const session = useContext(SessionContext);
  if (!session) throw new Error("Session provider required");
  return session;
}

type NavItem = {
  href: string;
  label: string;
  icon: typeof Activity;
  permission?: string | string[];
  keywords?: string;
};
type NavSection = { key: string; title: string; items: NavItem[] };

// Menu dikelompokkan per area kerja RS. Izin hanya menentukan tampilan;
// server tetap memeriksa setiap akses.
const sections: NavSection[] = [
  {
    key: "pelayanan",
    title: "Pelayanan pasien",
    items: [
      {
        href: "/workspace",
        label: "Ringkasan",
        icon: LayoutDashboard,
        keywords: "beranda dashboard home tugas notifikasi antarunit"
      },
      {
        href: "/patients",
        label: "Data pasien (MPI)",
        icon: ContactRound,
        permission: "mpi.read",
        keywords: "identitas rm mrn cari pasien"
      },
      {
        href: "/frontdesk",
        label: "Pendaftaran & antrean",
        icon: CalendarDays,
        permission: "frontdesk.read",
        keywords: "loket rawat jalan booking jadwal"
      },
      {
        href: "/acute",
        label: "IGD & rawat inap",
        icon: Siren,
        permission: "episodes.read",
        keywords: "gawat darurat triase admisi"
      },
      {
        href: "/beds",
        label: "Bed & kamar",
        icon: BedDouble,
        permission: "adt.read",
        keywords: "adt transfer bed board"
      }
    ]
  },
  {
    key: "klinis",
    title: "Klinis",
    items: [
      {
        href: "/emr",
        label: "Rekam medis (RME)",
        icon: BookOpen,
        permission: "emr.read",
        keywords: "soap resep order diagnosis"
      },
      {
        href: "/care",
        label: "Keperawatan & eMAR",
        icon: HeartPulse,
        permission: "care.read",
        keywords: "asuhan perawat pemberian obat handover"
      },
      {
        href: "/care/papan",
        label: "Papan perawat",
        icon: ClipboardList,
        permission: "care.read",
        keywords: "papan perawat rawat jalan poli dokter antrean unit bertugas"
      }
    ]
  },
  {
    key: "penunjang",
    title: "Penunjang",
    items: [
      {
        href: "/diagnostics?kind=lab",
        label: "Laboratorium",
        icon: FlaskConical,
        permission: ["diagnostics.read", "lab.read"],
        keywords: "lab spesimen hasil"
      },
      {
        href: "/diagnostics?kind=radiology",
        label: "Radiologi",
        icon: ScanLine,
        permission: ["diagnostics.read", "radiology.read"],
        keywords: "rontgen ct usg"
      },
      {
        href: "/dispensing",
        label: "Farmasi",
        icon: Pill,
        permission: "pharmacy.dispensing.read",
        keywords: "apotek resep dispensing obat"
      },
      {
        href: "/supply",
        label: "Stok & gudang",
        icon: Boxes,
        permission: "supply.read",
        keywords:
          "persediaan batch transfer distribusi stok opname recall pemusnahan reorder stok minimum logistik pengadaan pemasok PO anggaran pusat biaya permintaan penawaran retur alat medis IPSRS pemeliharaan kalibrasi aset"
      }
    ]
  },
  {
    key: "keuangan",
    title: "Keuangan",
    items: [
      {
        href: "/billing",
        label: "Billing & kasir",
        icon: Wallet,
        permission: "billing.read",
        keywords: "tagihan invoice bayar kwitansi"
      },
      {
        href: "/claims",
        label: "Klaim & casemix",
        icon: FileCheck2,
        permission: "claims.read",
        keywords: "bpjs inacbg"
      },
      {
        href: "/revenue",
        label: "Tarif & penjamin",
        icon: ReceiptText,
        permission: "revenue.read",
        keywords: "harga paket kontrak"
      },
      {
        href: "/revenue/accounting",
        label: "Akuntansi",
        icon: Landmark,
        permission: "finance.read",
        keywords: "jurnal coa buku besar gaji payroll"
      },
      {
        href: "/revenue/cash-bank",
        label: "Kas & bank",
        icon: Landmark,
        permission: "finance.read",
        keywords: "rekonsiliasi"
      }
    ]
  },
  {
    key: "sdm",
    title: "SDM",
    items: [
      {
        href: "/people/attendance",
        label: "Roster & presensi",
        icon: CalendarDays,
        permission: "people.attendance.read",
        keywords: "shift jadwal staf absensi kehadiran izin cuti lembur koreksi"
      },
      {
        href: "/people/payroll",
        label: "Payroll & slip",
        icon: ReceiptText,
        permission: "people.payroll.read",
        keywords: "penggajian gaji remunerasi jasa medis potongan"
      }
    ]
  },
  {
    key: "mutu",
    title: "Mutu & regulasi",
    items: [
      {
        href: "/quality",
        label: "Laporan mutu & insiden",
        icon: ClipboardList,
        permission: ["quality.read", "quality.report"],
        keywords: "keselamatan pasien ikp"
      },
      {
        href: "/frontdesk/laporan",
        label: "Laporan rawat jalan",
        icon: ClipboardList,
        permission: "frontdesk.report",
        keywords: "laporan harian kunjungan poli dokter penjamin waktu tunggu csv"
      },
      {
        href: "/governance",
        label: "SOP & template",
        icon: BookOpen,
        permission: "governance.read",
        keywords: "protokol dokumen kebijakan"
      }
    ]
  },
  {
    key: "admin",
    title: "Administrasi sistem",
    items: [
      {
        href: "/masters",
        label: "Master & formularium",
        icon: Building2,
        permission: "master.write",
        keywords: "unit kamar katalog obat"
      },
      {
        href: "/people",
        label: "Staf & kewenangan",
        icon: UserCheck,
        permission: ["people.read", "clinical.privilege.check"],
        keywords: "sip str privilege pegawai"
      },
      {
        href: "/access",
        label: "Pengguna & role",
        icon: UsersRound,
        permission: "identity.users.read",
        keywords: "akun user login"
      },
      { href: "/audit", label: "Jejak audit", icon: Fingerprint, permission: "audit.read", keywords: "log" },
      { href: "/files", label: "Berkas privat", icon: FileLock2, permission: "files.read", keywords: "dokumen upload" },
      {
        href: "/outbox",
        label: "Antrean integrasi",
        icon: Workflow,
        permission: "integrations.read",
        keywords: "satusehat bpjs outbox"
      },
      { href: "/pilot", label: "Kesiapan pilot", icon: ShieldCheck, permission: "pilot.read", keywords: "uat go live" },
      { href: "/modules", label: "Peta modul", icon: Boxes, permission: "identity.users.read", keywords: "roadmap" }
    ]
  },
  {
    key: "akun",
    title: "Akun saya",
    items: [{ href: "/security", label: "Keamanan akun", icon: ShieldCheck, keywords: "password mfa" }]
  }
];

// Use the same initial markup on the server and during hydration. Local time
// and persisted navigation preferences can be displayed after hydration.
const hydrationSubscription = () => () => {};
export function useHydrated() {
  return useSyncExternalStore(
    hydrationSubscription,
    () => true,
    () => false
  );
}

function NavClock() {
  const hydrated = useHydrated();
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const t = setInterval(() => setNow(new Date()), 30000);
    return () => clearInterval(t);
  }, []);
  if (!hydrated) return null;
  const date = now.toLocaleDateString("id-ID", {
    timeZone: "Asia/Jakarta",
    weekday: "long",
    day: "numeric",
    month: "long"
  });
  const time = now.toLocaleTimeString("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
  return (
    <Box textAlign="right" display={{ base: "none", xl: "block" }}>
      <Text fontSize="15px" fontWeight="650" lineHeight="1.1" style={{ fontVariantNumeric: "tabular-nums" }}>
        {time}{" "}
        <Text as="span" fontSize="11px" color="fg.muted" fontWeight="500">
          WIB
        </Text>
      </Text>
      <Text fontSize="11px" color="fg.muted">
        {date}
      </Text>
    </Box>
  );
}

function QuickMenu({ items, onGo }: { items: (NavItem & { section: string })[]; onGo: (href: string) => void }) {
  const [query, setQuery] = useState(""),
    [open, setOpen] = useState(false),
    [index, setIndex] = useState(0),
    input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    function key(event: KeyboardEvent) {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        input.current?.focus();
        setOpen(true);
      }
    }
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);
  const q = query.trim().toLowerCase();
  const results = q
    ? items.filter(item => `${item.label} ${item.section} ${item.keywords ?? ""}`.toLowerCase().includes(q)).slice(0, 8)
    : items.slice(0, 8);
  function go(href: string) {
    setQuery("");
    setOpen(false);
    input.current?.blur();
    onGo(href);
  }
  return (
    <Box position="relative" flex="1" maxW="460px" minW="0">
      <HStack
        gap="2.5"
        px="3.5"
        h="42px"
        borderRadius="lg"
        bg="bg.page"
        border="1px solid"
        borderColor="transparent"
        transition="border-color .15s, box-shadow .15s"
        _focusWithin={{ borderColor: "brand.400", bg: "white", boxShadow: "0 0 0 3px #CCE9F5" }}
      >
        <Search size={17} color="#5B6B7A" aria-hidden />
        <input
          ref={input}
          value={query}
          placeholder="Cari menu, misalnya rekam medis"
          aria-label="Cari menu"
          style={{
            border: 0,
            outline: "none",
            flex: 1,
            minWidth: 0,
            fontSize: "14px",
            background: "transparent",
            color: "inherit"
          }}
          onFocus={() => setOpen(true)}
          onBlur={() => setTimeout(() => setOpen(false), 150)}
          onChange={event => {
            setQuery(event.target.value);
            setIndex(0);
            setOpen(true);
          }}
          onKeyDown={event => {
            if (event.key === "ArrowDown") {
              event.preventDefault();
              setIndex(i => Math.min(i + 1, results.length - 1));
            } else if (event.key === "ArrowUp") {
              event.preventDefault();
              setIndex(i => Math.max(i - 1, 0));
            } else if (event.key === "Enter" && results[index]) {
              event.preventDefault();
              go(results[index].href);
            } else if (event.key === "Escape") {
              setOpen(false);
              input.current?.blur();
            }
          }}
        />
        <Box
          as="kbd"
          display={{ base: "none", md: "inline-flex" }}
          fontSize="11px"
          fontFamily="inherit"
          color="fg.muted"
          bg="white"
          border="1px solid"
          borderColor="border.line"
          borderRadius="md"
          px="1.5"
          py="0.5"
        >
          Ctrl K
        </Box>
      </HStack>
      {open && (
        <Box
          position="absolute"
          top="48px"
          left={{ base: "-44px", md: "0" }}
          right="0"
          w={{ base: "min(340px, calc(100vw - 24px))", md: "auto" }}
          bg="white"
          border="1px solid"
          borderColor="border.line"
          borderRadius="lg"
          boxShadow="0 12px 32px rgba(15,37,55,.14)"
          zIndex="30"
          py="1.5"
          maxH="380px"
          overflowY="auto"
        >
          {results.length === 0 && (
            <Text px="4" py="3" fontSize="13px" color="fg.muted">
              Menu tidak ditemukan. Coba kata lain, misalnya &quot;resep&quot; atau &quot;antrean&quot;.
            </Text>
          )}
          {results.map((item, i) => {
            const Icon = item.icon;
            return (
              <chakra.button
                key={item.href}
                type="button"
                w="100%"
                display="flex"
                alignItems="center"
                gap="3"
                px="4"
                py="2.5"
                textAlign="left"
                bg={i === index ? "brand.50" : "transparent"}
                color={i === index ? "brand.700" : "fg"}
                onMouseEnter={() => setIndex(i)}
                onMouseDown={(event: React.MouseEvent) => {
                  event.preventDefault();
                  go(item.href);
                }}
              >
                <Icon size={17} strokeWidth={1.8} />
                <Box>
                  <Text fontSize="14px" fontWeight="550">
                    {item.label}
                  </Text>
                  <Text fontSize="11px" color="fg.muted">
                    {item.section}
                  </Text>
                </Box>
              </chakra.button>
            );
          })}
        </Box>
      )}
    </Box>
  );
}

export function navigationFor(session: Session) {
  const allowed = (item: NavItem) => {
    if (session.mfa_setup_required) return item.href === "/security";
    if (item.href === "/workspace") return true;
    if (
      isFinanceRole(session.user.role) &&
      !["/revenue/accounting", "/revenue/cash-bank", "/security"].includes(item.href)
    )
      return false;
    if (isSupplyRole(session.user.role) && !["/supply", "/security"].includes(item.href)) return false;
    if (isBillingRole(session.user.role) && !["/billing", "/security"].includes(item.href)) return false;
    return !item.permission || [item.permission].flat().some(code => session.permissions.includes(code));
  };
  return sections
    .map(section => ({ ...section, items: section.items.filter(allowed) }))
    .filter(section => section.items.length > 0);
}

const userName = (session: Session) => session.user.name || session.user.email;
const userInitial = (session: Session) =>
  userName(session)
    .replace(/^(DEMO|dr\.|Ns\.|apt\.)\s*/gi, "")
    .slice(0, 1)
    .toUpperCase();
const userRole = (session: Session) => session.user.role_name || roleLabel(session.user.role);

function Brand({ mini }: { mini: boolean }) {
  return (
    <HStack gap="2.5" px={mini ? "0" : "5"} justify={mini ? "center" : "start"} h="68px" flexShrink="0">
      <Box
        w="34px"
        h="34px"
        borderRadius="lg"
        bg="brand.600"
        color="white"
        display="flex"
        alignItems="center"
        justifyContent="center"
        flexShrink="0"
      >
        <Plus size={20} strokeWidth={2.6} aria-hidden />
      </Box>
      {!mini && (
        <Box lineHeight="1.1">
          <Text fontSize="20px" fontWeight="700" letterSpacing="-.5px" color="white">
            aluraya
            <Text as="span" color="#0BB8E6">
              .
            </Text>
          </Text>
          <Text fontSize="10px" color="sidebar.fg" letterSpacing=".2px">
            Sistem informasi rumah sakit
          </Text>
        </Box>
      )}
    </HStack>
  );
}

type NavProps = {
  sections: NavSection[];
  mini: boolean;
  collapsed: Record<string, boolean>;
  toggleSection(key: string): void;
  activeLink(href: string): boolean;
  onNavigate?(): void;
};

function NavList({ sections: list, mini, collapsed, toggleSection, activeLink, onNavigate }: NavProps) {
  return (
    <VStack
      as="nav"
      aria-label="Navigasi utama"
      gap="0.5"
      align="stretch"
      px={mini ? "2.5" : "3"}
      pb="4"
      flex="1"
      overflowY="auto"
      css={{ scrollbarWidth: "thin", scrollbarColor: "#14405C transparent" }}
    >
      {list.map(section => {
        const hasActive = section.items.some(item => activeLink(item.href)),
          closed = !mini && collapsed[section.key] && !hasActive;
        return (
          <Box key={section.key} mb="1">
            {list.length > 1 &&
              (mini ? (
                <Box h="1px" bg="whiteAlpha.200" mx="2" my="2.5" />
              ) : (
                <chakra.button
                  type="button"
                  w="100%"
                  display="flex"
                  alignItems="center"
                  justifyContent="space-between"
                  px="3"
                  pt="3.5"
                  pb="1.5"
                  color="#8FA3B3"
                  fontSize="11px"
                  fontWeight="650"
                  letterSpacing=".4px"
                  onClick={() => toggleSection(section.key)}
                  aria-expanded={!closed}
                  _hover={{ color: "white" }}
                >
                  {section.title}
                  <Box as="span" transform={closed ? "rotate(-90deg)" : "none"} transition="transform .15s">
                    <ChevronDown size={13} />
                  </Box>
                </chakra.button>
              ))}
            {!closed &&
              section.items.map(({ href, label, icon: Icon }) => {
                const active = activeLink(href);
                return (
                  <Box
                    asChild
                    key={href}
                    display="flex"
                    alignItems="center"
                    justifyContent={mini ? "center" : "start"}
                    gap="3"
                    minH="42px"
                    px={mini ? "0" : "3"}
                    borderRadius="lg"
                    fontSize="14px"
                    fontWeight={active ? "600" : "500"}
                    bg={active ? "sidebar.active" : "transparent"}
                    color={active ? "white" : "sidebar.fg"}
                    transition="background .15s, color .15s"
                    _hover={active ? {} : { bg: "sidebar.hover", color: "white" }}
                  >
                    <Link
                      href={href}
                      aria-current={active ? "page" : undefined}
                      aria-label={mini ? label : undefined}
                      title={mini ? label : undefined}
                      onClick={onNavigate}
                    >
                      <Icon size={19} strokeWidth={1.8} aria-hidden />
                      {!mini && (
                        <Text as="span" truncate>
                          {label}
                        </Text>
                      )}
                    </Link>
                  </Box>
                );
              })}
          </Box>
        );
      })}
    </VStack>
  );
}

function UserCard({
  session,
  mini,
  loggingOut,
  logout
}: {
  session: Session;
  mini: boolean;
  loggingOut: boolean;
  logout(): void;
}) {
  return (
    <Box p="3" borderTop="1px solid" borderColor="whiteAlpha.200" flexShrink="0">
      <HStack gap="3" justify={mini ? "center" : "start"} px={mini ? "0" : "1"}>
        {!mini && (
          <>
            <Box
              w="36px"
              h="36px"
              borderRadius="full"
              bg="brand.600"
              color="white"
              display="flex"
              alignItems="center"
              justifyContent="center"
              fontSize="14px"
              fontWeight="700"
              flexShrink="0"
            >
              {userInitial(session)}
            </Box>
            <Box minW="0" flex="1">
              <Text fontSize="13px" fontWeight="600" color="white" truncate>
                {userName(session)}
              </Text>
              <Text fontSize="11px" color="sidebar.fg" truncate>
                {userRole(session)}
              </Text>
            </Box>
          </>
        )}
        <IconButton
          aria-label="Keluar dari akun"
          title="Keluar"
          variant="ghost"
          size="sm"
          color="sidebar.fg"
          _hover={{ bg: "sidebar.hover", color: "white" }}
          loading={loggingOut}
          onClick={logout}
        >
          <LogOut size={17} />
        </IconButton>
      </HStack>
    </Box>
  );
}

export function Shell({ session, children }: { session: Session; children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter(),
    query = useSearchParams();
  const visibleSections = navigationFor(session);
  const navigation = visibleSections.flatMap(section =>
    section.items.map(item => ({ ...item, section: section.title }))
  );
  const hydrated = useHydrated();
  const [preferences, setCollapsed] = useState<Record<string, boolean>>(() => {
    if (typeof window === "undefined") return {};
    try {
      const saved = window.localStorage.getItem("aluraya.nav.collapsed");
      return saved ? (JSON.parse(saved) ?? {}) : {};
    } catch {
      return {};
    }
  });
  const collapsed = hydrated ? preferences : {};
  const [miniPreference, setMini] = useState(() => {
    if (typeof window === "undefined") return false;
    try {
      return window.localStorage.getItem("aluraya.nav.mini") === "1";
    } catch {
      return false;
    }
  });
  const mini = hydrated && miniPreference;
  const [drawer, setDrawer] = useState(false);
  function toggleSection(key: string) {
    setCollapsed(current => {
      const next = { ...current, [key]: !current[key] };
      try {
        window.localStorage.setItem("aluraya.nav.collapsed", JSON.stringify(next));
      } catch {
        /* abaikan */
      }
      return next;
    });
  }
  function toggleMini() {
    setMini(current => {
      const next = !current;
      try {
        window.localStorage.setItem("aluraya.nav.mini", next ? "1" : "0");
      } catch {
        /* abaikan */
      }
      return next;
    });
  }
  function activeLink(href: string) {
    if (href === "/people") return pathname === href;
    // Laporan berada di bawah /frontdesk tetapi punya menu sendiri.
    if (href === "/frontdesk" && pathname === "/frontdesk/laporan") return false;
    if (
      href === "/revenue" &&
      (pathname === "/revenue/accounting" ||
        pathname.startsWith("/revenue/accounting/") ||
        pathname === "/revenue/cash-bank" ||
        pathname.startsWith("/revenue/cash-bank/"))
    )
      return false;
    if (href.startsWith("/diagnostics?")) {
      if (!(pathname === "/diagnostics" || pathname.startsWith("/diagnostics/"))) return false;
      const kind = query.get("kind") ?? (pathname === "/diagnostics" ? "lab" : null);
      return href === `/diagnostics?kind=${kind}`;
    }
    return pathname === href || pathname.startsWith(href + "/");
  }
  const [logoutError, setLogoutError] = useState("");
  const [loggingOut, setLoggingOut] = useState(false);
  async function logout() {
    setLogoutError("");
    setLoggingOut(true);
    try {
      await apiRequest("auth/logout", { method: "POST", body: "{}" }, session.csrf_token);
      router.replace("/login");
      router.refresh();
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        router.replace("/login");
        router.refresh();
      } else setLogoutError("Sesi belum berhasil dicabut. Periksa koneksi dan tekan Keluar kembali.");
    } finally {
      setLoggingOut(false);
    }
  }
  const width = mini ? "76px" : "264px";
  const navProps = { sections: visibleSections, collapsed, toggleSection, activeLink };
  return (
    <SessionContext.Provider value={session}>
      <PrivacyProvider>
        <TaskProvider session={session}>
          <Flex minH="100vh" align="stretch">
            <Flex
              as="aside"
              direction="column"
              w={width}
              bg="sidebar.bg"
              position="fixed"
              inset="0 auto 0 0"
              zIndex="20"
              display={{ base: "none", lg: "flex" }}
              transition="width .2s ease"
            >
              <Brand mini={mini} />
              <NavList {...navProps} mini={mini} />
              <UserCard session={session} mini={mini} loggingOut={loggingOut} logout={logout} />
            </Flex>
            <Drawer.Root open={drawer} onOpenChange={event => setDrawer(event.open)} placement="start">
              <Portal>
                <Drawer.Backdrop />
                <Drawer.Positioner>
                  <Drawer.Content bg="sidebar.bg" maxW="288px">
                    <Flex direction="column" h="100%">
                      <HStack justify="space-between" pr="3">
                        <Brand mini={false} />
                        <Drawer.CloseTrigger asChild>
                          <CloseButton
                            size="sm"
                            color="white"
                            _hover={{ bg: "sidebar.hover" }}
                            aria-label="Tutup menu"
                          />
                        </Drawer.CloseTrigger>
                      </HStack>
                      <NavList {...navProps} mini={false} onNavigate={() => setDrawer(false)} />
                      <UserCard session={session} mini={false} loggingOut={loggingOut} logout={logout} />
                    </Flex>
                  </Drawer.Content>
                </Drawer.Positioner>
              </Portal>
            </Drawer.Root>
            <Box flex="1" ml={{ base: 0, lg: width }} minW="0" transition="margin-left .2s ease">
              <Flex
                as="header"
                h="68px"
                position="sticky"
                top="0"
                zIndex="15"
                px={{ base: "3", md: "6", xl: "8" }}
                borderBottom="1px solid"
                borderColor="border.line"
                bg="white"
                align="center"
                gap={{ base: "2", md: "4" }}
              >
                <IconButton
                  display={{ base: "inline-flex", lg: "none" }}
                  aria-label="Buka menu"
                  variant="ghost"
                  size="sm"
                  onClick={() => setDrawer(true)}
                >
                  <Menu size={20} />
                </IconButton>
                <IconButton
                  display={{ base: "none", lg: "inline-flex" }}
                  aria-label={mini ? "Lebarkan menu" : "Ciutkan menu"}
                  title={mini ? "Lebarkan menu" : "Ciutkan menu"}
                  variant="ghost"
                  size="sm"
                  color="fg.muted"
                  onClick={toggleMini}
                >
                  {mini ? <PanelLeftOpen size={19} /> : <PanelLeftClose size={19} />}
                </IconButton>
                <QuickMenu items={navigation} onGo={href => router.push(href)} />
                <HStack gap={{ base: "1", md: "4" }} ml="auto" flexShrink="0">
                  <PrivacyToggle />
                  <HStack
                    display={{ base: "none", md: "flex" }}
                    gap="1.5"
                    px="2.5"
                    py="1"
                    bg="#FEF3E2"
                    borderRadius="full"
                  >
                    <Box w="6px" h="6px" bg="#B45309" borderRadius="full" />
                    <Text fontSize="11px" fontWeight="650" color="#B45309">
                      Development
                    </Text>
                  </HStack>
                  <NavClock />
                  <TaskBell />
                  <HStack
                    gap="2.5"
                    pl={{ base: "1", md: "4" }}
                    borderLeft={{ md: "1px solid" }}
                    borderColor={{ md: "border.line" }}
                  >
                    <Box
                      w="36px"
                      h="36px"
                      borderRadius="full"
                      bg="brand.50"
                      color="brand.700"
                      display="flex"
                      alignItems="center"
                      justifyContent="center"
                      fontSize="14px"
                      fontWeight="700"
                      flexShrink="0"
                      aria-hidden
                    >
                      {userInitial(session)}
                    </Box>
                    <Box display={{ base: "none", sm: "block" }} maxW={{ base: "27vw", lg: "180px" }}>
                      <Text fontSize="13px" fontWeight="650" truncate>
                        {userName(session)}
                      </Text>
                      <Text fontSize="11px" color="fg.muted" truncate>
                        {userRole(session)}
                      </Text>
                    </Box>
                  </HStack>
                </HStack>
              </Flex>
              {logoutError && (
                <Box role="alert" bg="#FEF3F2" color="#B42318" px={{ base: "4", md: "8" }} py="3" fontSize="13px">
                  {logoutError}
                </Box>
              )}
              {session.mfa_setup_required && pathname !== "/security" && (
                <Box bg="#FEF3E2" color="#8A3F06" px={{ base: "4", md: "8" }} py="3" fontSize="13px">
                  Lengkapi autentikasi dua langkah untuk menggunakan akun ini.{" "}
                  <Link href="/security">
                    <u>Amankan akun</u>
                  </Link>
                </Box>
              )}
              <Box as="main" p={{ base: "4", md: "6", xl: "8" }} maxW="1600px" mx="auto">
                {children}
              </Box>
            </Box>
          </Flex>
        </TaskProvider>
      </PrivacyProvider>
    </SessionContext.Provider>
  );
}

function PrivacyToggle() {
  const { hidden, toggle } = usePrivacy();
  return (
    <IconButton
      aria-label={hidden ? "Tampilkan identitas pasien" : "Sembunyikan identitas pasien"}
      title={hidden ? "Tampilkan identitas pasien" : "Sembunyikan identitas pasien (untuk demo atau berbagi layar)"}
      aria-pressed={hidden}
      variant={hidden ? "subtle" : "ghost"}
      colorPalette={hidden ? "brand" : "gray"}
      size="sm"
      onClick={toggle}
    >
      {hidden ? <EyeOff size={18} /> : <Eye size={18} />}
    </IconButton>
  );
}

function pageLocation(pathname: string, search: string) {
  let best: { section: string; label: string; length: number } | null = null;
  for (const section of sections)
    for (const item of section.items) {
      const [href, query] = item.href.split("?");
      const score = href.length + (query && search.includes(query) ? 1000 : 0);
      if ((pathname === href || pathname.startsWith(href + "/")) && (!best || score > best.length))
        best = { section: section.title, label: item.label, length: score };
    }
  return best;
}

/** Kepala halaman ringkas: lokasi menu, judul fungsional dan keterangan singkat. */
export function PageIntro({
  title,
  description,
  action,
  backHref
}: {
  eyebrow?: string;
  title: string;
  description: string;
  action?: React.ReactNode;
  backHref?: string;
}) {
  const pathname = usePathname(),
    search = useSearchParams().toString();
  const location = pageLocation(pathname, search);
  const heading = location?.label ?? title.replace(/\.$/, "");
  return (
    <Flex
      justify="space-between"
      align={{ base: "start", md: "center" }}
      direction={{ base: "column", md: "row" }}
      gap="4"
      mb="6"
    >
      <HStack gap="3" align="start" minW="0">
        {backHref && (
          <Box
            asChild
            flexShrink="0"
            display="inline-flex"
            alignItems="center"
            justifyContent="center"
            w="40px"
            h="40px"
            borderRadius="lg"
            bg="white"
            border="1px solid"
            borderColor="border.line"
            color="brand.700"
            _hover={{ borderColor: "brand.300", bg: "brand.50" }}
          >
            <Link href={backHref} aria-label="Kembali">
              <ArrowLeft size={18} />
            </Link>
          </Box>
        )}
        <Box minW="0">
          <Text
            as="h1"
            fontSize={{ base: "21px", md: "24px" }}
            fontWeight="700"
            letterSpacing="-.4px"
            lineHeight="1.25"
            color="fg"
            textWrap="balance"
          >
            {heading}
          </Text>
          {location && (
            <HStack as="nav" aria-label="Lokasi halaman" gap="1.5" fontSize="12px" color="fg.muted" mt="1">
              <Text>{location.section}</Text>
              <ChevronRight size={12} aria-hidden />
              <Text color="brand.700" fontWeight="600">
                {location.label}
              </Text>
            </HStack>
          )}
          <Text
            color="fg.muted"
            fontSize="13px"
            lineHeight="1.6"
            mt="1.5"
            maxW="72ch"
            lineClamp={2}
            title={description}
          >
            {description}
          </Text>
        </Box>
      </HStack>
      {action && (
        <HStack flexShrink="0" gap="2" flexWrap="wrap">
          {action}
        </HStack>
      )}
    </Flex>
  );
}

export function Notice({ children, error = false }: { children: React.ReactNode; error?: boolean }) {
  const Icon = error ? CircleAlert : Info;
  return (
    <HStack
      role={error ? "alert" : "status"}
      align="start"
      gap="3"
      p="4"
      my="4"
      borderRadius="lg"
      border="1px solid"
      borderColor={error ? "#F6D3CF" : "#CCE9F5"}
      bg={error ? "#FEF3F2" : "#E6F4FA"}
      color={error ? "#B42318" : "#005A80"}
      fontSize="13px"
      lineHeight="1.7"
    >
      <Box flexShrink="0" mt="0.5" display="inline-flex">
        <Icon size={16} aria-hidden />
      </Box>
      <Box minW="0">{children}</Box>
    </HStack>
  );
}
