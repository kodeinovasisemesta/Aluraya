"use client";

import { useState } from "react";
import Link from "next/link";
import { Box, Button, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { ArrowRight, CalendarCheck2, CircleAlert, CircleCheck, RefreshCw } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { canPrepareDemo, nextDemoStep, type DailyDemo, type DemoRegistration } from "./daily-demo";
import { errorMessage } from "./shared";

const actions: Record<string, [string, string, string]> = {
  schedule: ["Jadwal & cuti", "/frontdesk/schedules", "frontdesk.read"],
  nurse: ["Penugasan perawat", "/care", "care.read"],
  tariff: ["Tarif & penjamin", "/revenue", "revenue.read"],
  stock: ["Stok & gudang", "/supply", "supply.read"],
  cashier: ["Billing & kasir", "/billing", "billing.read"],
  coa: ["Akuntansi", "/revenue/accounting", "finance.read"],
  cash: ["Kas & bank", "/revenue/cash-bank", "finance.read"],
  owner: ["Akuntansi", "/revenue/accounting", "finance.read"],
  period: ["Akuntansi", "/revenue/accounting", "finance.read"],
};

function ServiceGuide({ demo }: { demo: DailyDemo }) {
  if (!demo.services) return null;
  const rows = [
    ["Konsultasi", "DEMO_CONSULT", "Rp75.000", demo.checks.some(c => c.key === "tariff" && c.ready)],
    ["Laboratorium", "DEMO_S2_LAB_TEST", "Rp100.000", demo.services.lab],
    ["Radiologi", "DEMO_S2_RAD_TEST", "Rp150.000", demo.services.radiology],
    ["Farmasi", "DEMO_S2_DRUG", "Rp25.000", demo.services.pharmacy],
  ] as const;
  return <Box mb="4" bg="white" borderWidth="1px" borderColor="brand.100" px="4" py="3" borderRadius="lg" color="brand.800">
    <details>
      <summary style={{ cursor: "pointer", fontSize: "14px", fontWeight: 600 }}>
        Latihan empat layanan · {rows.every(row => row[3]) ? "Rp350.000" : "Periksa tarif, profil atau stok simulasi"}
      </summary>
      <Text fontSize="xs" my="3">Pilih pasien umum. Di RME, ajukan setiap layanan satu kali dengan jumlah satu. Periksa semua biaya sebelum menerbitkan satu invoice.</Text>
      <Grid templateColumns={{ base: "1fr", md: "repeat(2, minmax(0, 1fr))", xl: "repeat(4, minmax(0, 1fr))" }} gap="3">
        {rows.map(([name, code, price, ready]) => <Box key={code}>
          <Text fontWeight="600" fontSize="sm">{name} · {price}</Text>
          <Text fontFamily="mono" fontSize="xs" userSelect="all" mt="1">{code}</Text>
          {!ready && <Text color="#8c431b" fontSize="xs">Perlu ditinjau</Text>}
        </Box>)}
      </Grid>
      <Text fontSize="xs" color="fg.muted" mt="3">Ikuti perkembangan di Ringkasan → Tugas aktif atau buka ikon lonceng. Petugas tiap unit tetap mengonfirmasi layanan.</Text>
    </details>
  </Box>;
}

export function DailyDemoPanel({ date, register }: { date: string; register: (demo: DemoRegistration) => void }) {
  const session = useSession();
  const [demo, setDemo] = useState<DailyDemo>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  if (!canPrepareDemo(session)) return null;
  const step = demo && nextDemoStep(demo, date);

  async function prepare() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      const result = await apiRequest<DailyDemo>("frontdesk/daily-demo", { method: "POST", body: "{}" }, session.csrf_token);
      if (result.date !== date || !result.checks?.length) throw new Error("Periksa tanggal WIB dan muat ulang Loket hari ini.");
      setDemo(result);
    } catch (cause) {
      setDemo(undefined);
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  return <Box as="section" aria-labelledby="demo-harian" mb="5" borderWidth="1px" borderColor="brand.200" borderRadius="xl"
    bg="brand.50" p={{ base: "4", md: "5" }} overflowWrap="anywhere">
    <Flex justify="space-between" align={{ base: "start", md: "center" }} gap="4" wrap="wrap">
      <Box flex="1 1 21rem" minW="0">
        <HStack color="brand.800"><CalendarCheck2 size={18} aria-hidden />
          <Text as="h2" id="demo-harian" fontWeight="600">Demo rawat jalan lokal</Text>
        </HStack>
        <Text fontSize="sm" color="brand.700" mt="1" role="status">
          {busy ? "Menyiapkan data dan memeriksa layanan…" : demo
            ? `${demo.checks.filter(row => row.ready).length} dari ${demo.checks.length} pemeriksaan siap.`
            : "Siapkan pasien simulasi, jadwal dokter dan shift perawat untuk hari ini. Riwayat sebelumnya tetap tersimpan."}
        </Text>
      </Box>
      <Button size="sm" colorPalette="brand" variant="outline" onClick={prepare} loading={busy}>
        {demo ? <><RefreshCw size={15} aria-hidden />Periksa ulang</> : "Siapkan Demo Hari Ini"}
      </Button>
    </Flex>
    {error && <Box mt="4"><Notice error>{error}</Notice></Box>}
    {demo && !busy && <>
      <Grid templateColumns={{ base: "1fr", md: "repeat(2,minmax(0,1fr))", xl: "repeat(5,minmax(0,1fr))" }}
        gap="4" py="4" my="4" borderBlockWidth="1px" borderColor="brand.200">
        {demo.checks.map(row => {
          const action = actions[row.key];
          return <Box key={row.key} minW="0">
            <HStack gap="1.5" color={row.ready ? "brand.700" : "#8c431b"}>
              {row.ready ? <CircleCheck size={15} aria-hidden /> : <CircleAlert size={15} aria-hidden />}
              <Text fontSize="sm" fontWeight="600">{row.label}</Text>
            </HStack>
            <Text fontSize="xs" mt="1" lineHeight="1.6">{!row.ready && <strong>Perlu ditinjau. </strong>}{row.detail}</Text>
            {!row.ready && action && session.permissions.includes(action[2]) &&
              <Text fontSize="xs" mt="1" color="brand.700"><Link href={action[1]} prefetch={false}><u>{action[0]}</u></Link></Text>}
          </Box>;
        })}
      </Grid>
      <ServiceGuide demo={demo} />
      <Flex gap="3" wrap="wrap" align="center" justify="space-between">
        <Text fontSize="sm">
          {[demo.patient_mrn && `RM ${demo.patient_mrn}`, demo.schedule_code && `Sesi ${demo.schedule_code}`].filter(Boolean).join(" · ")}
          {!step && " Periksa kesiapan pasien dan jadwal sebelum melanjutkan."}
        </Text>
        {step?.registration ? <Button size="sm" colorPalette="brand" onClick={() => register(step.registration)}>
          {step.action}<ArrowRight size={15} aria-hidden />
        </Button> : step?.href && <Button size="sm" asChild colorPalette="brand">
          <Link href={step.href} prefetch={false}>{step.action}<ArrowRight size={15} aria-hidden /></Link>
        </Button>}
      </Flex>
    </>}
  </Box>;
}
