"use client";

import Link from "next/link";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { PrintDocument, usePrintRecord } from "@/components/print/print-document";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { canDiagnostics } from "@/lib/diagnostic-access";
import { latestReleased, resultTitles, sexLabel } from "./print-rules";
import { timeLabel } from "./shared";
import type { CaseDetail } from "./types";

function Row({ label, value }: { label: string; value: string }) {
  return <><Text fontSize="12px" color="#44525E">{label}</Text><Text fontSize="13px" fontWeight="600" overflowWrap="anywhere">{value || "—"}</Text></>;
}

function birth(date?: string | null) {
  return date && /^\d{4}-\d{2}-\d{2}$/.test(date) ? new Date(`${date}T00:00:00Z`).toLocaleDateString("id-ID", { timeZone: "UTC", dateStyle: "long" }) : "";
}

// Lembar hasil penunjang (B4) dengan kop RS, versi rilis terbaru.
export function ResultPrint({ caseID }: { caseID: string }) {
  const session = useSession();
  const allowed = canDiagnostics(session.permissions, "read");
  const detail = useDeskRead<CaseDetail>(allowed ? `diagnostics/cases/${caseID}` : null);
  const result = detail.data ? latestReleased(detail.data.results) : null;
  const printing = usePrintRecord(`diagnostics/results/${result?.id ?? "none"}/prints`, session.csrf_token);
  if (!allowed) return <Notice error>Cetak hasil membutuhkan akses penunjang (laboratorium/radiologi).</Notice>;
  const row = detail.data?.item, patient = row?.patient_snapshot.canonical, content = result?.content, profile = row?.profile_snapshot;
  return <>
    <PageIntro title="Cetak hasil penunjang" description="Hanya hasil yang sudah dirilis yang dapat dicetak. Bila ada amandemen, yang tercetak adalah versi rilis terbaru." />
    <HStack justify="space-between" mb="4" flexWrap="wrap" gap="2">
      <Button asChild size="sm" variant="outline"><Link href={`/diagnostics/cases/${caseID}`}>Kembali ke kasus</Link></Button>
      <Button size="sm" onClick={() => printing.print()} loading={printing.busy} disabled={!result}>{printing.receipt ? "Cetak ulang" : "Cetak hasil"}</Button>
    </HStack>
    {detail.error && <Notice error>{detail.error}</Notice>}
    {printing.error && <Notice error>{printing.error}</Notice>}
    {detail.loading && <Text role="status" fontSize="sm">Memuat hasil…</Text>}
    {row && !result && <Notice>Belum ada hasil yang dirilis untuk kasus ini.</Notice>}
    {row && result && content && <PrintDocument title={resultTitles[row.kind] ?? "Hasil pemeriksaan"} receipt={printing.receipt}>
      <Grid templateColumns="max-content 1fr max-content 1fr" columnGap="5" rowGap="1.5" mb="5">
        <Row label="Nama pasien" value={patient?.name ?? ""} />
        <Row label="No. accession" value={row.accession} />
        <Row label="No. rekam medis" value={patient?.mrn ?? ""} />
        <Row label="Pemeriksaan" value={profile ? `${profile.name} (${profile.code})` : row.order_snapshot.code} />
        <Row label="Tanggal lahir" value={birth(patient?.birth_date)} />
        <Row label="Waktu pengamatan" value={timeLabel(content.observed_at)} />
        <Row label="Jenis kelamin" value={sexLabel(patient?.sex)} />
        <Row label="Waktu rilis" value={timeLabel(result.released_at)} />
      </Grid>
      {row.kind === "lab" && <Box border="1px solid #8A99A6" borderRadius="sm" mb="4">
        <Grid templateColumns="2fr 1fr 1fr 2fr" fontSize="11px" fontWeight="700" bg="#F1F4F6" px="3" py="1.5"><Text>Pemeriksaan</Text><Text>Hasil</Text><Text>Satuan</Text><Text>Nilai rujukan</Text></Grid>
        <Grid templateColumns="2fr 1fr 1fr 2fr" fontSize="12px" px="3" py="2"><Text>{profile?.name ?? row.order_snapshot.code}</Text><Text fontWeight="700">{content.value}{content.critical ? " (kritis)" : ""}</Text><Text>{content.unit}</Text><Text>{content.reference_range}</Text></Grid>
      </Box>}
      {content.critical && <Text fontSize="12px" fontWeight="700" mb="3">Nilai kritis: {content.critical_summary || "lihat catatan"}</Text>}
      <Grid templateColumns="max-content 1fr" columnGap="5" rowGap="1.5">
        <Row label="Metode" value={content.method} />
        {row.kind === "lab" && <Row label="Spesimen" value={profile?.specimen_type ?? ""} />}
        <Row label="Interpretasi" value={content.interpretation} />
        {row.kind === "radiology" && <Row label="Kesan / laporan" value={content.report} />}
        {row.kind === "lab" && content.report && <Row label="Catatan" value={content.report} />}
        {result.amendment_of_id && <Row label="Amandemen" value={`Revisi ${result.revision}: ${result.amendment_reason ?? ""}`} />}
      </Grid>
      <HStack justify="end" mt="8">
        <Box textAlign="center" minW="60mm">
          <Text fontSize="11px">Divalidasi oleh</Text>
          <Box h="12mm" />
          <Text fontSize="12px" fontWeight="700" borderTop="1px solid black" pt="1">{result.validator_snapshot?.name ?? "—"}</Text>
        </Box>
      </HStack>
      <Text fontSize="10px" mt="4" color="#44525E">Kode integritas hasil: {result.sha256?.slice(0, 16) ?? "—"}. Hasil ini berlaku sebagai salinan cetak dari laporan elektronik yang dirilis.</Text>
    </PrintDocument>}
  </>;
}
