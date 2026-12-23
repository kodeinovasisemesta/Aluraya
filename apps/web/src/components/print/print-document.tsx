"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { Box, Text } from "@chakra-ui/react";
import { apiRequest } from "@/lib/api/client";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { errorMessage, timeLabel } from "@/features/frontdesk/shared";
import { letterheadLines, receiptLabel, type Letterhead, type PrintReceipt } from "./print-rules";

const noop = () => () => {};

// Salinan cetak dirender langsung di <body>, sehingga hanya dokumen ini yang
// tercetak dan halaman panjang tetap terpotong rapi per kertas. Ukuran kertas
// mengikuti "page": a4, label (50 x 30 mm) atau ticket (80 mm).
export function PrintPortal({ page, children }: { page: "a4" | "label" | "ticket"; children: React.ReactNode }) {
  const mounted = useSyncExternalStore(
    noop,
    () => true,
    () => false
  );
  return mounted
    ? createPortal(
        <div className="print-root" data-page={page}>
          {children}
        </div>,
        document.body
      )
    : null;
}

export function useLetterhead() {
  return useDeskRead<Letterhead>("master/letterhead");
}

function A4Content({
  title,
  receipt,
  letterhead,
  error,
  children
}: {
  title: string;
  receipt: PrintReceipt | null;
  letterhead?: Letterhead;
  error?: string;
  children: React.ReactNode;
}) {
  return (
    <>
      <Box borderBottom="2px solid black" pb="3" mb="5" textAlign="center">
        <Text fontSize="18px" fontWeight="700" letterSpacing=".02em">
          {letterhead?.name ?? (error ? "Kop RS belum dapat dimuat" : "Memuat kop RS…")}
        </Text>
        {letterhead &&
          letterheadLines(letterhead).map(line => (
            <Text key={line} fontSize="11px">
              {line}
            </Text>
          ))}
      </Box>
      <Text as="h1" textAlign="center" fontSize="15px" fontWeight="700" textTransform="uppercase" mb="5">
        {title}
      </Text>
      {children}
      <Text mt="8" pt="2" borderTop="1px dashed #8A99A6" fontSize="10px" color="#44525E">
        {receiptText(receipt)}
      </Text>
    </>
  );
}

export function receiptText(receipt: PrintReceipt | null) {
  return receipt
    ? `${receiptLabel(receipt)} · dicetak oleh ${receipt.printed_by || "petugas"}, ${timeLabel(receipt.printed_at)}`
    : "Pratinjau layar. Nomor cetak tercatat saat tombol Cetak ditekan.";
}

// Lembar A4 dengan kop RS: pratinjau di layar dan salinan cetak.
export function PrintDocument({
  title,
  receipt,
  children
}: {
  title: string;
  receipt: PrintReceipt | null;
  children: React.ReactNode;
}) {
  const letterhead = useLetterhead();
  const props = { title, receipt, letterhead: letterhead.data, error: letterhead.error };
  return (
    <>
      <Box
        bg="white"
        border="1px solid #DAE1E7"
        borderRadius="lg"
        maxW="190mm"
        mx="auto"
        px={{ base: "3", md: "10mm" }}
        py={{ base: "5", md: "8mm" }}
        color="black"
        data-testid="print-document"
      >
        <A4Content {...props}>{children}</A4Content>
      </Box>
      <PrintPortal page="a4">
        <A4Content {...props}>{children}</A4Content>
      </PrintPortal>
    </>
  );
}

// Mencatat cetak di server lebih dulu, lalu membuka dialog cetak peramban.
// Bila pencatatan gagal, dokumen tidak dicetak.
export function usePrintRecord(path: string, csrf?: string) {
  const [receipt, setReceipt] = useState<PrintReceipt | null>(null);
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  useEffect(() => {
    if (!receipt) return;
    const timer = window.setTimeout(() => window.print(), 50);
    return () => window.clearTimeout(timer);
  }, [receipt]);
  async function print(body: Record<string, unknown> = {}) {
    setBusy(true);
    setError("");
    try {
      setReceipt(await apiRequest<PrintReceipt>(path, { method: "POST", body: JSON.stringify(body) }, csrf));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  return { receipt, busy, error, print };
}
