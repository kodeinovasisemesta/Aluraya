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

type Publication = {
  mode: "disabled" | "sandbox";
  status: "not_sent" | "sending" | "unknown" | "reconciling" | "accepted" | "rejected" | "needs_review";
  blockers: string[];
  can_send: boolean;
  can_reconcile: boolean;
  review_token: string;
  partner_id?: string;
  partner_version?: string;
  remote_departed_at?: string;
  local_departed_at?: string;
  departure_revision?: number;
  updated_at?: string;
  result_code?: string;
};

const statuses: Record<Publication["status"], string> = {
  not_sent: "Koreksi waktu kepulangan belum dikirim.",
  sending: "Sedang mengirim koreksi waktu kepulangan.",
  unknown: "Penerimaan koreksi belum terkonfirmasi.",
  reconciling: "Sedang memeriksa penerimaan koreksi.",
  accepted: "Koreksi waktu kepulangan terkonfirmasi di sandbox.",
  rejected: "Koreksi belum diterima. Periksa data dan status Encounter.",
  needs_review: "Hasil mitra memerlukan telaah petugas integrasi.",
};

const blockerLabels: Record<string, string> = {
  connector_disabled: "Konektor sandbox belum aktif untuk fasilitas ini.",
  finish_unconfirmed: "Penutupan Encounter perlu dikonfirmasi sebelum memperbarui waktu kepulangan.",
  registration_unconfirmed: "Registrasi kunjungan belum terkonfirmasi.",
  progress_unconfirmed: "Awal pemeriksaan dokter belum terkonfirmasi.",
  registration_source_changed: "Identitas atau pemetaan registrasi berubah dan perlu ditelaah.",
  progress_source_changed: "Bukti awal pemeriksaan berubah dan perlu ditelaah.",
  source_changed: "Data sumber berubah sejak pengiriman. Tinjau kembali bukti koreksi.",
  departure_missing: "Catat waktu kepulangan sebelum meninjau koreksi.",
  no_change: "Waktu kepulangan pada catatan lokal sudah sesuai dengan bukti mitra.",
  correction_invalid: "Data koreksi belum lengkap. Periksa waktu dan bukti Encounter.",
};

export function DeparturePublication({ context, onConfirmed }: { context: ClinicalContext; onConfirmed: () => void }) {
  const session = useSession();
  const endpoint = `emr/encounters/${context.encounter.id}/satusehat/departure/publication`;
  const state = useDeskRead<Publication>(endpoint);
  const data = state.data;
  const [reviewToken, setReviewToken] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);

  const authorized = data?.mode === "sandbox" && !session.mfa_setup_required && session.permissions.includes("emr.finalize");
  const canSend = !!authorized && !!data?.can_send && !!data.partner_id && !!data.remote_departed_at &&
    !!data.local_departed_at && ["not_sent", "rejected", "accepted"].includes(data.status);
  const canReconcile = !!authorized && !!data?.can_reconcile;
  const hasNewerLocalTime = !!data?.remote_departed_at && !!data.local_departed_at &&
    Math.floor(new Date(data.remote_departed_at).getTime() / 1000) !== Math.floor(new Date(data.local_departed_at).getTime() / 1000);

  async function execute(action: "send" | "reconcile") {
    if (!data || request.current || (action === "send" ? !canSend || reviewToken !== data.review_token : !canReconcile)) return;
    const controller = new AbortController();
    request.current = controller;
    setReviewToken(null);
    setPending(true);
    setMessage("");
    try {
      const result = await apiRequest<Publication>(endpoint, {
        method: "POST",
        signal: controller.signal,
        body: JSON.stringify({ action, review_token: data.review_token }),
      }, session.csrf_token);
      if (result.status === "accepted") onConfirmed();
    } catch (error) {
      if (!controller.signal.aborted) {
        if (error instanceof ApiError && (error.code === "SATUSEHAT_PREFLIGHT_REVIEW" || error.code === "SATUSEHAT_PREFLIGHT_UNAVAILABLE")) setMessage(error.message);
        else if (error instanceof ApiError && error.status === 409) setMessage("Data berubah saat ditinjau. Muat ulang status dan periksa kembali.");
        else if (error instanceof ApiError && [401, 403].includes(error.status)) setMessage("Periksa sesi dan kewenangan dokter.");
        else setMessage("Respons belum diterima. Muat ulang dan periksa status koreksi.");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(false);
        state.reload();
      }
    }
  }

  return <Box as="section" aria-label="Koreksi kepulangan SATUSEHAT" borderTopWidth="1px" mt="5" pt="4">
    <Text as="h4" fontWeight="600" fontSize="sm">Koreksi kepulangan · SATUSEHAT</Text>
    {state.loading && <Text role="status" fontSize="sm" mt="2">Memuat status koreksi…</Text>}
    {state.error && <Notice error>{state.error}</Notice>}
    {message && <Text role="status" fontSize="sm" mt="2">{message}</Text>}
    {data && <Box role="status" aria-live="polite" mt="2" fontSize="sm">
      <Text>{pending ? "Memproses permintaan…" : data.status === "accepted" && hasNewerLocalTime
        ? "Koreksi sebelumnya terkonfirmasi. Waktu kepulangan lokal telah berubah."
        : statuses[data.status] ?? "Status koreksi perlu diperiksa."}</Text>
      {data.status === "needs_review" && <Text mt="1">Petugas integrasi dapat memeriksa versi Encounter, durasi, serta waktu akhir lokasi dan kelas pada data mitra.</Text>}
      {data.result_code === "not_found" && <Text mt="1">Koreksi belum ditemukan pada Encounter di sandbox.</Text>}
      {data.mode === "sandbox" && <Text fontSize="xs" color="fg.muted" mt="1">Lingkungan uji SATUSEHAT</Text>}
      {!!data.blockers.length && <Box as="ul" ps="5" mt="2">{[...new Set(data.blockers)].map(code =>
        <li key={code}>{blockerLabels[code] ?? "Hubungi pengelola integrasi untuk memeriksa kesiapan koreksi."}</li>
      )}</Box>}
      {data.partner_id && <Box mt="3"><Datum label="ID Encounter sandbox" value={data.partner_id} /></Box>}
      {data.remote_departed_at && <Box mt="3"><Datum label="Waktu pada bukti mitra" value={timeLabel(data.remote_departed_at)} /></Box>}
      {data.local_departed_at && <Box mt="3"><Datum label="Waktu kepulangan terkini" value={timeLabel(data.local_departed_at)} /></Box>}
      {data.partner_version && <Box mt="3"><Datum label="Versi Encounter" value={data.partner_version} /></Box>}
      {data.updated_at && <Text mt="2" fontSize="xs" color="fg.muted">Diperbarui {timeLabel(data.updated_at)}</Text>}
    </Box>}
    <HStack mt="3" gap="2" flexWrap="wrap">
      {canSend && <Button size="sm" variant="outline" disabled={pending} onClick={() => setReviewToken(data!.review_token)}>Tinjau koreksi ke sandbox</Button>}
      {canReconcile && <Button size="sm" variant="outline" disabled={pending} onClick={() => void execute("reconcile")}>Periksa koreksi di sandbox</Button>}
      <Button size="sm" variant="ghost" disabled={pending || state.loading} onClick={() => { setReviewToken(null); setMessage(""); state.reload(); }}>Muat ulang status koreksi</Button>
    </HStack>
    <TransactionDialog open={!!reviewToken && canSend && reviewToken === data?.review_token} close={() => setReviewToken(null)} title="Tinjau koreksi kepulangan">
      <Text fontSize="sm" mb="4">Cocokkan pasien, Encounter dan waktu kepulangan sebelum mengirim koreksi ke sandbox.</Text>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="3">
        <Datum label="Pasien" value={context.patient.canonical.name} />
        <Datum label="Nomor rekam medis" value={context.patient.canonical.mrn} />
        <Datum label="ID Encounter sandbox" value={data?.partner_id} />
        <Datum label="Waktu pada bukti mitra" value={timeLabel(data?.remote_departed_at)} />
        <Datum label="Waktu kepulangan terkini" value={timeLabel(data?.local_departed_at)} />
      </Grid>
      <HStack mt="5" gap="2" flexWrap="wrap">
        <Button size="sm" colorPalette="brand" disabled={pending} onClick={() => void execute("send")}>Kirim koreksi ke sandbox</Button>
        <Button size="sm" variant="outline" onClick={() => setReviewToken(null)}>Batal</Button>
      </HStack>
    </TransactionDialog>
  </Box>;
}
