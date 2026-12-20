"use client";
import { useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Confirmation, Evidence, Feedback, FormButtons, fv, jakartaInput, Money, Select, shortID, TextField, timeLabel, useMutation, utcInput } from "./shared";
import { identityContext, type Patient, type Shift } from "./types";
import { activeMethods, MAX_TENDERS, tenderProblem, tenderTotal, type PaymentMethod, type Tender } from "./payment-rules";

// Pembayaran satu invoice dengan beberapa cara bayar sekaligus (C1). Semua
// bagian dicatat dalam satu transaksi: diterima semua atau tidak sama sekali.
export function SplitPayment({ patient, invoiceID, available, methods, shifts, limitedCashier, changed, cancel }: {
  patient: Patient; invoiceID: string; available: string; methods: PaymentMethod[]; shifts: Shift[]; limitedCashier: boolean; changed: () => void; cancel: () => void;
}) {
  const options = activeMethods(methods);
  const [tenders, setTenders] = useState<Tender[]>([{ channel: "TUNAI", amount: "", reference: "" }, { channel: options.find(m => m.settlement === "noncash")?.code ?? "", amount: "", reference: "" }]);
  const [occurredAt] = useState(jakartaInput);
  const command = useMutation(changed, true);
  const total = tenderTotal(tenders);
  const hasCash = tenders.some(t => options.find(m => m.code === t.channel)?.settlement === "cash");
  const set = (i: number, patch: Partial<Tender>) => setTenders(rows => rows.map((row, j) => j === i ? { ...row, ...patch } : row));
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const problem = tenderProblem(tenders, available, options);
    if (problem) { command.setError(problem); return; }
    const shift = fv(data, "shift_id");
    if ((hasCash || limitedCashier) && !shift) { command.setError("Pilih shift kas milik Anda yang terbuka."); return; }
    try {
      const result = await command.run<{ payments: unknown[] }>(limitedCashier ? "revenue/billing/cashier/payment-splits" : "revenue/billing/payment-splits", {
        ...identityContext(patient), invoice_id: invoiceID, ...(shift ? { shift_id: shift } : {}), received_at: utcInput(fv(data, "received_at")),
        tenders: tenders.map(t => ({ channel: t.channel, amount: `${tenderTotal([t])}`, external_reference: t.reference.trim() })),
        reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref"),
      }, "Pembayaran gabungan dan kuitansi tiap cara bayar tercatat.");
      if (result) cancel();
    } catch (error) { command.setError(error instanceof Error ? error.message : "Waktu penerimaan belum sah."); }
  }
  return <form onSubmit={submit}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
    <Feedback error={command.error} />
    <Text fontSize="sm" mb="3">Sisa yang dapat diterima dari pasien: <Money value={available} /></Text>
    {tenders.map((t, i) => {
      const m = options.find(row => row.code === t.channel);
      return <Grid key={i} templateColumns={{ base: "1fr", md: "1.2fr 1fr 1.4fr auto" }} gap="2" mb="2" alignItems="end">
        <label><Text fontSize="12px" mb="1">Cara bayar {i + 1}</Text>
          <select aria-label={`Cara bayar ${i + 1}`} value={t.channel} onChange={e => set(i, { channel: e.target.value })} style={{ width: "100%", height: 36, border: "1px solid #C8D1D9", borderRadius: 6, padding: "0 8px" }}>
            <option value="">Pilih…</option>
            {options.map(o => <option key={o.code} value={o.code}>{o.name}</option>)}
          </select>
        </label>
        <label><Text fontSize="12px" mb="1">Jumlah (IDR)</Text><Input size="sm" inputMode="numeric" aria-label={`Jumlah cara bayar ${i + 1}`} value={t.amount} onChange={e => set(i, { amount: e.target.value.replace(/[^0-9]/g, "") })} /></label>
        <label><Text fontSize="12px" mb="1">{m?.settlement === "noncash" ? `No. referensi${m.requires_reference ? " (wajib)" : ""}` : "Referensi"}</Text><Input size="sm" maxLength={200} disabled={m?.settlement !== "noncash"} aria-label={`Referensi cara bayar ${i + 1}`} value={t.reference} onChange={e => set(i, { reference: e.target.value })} /></label>
        <Button size="sm" variant="ghost" aria-label={`Hapus cara bayar ${i + 1}`} disabled={tenders.length <= 1} onClick={() => setTenders(rows => rows.filter((_, j) => j !== i))}>Hapus</Button>
      </Grid>;
    })}
    <HStack justify="space-between" my="3" flexWrap="wrap">
      <Button size="sm" variant="outline" disabled={tenders.length >= MAX_TENDERS} onClick={() => setTenders(rows => [...rows, { channel: "", amount: "", reference: "" }])}>Tambah cara bayar</Button>
      <Text fontSize="sm" fontWeight="600">Total: {total === null ? "—" : <Money value={`${total}.0000`} />}</Text>
    </HStack>
    <Box>
      <Select name="shift_id" label={hasCash || limitedCashier ? "Shift kas milik saya yang terbuka" : "Shift kas untuk rekap (opsional)"} required={hasCash || limitedCashier}
        options={shifts.map(row => ({ value: row.id, label: `${shortID(row.id)} · ${timeLabel(row.opened_at)}` }))} />
      <TextField name="received_at" label="Waktu penerimaan aktual (WIB)" type="datetime-local" initial={occurredAt} required />
    </Box>
    <Evidence />
    <Confirmation>Saya telah mencocokkan identitas, uang tunai, dan bukti non-tunai (struk EDC, bukti transfer atau QRIS){total ? <> sebesar <Money value={`${total}.0000`} /></> : ""}.</Confirmation>
    <FormButtons busy={command.busy} cancel={cancel} label="Catat pembayaran gabungan" />
  </fieldset></form>;
}
