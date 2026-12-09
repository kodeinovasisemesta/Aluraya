"use client";

import { useEffect, useRef, useState } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { TransactionDialog } from "@/features/billing/transaction-dialog";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import { Datum, timeLabel } from "./shared";
import type { ClinicalContext } from "./types";

type DiagnosisItem = {
  diagnosis_key: string; code: string; role: string; display?: string;
  snomed_code?: string; snomed_display?: string;
  status: string; blockers: string[]; can_send: boolean; can_reconcile: boolean; review_token: string;
  result_code?: string; partner_id?: string; partner_version?: string; updated_at?: string;
};
type Publication = {
  mode: "disabled" | "sandbox"; document_id?: string; finalized_at?: string;
  encounter_partner_id?: string; blockers: string[]; items: DiagnosisItem[];
};
type Review = { diagnosisKey: string; token: string };
type Action = "send" | "reconcile";

const blockers: Record<string, string> = {
  connector_disabled: "Konektor sandbox SATUSEHAT belum aktif untuk fasilitas ini.",
  completion_missing: "Selesaikan tinjauan akhir kunjungan dan pilih dokumen final.",
  document_invalid: "Periksa bukti finalisasi dokumen yang dipilih pada akhir kunjungan.",
  diagnosis_missing: "Dokumen akhir belum memuat diagnosis terstruktur.",
  addendum_review: "Pengiriman ditahan karena riwayat addendum perlu ditelaah. Hubungi penanggung jawab koreksi.",
  terminology_unmapped: "Pemetaan ICD-10 dan SNOMED CT pada diagnosis final perlu ditinjau.",
  condition_invalid: "Periksa kelengkapan kode, bukti dokumen dan waktu finalisasi diagnosis.",
  registration_unconfirmed: "Registrasi rawat jalan perlu dikonfirmasi di sandbox dari Ringkasan kunjungan.",
  registration_source_changed: "Identitas atau pemetaan kunjungan berubah sejak registrasi dikonfirmasi.",
  source_changed: "Data saat ini berbeda dari sumber pengiriman sebelumnya. Tinjau bukti asal.",
  ihs_missing: "Pencocokan IHS pasien uji belum tersedia.",
  mapping_missing: "Pemetaan fasilitas, poli atau dokter ke sandbox belum lengkap.",
  encounter_cancelled: "Kunjungan sudah dibatalkan.",
  registration_invalid: "Data registrasi kunjungan perlu ditinjau.",
};

const statusLabels: Record<string, string> = {
  not_sent: "Belum dikirim", sending: "Sedang mengirim diagnosis", reconciling: "Sedang memeriksa bukti penerimaan",
  accepted: "Diagnosis terkonfirmasi di sandbox", rejected: "Pengiriman belum berhasil",
  unknown: "Penerimaan belum terkonfirmasi", needs_review: "Hasil mitra perlu ditelaah",
};

function BlockerList({ reasons, scope }: { reasons: string[]; scope: "encounter" | "diagnosis" }) {
  if (!reasons.length) return null;
  const label = (code: string) => scope === "encounter" && code === "source_changed"
    ? "Identitas atau data registrasi berubah sejak bukti kunjungan disimpan. Periksa pasien dan kunjungan asal."
    : (blockers[code] ?? "Hubungi pengelola integrasi untuk meninjau prasyarat pengiriman.");
  return <Box as="ul" mt="2" ps="5" fontSize="sm">{[...new Set(reasons)].map(code =>
    <li key={code}>{label(code)}</li>
  )}</Box>;
}

const roleLabel = (role: string) => ({ primary: "Diagnosis utama", secondary: "Diagnosis sekunder" })[role] ?? "Diagnosis";
const codingLabel = (code: string, display?: string) => display ? `${code} · ${display}` : code;

export function ConditionPublication({ context, documentID, documentTitle }: {
  context: ClinicalContext; documentID: string; documentTitle?: string;
}) {
  const session = useSession();
  const endpoint = `emr/encounters/${context.encounter.id}/satusehat/conditions`;
  const state = useDeskRead<Publication>(endpoint);
  const [review, setReview] = useState<Review | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);
  const data = state.data;
  const authorized = data?.mode === "sandbox" && !session.mfa_setup_required && session.permissions.includes("emr.finalize");
  const canSend = (item: DiagnosisItem) => authorized && data?.document_id === documentID
    && !!data.encounter_partner_id && !!item.review_token && item.can_send && ["not_sent", "rejected"].includes(item.status);
  const canReconcile = (item: DiagnosisItem) => authorized && !!item.review_token && item.can_reconcile;
  const selected = data?.items.find(item => review?.diagnosisKey === item.diagnosis_key && review?.token === item.review_token && canSend(item));

  async function execute(item: DiagnosisItem, action: Action) {
    if (request.current || (action === "send" ? selected !== item : !canReconcile(item))) return;
    const controller = new AbortController();
    request.current = controller;
    setReview(null);
    setBusy(true);
    setMessage("");
    try {
      await apiRequest<Publication>(endpoint, {
        method: "POST", signal: controller.signal,
        body: JSON.stringify({ action, diagnosis_key: item.diagnosis_key, review_token: item.review_token }),
      }, session.csrf_token);
    } catch (cause) {
      if (!controller.signal.aborted) {
        if (cause instanceof ApiError && cause.status === 409) setMessage("Data diagnosis berubah. Cocokkan kembali hasil terbaru.");
        else if (cause instanceof ApiError && [401, 403].includes(cause.status)) setMessage("Periksa sesi dan kewenangan dokter untuk kunjungan ini.");
        else setMessage("Respons belum diterima. Periksa kembali status diagnosis ini.");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setBusy(false);
        state.reload();
      }
    }
  }

  return <Box as="section" aria-label="Diagnosis akhir SATUSEHAT" mt="5" pt="4" borderTopWidth="1px">
    <Text as="h3" fontSize="md" fontWeight="600">Diagnosis akhir · SATUSEHAT</Text>
    {state.loading && <Text role="status" fontSize="sm" mt="2">Memuat status diagnosis…</Text>}
    {state.error && <Notice error>{state.error}</Notice>}
    {message && <Text role="status" fontSize="sm" mt="2">{message}</Text>}
    {data && <>
      {data.mode === "sandbox" && <Text fontSize="sm" mt="2">Lingkungan uji SATUSEHAT</Text>}
      {data.document_id === documentID && <Text fontSize="sm" mt="2" overflowWrap="anywhere">Dokumen akhir · {documentTitle || documentID}{data.finalized_at && ` · ${timeLabel(data.finalized_at)}`}</Text>}
      <BlockerList reasons={data.blockers} scope="encounter" />
      {data.items.map(item => <Box as="section" aria-label={`${roleLabel(item.role)} ${item.code}`} key={item.diagnosis_key}
        mt="3" borderWidth="1px" borderRadius="md" p="3" minW="0">
        <Text fontSize="xs" color="fg.muted">{roleLabel(item.role)}</Text>
        <Text fontSize="sm" fontWeight="600" overflowWrap="anywhere">{codingLabel(item.code, item.display)}</Text>
        <Text role="status" fontSize="sm" mt="2">{statusLabels[item.status] ?? "Status pengiriman perlu diperiksa"}</Text>
        {item.result_code === "not_found" && <Text fontSize="sm">Pemeriksaan terakhir belum menemukan bukti diagnosis di sandbox.</Text>}
        <BlockerList reasons={item.blockers.filter(code => !data.blockers.includes(code))} scope="diagnosis" />
        {item.partner_id && <Grid mt="3" gap="2" templateColumns={{ base: "1fr", md: "2fr 1fr" }}>
          <Datum label="ID Condition sandbox" value={item.partner_id} />
          {item.partner_version && <Datum label="Versi Condition" value={item.partner_version} />}
        </Grid>}
        {item.updated_at && <Text fontSize="xs" mt="2" color="fg.muted">Diperbarui {timeLabel(item.updated_at)}</Text>}
        {canSend(item) && <Button size="sm" variant="outline" mt="3" disabled={busy}
          onClick={() => setReview({ diagnosisKey: item.diagnosis_key, token: item.review_token })}>Tinjau diagnosis</Button>}
        {canReconcile(item) && <Button size="sm" variant="outline" mt="3" disabled={busy}
          onClick={() => void execute(item, "reconcile")}>Periksa penerimaan diagnosis</Button>}
      </Box>)}
    </>}
    <Button size="sm" variant="ghost" mt="3" disabled={busy || state.loading}
      onClick={() => { setReview(null); setMessage(""); state.reload(); }}>Muat ulang status diagnosis</Button>
    <TransactionDialog open={!!selected} close={() => setReview(null)} title="Tinjau pengiriman diagnosis">
      {selected && <><Text fontSize="sm" mb="4">Cocokkan identitas pasien dan kedua kode diagnosis dengan dokumen final sebelum mengirim ke sandbox.</Text>
        <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="3">
          <Datum label="Pasien" value={context.patient.canonical.name} /><Datum label="Nomor rekam medis" value={context.patient.canonical.mrn} />
          <Datum label="Dokumen final" value={documentTitle || documentID} /><Datum label="Waktu finalisasi" value={timeLabel(data?.finalized_at)} />
          <Datum label="Peran diagnosis" value={roleLabel(selected.role)} /><Datum label="ID Encounter sandbox" value={data?.encounter_partner_id} />
          <Datum label="ICD-10" value={codingLabel(selected.code, selected.display)} />
          <Datum label="SNOMED CT" value={selected.snomed_code && codingLabel(selected.snomed_code, selected.snomed_display)} />
        </Grid>
        <HStack flexWrap="wrap" gap="2" my="4">
          <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => void execute(selected, "send")}>Kirim diagnosis ke sandbox</Button>
          <Button size="sm" variant="outline" onClick={() => setReview(null)}>Batal</Button>
        </HStack>
      </>}
    </TransactionDialog>
  </Box>;
}
