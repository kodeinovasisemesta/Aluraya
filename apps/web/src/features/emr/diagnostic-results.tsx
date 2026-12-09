"use client";

import { useEffect, useState } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Datum, errorMessage, Pagination, Panel, timeLabel } from "./shared";
import type { ClinicalContext, ListResult } from "./types";

type Publication = {
  case_id: string; order_id: string; kind: "lab" | "radiology"; accession: string; revision: number; sha256: string; released_at: string; amendment_reason?: string;
  validator_snapshot?: { name?: string };
  content: { method: string; unit: string; reference_range: string; value: string; interpretation: string; report: string; source: string; observed_at: string; critical: boolean; critical_summary?: string };
};
type Receipt = { id: string; source_revision: number; received_at: string; sha256: string; publication: Publication };

export function DiagnosticResults({ context }: { context: ClinicalContext }) {
  const [items, setItems] = useState<Receipt[]>([]), [offset, setOffset] = useState(0), [refresh, setRefresh] = useState(0), [busy, setBusy] = useState(true), [error, setError] = useState("");
  useEffect(() => { const controller = new AbortController();
    apiRequest<ListResult<Receipt>>(`emr/encounters/${context.encounter.id}/diagnostic-results?limit=20&offset=${offset}`, { signal: controller.signal }).then(result => { if (!controller.signal.aborted) { setItems(result.items ?? []); setError(""); } }).catch(error => { if (!controller.signal.aborted) { setItems([]); setError(errorMessage(error)); } }).finally(() => { if (!controller.signal.aborted) setBusy(false); });
    return () => controller.abort();
  }, [context.encounter.id, offset, refresh]);
  function load(nextOffset = offset) { setBusy(true); setItems([]); setOffset(nextOffset); setRefresh(value => value + 1); }
  return <Panel title="Hasil penunjang yang telah dirilis"><HStack justify="space-between" flexWrap="wrap" mb="4"><Text fontSize="12px" color="fg.muted">Hasil final dan amendemen dari laboratorium/radiologi pada kunjungan ini. Versi terdahulu tetap dipertahankan.</Text><Button size="sm" variant="outline" loading={busy} onClick={() => load()}>Muat ulang hasil penunjang</Button></HStack>{error && <Notice error>{error}</Notice>}{busy && <Text fontSize="12px" color="fg.muted">Memeriksa akses dan hasil rilis…</Text>}{!busy && !error && !items.length && <Text fontSize="12px" color="fg.muted">Belum ada hasil penunjang yang dirilis pada kunjungan ini.</Text>}{items.map(item => { const p = item.publication, c = p.content; return <Box key={item.id} borderTop="1px solid #e2e8dc" py="5"><HStack justify="space-between" flexWrap="wrap" mb="4"><Box><Text fontWeight="600">{p.kind === "lab" ? "Laboratorium" : "Radiologi"} · {p.accession}</Text><Text fontSize="11px" color="fg.muted">Revisi {p.revision} · dirilis {timeLabel(p.released_at)} · {p.validator_snapshot?.name ?? "Validator terotorisasi"}</Text></Box><Text fontSize="11px" color="brand.700">{p.revision > 1 ? "Amendemen dirilis" : "Hasil dirilis"}</Text></HStack>{p.amendment_reason && <Notice>Alasan amendemen: {p.amendment_reason}</Notice>}<Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4"><Datum label="Metode / sumber" value={`${c.method} / ${c.source}`} /><Datum label="Waktu observasi" value={timeLabel(c.observed_at)} /><Datum label="Diterima di RME" value={timeLabel(item.received_at)} />{p.kind === "lab" && <><Datum label="Nilai / satuan" value={`${c.value} ${c.unit}`} /><Datum label="Rentang rujukan tercatat" value={c.reference_range} /></>}</Grid>{c.interpretation && <Box mt="4"><Text fontSize="11px" color="fg.muted">Interpretasi penunjang</Text><Text fontSize="13px" whiteSpace="pre-wrap">{c.interpretation}</Text></Box>}{c.report && <Box mt="4"><Text fontSize="11px" color="fg.muted">Laporan</Text><Text fontSize="13px" whiteSpace="pre-wrap">{c.report}</Text></Box>}{c.critical && <Notice>Hasil ditandai kritis oleh penunjang: {c.critical_summary}. Periksa Task & hasil kritis untuk acknowledgement; diterima di RME belum berarti dokter telah mengakui hasil.</Notice>}<Text mt="4" fontSize="10px" color="fg.muted" overflowWrap="anywhere">Hash isi hasil: {p.sha256}</Text></Box>; })}<Pagination offset={offset} count={items.length} busy={busy} change={load} /></Panel>;
}
