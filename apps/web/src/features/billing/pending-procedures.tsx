"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { apiRequest } from "@/lib/api/client";
import { Confirmation, dateLabel, Datum, errorMessage, formValue, Panel, SelectField, timeLabel, useIdempotency } from "@/features/frontdesk/shared";
import { TransactionDialog } from "./transaction-dialog";

type Pending = { id: string; encounter_id: string; code: string; quantity: string; occurred_at: string; patient_id: string; patient_version: number; patient_name: string; mrn: string; birth_date?: string | null };
type Coverage = {
  pricing_status: "self_pay" | "contract_reference" | "pending_contract" | "not_selected";
  guarantor_name?: string;
  contract_name?: string;
  service_class_id?: string | null;
  service_class_name?: string;
};
type Tariff = { id: string; code: string; name: string; price: string; effective_from: string; effective_until?: string | null };

export function PendingProcedures() {
  const session = useSession(), key = useIdempotency();
  const [offset, setOffset] = useState(0);
  const list = useDeskRead<{items: Pending[]; has_more: boolean}>(`revenue/billing/pending-procedures?limit=100&offset=${offset}`);
  const [selected, setSelected] = useState<Pending | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState("");
  const tariffs = useDeskRead<{items: Tariff[]; coverage: Coverage}>(selected ? `revenue/billing/procedures/${selected.id}/tariffs` : null);
  const coverage = tariffs.data?.coverage;
  const pendingCoverage = coverage && coverage.pricing_status !== "self_pay" && coverage.pricing_status !== "contract_reference";
  const canCharge = session.permissions.includes("billing.procedure.charge");
  async function charge(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!selected || busy || !canCharge || pendingCoverage || !tariffs.data?.items.length) return;
    const data = new FormData(event.currentTarget), payload = { patient_id:selected.patient_id, patient_version:selected.patient_version, identity_confirmed:true, tariff_id:formValue(data,"tariff_id") };
    setBusy(true); setError("");
    try {
      await apiRequest(`revenue/billing/procedures/${selected.id}/charge`, {method:"POST",body:JSON.stringify({...payload,idempotency_key:key({source:selected.id,...payload})})},session.csrf_token);
      setSelected(null); setMessage("Biaya tindakan berhasil dicatat. Buka Sumber & paket untuk menyusun invoice."); if (offset > 0 && list.data?.items.length === 1) setOffset(value => value-100); else list.reload();
    } catch (problem) { setError(errorMessage(problem)); } finally { setBusy(false); }
  }
  return <Panel title="Tindakan dengan biaya tertunda">
    <HStack justify="space-between" flexWrap="wrap" mb="4"><Text fontSize="sm">Pilih tindakan yang sudah dilaksanakan untuk melengkapi tarif sesuai waktu layanan.</Text><Button size="sm" variant="outline" onClick={list.reload}>Muat ulang</Button></HStack>
    {message && <Notice>{message}</Notice>}
    {list.loading && <Text role="status">Memuat tindakan…</Text>}{list.error && <Notice error>{list.error}</Notice>}
    {list.data && !list.data.items.length && <Text fontSize="sm" color="fg.muted">Tidak ada biaya tindakan yang menunggu.</Text>}
    {list.data?.items.map(row => <Box key={row.id} borderTopWidth="1px" py="4"><HStack justify="space-between" align="start" flexWrap="wrap" gap="3"><Box><Text fontWeight="600" fontSize="sm">{row.patient_name} · {row.mrn}</Text><Text fontSize="xs" color="fg.muted">{row.code} · {row.quantity} · {timeLabel(row.occurred_at)}</Text></Box>{canCharge && <Button size="sm" variant="outline" onClick={() => {setError("");setMessage("");setSelected(row);}}>Lengkapi biaya</Button>}</HStack></Box>)}
    {list.data && <HStack mt="4"><Button size="xs" variant="outline" disabled={offset === 0} onClick={() => setOffset(value => Math.max(0,value-100))}>Sebelumnya</Button><Button size="xs" variant="outline" disabled={!list.data.has_more} onClick={() => setOffset(value => value+100)}>Berikutnya</Button></HStack>}
    <TransactionDialog open={!!selected} title="Lengkapi biaya tindakan" close={() => {if(!busy)setSelected(null);}}>
      {selected && <form onSubmit={charge}>
        <HStack gap="6" flexWrap="wrap" mb="4"><Datum label="Pasien" value={selected.patient_name} /><Datum label="No. RM" value={selected.mrn} /><Datum label="Tanggal lahir" value={dateLabel(selected.birth_date)} /><Datum label="Tindakan" value={`${selected.code} · ${selected.quantity}`} /><Datum label="Waktu tindakan" value={timeLabel(selected.occurred_at)} /></HStack>
        {tariffs.loading && <Text role="status">Memuat tarif sesuai waktu pelayanan…</Text>}{tariffs.error && <Notice error>{tariffs.error}</Notice>}
        {coverage && <HStack gap="6" flexWrap="wrap" mb="4">
          <Datum label="Penjamin" value={coverage.pricing_status === "self_pay" ? "Umum" : coverage.guarantor_name || "Belum terverifikasi"} />
          {coverage.contract_name && <Datum label="Kontrak" value={coverage.contract_name} />}
          <Datum label="Kelas saat tindakan" value={coverage.service_class_name || coverage.service_class_id || "Tanpa kelas khusus"} />
        </HStack>}
        {pendingCoverage && <Notice>Lengkapi penjamin dan kontrak pada episode pasien sebelum memilih tarif.</Notice>}
        {tariffs.data && !pendingCoverage && <SelectField name="tariff_id" label="Tarif tindakan" required options={tariffs.data.items.map(t=>({value:t.id,label:`${t.code} · ${t.name} · Rp ${t.price} · berlaku ${t.effective_from}${t.effective_until ? ` s.d. ${t.effective_until}` : ""}`}))} />}
        {tariffs.data && !pendingCoverage && !tariffs.data.items.length && <Notice>Tarif untuk waktu pelayanan dan penjamin ini belum tersedia.</Notice>}
        <Text fontSize="xs" color="fg.muted" mt="2">Harga tarif adalah harga satuan. Porsi penjamin dihitung sesuai konfigurasi dan kontrak yang berlaku.</Text>
        <Confirmation>Saya telah mencocokkan nama, nomor RM, tanggal lahir, tindakan, penjamin, kelas dan tarif.</Confirmation>
        {error && <Notice error>{error}</Notice>}
        <HStack><Button type="submit" size="sm" colorPalette="brand" loading={busy} disabled={!canCharge || pendingCoverage || !tariffs.data?.items.length}>Catat biaya</Button><Button type="button" size="sm" variant="outline" disabled={busy} onClick={()=>setSelected(null)}>Batal</Button></HStack>
      </form>}
    </TransactionDialog>
  </Panel>;
}
