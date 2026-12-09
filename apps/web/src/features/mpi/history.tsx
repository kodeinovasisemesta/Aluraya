"use client";

import { useCallback, useEffect, useState } from "react";
import { Box, Button, HStack, Table, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { MergeReview, RecoveryReview } from "./merges";
import { errorMessage, Panel, stateLabels, timeLabel } from "./shared";
import type { ListResult, Merge, Recovery } from "./types";

function History({ patientID, recover }: { patientID: string; recover: boolean }) {
  const [kind, setKind] = useState<"merges" | "recoveries">("merges"), [offset, setOffset] = useState(0), [items, setItems] = useState<(Merge | Recovery)[]>([]);
  const [selected, setSelected] = useState<string | null>(null), [busy, setBusy] = useState(true), [error, setError] = useState("");
  const limit = 20;
  const load = useCallback(() => apiRequest<ListResult<Merge | Recovery>>(`mpi/${kind}?patient_id=${patientID}&limit=${limit}&offset=${offset}`).then(result => { setItems(result.items ?? []); setError(""); }).catch(error => { setError(errorMessage(error)); }).finally(() => { setBusy(false); }), [kind, patientID, offset]);
  useEffect(() => { void load(); }, [load]);
  return <><Panel title="Riwayat alias, merge dan pemulihan"><HStack mb="4" flexWrap="wrap"><Button size="sm" variant={kind === "merges" ? "solid" : "outline"} colorPalette="brand" onClick={() => { setKind("merges"); setOffset(0); setSelected(null); setBusy(true); }}>Penggabungan</Button>{recover && <Button size="sm" variant={kind === "recoveries" ? "solid" : "outline"} colorPalette="brand" onClick={() => { setKind("recoveries"); setOffset(0); setSelected(null); setBusy(true); }}>Pemulihan</Button>}</HStack><Box overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Waktu</Table.ColumnHeader><Table.ColumnHeader>Alasan</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{items.map(item => <Table.Row key={item.id}><Table.Cell whiteSpace="nowrap">{timeLabel(item.created_at)}</Table.Cell><Table.Cell maxW="350px" whiteSpace="pre-wrap" overflowWrap="anywhere">{item.reason}</Table.Cell><Table.Cell>{stateLabels[item.status]}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={busy} onClick={() => setSelected(item.id)}>Lihat bukti & riwayat</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>{!items.length && <Text fontSize="12px" color="fg.muted" py="4">{busy ? "Memuat riwayat…" : "Belum ada riwayat pada halaman ini."}</Text>}<HStack justify="space-between" mt="4" flexWrap="wrap"><Button size="xs" variant="outline" disabled={busy || offset === 0} onClick={() => { setOffset(Math.max(0, offset - limit)); setSelected(null); setBusy(true); }}>Sebelumnya</Button><Text fontSize="11px" color="fg.muted">Halaman {offset / limit + 1}</Text><Button size="xs" variant="outline" disabled={busy || items.length < limit} onClick={() => { setOffset(offset + limit); setSelected(null); setBusy(true); }}>Berikutnya</Button></HStack>{error && <Notice error>{error}</Notice>}</Panel>{selected && kind === "merges" && <MergeReview key={selected} mergeID={selected} onDone={async () => { setSelected(null); await load(); }} />}{selected && kind === "recoveries" && <RecoveryReview key={selected} recoveryID={selected} onDone={async () => { setSelected(null); await load(); }} />}</>;
}

export function PatientMergeHistory({ patientID }: { patientID: string }) {
  const session = useSession();
  if (!session.permissions.includes("mpi.merge")) return null;
  return <History key={patientID} patientID={patientID} recover={session.permissions.includes("mpi.recover")} />;
}
