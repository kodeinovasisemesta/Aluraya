"use client";

import { useRef, useState } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { DemoVerificationNotice, errorMessage, shortID } from "./shared";

type Document = {
  id: string; version: number; status: string; accounting_date: string; evidence_ref: string;
  created_by: string; last_edited_by: string; submitted_by?: string | null; reviewed_by?: string | null;
};

// The parent keys this control on both document ID and version. A lost response
// may be retried with the same key, but never against a different snapshot.
export function LedgerCommand({ doc, reversal, busy, onBusy, completed }: {
  doc: Document; reversal?: boolean; busy: boolean; onBusy: (value: boolean) => void; completed: () => void;
}) {
  const session = useSession();
  const [confirmed, setConfirmed] = useState(false);
  const [error, setError] = useState("");
  const key = useRef("");
  const sending = useRef(false);
  if (doc.status !== "approved" || !session.permissions.includes(reversal ? "finance.reverse" : "finance.post")) return null;
  if (session.local_demo_password_only) return <DemoVerificationNotice />;
  if ([doc.created_by, doc.last_edited_by, doc.submitted_by, doc.reviewed_by].includes(session.user.id)) {
    return <Notice>Pembukuan memerlukan petugas lain yang tidak terlibat dalam pembuatan atau persetujuan dokumen ini.</Notice>;
  }
  const label = reversal ? "Laksanakan pembalikan" : "Bukukan jurnal";
  async function submit() {
    if (sending.current || !confirmed || busy) return;
    sending.current = true;
    onBusy(true);
    setError("");
    try {
      key.current ||= crypto.randomUUID();
      const path = reversal ? `reversal-proposals/${doc.id}/execute` : `journals/${doc.id}/post`;
      const result = await apiRequest<{ entry_id?: string; reversal_id?: string }>(`finance/${path}`, {
        method: "POST", body: JSON.stringify({ version: doc.version, request_key: key.current }),
      }, session.csrf_token);
      if (!(reversal ? result.reversal_id : result.entry_id)) throw new Error("Bukti pembukuan belum diterima. Periksa status atau coba lagi.");
      completed();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      sending.current = false;
      onBusy(false);
    }
  }
  return <Box mt="4" borderWidth="1px" borderRadius="lg" p="4">
    <Text fontWeight="semibold" fontSize="sm">{label} · {shortID(doc.id)} · {doc.accounting_date}</Text>
    <Text fontSize="sm" mt="1">{reversal ? "Entri asal tetap tersimpan. Debit dan kredit akan dibalik pada periode usulan." : "Entri akan masuk buku besar Aluraya. Koreksi setelah pembukuan memerlukan usulan pembalikan."}</Text>
    <Box as="label" display="flex" alignItems="start" gap="2" my="3" fontSize="sm">
      <input type="checkbox" disabled={busy} checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />
      <span>Saya telah mencocokkan nilai, periode dan bukti {doc.evidence_ref}.</span>
    </Box>
    {error && <Notice error>{error}</Notice>}
    <HStack><Button type="button" size="sm" colorPalette="brand" disabled={!confirmed || busy} onClick={submit}>{label}</Button></HStack>
  </Box>;
}
