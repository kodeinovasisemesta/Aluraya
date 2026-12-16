"use client";

import Link from "next/link";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Datum, Details, shortID, timeLabel } from "@/features/billing/shared";
import { pilotLabels, purposeLabels, type Runtime, type Release } from "./types";

export const splitValues = (value: string) => [...new Set(value.split(/[\s,;]+/).map(item => item.trim()).filter(Boolean))];
export const localTime = (value?: string) => value ? new Date(new Date(value).getTime() + 7 * 3600000).toISOString().slice(0, -1) : "";
export function PilotStatus({ value }: { value: string }) {
  const good = ["go", "satisfied", "accepted", "ready_for_rehearsal", "ready_for_operational_review"].includes(value);
  return <Text as="span" display="inline-block" borderRadius="full" px="3" py="1" fontSize="11px" bg={good ? "#E9EEF1" : "#FEF3E2"} color={good ? "brand.700" : "#B42318"}>{pilotLabels[value] ?? value}</Text>;
}
export function PilotLinks() {
  return <HStack gap="3" flexWrap="wrap" mb="5"><Button asChild size="sm" variant="outline"><Link href="/pilot">Paket pilot</Link></Button><Button asChild size="sm" variant="outline"><Link href="/governance">SOP efektif</Link></Button><Button asChild size="sm" variant="outline"><Link href="/billing">Rekonsiliasi billing</Link></Button><Button asChild size="sm" variant="outline"><Link href="/outbox">Antrean integrasi</Link></Button></HStack>;
}
export function ReleaseSummary({ item }: { item: Release }) {
  return <Box bg="#ECF0F3" border="1px solid #CDD8DF" borderRadius="xl" p={{ base: "4", md: "6" }} mb="6"><Details><Datum label="Kode / revisi" value={`${item.code} · r${item.revision} / v${item.version}`} /><Datum label="Tujuan" value={purposeLabels[item.purpose]} /><Datum label="Status paket"><PilotStatus value={item.status} /></Datum><Datum label="Unit" value={shortID(item.unit_id)} /><Datum label="Lingkungan tujuan" value={item.target_environment} /><Datum label="Jadwal" value={`${timeLabel(item.starts_at)} — ${timeLabel(item.ends_at)}`} /></Details></Box>;
}
export function RuntimeView({ runtime }: { runtime: Runtime }) {
  return <><Details><Datum label="Lingkungan pemeriksaan" value={runtime.environment} /><Datum label="Kesiapan aplikasi" value={runtime.ready ? "Pemeriksaan sistem terpenuhi" : "Pemeriksaan sistem belum terpenuhi"} /></Details>{runtime.integrations.map(integration => <Box key={integration.code} py="3" borderTop="1px solid #DBE1E6"><HStack justify="space-between" gap="3" flexWrap="wrap"><Text fontSize="13px" fontWeight="600">{integration.code}</Text><PilotStatus value={integration.verified ? "satisfied" : "missing"} /></HStack><Text fontSize="12px" mt="2" color="fg.muted">{integration.configured ? "Konfigurasi tercatat" : "Belum dikonfigurasi"} · {integration.verified ? "Verifikasi mitra tercatat" : "Verifikasi mitra belum terbukti"} · {integration.status}</Text></Box>)}</>;
}
