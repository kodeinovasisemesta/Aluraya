"use client";

import { useEffect, useRef, useState } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { timeLabel } from "@/features/frontdesk/shared";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import type { Patient } from "./types";

const statusLabels = {
  unchecked: "Belum diperiksa.",
  no_nik: "NIK belum tercatat di MPI.",
  multiple_nik: "Terdapat beberapa NIK aktif. Periksa kembali identitas di MPI.",
  merged: "Identitas ini sudah digabung. Buka pasien kanonis di MPI.",
  stale: "Identitas MPI berubah sejak pemeriksaan terakhir. Cocokkan kembali identitas pasien.",
  matched: "IHS ditemukan di sandbox.",
  not_found: "IHS untuk NIK ini belum ditemukan di sandbox.",
  needs_review: "Hasil belum dapat dipastikan. Petugas MPI perlu meninjau identitas pasien.",
  unavailable: "Pencarian sandbox belum berhasil. Coba lagi nanti.",
  in_progress: "Pemeriksaan sedang berlangsung. Muat ulang status untuk melihat hasilnya.",
  sandbox_only: "Pencarian sandbox tersedia untuk NIK uji dari daftar resmi Kemenkes.",
};

type IHSState = {
  mode: "disabled" | "sandbox"; status: keyof typeof statusLabels;
  patient_version: number; revision: number; ihs_id?: string; checked_at?: string; can_lookup: boolean;
};
type Props = { patient: Pick<Patient, "id" | "version">; atDesk?: boolean };

function IdentityLookup({ patient, atDesk }: Props) {
  const { csrf_token, permissions } = useSession();
  const endpoint = `mpi/patients/${patient.id}/ihs`;
  const { data, error, loading, reload } = useDeskRead<IHSState>(endpoint);
  const request = useRef<AbortController | null>(null);
  const [checking, setChecking] = useState(false);
  const [message, setMessage] = useState("");
  useEffect(() => () => request.current?.abort(), []);

  const current = data?.patient_version === patient.version;
  const canCheck = data?.mode === "sandbox" && data.can_lookup && current && permissions.includes("mpi.write");

  async function lookup() {
    if (!canCheck || !data || request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setChecking(true);
    setMessage("");
    try {
      await apiRequest<IHSState>(endpoint, {
        method: "POST", signal: controller.signal,
        body: JSON.stringify({ patient_version: patient.version, revision: data.revision }),
      }, csrf_token);
    } catch (cause) {
      if (controller.signal.aborted) return;
      if (cause instanceof ApiError && cause.status === 409) {
        setMessage("Data berubah saat diproses. Periksa status terbaru di bawah.");
      } else if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
        setMessage("Periksa akses dan sesi Anda sebelum melakukan pencarian.");
      } else {
        setMessage("Respons pemeriksaan belum diterima. Periksa status terakhir sebelum mencoba lagi.");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setChecking(false);
        // A request can commit after the browser loses its response.
        reload();
      }
    }
  }

  let status = "Memuat status IHS…";
  if (checking) status = "Mencari IHS di sandbox…";
  else if (error) status = "Status IHS belum dapat dimuat.";
  else if (data && !current) status = "Identitas MPI sudah berubah. Buka kembali identitas pasien sebelum memeriksa IHS.";
  else if (data) status = statusLabels[data.status] ?? "Status pemeriksaan belum dikenali.";

  return <Box as="section" aria-label="Pencocokan IHS SATUSEHAT" borderWidth="1px" borderRadius="lg" p="4" mb="4">
    <HStack flexWrap="wrap" gap="2" alignItems="center">
      <Text as="h2" fontSize="sm" fontWeight="600">IHS pasien · SATUSEHAT</Text>
      {data && <Text as="span" fontSize="xs" px="2" py="1" borderRadius="sm" bg="bg.muted">
        {data.mode === "disabled" ? "Sandbox nonaktif" : "Sandbox · lingkungan uji"}
      </Text>}
    </HStack>
    <Box role="status" aria-live="polite" mt="2" fontSize="sm" overflowWrap="anywhere">
      {message && <Text mb="1">{message}</Text>}
      <Text>{status}</Text>
      {!checking && current && data?.status === "matched" && data.ihs_id &&
        <Text mt="1">Nomor IHS sandbox <strong>{data.ihs_id}</strong></Text>}
      {!checking && current && data?.checked_at && <Text fontSize="xs" color="fg.muted" mt="1">
        Pemeriksaan terakhir {timeLabel(data.checked_at)}
      </Text>}
    </Box>
    {atDesk && <Text fontSize="xs" color="fg.muted" mt="2">Pendaftaran dan antrean lokal dapat dilanjutkan.</Text>}
    <HStack flexWrap="wrap" gap="2" mt="2">
      {canCheck && <Button type="button" size="xs" variant="outline" colorPalette="brand"
        disabled={checking} loading={checking} onClick={lookup}>Cari IHS di sandbox</Button>}
      <Button type="button" size="xs" variant="ghost" disabled={loading || checking}
        onClick={() => { setMessage(""); reload(); }}>Muat ulang status IHS</Button>
    </HStack>
  </Box>;
}

export function IHSPatientPanel(props: Props) {
  const session = useSession();
  if (!session.permissions.includes("mpi.read") || session.mfa_setup_required) return null;
  return <IdentityLookup key={`${props.patient.id}:${props.patient.version}`} {...props} />;
}
