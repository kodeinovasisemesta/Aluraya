"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Box, Button, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { ArrowRight, Check, RefreshCw } from "lucide-react";
import { navigationFor, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { roleLabel } from "@/lib/role-navigation";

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

function greeting() {
  const hour = Number(new Date().toLocaleString("en-US", { timeZone: "Asia/Jakarta", hour: "numeric", hour12: false }));
  return hour < 11 ? "Selamat pagi" : hour < 15 ? "Selamat siang" : hour < 19 ? "Selamat sore" : "Selamat malam";
}

export function Overview({ initialReady }: { initialReady: boolean }) {
  const session = useSession();
  const [ready, setReady] = useState(initialReady), [checking, setChecking] = useState(false), [hello, setHello] = useState(""), [today, setToday] = useState("");
  useEffect(() => { setHello(greeting()); setToday(new Date().toLocaleDateString("id-ID", { timeZone: "Asia/Jakarta", weekday: "long", day: "numeric", month: "long", year: "numeric" })); }, []);
  const admin = session.permissions.includes("identity.users.read");
  const sections = navigationFor(session).map(section => ({ ...section, items: section.items.filter(item => item.href !== "/workspace" && item.href !== "/security") })).filter(section => section.items.length);
  async function refresh() {
    setChecking(true);
    try { await apiRequest("system/status"); setReady(true); } catch { setReady(false); }
    finally { setChecking(false); }
  }
  const name = session.user.name || session.user.email;
  return <>
    <Flex justify="space-between" align={{ base: "start", md: "end" }} direction={{ base: "column", md: "row" }} gap="4" mb="8">
      <Box>
        <Text fontSize="12px" color="#838B91" mb="1">{today}</Text>
        <Text as="h1" fontSize={{ base: "26px", md: "32px" }} fontFamily="Georgia, serif" letterSpacing="-.6px" lineHeight="1.2">{hello ? `${hello}, ${name}` : name}</Text>
        <Text fontSize="13px" color="#6C747A" mt="2">{session.user.role_name || roleLabel(session.user.role)} · pilih pekerjaan yang ingin Anda mulai.</Text>
      </Box>
      {admin && <Button variant="outline" bg="white" size="sm" loading={checking} onClick={refresh}><RefreshCw size={14} />Periksa koneksi</Button>}
    </Flex>
    {sections.map(section => <Box key={section.key} mb="7">
      <Text fontSize="11px" fontWeight="700" letterSpacing="1.4px" color="#7B838A" textTransform="uppercase" mb="3">{section.title}</Text>
      <Grid templateColumns={{ base: "1fr", sm: "repeat(2, 1fr)", lg: "repeat(3, 1fr)", "2xl": "repeat(4, 1fr)" }} gap="4">
        {section.items.map(({ href, label, icon: Icon }) => <Box asChild key={href} display="flex" gap="4" alignItems="start" p="5" bg="white" border="1px solid #DEE4E7" borderRadius="xl" transition="all .15s" _hover={{ borderColor: "brand.500", boxShadow: "0 6px 18px rgba(15,37,55,.08)", transform: "translateY(-1px)" }}>
          <Link href={href}><Box flexShrink="0" display="inline-flex" color="brand.700" p="2.5" bg="#ECF0F3" borderRadius="lg"><Icon size={20} strokeWidth={1.7} /></Box><Box flex="1" minW="0"><HStack justify="space-between"><Text fontSize="14px" fontWeight="600">{label}</Text><ArrowRight size={15} color="#969FA6" /></HStack><Text fontSize="12px" color="#7C8388" mt="1" lineHeight="1.6">{hints[href] ?? ""}</Text></Box></Link>
        </Box>)}
      </Grid>
    </Box>)}
    {admin && <Box bg="white" p="6" border="1px solid #DEE4E7" borderRadius="xl" mb="6" maxW="560px">
      <HStack justify="space-between" mb="4"><Text fontWeight="600" fontSize="13px">Status sistem</Text><Box w="8px" h="8px" borderRadius="full" bg={ready ? "#668193" : "#c27b4e"} /></HStack>
      {[["API & database", ready ? "Terhubung" : "Perlu pemeriksaan"], ["Lingkungan", "Development"], ["Autentikasi dua langkah", session.user.mfa_enabled ? "Aktif" : "Belum aktif"]].map(([label, value]) => <Flex key={label} justify="space-between" gap="3" py="2.5" borderBottom="1px solid #EDF0F3"><Text color="#7E8991" fontSize="12px">{label}</Text><Text fontSize="12px" fontWeight="500">{value}</Text></Flex>)}
    </Box>}
    <Flex borderTop="1px solid #DFE4E7" pt="5" gap="4" flexWrap="wrap"><HStack gap="2" color="#7B838A" fontSize="11px"><Check size={14} /><Text>Data development sintetis · tanpa data pasien nyata</Text></HStack></Flex>
  </>;
}
