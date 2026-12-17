"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, shortID, timeLabel } from "./shared";
import type { JournalSource } from "./journals";

type ActiveJournal = { id: string; status: string; version: number; accounting_date: string; period_id: string };
type Snapshot = { source_kind: JournalSource["kind"]; source_id: string; checked_at: string; active_journal: ActiveJournal | null };
const labels: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", approved: "Menunggu pembukuan", posted: "Dibukukan", reversed: "Dibalik", withdraw_pending: "Penarikan menunggu review" };

export function JournalSourceLink({ source, eligible, onOpen, onPrepare }: { source: JournalSource; eligible: boolean; onOpen?: (source: JournalSource, id: string) => void; onPrepare?: (source: JournalSource) => void }) {
  const session = useSession();
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null), [busy, setBusy] = useState(true), [error, setError] = useState(""), [notice, setNotice] = useState("");
  const serial = useRef(0);
  const read = useCallback(async (signal?: AbortSignal) => {
    const response = await apiRequest<{ item: Snapshot }>(`finance/sources/${source.kind}/${source.id}/journal`, { signal });
    if (!response.item || response.item.source_kind !== source.kind || response.item.source_id !== source.id || (response.item.active_journal && !response.item.active_journal.id)) throw new Error("Data sumber jurnal tidak sesuai. Muat ulang dan coba lagi.");
    return response.item;
  }, [source.kind, source.id]);
  useEffect(() => {
    const controller = new AbortController(), sequence = serial, request = ++sequence.current;
    read(controller.signal).then(item => { if (!controller.signal.aborted && request === serial.current) { setSnapshot(item); setError(""); setBusy(false); } }).catch(problem => { if (!controller.signal.aborted && request === serial.current) { setSnapshot(null); setError(errorMessage(problem)); setBusy(false); } });
    return () => { ++sequence.current; controller.abort(); };
  }, [read]);
  async function refresh(action?: "open" | "prepare") {
    if (busy) return;
    const previous = snapshot?.active_journal?.id ?? null, request = ++serial.current;
    setBusy(true); setError(""); setNotice("");
    try {
      const next = await read();
      if (request !== serial.current) return;
      setSnapshot(next);
      const current = next.active_journal?.id ?? null;
      if (action && previous !== current) setNotice("Status jurnal berubah. Periksa hasil terbaru sebelum melanjutkan.");
      else if (action === "open" && current && onOpen) onOpen(source, current);
      else if (action === "prepare" && !current && onPrepare) onPrepare(source);
    } catch (problem) { if (request === serial.current) { setSnapshot(null); setError(errorMessage(problem)); } }
    finally { if (request === serial.current) setBusy(false); }
  }
  return <Box mt="4" p="4" borderWidth="1px" borderRadius="lg" aria-live="polite">
    <Text fontWeight="600" fontSize="sm">Jurnal untuk sumber ini</Text>
    {busy && <Text fontSize="sm" role="status">Memeriksa jurnal…</Text>}
    {error && <Notice error>{error}</Notice>}{notice && <Notice>{notice}</Notice>}
    {snapshot && <><Text fontSize="sm" mt="2">{snapshot.active_journal ? `Jurnal aktif ${shortID(snapshot.active_journal.id)} · ${labels[snapshot.active_journal.status] ?? snapshot.active_journal.status} · v${snapshot.active_journal.version}` : "Belum ada jurnal aktif untuk sumber ini."}</Text><Text fontSize="xs" color="fg.muted">Diperiksa {timeLabel(snapshot.checked_at)}. Kondisi dapat berubah; ini belum berarti jurnal diposting.</Text></>}
    <HStack mt="3" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy} onClick={() => void refresh()}>Perbarui status jurnal</Button>{snapshot?.active_journal && onOpen && <Button size="sm" variant="outline" disabled={busy} onClick={() => void refresh("open")}>Buka jurnal</Button>}{snapshot && !snapshot.active_journal && eligible && onPrepare && session.permissions.includes("finance.write") && <Button size="sm" variant="outline" disabled={busy} onClick={() => void refresh("prepare")}>Siapkan draft jurnal</Button>}</HStack>
    {!onOpen && !onPrepare && <Text fontSize="xs" color="fg.muted" mt="2">Akses ke layar jurnal belum tersedia untuk akun ini.</Text>}
  </Box>;
}
