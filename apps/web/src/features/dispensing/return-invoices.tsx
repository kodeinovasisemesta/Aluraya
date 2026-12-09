"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Box, Button, Text } from "@chakra-ui/react";
import { apiRequest } from "@/lib/api/client";
import { Feedback, Status } from "./shared";

type Candidate = { id: string; number: string; status: string };
type CandidateResponse = { return_id: string; items: Candidate[] };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

/** Candidates are links only: Billing still validates the identity, return and valuation. */
export function ReturnInvoices({ returnID, disabled }: { returnID: string; disabled: boolean }) {
  const [items, setItems] = useState<Candidate[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);

  async function lookup() {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    setItems(null); setError(""); setBusy(true);
    try {
      const data = await apiRequest<CandidateResponse>(`revenue/billing/pharmacy-returns/${returnID}/invoices`, { signal: controller.signal });
      if (controller.signal.aborted) return;
      if (data.return_id.toLowerCase() !== returnID.toLowerCase() || !Array.isArray(data.items) || data.items.some(item => !uuid.test(item.id))) throw new Error("Hasil invoice tidak sesuai. Muat ulang dan coba lagi.");
      setItems(data.items);
    } catch (problem) {
      if (!controller.signal.aborted) setError(problem instanceof Error ? problem.message : "Invoice terkait belum dapat diperiksa.");
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }

  return <Box mt="3">
    <Button type="button" size="sm" variant="outline" loading={busy} disabled={disabled || !uuid.test(returnID)} onClick={lookup}>Cari invoice terkait</Button>
    <Feedback error={error} />
    {items && <Box mt="3">
      <Text fontSize="12px" color="fg.muted">Daftar ini hanya kandidat berdasarkan sumber. Periksa identitas dan valuasi terbaru di Billing; pencarian tidak membuat kredit atau refund.</Text>
      {items.length === 0 ? <Text fontSize="12px" mt="2">Belum ada invoice terkait yang tersedia. Periksa charge atau kelompok paket di Billing.</Text> : items.map(item => <Box key={item.id} mt="3" p="3" borderWidth="1px" borderRadius="md">
        <Text fontSize="13px" fontWeight="600">{item.number || item.id}</Text><Status value={item.status} />
        {item.status !== "issued" && <Text fontSize="12px" mt="2">Invoice belum dapat digunakan untuk pengajuan kredit dalam status ini.</Text>}
        {!disabled && <Button asChild size="sm" variant="outline" mt="2"><Link href={`/billing/invoices/${item.id}?return_id=${returnID}`}>Buka invoice terkait</Link></Button>}
      </Box>)}
    </Box>}
  </Box>;
}
