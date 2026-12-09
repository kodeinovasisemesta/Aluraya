"use client";

import { useState } from "react";
import Link from "next/link";
import { Box, Button, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { Activity, ArrowRight, Check, Fingerprint, RefreshCw, ShieldCheck, Workflow } from "lucide-react";
import { PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";

export function Overview({ initialReady }: { initialReady: boolean }) {
  const session = useSession();
  const [ready, setReady] = useState(initialReady);
  const [checking, setChecking] = useState(false);
  async function refresh() {
    setChecking(true);
    try { await apiRequest("system/status"); setReady(true); } catch { setReady(false); }
    finally { setChecking(false); }
  }
  return <>
    <PageIntro eyebrow="RUANG KERJA / RINGKASAN" title="Fondasi untuk layanan yang lebih baik." description="Kelola identitas, kunjungan administratif, catatan klinis terotorisasi dan referensi layanan dalam satu ruang kerja." action={<Button variant="outline" bg="white" size="sm" loading={checking} onClick={refresh}><RefreshCw size={14} />Periksa koneksi</Button>} />
    <Grid templateColumns={{ base: "1fr", xl: "1.65fr 1fr" }} gap="6" mb="7">
      <Box bg="#e7eee1" p={{ base: "7", md: "9" }} borderRadius="2xl" position="relative" overflow="hidden">
        <HStack fontSize="10px" letterSpacing="1.3px" color="brand.700" mb="7"><Activity size={15} /><Text fontWeight="700">ALURAYA PLATFORM</Text></HStack>
        <Text fontFamily="Georgia, serif" fontSize="31px" letterSpacing="-.7px" lineHeight="1.25" maxW="380px" mb="4">Dimulai dari akses yang tepat dan data yang terjaga.</Text>
        <Text color="#6b7c67" lineHeight="1.9" fontSize="12px" maxW="370px" mb="7">Identitas, pendaftaran dan dokumentasi klinis terhubung dengan referensi layanan serta jejak perubahan. Setiap ruang kerja mengikuti hubungan pasien dan kewenangan petugasnya.</Text>
        <Button asChild colorPalette="brand" size="sm"><Link href="/patients">Buka identitas pasien<ArrowRight size={14} /></Link></Button>
      </Box>
      <Box bg="white" p="7" border="1px solid #e3e8df" borderRadius="2xl">
        <HStack justify="space-between" mb="7"><Text fontWeight="600" fontSize="13px">Status ruang kerja</Text><Box w="7px" h="7px" borderRadius="full" bg={ready ? "#6d9467" : "#c27b4e"} /></HStack>
        {[
          ["API & database", ready ? "Terhubung" : "Perlu pemeriksaan"],
          ["Lingkungan", "Development"],
          ["Autentikasi akun", session.user.mfa_enabled ? "Dua langkah aktif" : "Perlu diaktifkan"],
          ["Master & tata kelola", "T03 tersedia"],
          ["Identitas pasien / MPI", "T04 tersedia"],
          ["Tarif & charge", "T05 tersedia"],
          ["Pendaftaran & antrean", "T06 tersedia"],
          ["RME & order", "T07 tersedia"],
          ["Stok & persediaan", "T08 tersedia"],
          ["Lab & radiologi manual", "T09 tersedia"]
        ].map(([label, value]) => <Flex key={label} justify="space-between" gap="3" py="3.5" borderBottom="1px solid #f0f2ec"><Text color="#83907d" fontSize="12px">{label}</Text><Text fontSize="12px" fontWeight="500">{value}</Text></Flex>)}
      </Box>
    </Grid>
    <Text as="h2" fontSize="15px" fontWeight="600" mb="4">Kontrol platform</Text>
    <Grid templateColumns={{ base: "1fr", md: "repeat(3, 1fr)" }} gap="5" mb="8">
      {[
        { href: "/access", title: "Pengguna & kewenangan", text: "Atur akun dan ruang lingkup kerja sesuai penugasan.", icon: ShieldCheck, label: "Kelola akses" },
        { href: "/audit", title: "Jejak aktivitas", text: "Telusuri aktivitas yang tercatat oleh layanan platform.", icon: Fingerprint, label: "Buka jejak audit" },
        { href: "/outbox", title: "Antrean integrasi", text: "Pantau proses tertunda dan hasil pemrosesan worker.", icon: Workflow, label: "Lihat antrean" }
      ].map(({ href, title, text, icon: Icon, label }) => <Box key={href} bg="white" p="6" borderRadius="xl" border="1px solid #e3e8df"><Box display="inline-flex" color="brand.700" p="2.5" bg="#f1f5ed" borderRadius="lg" mb="5"><Icon size={19} strokeWidth={1.6} /></Box><Text fontSize="13px" fontWeight="600" mb="3">{title}</Text><Text fontSize="12px" color="#84907f" lineHeight="1.8" mb="5">{text}</Text><Box asChild display="flex" alignItems="center" justifyContent="space-between" fontSize="11px" fontWeight="600" color="brand.700"><Link href={href}>{label}<ArrowRight size={14} /></Link></Box></Box>)}
    </Grid>
    <Flex borderTop="1px solid #e1e7df" pt="5" justify="space-between" gap="4" flexWrap="wrap"><HStack gap="2" color="#7c8979" fontSize="11px"><Check size={14} /><Text>Data development sintetis · tanpa data pasien nyata</Text></HStack><Text color="#929c8d" fontSize="11px">Aluraya Health · Fondasi platform</Text></Flex>
  </>;
}
