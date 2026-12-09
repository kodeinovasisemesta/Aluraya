"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { TransactionDialog } from "@/features/billing/transaction-dialog";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import { Confirmation, Datum, TextArea, TextField, timeLabel } from "./shared";
import type { ClinicalContext } from "./types";
import { DeparturePublication } from "./departure-publication";

type FinishState = {
  mode: "disabled" | "sandbox"; status: string; blockers: string[];
  can_send: boolean; can_reconcile: boolean; review_token: string;
  partner_id?: string; partner_version?: string; completed_at?: string; departed_at?: string; can_record_departure: boolean;
  can_correct_departure: boolean; departure_revision?: number;
  diagnoses: { code: string; role: string; partner_id: string }[];
  updated_at?: string; result_code?: string;
};

type DepartureHistory = {
  items: { revision: number; departed_at: string; recorded_by: string; recorded_at: string; reason: string }[];
};

const blockers: Record<string, string> = {
  connector_disabled: "Konektor sandbox SATUSEHAT belum aktif untuk fasilitas ini.",
  registration_unconfirmed: "Registrasi rawat jalan perlu dikonfirmasi di sandbox.",
  registration_source_changed: "Identitas atau pemetaan kunjungan berubah sejak registrasi dikonfirmasi.",
  progress_unconfirmed: "Waktu mulai pemeriksaan dokter perlu dikonfirmasi di sandbox.",
  progress_source_changed: "Data pemeriksaan dokter berubah sejak dikonfirmasi. Tinjau kembali bukti asal.",
  diagnosis_unconfirmed: "Konfirmasikan penerimaan setiap diagnosis sebelum menutup Encounter.",
  primary_diagnosis_invalid: "Tinjau diagnosis utama dan urutannya pada dokumen akhir.",
  completion_missing: "Selesaikan tinjauan akhir kunjungan terlebih dahulu.",
  departure_missing: "Catat waktu aktual pasien meninggalkan fasilitas.",
  completion_time_invalid: "Periksa waktu selesai klinis dan waktu mulai pemeriksaan.",
  document_invalid: "Bukti dokumen akhir memerlukan telaah dokter.",
  diagnosis_missing: "Dokumen akhir belum memuat diagnosis terstruktur.",
  addendum_review: "Riwayat addendum perlu ditelaah oleh penanggung jawab koreksi.",
  terminology_unmapped: "Pemetaan ICD-10 dan SNOMED CT perlu ditinjau.",
  source_changed: "Data sumber berubah. Periksa bukti kunjungan dan diagnosis.",
  finish_invalid: "Data penutupan Encounter belum lengkap.",
  ihs_missing: "Pencocokan IHS pasien uji belum tersedia.",
  mapping_missing: "Pemetaan fasilitas, poli atau dokter ke sandbox belum lengkap.",
  encounter_cancelled: "Kunjungan sudah dibatalkan.",
  registration_invalid: "Data registrasi kunjungan perlu ditinjau.",
  condition_invalid: "Periksa kelengkapan diagnosis dan bukti penerimaannya.",
  partner_correction_required: "Waktu kepulangan telah berubah setelah penutupan dikirim. Tinjau koreksi pada bagian SATUSEHAT di bawah.",
};
const statuses: Record<string, string> = {
  not_sent: "Penutupan belum dikirim.", sending: "Sedang mengirim penutupan.",
  reconciling: "Sedang memeriksa penutupan di sandbox.", accepted: "Penutupan Encounter terkonfirmasi di sandbox.",
  rejected: "Penutupan belum diterima. Periksa status dan data kunjungan.",
  unknown: "Penerimaan belum terkonfirmasi. Periksa status Encounter di sandbox.",
  needs_review: "Hasil mitra perlu ditelaah.",
};

export function EncounterFinishPublication({ context, documentTitle }: { context: ClinicalContext; documentTitle?: string }) {
  const session = useSession();
  const endpoint = `emr/encounters/${context.encounter.id}/satusehat/finished`;
  const state = useDeskRead<FinishState>(endpoint);
  const data = state.data;
  const [review, setReview] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState("");
  const [correcting, setCorrecting] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const correctionsEndpoint = `emr/encounters/${context.encounter.id}/satusehat/departure/corrections`;
  const history = useDeskRead<DepartureHistory>(showHistory ? correctionsEndpoint : null);
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);
  const authorized = data?.mode === "sandbox" && !session.mfa_setup_required && session.permissions.includes("emr.finalize");
  const canSend = authorized && data.can_send && ["not_sent", "rejected"].includes(data.status) && !!data.partner_id && !!data.completed_at && !!data.departed_at;
  const canReconcile = authorized && data.can_reconcile;

  async function recordDeparture(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!data?.can_record_departure || request.current) return;
    const value = new FormData(event.currentTarget).get("departed_at");
    const parsed = typeof value === "string" ? new Date(value) : new Date(NaN);
    if (!Number.isFinite(parsed.getTime())) {
      setMessage("Masukkan waktu pasien meninggalkan fasilitas.");
      return;
    }
    const controller = new AbortController();
    request.current = controller;
    setPending(true); setMessage("");
    try {
      await apiRequest<FinishState>(`emr/encounters/${context.encounter.id}/satusehat/departure`, {
        method: "POST", signal: controller.signal,
        body: JSON.stringify({ departed_at: parsed.toISOString(), review_token: data.review_token }),
      }, session.csrf_token);
    } catch (error) {
      if (!controller.signal.aborted) {
        if (error instanceof ApiError && error.status === 409) setMessage("Data kunjungan berubah. Muat ulang dan tinjau kembali.");
        else if (error instanceof ApiError && [401, 403].includes(error.status)) setMessage("Periksa sesi dan kewenangan dokter.");
        else setMessage("Waktu keluar belum tersimpan. Periksa kembali tanggal dan waktu aktual.");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null; setPending(false); state.reload();
      }
    }
  }

  async function correctDeparture(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!data?.can_correct_departure || request.current) return;
    const form = new FormData(event.currentTarget);
    const rawTime = form.get("corrected_departed_at");
    const parsed = typeof rawTime === "string" ? new Date(rawTime) : new Date(NaN);
    const reason = String(form.get("reason") ?? "").trim();
    if (!Number.isFinite(parsed.getTime()) || reason.length < 10) {
      setMessage("Masukkan waktu kepulangan dan alasan koreksi minimal 10 karakter.");
      return;
    }
    const controller = new AbortController();
    request.current = controller;
    setPending(true);
    setMessage("");
    try {
      await apiRequest<FinishState>(correctionsEndpoint, {
        method: "POST", signal: controller.signal,
        body: JSON.stringify({ departed_at: parsed.toISOString(), reason, review_token: data.review_token }),
      }, session.csrf_token);
      setCorrecting(false);
      setMessage("Koreksi waktu kepulangan tersimpan.");
    } catch (error) {
      if (!controller.signal.aborted) {
        if (error instanceof ApiError && error.status === 409) setMessage("Data kunjungan berubah. Muat ulang dan tinjau kembali.");
        else if (error instanceof ApiError && [401, 403].includes(error.status)) setMessage("Periksa sesi dan kewenangan dokter.");
        else setMessage("Koreksi belum dapat dipastikan. Muat ulang status dan riwayat.");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(false);
        state.reload();
        history.reload();
      }
    }
  }

  async function execute(action: "send" | "reconcile") {
    if (!data || request.current || (action === "send" ? !canSend || review !== data.review_token : !canReconcile)) return;
    const controller = new AbortController();
    request.current = controller;
    setReview(null); setPending(true); setMessage("");
    try {
      await apiRequest<FinishState>(endpoint, {
        method: "POST", signal: controller.signal,
        body: JSON.stringify({ action, review_token: data.review_token }),
      }, session.csrf_token);
    } catch (error) {
      if (!controller.signal.aborted) {
        if (error instanceof ApiError && error.status === 409) setMessage("Data kunjungan berubah. Muat ulang dan tinjau kembali.");
        else if (error instanceof ApiError && [401, 403].includes(error.status)) setMessage("Periksa sesi dan kewenangan dokter.");
        else setMessage("Respons belum diterima. Periksa kembali status penutupan.");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null; setPending(false); state.reload();
      }
    }
  }

  return <Box as="section" aria-label="Penutupan kunjungan SATUSEHAT" mt="5" pt="4" borderTopWidth="1px">
    <Text as="h3" fontSize="md" fontWeight="600">Penutupan kunjungan · SATUSEHAT</Text>
    {state.loading && <Text role="status" fontSize="sm" mt="2">Memuat status penutupan…</Text>}
    {state.error && <Notice error>{state.error}</Notice>}
    {message && <Text role="status" fontSize="sm" mt="2">{message}</Text>}
    {data && <Box role="status" aria-live="polite" mt="2" fontSize="sm">
      <Text>{pending ? "Memproses permintaan…" : statuses[data.status] ?? "Status penutupan perlu diperiksa."}</Text>
      {data.result_code === "not_found" && <Text mt="1">Penutupan belum ditemukan pada Encounter di sandbox.</Text>}
      {data.mode === "sandbox" && <Text fontSize="xs" color="fg.muted" mt="1">Lingkungan uji SATUSEHAT</Text>}
      {!!data.blockers.length && <Box as="ul" ps="5" mt="2">{[...new Set(data.blockers)].map(code => <li key={code}>{blockers[code] ?? "Hubungi pengelola integrasi untuk meninjau prasyarat penutupan."}</li>)}</Box>}
      {data.partner_id && <Box mt="3"><Datum label="ID Encounter sandbox" value={data.partner_id} /></Box>}
      {data.completed_at && <Box mt="3"><Datum label="Waktu selesai klinis" value={timeLabel(data.completed_at)} /></Box>}
      {data.departed_at && <Box mt="3"><Datum label="Waktu pasien meninggalkan fasilitas" value={timeLabel(data.departed_at)} /></Box>}
      {data.partner_version && <Box mt="3"><Datum label="Versi Encounter" value={data.partner_version} /></Box>}
      {data.updated_at && <Text mt="2" fontSize="xs" color="fg.muted">Diperbarui {timeLabel(data.updated_at)}</Text>}
    </Box>}
    {data?.can_record_departure && <Box mt="4" maxW="440px"><form onSubmit={recordDeparture}>
      <TextField name="departed_at" label="Waktu pasien meninggalkan fasilitas" type="datetime-local" required
        hint="Gunakan waktu setempat pada perangkat dan catat waktu keluar yang benar-benar terjadi." />
      <Confirmation>Saya telah memastikan waktu aktual pasien meninggalkan fasilitas.</Confirmation>
      <Button type="submit" size="sm" variant="outline" disabled={pending}>Simpan waktu pasien keluar</Button>
    </form></Box>}
    {data?.departed_at && <Box mt="4">
      <HStack gap="2" flexWrap="wrap">
        {data.can_correct_departure && <Button size="sm" variant="outline" disabled={pending}
          onClick={() => { setCorrecting(!correcting); setMessage(""); }}>{correcting ? "Tutup koreksi" : "Koreksi waktu kepulangan"}</Button>}
        <Button size="sm" variant="ghost" disabled={pending} onClick={() => setShowHistory(!showHistory)}>
          {showHistory ? "Tutup riwayat kepulangan" : "Lihat riwayat kepulangan"}
        </Button>
      </HStack>
      {correcting && data.can_correct_departure && <Box mt="4" maxW="440px"><form onSubmit={correctDeparture}>
        <Text fontSize="sm" mb="3">Waktu yang tersimpan · {timeLabel(data.departed_at)}</Text>
        <TextField name="corrected_departed_at" label="Waktu kepulangan yang benar" type="datetime-local" required
          hint="Gunakan waktu setempat pada perangkat sesuai kejadian yang telah diperiksa." />
        <Box mt="4"><TextArea name="reason" label="Alasan koreksi" required minLength={10} maxLength={1000} /></Box>
        <Confirmation>Saya telah memeriksa identitas pasien dan waktu kepulangan yang benar.</Confirmation>
        <Button type="submit" size="sm" colorPalette="brand" disabled={pending}>Simpan koreksi waktu</Button>
      </form></Box>}
      {showHistory && <Box as="section" aria-label="Riwayat waktu kepulangan" mt="4">
        {history.loading && <Text role="status" fontSize="sm">Memuat riwayat kepulangan…</Text>}
        {history.error && <Notice error>{history.error}</Notice>}
        {(history.data?.items ?? []).map(item => <Box key={item.revision} borderTopWidth="1px" py="3" fontSize="sm">
          <Text fontWeight="600">Waktu pasien keluar · {timeLabel(item.departed_at)}</Text>
          <Text color="fg.muted" fontSize="xs">Dicatat {timeLabel(item.recorded_at)} · Petugas {item.recorded_by}</Text>
          {item.reason && <Text mt="1">{item.reason}</Text>}
        </Box>)}
        <Button size="sm" variant="ghost" disabled={history.loading} onClick={history.reload}>Muat ulang riwayat</Button>
      </Box>}
    </Box>}
    <HStack mt="3" gap="2" flexWrap="wrap">
      {canSend && <Button size="sm" variant="outline" disabled={pending} onClick={() => setReview(data.review_token)}>Tinjau penutupan</Button>}
      {canReconcile && <Button size="sm" variant="outline" disabled={pending} onClick={() => void execute("reconcile")}>Periksa penutupan di sandbox</Button>}
      <Button size="sm" variant="ghost" disabled={pending || state.loading} onClick={() => { setMessage(""); setReview(null); state.reload(); }}>Muat ulang status penutupan</Button>
    </HStack>
    <TransactionDialog open={!!review && !!canSend && review === data?.review_token} close={() => setReview(null)} title="Tinjau penutupan kunjungan">
      <Text fontSize="sm" mb="4">Cocokkan pasien, waktu keluar dari fasilitas, dan diagnosis yang telah terkonfirmasi sebelum mengirim penutupan.</Text>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="3">
        <Datum label="Pasien" value={context.patient.canonical.name} />
        <Datum label="Nomor rekam medis" value={context.patient.canonical.mrn} />
        <Datum label="Dokumen akhir" value={documentTitle} />
        <Datum label="ID Encounter sandbox" value={data?.partner_id} />
        <Datum label="Waktu selesai klinis" value={timeLabel(data?.completed_at)} />
        <Datum label="Waktu pasien meninggalkan fasilitas" value={timeLabel(data?.departed_at)} />
      </Grid>
      {(data?.diagnoses ?? []).map(item => <Box key={item.partner_id} mt="3">
        <Text fontSize="sm" fontWeight="600">{item.role === "primary" ? "Diagnosis utama" : "Diagnosis sekunder"} · {item.code}</Text>
        <Text fontSize="xs" overflowWrap="anywhere">ID Condition {item.partner_id}</Text>
      </Box>)}
      <HStack mt="5" gap="2" flexWrap="wrap">
        <Button size="sm" colorPalette="brand" disabled={pending} onClick={() => void execute("send")}>Kirim penutupan ke sandbox</Button>
        <Button size="sm" variant="outline" onClick={() => setReview(null)}>Batal</Button>
      </HStack>
    </TransactionDialog>
    {data?.departed_at && <DeparturePublication key={context.encounter.id + ":" + (data.departure_revision ?? 1)} context={context} onConfirmed={state.reload} />}
  </Box>;
}
