"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Box, Button, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { PatientAvatar } from "@/components/platform/patient-header";
import { usePrivacy } from "@/components/platform/privacy";
import { SectionCard } from "@/components/platform/section-card";
import { StatusBadge } from "@/components/platform/status-badge";
import type { Impact, Patient } from "./types";

export const sexLabels: Record<string, string> = { male: "Laki-laki", female: "Perempuan", other: "Lainnya", unknown: "Belum diketahui" };
export const identityLabels: Record<string, string> = { temporary: "Identitas sementara", unverified: "Belum diverifikasi", verified: "Terverifikasi" };
export const kindLabels: Record<string, string> = { known: "Identitas dikenal", unknown: "Belum dikenal", infant: "Bayi" };
export const sourceLabels: Record<string, string> = { unknown: "Belum ada sumber", document_seen: "Dokumen diperiksa", patient_statement: "Keterangan pasien / keluarga", referral_document: "Dokumen rujukan" };
export const stateLabels: Record<string, string> = { pending: "Menunggu review", proposed: "Diajukan", approved: "Disetujui", rejected: "Ditolak", active: "Aktif", merged: "Alias pasien kanonis" };
export const shortID = (value?: string | null) => value ? `${value.slice(0, 8)}…` : "—";
export const dateLabel = (value?: string | null) => value ? value.slice(0, 10).split("-").reverse().join("/") : "Belum diketahui";
export const timeLabel = (value?: string | null) => value ? new Date(value).toLocaleString("id-ID") : "—";
export const errorMessage = (error: unknown) => error instanceof Error ? error.message : "Permintaan belum berhasil. Coba lagi.";

export function MpiGate({ children, permission = "mpi.read" }: { children: React.ReactNode; permission?: string }) {
  const session = useSession();
  if (session.mfa_setup_required) return <Notice>Lengkapi verifikasi dua langkah di Keamanan akun untuk mengakses data pasien.</Notice>;
  if (!session.permissions.includes(permission)) return <Notice>Akses MPI belum diberikan untuk akun ini. Hubungi petugas rekam medis yang berwenang.</Notice>;
  return children;
}

export function MpiNav() {
  const path = usePathname();
  const session = useSession();
  const links = [{ href: "/patients", label: "Cari dan daftarkan pasien", show: true }, { href: "/patients/reviews", label: "Tinjauan identitas", show: session.permissions.includes("mpi.review") || session.permissions.includes("mpi.merge") || session.permissions.includes("mpi.recover") }].filter(link => link.show);
  if (links.length < 2) return null;
  return <HStack as="nav" aria-label="Bagian data pasien" gap="1" mb="5" p="1" bg="white" border="1px solid" borderColor="border.line" borderRadius="lg" w="fit-content" maxW="100%" overflowX="auto">
    {links.map(link => { const active = path === link.href; return <Button key={link.href} asChild size="sm" variant={active ? "solid" : "ghost"} colorPalette={active ? "brand" : "gray"} flexShrink="0"><Link href={link.href} aria-current={active ? "page" : undefined}>{link.label}</Link></Button>; })}
  </HStack>;
}

export function Panel({ title, children }: { title?: string; children: React.ReactNode }) {
  return <SectionCard title={title}>{children}</SectionCard>;
}

export function Datum({ label, value }: { label: string; value?: string | number | null }) {
  return <Box minW="0"><Text fontSize="10px" color="fg.muted" mb="1">{label}</Text><Text fontSize="13px" overflowWrap="anywhere">{value || "—"}</Text></Box>;
}

export function PatientIdentity({ patient, heading, action }: { patient: Patient; heading?: string; action?: React.ReactNode }) {
  const { display } = usePrivacy();
  return <Box border="1px solid" borderColor="border.line" borderRadius="lg" p="4" bg="white" minW="0">
    {heading && <Box mb="3"><StatusBadge tone="primary">{heading.charAt(0) + heading.slice(1).toLowerCase()}</StatusBadge></Box>}
    <Flex justify="space-between" gap="3" mb="4" flexWrap="wrap"><HStack gap="3" minW="0"><PatientAvatar name={patient.name} size={40} /><Box minW="0"><Text fontSize="16px" fontWeight="650" overflowWrap="anywhere">{display(patient.name)}</Text><Text fontSize="12px" color="brand.700" mt="0.5">No. RM {patient.mrn}</Text></Box></HStack><Box><Text fontSize="10px" color={patient.identity_status === "temporary" ? "#B45309" : "fg.muted"}>{identityLabels[patient.identity_status]}</Text><Text fontSize="10px" color="fg.muted" mt="1">{stateLabels[patient.status]} · versi {patient.version}</Text></Box></Flex>
    <Grid templateColumns={{ base: "1fr 1fr", md: "repeat(3, 1fr)" }} gap="4"><Datum label="Tanggal lahir" value={dateLabel(patient.birth_date)} /><Datum label="Jenis kelamin" value={sexLabels[patient.sex]} /><Datum label="Jenis identitas" value={kindLabels[patient.identity_kind]} /><Datum label="Telepon" value={patient.phone} /><Datum label="Identifier" value={(patient.identifiers ?? []).map(v => `${v.system}: ${v.value}`).join(" · ")} /></Grid>
    {!!patient.matched_aliases?.length && <Text fontSize="11px" mt="3" color="brand.700">Ditemukan melalui MRN lama: {patient.matched_aliases.map(a => a.mrn).join(", ")}</Text>}
    {action && <HStack mt="4" flexWrap="wrap">{action}</HStack>}
  </Box>;
}

export function IdentityPair({ source, target, sourceLabel = "SUMBER — menjadi alias", targetLabel = "TUJUAN — identitas kanonis" }: { source: Patient; target: Patient; sourceLabel?: string; targetLabel?: string }) {
  return <Grid templateColumns={{ base: "1fr", lg: "1fr 1fr" }} gap="4" mb="4"><PatientIdentity patient={source} heading={sourceLabel} /><PatientIdentity patient={target} heading={targetLabel} /></Grid>;
}

export function MergeImpact({ impact }: { impact?: Impact }) {
  return <Box bg="#E9EEF1" p="4" borderRadius="lg" mb="4"><Text fontWeight="600" fontSize="12px" mb="2">Dampak penggabungan</Text><Text fontSize="12px" lineHeight="1.9">ID dan MRN sumber tetap dapat ditelusuri. Pencarian identitas lama akan mengarah ke pasien tujuan. {impact?.moves_identifiers === false && "Identifier tetap melekat pada catatan asal. "}{impact?.rewrites_clinical_rows === false && "Referensi dokumen klinis tidak ditulis ulang. "}</Text></Box>;
}

const fieldLabels: Record<string, string> = { name: "Nama", birth_date: "Tanggal lahir", sex: "Jenis kelamin", identity_status: "Status identitas", identity_kind: "Jenis identitas", infant_of_patient_id: "MPI ibu", phone: "Telepon", email: "Email", address: "Alamat", identifiers: "Identifier", related_people: "Keluarga / penanggung jawab" };
export function readableField(key: string) { return fieldLabels[key] ?? key; }
export function readableValue(key: string, value: unknown, proposed = false): string {
  if (value === null || value === undefined || value === "") return proposed ? "Dikosongkan" : "Belum diisi";
  if (key === "birth_date") return dateLabel(String(value));
  if (key === "sex") return sexLabels[String(value)] ?? String(value);
  if (key === "identity_status") return identityLabels[String(value)] ?? String(value);
  if (key === "identity_kind") return kindLabels[String(value)] ?? String(value);
  if (Array.isArray(value)) {
    if (!value.length) return proposed ? "Semua entri dihapus" : "Belum ada entri";
    return value.map(v => {
      if (typeof v !== "object" || v === null) return String(v);
      if (key === "identifiers") return `${v.system}: ${v.value}`;
      return [`Nama: ${v.name || "Belum diisi"}`, `Hubungan: ${v.relationship || "Belum diisi"}`, `MPI terkait: ${v.related_patient_id || "Tidak ditautkan"}`, `Telepon: ${v.phone || "Belum diisi"}`, `Email: ${v.email || "Belum diisi"}`, `Jenis bukti: ${v.evidence_type || "Belum diisi"}`, `Referensi bukti: ${v.evidence_reference || "Belum diisi"}`, `Berlaku mulai: ${v.valid_from ? timeLabel(v.valid_from) : "Belum ditetapkan"}`, `Berlaku sampai: ${v.valid_until ? timeLabel(v.valid_until) : "Tidak dibatasi"}`].join("\n");
    }).join("\n\n");
  }
  return String(value);
}
