"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { apiRequest } from "@/lib/api/client";
import { Confirmation, dateLabel, Datum, errorMessage, formValue, Panel, SelectField, timeLabel, useIdempotency } from "@/features/frontdesk/shared";
import { TransactionDialog } from "./transaction-dialog";

type Pending = { kind: "nursing_procedure" | "consumable"; id: string; encounter_id: string; code: string; name: string; quantity: string; occurred_at: string; patient_id: string; patient_version: number; patient_name: string; mrn: string; birth_date?: string | null };
type Coverage = { pricing_status: string; guarantor_id?: string | null; contract_id?: string | null; service_class_id?: string | null };
type Tariff = { id: string; code: string; name: string; price: string; effective_from: string; effective_until?: string | null };

export const careKindLabel = (kind: Pending["kind"]) => kind === "consumable" ? "BHP / alkes" : "Tindakan perawat";

// Nurse procedures and BHP recorded on IGD/inpatient episodes without a charge.
// Billing picks the tariff valid at the service time; nothing else changes.
export function PendingCareItems() {
  const session = useSession(), key = useIdempotency();
  const [offset, setOffset] = useState(0);
  const list = useDeskRead<{ items: Pending[]; has_more: boolean }>(`revenue/billing/pending-care-items?limit=100&offset=${offset}`);
  const [selected, setSelected] = useState<Pending | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState("");
  const tariffs = useDeskRead<{ items: Tariff[]; coverage: Coverage }>(selected ? `revenue/billing/care-items/${selected.kind}/${selected.id}/tariffs` : null);
  const coverage = tariffs.data?.coverage;
  const pendingCoverage = !!coverage && coverage.pricing_status !== "self_pay" && coverage.pricing_status !== "contract_reference";
  const canCharge = session.permissions.includes("billing.procedure.charge");
  async function charge(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!selected || busy || !canCharge || pendingCoverage || !tariffs.data?.items.length) return;
    const data = new FormData(event.currentTarget), payload = { patient_id: selected.patient_id, patient_version: selected.patient_version, identity_confirmed: true, tariff_id: formValue(data, "tariff_id") };
    setBusy(true); setError("");
    try {
      await apiRequest(`revenue/billing/care-items/${selected.kind}/${selected.id}/charge`, { method: "POST", body: JSON.stringify({ ...payload, idempotency_key: key({ source: selected.id, ...payload }) }) }, session.csrf_token);
      setSelected(null); setMessage("Biaya berhasil dicatat. Buka Sumber & paket untuk menyusun invoice."); if (offset > 0 && list.data?.items.length === 1) setOffset(value => value - 100); else list.reload();
    } catch (problem) { setError(errorMessage(problem)); } finally { setBusy(false); }
  }
  return <Panel title="Tindakan perawat dan BHP tanpa tarif">
    <HStack justify="space-between" flexWrap="wrap" mb="4"><Text fontSize="sm">Dicatat perawat di IGD atau rawat inap saat tarif belum ada atau penjamin belum lengkap.</Text><Button size="sm" variant="outline" onClick={list.reload}>Muat ulang</Button></HStack>
    {message && <Notice>{message}</Notice>}
    {list.loading && <Text role="status">Memuat…</Text>}{list.error && <Notice error>{list.error}</Notice>}
    {list.data && !list.data.items.length && <Text fontSize="sm" color="fg.muted">Tidak ada tindakan perawat atau BHP yang menunggu tarif.</Text>}
    {list.data?.items.map(row => <Box key={`${row.kind}:${row.id}`} borderTopWidth="1px" py="4"><HStack justify="space-between" align="start" flexWrap="wrap" gap="3"><Box minW="0"><Text fontWeight="600" fontSize="sm">{row.patient_name} · {row.mrn}</Text><Text fontSize="xs" color="fg.muted" overflowWrap="anywhere">{careKindLabel(row.kind)} · {row.name} ({row.code}) · {Number(row.quantity)} · {timeLabel(row.occurred_at)}</Text></Box>{canCharge && <Button size="sm" variant="outline" onClick={() => { setError(""); setMessage(""); setSelected(row); }}>Lengkapi biaya</Button>}</HStack></Box>)}
    {list.data && <HStack mt="4"><Button size="xs" variant="outline" disabled={offset === 0} onClick={() => setOffset(value => Math.max(0, value - 100))}>Sebelumnya</Button><Button size="xs" variant="outline" disabled={!list.data.has_more} onClick={() => setOffset(value => value + 100)}>Berikutnya</Button></HStack>}
    <TransactionDialog open={!!selected} title="Lengkapi biaya" close={() => { if (!busy) setSelected(null); }}>
      {selected && <form onSubmit={charge}>
        <HStack gap="6" flexWrap="wrap" mb="4"><Datum label="Pasien" value={selected.patient_name} /><Datum label="No. RM" value={selected.mrn} /><Datum label="Tanggal lahir" value={dateLabel(selected.birth_date)} /><Datum label={careKindLabel(selected.kind)} value={`${selected.name} · ${Number(selected.quantity)}`} /><Datum label="Waktu layanan" value={timeLabel(selected.occurred_at)} /></HStack>
        {tariffs.loading && <Text role="status">Memuat tarif sesuai waktu pelayanan…</Text>}{tariffs.error && <Notice error>{tariffs.error}</Notice>}
        {coverage && <HStack gap="6" flexWrap="wrap" mb="4"><Datum label="Penjamin" value={coverage.pricing_status === "self_pay" ? "Umum" : coverage.pricing_status === "contract_reference" ? "Penjamin dengan kontrak" : "Belum terverifikasi"} /><Datum label="Kelas saat layanan" value={coverage.service_class_id ? "Kelas sesuai episode" : "Tanpa kelas khusus"} /></HStack>}
        {pendingCoverage && <Notice>Lengkapi penjamin dan kontrak pada episode pasien sebelum memilih tarif.</Notice>}
        {tariffs.data && !pendingCoverage && tariffs.data.items.length > 0 && <SelectField name="tariff_id" label="Tarif" required options={tariffs.data.items.map(t => ({ value: t.id, label: `${t.code} · ${t.name} · Rp ${t.price} · berlaku ${t.effective_from}${t.effective_until ? ` s.d. ${t.effective_until}` : ""}` }))} />}
        {tariffs.data && !pendingCoverage && !tariffs.data.items.length && <Notice>Tarif untuk waktu pelayanan dan penjamin ini belum tersedia. Tambahkan dulu di master tarif{selected.kind === "consumable" ? " dengan jenis BHP / alkes dan kode barang yang sama" : ""}.</Notice>}
        <Confirmation>Saya telah mencocokkan nama, nomor RM, tanggal lahir, item, penjamin dan tarif.</Confirmation>
        {error && <Notice error>{error}</Notice>}
        <HStack><Button type="submit" size="sm" colorPalette="brand" loading={busy} disabled={!canCharge || pendingCoverage || !tariffs.data?.items.length}>Catat biaya</Button><Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => setSelected(null)}>Batal</Button></HStack>
      </form>}
    </TransactionDialog>
  </Panel>;
}
