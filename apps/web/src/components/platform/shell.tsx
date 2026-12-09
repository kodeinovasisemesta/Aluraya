"use client";

import { createContext, useContext, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Box, Button, Flex, HStack, Text, VStack } from "@chakra-ui/react";
import { Activity, ArrowUpRight, Boxes, CircleHelp, FileLock2, Fingerprint, LayoutDashboard, LogOut, ShieldCheck, UsersRound, Workflow, Building2, ClipboardList, BookOpen, UserCheck, ContactRound, ReceiptText, CalendarDays } from "lucide-react";
import { ApiError, type Session } from "@/lib/api/types";
import { apiRequest } from "@/lib/api/client";
import { isBillingRole, isFinanceRole, roleLabel } from "@/lib/role-navigation";

const SessionContext = createContext<Session | null>(null);
export function useSession() {
  const session = useContext(SessionContext);
  if (!session) throw new Error("Session provider required");
  return session;
}

const items = [
  { href: "/workspace", label: "Ringkasan", icon: LayoutDashboard },
  { href: "/patients", label: "Identitas pasien / MPI", icon: ContactRound },
  { href: "/frontdesk", label: "Loket hari ini", icon: CalendarDays },
  { href: "/acute", label: "IGD & rawat inap", icon: ClipboardList },
  { href: "/beds", label: "Bed & ADT", icon: Building2 },
  { href: "/emr", label: "Rekam medis / RME", icon: BookOpen },
  { href: "/care", label: "Keperawatan & eMAR", icon: UserCheck },
  { href: "/supply", label: "Stok & persediaan", icon: Boxes },
  { href: "/diagnostics?kind=lab", label: "Laboratorium", icon: ClipboardList, permission: "diagnostics.read" },
  { href: "/diagnostics?kind=radiology", label: "Radiologi", icon: ClipboardList, permission: "diagnostics.read" },
  { href: "/dispensing", label: "Pelayanan farmasi", icon: Boxes },
  { href: "/revenue", label: "Tarif & Revenue", icon: ReceiptText },
  { href: "/revenue/accounting", label: "Finance & akuntansi", icon: ReceiptText, permission: "finance.read" },
  { href: "/revenue/cash-bank", label: "Cash & Bank", icon: ReceiptText, permission: "finance.read" },
  { href: "/billing", label: "Billing & kasir", icon: ReceiptText },
  { href: "/claims", label: "Klaim & casemix", icon: ClipboardList },
  { href: "/pilot", label: "Kesiapan pilot", icon: ShieldCheck },
  { href: "/masters", label: "Master & formularium", icon: Building2 },
  { href: "/people", label: "Staf & privilege", icon: UserCheck },
  { href: "/governance", label: "SOP & template", icon: BookOpen },
  { href: "/quality", label: "Laporan mutu", icon: ClipboardList },
  { href: "/access", label: "Pengguna & akses", icon: UsersRound },
  { href: "/audit", label: "Jejak audit", icon: Fingerprint },
  { href: "/files", label: "Berkas privat", icon: FileLock2 },
  { href: "/outbox", label: "Antrean integrasi", icon: Workflow },
  { href: "/security", label: "Keamanan akun", icon: ShieldCheck },
  { href: "/modules", label: "Peta modul", icon: Boxes }
];

export function Shell({ session, children }: { session: Session; children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter(), query = useSearchParams();
  const scoped = isBillingRole(session.user.role) || isFinanceRole(session.user.role);
  const navigation = items.filter(item => {
    if (session.mfa_setup_required) return item.href === "/security";
    if (isFinanceRole(session.user.role) && !["/revenue/accounting", "/revenue/cash-bank", "/security"].includes(item.href)) return false;
    if (isBillingRole(session.user.role) && !["/billing", "/security"].includes(item.href)) return false;
    return !item.permission || session.permissions.includes(item.permission);
  });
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
      <Box as="aside" w="248px" bg="#fcfdfb" borderRight="1px solid" borderColor="#e1e7df" position="fixed" inset="0 auto 0 0" display={{ base: "none", lg: "block" }}>
        <HStack px="7" pt="8" pb="10" gap="3">
          <Box p="2" borderRadius="xl" bg="brand.700" color="white"><Activity size={22} strokeWidth={1.7} /></Box>
          <Text fontSize="27px" fontWeight="600" letterSpacing="-1.2px">aluraya<Text as="span" color="brand.500">.</Text></Text>
        </HStack>
        <Text px="7" mb="3" color="#869287" fontSize="10px" fontWeight="700" letterSpacing="1.8px">RUANG KERJA</Text>
        <VStack as="nav" aria-label="Navigasi utama" gap="1" align="stretch" px="4" maxH="calc(100vh - 360px)" overflowY="auto">
          {navigation.map(({ href, label, icon: Icon }) => {
            const active = activeLink(href);
            return <Box asChild key={href} display="flex" alignItems="center" gap="3" py="3" px="4" borderRadius="lg" fontSize="13px" fontWeight={active ? "600" : "400"} bg={active ? "#eaf2e9" : "transparent"} color={active ? "brand.700" : "#647167"} _hover={{ bg: "#eff4ec", color: "brand.700" }}>
              <Link href={href} aria-current={active ? "page" : undefined}><Icon size={17} strokeWidth={1.7} />{label}</Link>
            </Box>;
          })}
        </VStack>
        {!scoped && !session.mfa_setup_required && <Box position="absolute" bottom="6" left="5" right="5" p="4" border="1px solid #e1e7df" borderRadius="xl" bg="#f5f7f1">
          <HStack mb="2" gap="2"><CircleHelp size={15} /><Text fontSize="12px" fontWeight="600">Mulai dari fondasi</Text></HStack>
          <Text fontSize="11px" color="#758170" lineHeight="1.8" mb="3">Kontrol akses dan alur data menjadi dasar setiap layanan.</Text>
          <Box asChild fontSize="11px" color="brand.700" fontWeight="600" display="flex" justifyContent="space-between"><Link href="/modules">Lihat peta pengembangan<ArrowUpRight size={14} /></Link></Box>
        </Box>}
      </Box>
      <Box flex="1" ml={{ base: 0, lg: "248px" }} minW="0">
        <Flex as="header" h="80px" px={{ base: "5", md: "10" }} borderBottom="1px solid #e4e8e0" bg="#fcfdfb" align="center" justify="space-between" gap="4">
          <Box><Text fontSize="11px" color="#849081" mb="1">ALURAYA HEALTH</Text><Text fontSize="13px" fontWeight="500">Menyatukan alur layanan kesehatan.</Text></Box>
          <HStack gap="4">
            <HStack display={{ base: "none", md: "flex" }} gap="2" px="3" py="1.5" bg="#f2f4e9" borderRadius="full"><Box w="5px" h="5px" bg="#8c9b54" borderRadius="full" /><Text fontSize="10px" fontWeight="600" color="#78863f">DEVELOPMENT</Text></HStack>
            <Box textAlign="right" display={{ base: "none", sm: "block" }}><Text fontSize="12px" fontWeight="600">{session.user.name || session.user.email}</Text><Text fontSize="10px" color="#849081">{roleLabel(session.user.role)}</Text></Box>
            <Button aria-label="Keluar dari akun" variant="ghost" size="sm" loading={loggingOut} onClick={logout}><LogOut size={17} /></Button>
          </HStack>
        </Flex>
        {logoutError && <Box role="alert" bg="#fbece7" color="#924b35" px="10" py="3" fontSize="12px">{logoutError}</Box>}
        <Box display={{ base: "flex", lg: "none" }} as="nav" aria-label="Navigasi utama" overflowX="auto" gap="2" p="3" borderBottom="1px solid #e1e7df">
          {navigation.map(({ href, label }) => <Button asChild key={href} variant={activeLink(href) ? "subtle" : "ghost"} size="xs" colorPalette="brand" flexShrink="0"><Link href={href} aria-current={activeLink(href) ? "page" : undefined}>{label}</Link></Button>)}
        </Box>
        {session.mfa_setup_required && pathname !== "/security" && <Box bg="#faf2dc" px="10" py="3" fontSize="12px">Lengkapi autentikasi dua langkah untuk menggunakan akun ini. <Link href="/security"><u>Amankan akun</u></Link></Box>}
        <Box as="main" p={{ base: "5", md: "9", xl: "10" }} maxW="1600px" mx="auto">{children}</Box>
      </Box>
    </Flex>
  </SessionContext.Provider>;
}

export function PageIntro({ eyebrow, title, description, action }: { eyebrow: string; title: string; description: string; action?: React.ReactNode }) {
  return <Flex justify="space-between" align={{ base: "start", md: "end" }} direction={{ base: "column", md: "row" }} gap="5" mb="8">
    <Box><Text fontSize="10px" color="brand.600" letterSpacing="1.7px" fontWeight="700" mb="3">{eyebrow}</Text><Text as="h1" fontSize={{ base: "29px", md: "36px" }} fontFamily="Georgia, serif" letterSpacing="-1px" lineHeight="1.2" mb="3">{title}</Text><Text color="#7b877c" fontSize="13px" lineHeight="1.8" maxW="650px">{description}</Text></Box>{action}
  </Flex>;
}

export function Notice({ children, error = false }: { children: React.ReactNode; error?: boolean }) {
  return <Box role={error ? "alert" : "status"} p="4" my="4" borderRadius="lg" bg={error ? "#fbece7" : "#eef5eb"} color={error ? "#924b35" : "#426743"} fontSize="13px" lineHeight="1.7">{children}</Box>;
}
