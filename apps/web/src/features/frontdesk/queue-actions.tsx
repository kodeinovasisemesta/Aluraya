"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { Confirmation, errorMessage, formValue, ReasonField, useIdempotency } from "./shared";
import type { QueueStage, QueueTicket } from "./types";

export const queueStages = ["registration", "clinic", "doctor"] as const;
export const stageLabels: Record<QueueStage, string> = { registration: "Loket pendaftaran", clinic: "Poli", doctor: "Dokter" };
const actionLabels = { call: "Panggil", start: "Mulai layani", skip: "Lewati", finish: "Selesaikan tahap", cancel: "Batalkan tiket" };
type Action = keyof typeof actionLabels;
const permittedActions: Record<string, Action[]> = {
  waiting: ["call", "cancel"],
  skipped: ["call", "cancel"],
  called: ["start", "skip", "cancel"],
  serving: ["finish", "skip", "cancel"],
};

function finishDescription(stage: QueueStage) {
  if (stage === "registration") return "Nomor antrean poli akan diterbitkan untuk kunjungan ini.";
  if (stage === "clinic") return "Nomor antrean dokter akan diterbitkan untuk kunjungan ini.";
  return "Tahap antrean dokter selesai. Penyelesaian administratif kunjungan dilakukan secara terpisah.";
}

type Props = { ticket: QueueTicket; encounterID: string; onRefresh: () => void | Promise<void> };

export function QueueActions({ ticket, encounterID, onRefresh }: Props) {
  const session = useSession();
  const idempotencyKey = useIdempotency();
  const [action, setAction] = useState<Action | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const pending = useRef<AbortController | null>(null);
  useEffect(() => () => pending.current?.abort(), []);

  const options = permittedActions[ticket.status] ?? [];
  const canOperate = ticket.encounter_id === encounterID && session.permissions.includes("frontdesk.queue");
  if (!canOperate || !options.length) return null;

  async function change(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action || !options.includes(action) || !canOperate || pending.current) return;
    const reason = formValue(new FormData(event.currentTarget), "reason");
    if ((action === "skip" || action === "cancel") && reason.length < 10) {
      setError("Isi alasan minimal 10 karakter.");
      return;
    }
    const request = new AbortController();
    pending.current = request;
    setBusy(true);
    setError("");
    const path = `frontdesk/queue/${ticket.id}`;
    const payload = { version: ticket.version, reason };
    try {
      const result = await apiRequest<{ item: QueueTicket }>(path + "/" + action, {
        method: "POST", signal: request.signal, body: JSON.stringify({
          ...payload, idempotency_key: idempotencyKey({ ticket: ticket.id, action, ...payload }),
        }),
      }, session.csrf_token);
      if (request.signal.aborted) return;
      if (result.item.id !== ticket.id || result.item.encounter_id !== encounterID) {
        throw new Error("Identitas tiket pada respons berbeda. Periksa ulang kunjungan.");
      }
      setAction(null);
      await onRefresh();
    } catch (problem) {
      if (request.signal.aborted) return;
      try {
        // A second desk or a lost response can advance the ticket before this form returns.
        const live = await apiRequest<{ item: QueueTicket }>(path, { signal: request.signal });
        if (live.item.encounter_id === encounterID && live.item.id === ticket.id && live.item.version !== ticket.version) {
          setAction(null);
          await onRefresh();
          return;
        }
      } catch { /* The same submission key remains available when connectivity returns. */ }
      if (!request.signal.aborted) setError(errorMessage(problem));
    } finally {
      pending.current = null;
      if (!request.signal.aborted) setBusy(false);
    }
  }

  return <Box mt="4">
    {!action && <HStack flexWrap="wrap" gap="2">{options.map(name => (
      <Button size="sm" key={name} colorPalette="brand" variant={name === "cancel" || name === "skip" ? "outline" : "solid"}
        onClick={() => { setError(""); setAction(name); }}>{actionLabels[name]}</Button>
    ))}</HStack>}
    {action && <form key={action} onSubmit={change} method="post"><fieldset disabled={busy} style={{ border: 0, margin: 0, padding: 0 }}>
      <Text fontWeight="600" fontSize="sm" mb="3">{actionLabels[action]} · {ticket.number} · {stageLabels[ticket.stage]}</Text>
      <ReasonField label={action === "skip" || action === "cancel" ? "Alasan" : "Catatan (opsional)"} required={action === "skip" || action === "cancel"} />
      <Confirmation>Saya telah mencocokkan pasien, kunjungan, dan tiket {ticket.number}. {action === "finish" ? finishDescription(ticket.stage) : ""}</Confirmation>
      {error && <Notice error>{error}</Notice>}
      <HStack gap="2" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>Konfirmasi {actionLabels[action].toLowerCase()}</Button>
        <Button type="button" size="sm" variant="ghost" onClick={() => { setError(""); setAction(null); }}>Batal</Button></HStack>
    </fieldset></form>}
  </Box>;
}
