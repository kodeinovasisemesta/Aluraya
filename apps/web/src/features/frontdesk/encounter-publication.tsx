"use client";

import { useEffect, useRef, useState } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { TransactionDialog } from "@/features/billing/transaction-dialog";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import { useDeskRead } from "./desk-read";
import { dateLabel, Datum, timeLabel } from "./shared";
import type { VisitOverview } from "./visit-overview";

const stages = {
  registration: {
    region: "Registrasi rawat jalan SATUSEHAT", heading: "Registrasi rawat jalan · SATUSEHAT",
    review: "Tinjau pengiriman", dialog: "Tinjau registrasi rawat jalan", submit: "Kirim registrasi ke sandbox",
    reconcile: "Periksa registrasi di SATUSEHAT", refresh: "Muat ulang status pengiriman",
    instructions: "Cocokkan identitas pasien, poli, dan dokter yang tercatat saat check-in. Pengiriman status kedatangan menggunakan nomor IHS yang terverifikasi untuk identitas MPI terkini.",
    status: {
      not_sent: "Registrasi belum dikirim.", sending: "Pengiriman sedang berlangsung.",
      unknown: "Penerimaan belum terkonfirmasi. Periksa registrasi di SATUSEHAT.",
      reconciling: "Sedang memeriksa registrasi di SATUSEHAT.", accepted: "Registrasi diterima di sandbox SATUSEHAT.",
      rejected: "Pengiriman registrasi gagal. Periksa data registrasi dan koneksi sandbox sebelum mencoba lagi.",
      needs_review: "Hasil pencocokan memerlukan telaah petugas integrasi.",
    },
  },
  inProgress: {
    region: "Pemeriksaan dokter SATUSEHAT", heading: "Pemeriksaan dokter · SATUSEHAT",
    review: "Tinjau pembaruan", dialog: "Tinjau waktu mulai pemeriksaan", submit: "Kirim pembaruan ke sandbox",
    reconcile: "Periksa status Encounter di sandbox", refresh: "Muat ulang status pemeriksaan",
    instructions: "Cocokkan pasien, ID Encounter, dan waktu pertama kali layanan dimulai pada antrean dokter. Konfirmasi akan memperbarui status Encounter tersebut menjadi in-progress di sandbox SATUSEHAT.",
    status: {
      not_sent: "Status mulai pemeriksaan belum dikirim.", sending: "Sedang memperbarui Encounter di sandbox.",
      unknown: "Pembaruan belum terkonfirmasi. Periksa status Encounter di sandbox.",
      reconciling: "Sedang memeriksa status Encounter di sandbox.",
      accepted: "Waktu mulai pemeriksaan dokter terkonfirmasi di sandbox SATUSEHAT.",
      rejected: "Pembaruan belum diterima. Tinjau kembali waktu pemeriksaan dan status Encounter.",
      needs_review: "Petugas integrasi perlu menelaah status dan riwayat Encounter di sandbox.",
    },
  },
};

const blockerLabels: Record<string, string> = {
  connector_disabled: "Konektor pengiriman sandbox belum aktif untuk fasilitas ini.",
  mapping_missing: "Petugas integrasi perlu melengkapi pemetaan fasilitas, poli dan dokter ke sandbox.",
  ihs_missing: "Periksa pencocokan IHS pasien uji di MPI.",
  registration_invalid: "Periksa data dan waktu registrasi kunjungan agar sesuai dengan ketentuan sandbox.",
  encounter_cancelled: "Kunjungan ini telah dibatalkan.",
  source_changed: "Data sumber berubah sejak pengiriman. Petugas integrasi perlu meninjau kembali registrasi ini.",
  registration_unconfirmed: "Tunggu konfirmasi penerimaan registrasi rawat jalan di sandbox.",
  registration_source_changed: "Petugas integrasi perlu mencocokkan data kunjungan dengan bukti penerimaan registrasi.",
  doctor_not_started: "Waktu mulai belum tercatat pada antrean dokter.",
  doctor_start_invalid: "Periksa urutan waktu registrasi dan mulai layanan pada antrean dokter.",
};

type Stage = keyof typeof stages;
type PublicationState = {
  mode: "disabled" | "sandbox"; status: keyof typeof stages.registration.status;
  blockers: string[]; can_send: boolean; can_reconcile: boolean; review_token: string;
  source_changed: boolean; partner_id?: string; partner_version?: string; updated_at?: string;
  doctor_started_at?: string; result_code?: string;
};

function PublicationControls({ visit, stage, endpoint, state, refresh }: {
  visit: VisitOverview; stage: Stage; endpoint: string;
  state: ReturnType<typeof useDeskRead<PublicationState>>; refresh: () => void;
}) {
  const session = useSession();
  const { data, error, loading } = state;
  const copy = stages[stage];
  const inProgress = stage === "inProgress";
  const [reviewToken, setReviewToken] = useState<string | null>(null);
  const [pending, setPending] = useState<"send" | "reconcile" | null>(null);
  const [message, setMessage] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);

  const mayAct = data?.mode === "sandbox" && !!data.review_token && session.permissions.includes("integrations.manage");
  const canSend = mayAct && data.can_send && (data.status === "not_sent" || data.status === "rejected")
    && (!inProgress || (!!data.doctor_started_at && !!data.partner_id));
  const canReconcile = mayAct && data.can_reconcile;
  const blockers = new Set(data?.blockers ?? []);
  if (data?.source_changed && !blockers.has("registration_source_changed")) blockers.add("source_changed");

  async function execute(action: "send" | "reconcile") {
    if (!data || request.current) return;
    if (action === "send" && (!canSend || reviewToken !== data.review_token)) return;
    if (action === "reconcile" && !canReconcile) return;
    const controller = new AbortController();
    request.current = controller;
    setReviewToken(null);
    setPending(action);
    setMessage("");
    try {
      await apiRequest<PublicationState>(endpoint, {
        method: "POST", signal: controller.signal,
        body: JSON.stringify({ action, review_token: data.review_token }),
      }, session.csrf_token);
    } catch (cause) {
      if (controller.signal.aborted) return;
      if (cause instanceof ApiError && cause.status === 409) {
        setMessage("Data berubah saat ditinjau. Periksa status terbaru.");
      } else if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
        setMessage("Periksa sesi dan izin integrasi Anda.");
      } else {
        setMessage("Respons belum diterima. Periksa status lokal terakhir.");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(null);
        refresh();
      }
    }
  }

  let status = data ? (copy.status[data.status] ?? "Status pengiriman belum dikenali.") : "Memuat status pengiriman…";
  if (data?.status === "unknown" && data.result_code === "not_found") {
    status = inProgress ? "Riwayat Encounter belum menunjukkan waktu mulai pemeriksaan. Periksa kembali di sandbox."
      : "Pemeriksaan terakhir belum menemukan registrasi. Periksa kembali di SATUSEHAT.";
  }
  if (data?.status === "unknown" && data.result_code === "unavailable") status = "SATUSEHAT belum dapat dikonfirmasi. Periksa kembali saat layanan tersedia.";
  if (error) status = "Status pengiriman belum dapat dimuat.";
  if (pending) status = pending === "send" ? copy.status.sending : copy.status.reconciling;

  return <Box as="section" aria-label={copy.region} borderTopWidth="1px" mt="5" pt="4">
    <Text as="h3" fontWeight="600" fontSize="sm">{copy.heading}</Text>
    <Box role="status" aria-live="polite" mt="2" fontSize="sm">
      <Text>{status}</Text>
      {message && <Text mt="1">{message}</Text>}
      {data?.mode === "sandbox" && <Text fontSize="xs" color="fg.muted">Lingkungan uji SATUSEHAT</Text>}
      {!!blockers.size && <Box as="ul" ps="5" mt="2">
        {Array.from(blockers).map(code => <li key={code}>{blockerLabels[code] ?? "Hubungi petugas integrasi untuk memeriksa kesiapan data."}</li>)}
      </Box>}
      {inProgress && data?.doctor_started_at && <Box mt="3"><Datum label="Mulai layanan pada antrean dokter" value={timeLabel(data.doctor_started_at)} /></Box>}
      {(inProgress || data?.status === "accepted") && data?.partner_id && <Grid mt="3" templateColumns={{ base: "1fr", md: "repeat(2, minmax(0,1fr))" }} gap="2">
        <Datum label="ID Encounter sandbox" value={data.partner_id} />
        {data.partner_version && <Datum label="Versi di SATUSEHAT" value={data.partner_version} />}
      </Grid>}
      {data?.updated_at && <Text mt="2" fontSize="xs" color="fg.muted">Diperbarui {timeLabel(data.updated_at)}</Text>}
    </Box>
    <HStack mt="3" flexWrap="wrap" gap="2">
      {canSend && <Button type="button" size="sm" variant="outline" colorPalette="brand" disabled={!!pending}
        onClick={() => setReviewToken(data.review_token)}>{copy.review}</Button>}
      {canReconcile && <Button type="button" size="sm" variant="outline" colorPalette="brand" disabled={!!pending}
        onClick={() => void execute("reconcile")}>{copy.reconcile}</Button>}
      <Button type="button" size="sm" variant="ghost" disabled={loading || !!pending}
        onClick={() => { setMessage(""); refresh(); }}>{copy.refresh}</Button>
    </HStack>
    <TransactionDialog open={!!reviewToken && canSend && reviewToken === data.review_token} close={() => setReviewToken(null)}
      title={copy.dialog}>
      <Text fontSize="sm" mb="4">{copy.instructions}</Text>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="3">
        <Datum label="Pasien" value={visit.name} /><Datum label="Nomor rekam medis" value={visit.mrn} />
        <Datum label="Tanggal lahir" value={dateLabel(visit.birth_date)} />
        <Datum label="Poli" value={visit.unit} /><Datum label="Dokter" value={visit.doctor} />
        <Datum label="Waktu pendaftaran" value={timeLabel(visit.registered_at)} />
        {inProgress && <>
          <Datum label="ID Encounter sandbox" value={data?.partner_id} />
          <Datum label="Mulai layanan pada antrean dokter" value={timeLabel(data?.doctor_started_at)} />
        </>}
      </Grid>
      <HStack my="4" flexWrap="wrap">
        <Button type="button" size="sm" colorPalette="brand" onClick={() => void execute("send")}>{copy.submit}</Button>
        <Button type="button" size="sm" variant="outline" onClick={() => setReviewToken(null)}>Batal</Button>
      </HStack>
    </TransactionDialog>
  </Box>;
}

function VisitPublication({ visit }: { visit: VisitOverview }) {
  const endpoint = `frontdesk/encounters/${visit.id}/satusehat`;
  const progressEndpoint = `${endpoint}/in-progress`;
  const registration = useDeskRead<PublicationState>(endpoint);
  const progress = useDeskRead<PublicationState>(progressEndpoint);
  function refreshRegistration() {
    registration.reload();
    progress.reload();
  }
  return <>
    <PublicationControls visit={visit} stage="registration" endpoint={endpoint} state={registration} refresh={refreshRegistration} />
    <PublicationControls visit={visit} stage="inProgress" endpoint={progressEndpoint} state={progress} refresh={progress.reload} />
  </>;
}

export function EncounterPublication({ visit }: { visit: VisitOverview }) {
  const session = useSession();
  if (session.mfa_setup_required || !session.permissions.includes("frontdesk.read") || !session.permissions.includes("integrations.read")) return null;
  return <VisitPublication key={visit.id} visit={visit} />;
}
