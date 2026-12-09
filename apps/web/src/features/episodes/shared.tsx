"use client";

import Link from "next/link";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Datum, Details, shortID, timeLabel } from "@/features/billing/shared";

export const episodeBase = "frontdesk/episodes";
export const adtBase = "frontdesk/adt";
export const localTime = (value?: string | null) => value ? new Date(new Date(value).getTime() + 7 * 3600000).toISOString().slice(0, -1) : "";
export const uuid = (value: string) => /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(value);

const labels: Record<string, string> = {
  emergency: "IGD", inpatient: "Rawat inap", outpatient: "Rawat jalan", requested: "Permintaan tercatat",
  waiting: "Daftar tunggu", pending: "Menunggu", active: "Aktif", registered: "Terdaftar", admitted: "Sudah ditempatkan",
  ready: "Siap digunakan", blocked: "Diblokir", cleaning: "Perlu pembersihan", reserved: "Direservasi", occupied: "Terisi",
  expired: "Reservasi kedaluwarsa", released: "Dilepas", cancelled: "Dibatalkan", completed: "Selesai", closed: "Ditutup",
  planned: "Rencana transfer", accepted: "Diterima", committed: "Transfer tercatat", pending_review: "Menunggu reviewer",
  draft: "Draft", submitted: "Menunggu review", approved: "Disetujui", rejected: "Ditolak",
  discharged: "Pulang klinis", referred: "Dirujuk", deceased: "Meninggal", physical_exit: "Keluar fisik tercatat",
  not_documented: "Belum didokumentasikan", not_invoiced: "Belum ditagihkan", hourly_ceiling: "Jam terpakai dibulatkan ke atas",
  per_hour_ceiling: "Per jam terpakai", elapsed_24h_ceiling: "Per 24 jam terpakai", native_pending: "Menunggu buku besar"
};
export const statusLabel = (value?: string | null) => labels[value ?? ""] ?? value ?? "—";
export function AcuteStatus({ value }: { value?: string | null }) {
  const warning = ["blocked", "cleaning", "pending", "waiting", "pending_review", "submitted", "expired", "rejected", "deceased"].includes(value ?? "");
  return <Text as="span" display="inline-block" borderRadius="full" px="3" py="1" fontSize="11px" bg={warning ? "#fff1e8" : "#eef4e9"} color={warning ? "#915033" : "brand.700"}>{statusLabel(value)}</Text>;
}
export function AcuteLinks() {
  return <HStack gap="3" flexWrap="wrap" mb="5"><Button asChild size="sm" variant="outline"><Link href="/acute">IGD & admisi</Link></Button><Button asChild size="sm" variant="outline"><Link href="/beds">Bed & perpindahan</Link></Button><Button asChild size="sm" variant="outline"><Link href="/patients">Identitas pasien</Link></Button><Button asChild size="sm" variant="outline"><Link href="/billing">Billing & kasir</Link></Button></HStack>;
}
export function SourceRecord({ id, title, status, at, children }: { id: string; title: string; status?: string | null; at?: string | null; children?: React.ReactNode }) {
  return <Box border="1px solid #dfe6d9" borderRadius="lg" p="4" my="4" minW="0" data-record-id={id}><HStack justify="space-between" gap="3" flexWrap="wrap"><Text fontSize="14px" fontWeight="600" overflowWrap="anywhere">{title}</Text>{status && <AcuteStatus value={status} />}</HStack><Details><Datum label="Referensi" value={shortID(id)} />{at && <Datum label="Waktu kejadian" value={timeLabel(at)} />}</Details>{children}</Box>;
}
