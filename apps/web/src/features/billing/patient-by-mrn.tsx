"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import { PatientSummary } from "./patient";
import { Feedback, TextField } from "./shared";
import type { Patient } from "./types";

export type BillingPatientMatch = { patient: Patient; matched_alias: boolean };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

/** Exact RM lookup only; the identifier is sent in the request body. */
export function BillingPatientByMRN({ mode, match, onChange }: {
  mode: "invoice" | "cashier";
  match: BillingPatientMatch | null;
  onChange: (match: BillingPatientMatch | null, active: boolean) => void;
}) {
  const session = useSession();
  const [mrn, setMRN] = useState("");
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  const request = useRef<AbortController | null>(null), sequence = useRef(0);
  useEffect(() => () => { sequence.current++; request.current?.abort(); }, []);

  function change(value: string) {
    request.current?.abort(); sequence.current++;
    setBusy(false); setError(""); setMRN(value);
    onChange(null, !!value.trim());
  }
  function clear() {
    request.current?.abort(); sequence.current++;
    setBusy(false); setError(""); setMRN(""); onChange(null, false);
  }
  async function lookup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = mrn.trim();
    if (value.length < 2 || value.length > 80) {
      setError("Isi nomor RM lengkap, 2–80 karakter."); onChange(null, true); return;
    }
    request.current?.abort();
    const controller = new AbortController(), current = ++sequence.current;
    request.current = controller; setBusy(true); setError(""); onChange(null, true);
    try {
      const path = mode === "invoice" ? "invoice-patient-lookup" : "cashier-patient-lookup";
      const result = await apiRequest<{ item: BillingPatientMatch }>(`revenue/billing/${path}`, {
        method: "POST", signal: controller.signal, body: JSON.stringify({ mrn: value }),
      }, session.csrf_token);
      if (controller.signal.aborted || current !== sequence.current) return;
      const item = result.item, patient = item?.patient;
      if (!patient || !uuid.test(patient.id) || !patient.name || !patient.mrn || !Number.isSafeInteger(patient.version) || patient.version < 1 || typeof item.matched_alias !== "boolean") {
        throw new Error("Identitas belum lengkap. Muat ulang dan cari kembali.");
      }
      onChange(item, true);
    } catch (problem) {
      if (!controller.signal.aborted && current === sequence.current) {
        setError(problem instanceof ApiError && problem.status === 404 ? "Nomor RM tidak ditemukan pada fasilitas ini." : problem instanceof Error ? problem.message : "Pencarian pasien belum berhasil.");
        onChange(null, true);
      }
    } finally {
      if (!controller.signal.aborted && current === sequence.current) setBusy(false);
    }
  }

  return <Box bg="#F3F5F7" p="4" borderRadius="lg" mt="4" mb="4">
    <form onSubmit={lookup} data-navigation-safe>
      <HStack align="end" gap="3" flexWrap="wrap">
        <TextField name="billing_patient_mrn" label="Nomor RM pasien" value={mrn} onChange={change} maxLength={80} required />
        <Button type="submit" size="sm" variant="outline" loading={busy} disabled={mrn.trim().length < 2}>Cari nomor RM</Button>
        <Button type="button" size="sm" variant="ghost" onClick={clear}>Lihat semua</Button>
      </HStack>
    </form>
    <Feedback error={error} />
    {match && <Box mt="3"><PatientSummary patient={match.patient} />
      {match.matched_alias && <Text fontSize="sm">Nomor RM yang dicari terhubung ke identitas kanonis ini. Cocokkan kembali identitas pasien.</Text>}
      <Text fontSize="xs" color="fg.muted" mt="2">Identitas dapat berubah; cocokkan identitas terkini saat membuka sumber atau invoice.</Text>
    </Box>}
  </Box>;
}
