"use client";

import { useEffect, useRef, useState } from "react";
import { Box, Button, Text } from "@chakra-ui/react";
import { Notice } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, Panel, timeLabel } from "./shared";

type CheckStatus = "pass" | "fail" | "not_applicable";
type Check = { code: string; label: string; status: CheckStatus; detail: string };
type Result = { entry_id: string; checked_at: string; has_discrepancy: boolean; checks: Check[]; limitations: string[] };
const statusLabel: Record<CheckStatus, string> = { pass: "Sesuai", fail: "Perlu ditinjau", not_applicable: "Tidak berlaku" };
const requiredCodes = new Set(["journal", "source", "owner_binding", "entry_period", "entry_balance", "accounts", "reversal", "reversal_period"]);
const optionalCodes = new Set(["reversal", "reversal_period"]);

function validResult(value: Result | undefined, entryID: string): value is Result {
  if (!value || value.entry_id !== entryID || typeof value.checked_at !== "string" || !Number.isFinite(Date.parse(value.checked_at)) || typeof value.has_discrepancy !== "boolean" || !Array.isArray(value.checks) || value.checks.length !== requiredCodes.size || !Array.isArray(value.limitations) || !value.limitations.every(limit => typeof limit === "string")) return false;
  const seen = new Set<string>();
  for (const check of value.checks) {
    if (!check || typeof check.code !== "string" || !requiredCodes.has(check.code) || seen.has(check.code) || typeof check.label !== "string" || !check.label || typeof check.detail !== "string" || !check.detail || (check.status !== "pass" && check.status !== "fail" && check.status !== "not_applicable") || (check.status === "not_applicable" && !optionalCodes.has(check.code))) return false;
    seen.add(check.code);
  }
  const reversal = value.checks.find(check => check.code === "reversal")!;
  const reversalPeriod = value.checks.find(check => check.code === "reversal_period")!;
  if ((reversal.status === "not_applicable") !== (reversalPeriod.status === "not_applicable")) return false;
  return value.has_discrepancy === value.checks.some(check => check.status === "fail");
}

export function NativeLedgerReconciliation({ entryID }: { entryID: string }) {
  const [result, setResult] = useState<Result | null>(null), [error, setError] = useState(""), [busy, setBusy] = useState(false);
  const serial = useRef(0), controller = useRef<AbortController | null>(null);
  useEffect(() => () => { ++serial.current; controller.current?.abort(); }, [entryID]);
  async function check() {
    if (controller.current) return;
    const request = ++serial.current, next = new AbortController();
    controller.current = next; setBusy(true); setError(""); setResult(null);
    try {
      const response = await apiRequest<{ item: Result }>(`finance/native-ledger/${entryID}/reconciliation`, { signal: next.signal });
      if (next.signal.aborted || request !== serial.current) return;
      if (!validResult(response.item, entryID)) throw new Error("Hasil pemeriksaan tidak sesuai atau belum dapat diverifikasi.");
      setResult(response.item);
    } catch (problem) {
      if (!next.signal.aborted && request === serial.current) setError(errorMessage(problem));
    } finally {
      if (request === serial.current) { controller.current = null; setBusy(false); }
    }
  }
  return <Panel title="Pemeriksaan rekonsiliasi">
    <Notice>Pemeriksaan ini hanya mencakup catatan yang dipilih pada saat diperiksa. Hasil bukan saldo atau laporan resmi, bukti kas/bank atau ERP, pemeriksaan kelengkapan seluruh transaksi, maupun izin posting.</Notice>
    <Button size="sm" variant="outline" mt="4" disabled={busy} onClick={() => void check()}>Periksa rekonsiliasi</Button>
    {busy && <Text role="status" fontSize="sm" mt="4">Memeriksa keterkaitan catatan…</Text>}
    {error && <Notice error>{error}</Notice>}
    {result && <Box mt="4" aria-live="polite">
      <Text fontWeight="600">{result.has_discrepancy ? "Ada selisih yang perlu ditinjau" : "Tidak ditemukan selisih pada pemeriksaan ini"}</Text>
      <Text fontSize="xs" color="fg.muted" mt="1">Pemeriksaan dimulai {timeLabel(result.checked_at)}. Kondisi dapat berubah setelah pemeriksaan.</Text>
      {result.checks.map(item => <Box key={item.code} borderTopWidth="1px" py="3" mt="2"><Text fontSize="sm" fontWeight="600">{item.label} · {statusLabel[item.status]}</Text><Text fontSize="sm" mt="1">{item.detail}</Text></Box>)}
      {!!result.limitations.length && <Box mt="3"><Text fontSize="sm" fontWeight="600">Batas pemeriksaan</Text>{result.limitations.map((limit, index) => <Text key={index} fontSize="sm" mt="1">{limit}</Text>)}</Box>}
    </Box>}
  </Panel>;
}
