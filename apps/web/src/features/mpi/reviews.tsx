"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Box, Button, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { CorrectionReview } from "./corrections";
import { MergeProposal, MergeReview, RecoveryReview } from "./merges";
import { errorMessage, MpiGate, MpiNav, Panel, shortID, stateLabels, timeLabel } from "./shared";
import type { Correction, ListResult, Merge, Patient, PatientResult, Recovery } from "./types";

type Kind = "corrections" | "merges" | "recoveries";
type ReviewRow = Correction | Merge | Recovery;

function Queue({ kind }: { kind: Kind }) {
  const [rows, setRows] = useState<ReviewRow[]>([]), [patients, setPatients] = useState<Record<string, Patient>>({}), [offset, setOffset] = useState(0);
  const [selected, setSelected] = useState<string | null>(null), [correction, setCorrection] = useState<Correction | null>(null), [patient, setPatient] = useState<Patient | null>(null);
  const [creating, setCreating] = useState(false), [busy, setBusy] = useState(true), [error, setError] = useState(""), [message, setMessage] = useState("");
  const limit = 20;
  const load = useCallback(() => apiRequest<ListResult<ReviewRow>>(`mpi/${kind}?limit=${limit}&offset=${offset}`).then(async result => {
      setError("");
      setRows(result.items ?? []);
      const ids = [...new Set((result.items ?? []).flatMap(row => "patient_id" in row ? [row.patient_id] : [row.source_id, row.target_id]))];
      const identities = await Promise.allSettled(ids.map(async id => ({ id, data: await apiRequest<PatientResult>(`mpi/patients/${id}`) })));
      setPatients(Object.fromEntries(identities.flatMap(v => v.status === "fulfilled" ? [[v.value.id, v.value.data.patient]] : [])));
  }).catch(error => { setError(errorMessage(error)); }).finally(() => { setBusy(false); }), [kind, offset]);
  useEffect(() => { void load(); }, [load]);
  async function select(id: string) {
    setSelected(null); setCorrection(null); setPatient(null); setError("");
    if (kind !== "corrections") { setSelected(id); return; }
    setBusy(true);
    try {
      const result = await apiRequest<{ correction: Correction }>(`mpi/corrections/${id}`);
      const identity = await apiRequest<PatientResult>(`mpi/patients/${result.correction.patient_id}`);
      setCorrection(result.correction); setPatient(identity.patient); setSelected(id);
    } catch (error) { setError(errorMessage(error)); } finally { setBusy(false); }
  }
  async function done() { setSelected(null); setCorrection(null); setCreating(false); setMessage("Keputusan / usulan berhasil dicatat. Periksa status terbaru pada daftar."); await load(); }
  const name = (id: string) => patients[id] ? `${patients[id].name} · ${patients[id].mrn}` : `Pasien ${shortID(id)}`;
  return <>
    <Panel title={kind === "corrections" ? "Antrean & riwayat koreksi" : kind === "merges" ? "Usulan & riwayat penggabungan" : "Usulan & riwayat pemulihan"}><HStack justify="space-between" mb="5" flexWrap="wrap"><Text fontSize="12px" color="fg.muted">Persetujuan diberikan petugas berbeda setelah meninjau identitas, bukti dan versi.</Text><HStack flexWrap="wrap"><Button size="sm" variant="outline" loading={busy} onClick={() => { setBusy(true); void load(); }}>Muat ulang</Button>{kind === "merges" && <Button size="sm" colorPalette="brand" onClick={() => { setCreating(v => !v); setSelected(null); }}>{creating ? "Tutup pengajuan" : "Ajukan merge"}</Button>}</HStack></HStack>
      <Box overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>{kind === "corrections" ? "Pasien" : "Sumber → tujuan"}</Table.ColumnHeader><Table.ColumnHeader>Alasan</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Diajukan</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{rows.map(row => <Table.Row key={row.id}><Table.Cell minW="200px" fontSize="12px">{"patient_id" in row ? name(row.patient_id) : <>{name(row.source_id)}<br /><Text as="span" color="brand.700">→ {name(row.target_id)}</Text></>}</Table.Cell><Table.Cell maxW="300px" whiteSpace="pre-wrap" overflowWrap="anywhere">{row.reason}</Table.Cell><Table.Cell>{stateLabels[row.status]}</Table.Cell><Table.Cell whiteSpace="nowrap">{timeLabel(row.created_at)}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={busy} onClick={() => select(row.id)}>Tinjau / riwayat</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>{!rows.length && <Text fontSize="12px" color="fg.muted" py="5">{busy ? "Memuat usulan…" : "Belum ada usulan pada halaman ini."}</Text>}<HStack justify="space-between" mt="5" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => { setOffset(Math.max(0, offset - limit)); setSelected(null); }}>Sebelumnya</Button><Text fontSize="11px" color="fg.muted">Halaman {offset / limit + 1}</Text><Button size="sm" variant="outline" disabled={busy || rows.length < limit} onClick={() => { setOffset(offset + limit); setSelected(null); }}>Berikutnya</Button></HStack>
    </Panel>{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}
    {creating && kind === "merges" && <MergeProposal onDone={async id => { setCreating(false); await load(); setSelected(id); }} />}
    {selected && kind === "corrections" && correction && patient && <><Button asChild size="sm" variant="outline" mb="4"><Link href={`/patients/${patient.id}`}>Buka detail pasien</Link></Button><CorrectionReview key={`${correction.id}:${correction.version}`} correction={correction} patient={patient} onDone={done} /></>}
    {selected && kind === "merges" && <MergeReview key={selected} mergeID={selected} onDone={done} />}
    {selected && kind === "recoveries" && <RecoveryReview key={selected} recoveryID={selected} onDone={done} />}
  </>;
}

function Reviews() {
  const session = useSession();
  const available = (Object.entries({ corrections: ["Koreksi identitas", "mpi.review"], merges: ["Penggabungan", "mpi.merge"], recoveries: ["Pemulihan", "mpi.recover"] }) as [Kind, string[]][]).filter(([, v]) => session.permissions.includes(v[1]));
  const [kind, setKind] = useState<Kind>(available[0]?.[0] ?? "corrections");
  return <><PageIntro eyebrow="CORE / REVIEW IDENTITAS" title="Keputusan identitas yang terlacak." description="Tinjau usulan koreksi, penggabungan dan pemulihan dengan pengenal serta bukti yang konkret. Identitas lama dan keputusan sebelumnya tetap dapat ditelusuri." /><MpiNav />{!available.length ? <Notice>Izin review identitas belum diberikan.</Notice> : <><HStack mb="6" flexWrap="wrap">{available.map(([key, value]) => <Button key={key} size="sm" colorPalette="brand" variant={kind === key ? "solid" : "outline"} onClick={() => setKind(key)}>{value[0]}</Button>)}</HStack><Queue key={kind} kind={kind} /></>}</>;
}

export function PatientReviews() { return <MpiGate><Reviews /></MpiGate>; }
