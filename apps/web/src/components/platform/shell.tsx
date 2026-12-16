"use client";

import { createContext, useContext, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Box, Button, chakra, Flex, HStack, Text, VStack } from "@chakra-ui/react";
import { Activity, ArrowLeft, BedDouble, CircleAlert, Info, BookOpen, Boxes, Building2, CalendarDays, ChevronDown, ChevronRight, ClipboardList, ContactRound, FileCheck2, FileLock2, Fingerprint, FlaskConical, HeartPulse, Landmark, LayoutDashboard, LogOut, Pill, ReceiptText, ScanLine, Search, ShieldCheck, Siren, UserCheck, UsersRound, Wallet, Workflow } from "lucide-react";
import { ApiError, type Session } from "@/lib/api/types";
import { apiRequest } from "@/lib/api/client";
import { isBillingRole, isFinanceRole, roleLabel } from "@/lib/role-navigation";

const SessionContext = createContext<Session | null>(null);
export function useSession() {
  const session = useContext(SessionContext);
  if (!session) throw new Error("Session provider required");
  return session;
}

type NavItem = { href: string; label: string; icon: typeof Activity; permission?: string | string[]; keywords?: string };
type NavSection = { key: string; title: string; items: NavItem[] };

// Menu dikelompokkan per area kerja RS. Izin hanya menentukan tampilan;
// server tetap memeriksa setiap akses.
const sections: NavSection[] = [
  { key: "pelayanan", title: "Pelayanan pasien", items: [
    { href: "/workspace", label: "Ringkasan", icon: LayoutDashboard, keywords: "beranda dashboard home" },
    { href: "/patients", label: "Data pasien (MPI)", icon: ContactRound, permission: "mpi.read", keywords: "identitas rm mrn cari pasien" },
    { href: "/frontdesk", label: "Pendaftaran & antrean", icon: CalendarDays, permission: "frontdesk.read", keywords: "loket rawat jalan booking jadwal" },
    { href: "/acute", label: "IGD & rawat inap", icon: Siren, permission: "episodes.read", keywords: "gawat darurat triase admisi" },
    { href: "/beds", label: "Bed & kamar", icon: BedDouble, permission: "adt.read", keywords: "adt transfer bed board" },
  ] },
  { key: "klinis", title: "Klinis", items: [
    { href: "/emr", label: "Rekam medis (RME)", icon: BookOpen, permission: "emr.read", keywords: "soap resep order diagnosis" },
    { href: "/care", label: "Keperawatan & eMAR", icon: HeartPulse, permission: "care.read", keywords: "asuhan perawat pemberian obat handover" },
  ] },
  { key: "penunjang", title: "Penunjang", items: [
    { href: "/diagnostics?kind=lab", label: "Laboratorium", icon: FlaskConical, permission: ["diagnostics.read", "lab.read"], keywords: "lab spesimen hasil" },
    { href: "/diagnostics?kind=radiology", label: "Radiologi", icon: ScanLine, permission: ["diagnostics.read", "radiology.read"], keywords: "rontgen ct usg" },
    { href: "/dispensing", label: "Farmasi", icon: Pill, permission: "pharmacy.dispensing.read", keywords: "apotek resep dispensing obat" },
    { href: "/supply", label: "Stok & gudang", icon: Boxes, permission: "supply.read", keywords: "persediaan batch logistik" },
  ] },
  { key: "keuangan", title: "Keuangan", items: [
    { href: "/billing", label: "Billing & kasir", icon: Wallet, permission: "billing.read", keywords: "tagihan invoice bayar kwitansi" },
    { href: "/claims", label: "Klaim & casemix", icon: FileCheck2, permission: "claims.read", keywords: "bpjs inacbg" },
    { href: "/revenue", label: "Tarif & penjamin", icon: ReceiptText, permission: "revenue.read", keywords: "harga paket kontrak" },
    { href: "/revenue/accounting", label: "Akuntansi", icon: Landmark, permission: "finance.read", keywords: "jurnal coa buku besar" },
    { href: "/revenue/cash-bank", label: "Kas & bank", icon: Landmark, permission: "finance.read", keywords: "rekonsiliasi" },
  ] },
  { key: "mutu", title: "Mutu & regulasi", items: [
    { href: "/quality", label: "Laporan mutu & insiden", icon: ClipboardList, permission: "quality.read", keywords: "keselamatan pasien ikp" },
    { href: "/governance", label: "SOP & template", icon: BookOpen, permission: "governance.read", keywords: "protokol dokumen kebijakan" },
  ] },
  { key: "admin", title: "Administrasi sistem", items: [
    { href: "/masters", label: "Master & formularium", icon: Building2, permission: "master.write", keywords: "unit kamar katalog obat" },
    { href: "/people", label: "Staf & kewenangan", icon: UserCheck, permission: "people.read", keywords: "sip str privilege pegawai" },
    { href: "/access", label: "Pengguna & role", icon: UsersRound, permission: "identity.users.read", keywords: "akun user login" },
    { href: "/audit", label: "Jejak audit", icon: Fingerprint, permission: "audit.read", keywords: "log" },
    { href: "/files", label: "Berkas privat", icon: FileLock2, permission: "files.read", keywords: "dokumen upload" },
    { href: "/outbox", label: "Antrean integrasi", icon: Workflow, permission: "integrations.read", keywords: "satusehat bpjs outbox" },
    { href: "/pilot", label: "Kesiapan pilot", icon: ShieldCheck, permission: "pilot.read", keywords: "uat go live" },
    { href: "/modules", label: "Peta modul", icon: Boxes, permission: "identity.users.read", keywords: "roadmap" },
  ] },
  { key: "akun", title: "Akun saya", items: [
    { href: "/security", label: "Keamanan akun", icon: ShieldCheck, keywords: "password mfa" },
  ] },
];

function NavClock() {
  const [now, setNow] = useState<Date | null>(null);
  useEffect(() => { setNow(new Date()); const t = setInterval(() => setNow(new Date()), 30000); return () => clearInterval(t); }, []);
  if (!now) return null;
  const date = now.toLocaleDateString("id-ID", { timeZone: "Asia/Jakarta", weekday: "long", day: "numeric", month: "long" });
  const time = now.toLocaleTimeString("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
  return <Box textAlign="right" display={{ base: "none", md: "block" }}><Text fontSize="18px" fontWeight="600" lineHeight="1.1">{time} <Text as="span" fontSize="11px" color="#838B91">WIB</Text></Text><Text fontSize="11px" color="#838B91">{date}</Text></Box>;
}

function QuickMenu({ items, onGo }: { items: (NavItem & { section: string })[]; onGo: (href: string) => void }) {
  const [query, setQuery] = useState(""), [open, setOpen] = useState(false), [index, setIndex] = useState(0), input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    function key(event: KeyboardEvent) { if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") { event.preventDefault(); input.current?.focus(); setOpen(true); } }
    window.addEventListener("keydown", key); return () => window.removeEventListener("keydown", key);
  }, []);
  const q = query.trim().toLowerCase();
  const results = q ? items.filter(item => `${item.label} ${item.section} ${item.keywords ?? ""}`.toLowerCase().includes(q)).slice(0, 8) : items.slice(0, 8);
  function go(href: string) { setQuery(""); setOpen(false); input.current?.blur(); onGo(href); }
  return <Box position="relative" w={{ base: "100%", md: "340px" }}>
    <HStack gap="2" px="3" h="40px" border="1px solid #D6DCE1" borderRadius="lg" bg="white" _focusWithin={{ borderColor: "brand.500", boxShadow: "0 0 0 3px #E3E9ED" }}>
      <Search size={16} color="#838B91" />
      <input ref={input} value={query} placeholder="Cari menu… (Ctrl+K)" aria-label="Cari menu" style={{ border: 0, outline: "none", flex: 1, fontSize: "13px", background: "transparent" }}
        onFocus={() => setOpen(true)} onBlur={() => setTimeout(() => setOpen(false), 150)}
        onChange={event => { setQuery(event.target.value); setIndex(0); setOpen(true); }}
        onKeyDown={event => { if (event.key === "ArrowDown") { event.preventDefault(); setIndex(i => Math.min(i + 1, results.length - 1)); } else if (event.key === "ArrowUp") { event.preventDefault(); setIndex(i => Math.max(i - 1, 0)); } else if (event.key === "Enter" && results[index]) { event.preventDefault(); go(results[index].href); } else if (event.key === "Escape") { setOpen(false); input.current?.blur(); } }} />
    </HStack>
    {open && <Box position="absolute" top="44px" left="0" right="0" bg="white" border="1px solid #D6DCE1" borderRadius="lg" boxShadow="0 12px 32px rgba(15,37,55,.12)" zIndex="20" py="1" maxH="360px" overflowY="auto">
      {results.length === 0 && <Text px="4" py="3" fontSize="12px" color="#838B91">Menu tidak ditemukan.</Text>}
      {results.map((item, i) => { const Icon = item.icon; return <chakra.button key={item.href} type="button" w="100%" display="flex" alignItems="center" gap="3" px="4" py="2.5" textAlign="left" bg={i === index ? "#ECF0F3" : "transparent"} onMouseEnter={() => setIndex(i)} onMouseDown={(event: React.MouseEvent) => { event.preventDefault(); go(item.href); }}><Icon size={16} strokeWidth={1.7} /><Box><Text fontSize="13px" fontWeight="500">{item.label}</Text><Text fontSize="10px" color="#838B91">{item.section}</Text></Box></chakra.button>; })}
    </Box>}
  </Box>;
}

export function navigationFor(session: Session) {
  const allowed = (item: NavItem) => {
    if (session.mfa_setup_required) return item.href === "/security";
    if (isFinanceRole(session.user.role) && !["/revenue/accounting", "/revenue/cash-bank", "/security"].includes(item.href)) return false;
    if (isBillingRole(session.user.role) && !["/billing", "/security"].includes(item.href)) return false;
    return !item.permission || [item.permission].flat().some(code => session.permissions.includes(code));
  };
  return sections.map(section => ({ ...section, items: section.items.filter(allowed) })).filter(section => section.items.length > 0);
}

export function Shell({ session, children }: { session: Session; children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter(), query = useSearchParams();
  const visibleSections = navigationFor(session);
  const navigation = visibleSections.flatMap(section => section.items.map(item => ({ ...item, section: section.title })));
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  useEffect(() => { try { const saved = window.localStorage.getItem("aluraya.nav.collapsed"); if (saved) setCollapsed(JSON.parse(saved)); } catch { /* preferensi tampilan opsional */ } }, []);
  function toggleSection(key: string) { setCollapsed(current => { const next = { ...current, [key]: !current[key] }; try { window.localStorage.setItem("aluraya.nav.collapsed", JSON.stringify(next)); } catch { /* abaikan */ } return next; }); }
  function activeLink(href: string) {
    if (href === "/revenue" && (pathname === "/revenue/accounting" || pathname.startsWith("/revenue/accounting/") || pathname === "/revenue/cash-bank" || pathname.startsWith("/revenue/cash-bank/"))) return false;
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
    setLogoutError(""); setLoggingOut(true);
    try {
      await apiRequest("auth/logout", { method: "POST", body: "{}" }, session.csrf_token);
      router.replace("/login"); router.refresh();
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) { router.replace("/login"); router.refresh(); }
      else setLogoutError("Sesi belum berhasil dicabut. Periksa koneksi dan tekan Keluar kembali.");
    } finally { setLoggingOut(false); }
  }
  return <SessionContext.Provider value={session}>
    <Flex minH="100vh" align="stretch">
      <Box as="aside" w="248px" bg="#FCFDFD" borderRight="1px solid" borderColor="#DFE4E7" position="fixed" inset="0 auto 0 0" display={{ base: "none", lg: "block" }}>
        <HStack px="7" pt="8" pb="10" gap="3">
          <Box p="2" borderRadius="xl" bg="brand.700" color="white"><Activity size={22} strokeWidth={1.7} /></Box>
          <Text fontSize="27px" fontWeight="600" letterSpacing="-1.2px">aluraya<Text as="span" color="brand.500">.</Text></Text>
        </HStack>
        <VStack as="nav" aria-label="Navigasi utama" gap="1" align="stretch" px="3" pb="28" h="calc(100vh - 96px)" overflowY="auto">
          {visibleSections.map(section => {
            const hasActive = section.items.some(item => activeLink(item.href)), closed = collapsed[section.key] && !hasActive;
            return <Box key={section.key} mb="1">
              {visibleSections.length > 1 && <chakra.button type="button" w="100%" display="flex" alignItems="center" justifyContent="space-between" px="4" pt="3" pb="1.5" color="#878D92" fontSize="10px" fontWeight="700" letterSpacing="1.4px" textTransform="uppercase" onClick={() => toggleSection(section.key)} aria-expanded={!closed}>{section.title}<Box as="span" transform={closed ? "rotate(-90deg)" : "none"} transition="transform .15s"><ChevronDown size={13} /></Box></chakra.button>}
              {!closed && section.items.map(({ href, label, icon: Icon }) => {
                const active = activeLink(href);
                return <Box asChild key={href} display="flex" alignItems="center" gap="3" py="2.5" px="4" borderRadius="lg" fontSize="14px" fontWeight={active ? "600" : "400"} bg={active ? "#E3E9ED" : "transparent"} color={active ? "brand.700" : "#50585E"} borderLeft="3px solid" borderLeftColor={active ? "brand.600" : "transparent"} _hover={{ bg: "#ECF0F3", color: "brand.700" }}>
                  <Link href={href} aria-current={active ? "page" : undefined}><Icon size={18} strokeWidth={1.8} />{label}</Link>
                </Box>;
              })}
            </Box>;
          })}
        </VStack>
        <Box position="absolute" bottom="0" left="0" right="0" p="4" borderTop="1px solid #DFE4E7" bg="#FCFDFD">
          <HStack gap="3"><Box w="34px" h="34px" borderRadius="full" bg="brand.700" color="white" display="flex" alignItems="center" justifyContent="center" fontSize="13px" fontWeight="600" flexShrink="0">{(session.user.name || session.user.email).replace(/^(DEMO|dr\.|Ns\.|apt\.)\s*/gi, "").slice(0, 1).toUpperCase()}</Box><Box minW="0" flex="1"><Text fontSize="12px" fontWeight="600" truncate>{session.user.name || session.user.email}</Text><Text fontSize="10px" color="#838B91" truncate>{(session.user.role_name || roleLabel(session.user.role))}</Text></Box><Button aria-label="Keluar dari akun" title="Keluar" variant="ghost" size="sm" loading={loggingOut} onClick={logout}><LogOut size={17} /></Button></HStack>
        </Box>
      </Box>
      <Box flex="1" ml={{ base: 0, lg: "248px" }} minW="0">
        <Flex as="header" h="72px" position="sticky" top="0" zIndex="10" px={{ base: "5", md: "10" }} borderBottom="1px solid #DFE4E7" bg="#FCFDFD" align="center" justify="space-between" gap="4">
          <QuickMenu items={navigation} onGo={href => router.push(href)} />
          <HStack gap="5">
            <HStack display={{ base: "none", md: "flex" }} gap="2" px="3" py="1.5" bg="#ECF0F3" borderRadius="full"><Box w="5px" h="5px" bg="#5D7C92" borderRadius="full" /><Text fontSize="10px" fontWeight="600" color="#0A87BA">DEVELOPMENT</Text></HStack>
            <NavClock />
            <Box textAlign="right" display={{ base: "block", lg: "none" }}><Text fontSize="12px" fontWeight="600">{session.user.name || session.user.email}</Text><Text fontSize="10px" color="#838B91">{(session.user.role_name || roleLabel(session.user.role))}</Text></Box>
            <Button display={{ base: "inline-flex", lg: "none" }} aria-label="Keluar dari akun" variant="ghost" size="sm" loading={loggingOut} onClick={logout}><LogOut size={17} /></Button>
          </HStack>
        </Flex>
        {logoutError && <Box role="alert" bg="#FEF3F2" color="#B42318" px="10" py="3" fontSize="12px">{logoutError}</Box>}
        <Box display={{ base: "flex", lg: "none" }} as="nav" aria-label="Navigasi utama" overflowX="auto" gap="2" p="3" borderBottom="1px solid #DFE4E7">
          {navigation.map(({ href, label }) => <Button asChild key={href} variant={activeLink(href) ? "subtle" : "ghost"} size="xs" colorPalette="brand" flexShrink="0"><Link href={href} aria-current={activeLink(href) ? "page" : undefined}>{label}</Link></Button>)}
        </Box>
        {session.mfa_setup_required && pathname !== "/security" && <Box bg="#E6F4FA" px="10" py="3" fontSize="12px">Lengkapi autentikasi dua langkah untuk menggunakan akun ini. <Link href="/security"><u>Amankan akun</u></Link></Box>}
        <Box as="main" p={{ base: "5", md: "9", xl: "10" }} maxW="1600px" mx="auto">{children}</Box>
      </Box>
    </Flex>
  </SessionContext.Provider>;
}

function pageLocation(pathname: string, search: string) {
  let best: { section: string; label: string; length: number } | null = null;
  for (const section of sections) for (const item of section.items) {
    const [href, query] = item.href.split("?");
    const score = href.length + (query && search.includes(query) ? 1000 : 0);
    if ((pathname === href || pathname.startsWith(href + "/")) && (!best || score > best.length)) best = { section: section.title, label: item.label, length: score };
  }
  return best;
}

/** Kepala halaman ringkas: lokasi menu, judul fungsional dan keterangan singkat. */
export function PageIntro({ title, description, action, backHref }: { eyebrow?: string; title: string; description: string; action?: React.ReactNode; backHref?: string }) {
  const pathname = usePathname(), search = useSearchParams().toString();
  const location = pageLocation(pathname, search);
  const heading = location?.label ?? title.replace(/\.$/, "");
  return <Flex justify="space-between" align={{ base: "start", md: "center" }} direction={{ base: "column", md: "row" }} gap="4" mb="6">
    <HStack gap="3" align="start" minW="0">
      {backHref && <Box asChild flexShrink="0" display="inline-flex" alignItems="center" justifyContent="center" w="40px" h="40px" borderRadius="lg" bg="white" border="1px solid" borderColor="border.line" color="brand.700" _hover={{ borderColor: "brand.300", bg: "brand.50" }}><Link href={backHref} aria-label="Kembali"><ArrowLeft size={18} /></Link></Box>}
      <Box minW="0">
        <Text as="h1" fontSize={{ base: "21px", md: "24px" }} fontWeight="700" letterSpacing="-.4px" lineHeight="1.25" color="fg" textWrap="balance">{heading}</Text>
        {location && <HStack as="nav" aria-label="Lokasi halaman" gap="1.5" fontSize="12px" color="fg.muted" mt="1"><Text>{location.section}</Text><ChevronRight size={12} aria-hidden /><Text color="brand.700" fontWeight="600">{location.label}</Text></HStack>}
        <Text color="fg.muted" fontSize="13px" lineHeight="1.6" mt="1.5" maxW="72ch" lineClamp={2} title={description}>{description}</Text>
      </Box>
    </HStack>
    {action && <HStack flexShrink="0" gap="2" flexWrap="wrap">{action}</HStack>}
  </Flex>;
}

export function Notice({ children, error = false }: { children: React.ReactNode; error?: boolean }) {
  const Icon = error ? CircleAlert : Info;
  return <HStack role={error ? "alert" : "status"} align="start" gap="3" p="4" my="4" borderRadius="lg" border="1px solid" borderColor={error ? "#F6D3CF" : "#CCE9F5"} bg={error ? "#FEF3F2" : "#E6F4FA"} color={error ? "#B42318" : "#005A80"} fontSize="13px" lineHeight="1.7"><Box flexShrink="0" mt="0.5" display="inline-flex"><Icon size={16} aria-hidden /></Box><Box minW="0">{children}</Box></HStack>;
}
