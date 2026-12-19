"use client";

import { useEffect, useState } from "react";
import { Box, Text } from "@chakra-ui/react";
import { apiRequest } from "@/lib/api/client";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { errorMessage, timeLabel } from "@/features/frontdesk/shared";
import { letterheadLines, receiptLabel, type Letterhead, type PrintReceipt } from "./print-rules";

// Lembar cetak dengan kop RS. Hanya elemen di dalam .print-area yang tercetak.
export function PrintDocument({ title, receipt, children }: { title: string; receipt: PrintReceipt | null; children: React.ReactNode }) {
  const letterhead = useDeskRead<Letterhead>("master/letterhead");
  const l = letterhead.data;
  return <Box className="print-area" bg="white" border="1px solid #DAE1E7" borderRadius="lg" maxW="190mm" mx="auto" px="10mm" py="8mm" color="black" data-testid="print-document">
    <Box borderBottom="2px solid black" pb="3" mb="5" textAlign="center">
      <Text fontSize="18px" fontWeight="700" letterSpacing=".02em">{l?.name ?? (letterhead.error ? "Kop RS belum dapat dimuat" : "Memuat kop RS…")}</Text>
      {l && letterheadLines(l).map(line => <Text key={line} fontSize="11px">{line}</Text>)}
    </Box>
    <Text as="h1" textAlign="center" fontSize="15px" fontWeight="700" textTransform="uppercase" mb="5">{title}</Text>
    {children}
    <Text mt="8" pt="2" borderTop="1px dashed #8A99A6" fontSize="10px" color="#44525E" data-testid="print-receipt">
      {receipt ? `${receiptLabel(receipt)} · dicetak oleh ${receipt.printed_by || "petugas"}, ${timeLabel(receipt.printed_at)}` : "Pratinjau layar. Nomor cetak tercatat saat tombol Cetak ditekan."}
    </Text>
  </Box>;
}

// Mencatat cetak di server lebih dulu, lalu membuka dialog cetak peramban.
// Bila pencatatan gagal, dokumen tidak dicetak.
export function usePrintRecord(path: string, csrf?: string) {
  const [receipt, setReceipt] = useState<PrintReceipt | null>(null);
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  useEffect(() => {
    if (!receipt) return;
    const timer = window.setTimeout(() => window.print(), 50);
    return () => window.clearTimeout(timer);
  }, [receipt]);
  async function print() {
    setBusy(true); setError("");
    try { setReceipt(await apiRequest<PrintReceipt>(path, { method: "POST", body: "{}" }, csrf)); }
    catch (e) { setError(errorMessage(e)); }
    finally { setBusy(false); }
  }
  return { receipt, busy, error, print };
}
