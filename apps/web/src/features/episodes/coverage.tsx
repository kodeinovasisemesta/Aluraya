"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Button, Grid, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { Confirmation, Datum, Details, Evidence, Feedback, FormButtons, fv, Panel, Select, useDetail, useMutation } from "@/features/billing/shared";
import { registrationRows } from "@/features/frontdesk/registration-data";
import { referenceOptions } from "./references";
import { episodeBase, localTime } from "./shared";
import { patientContext, type EpisodeCoverage, type EpisodeDetail, type Reference } from "./types";

type Contract = Reference & {
  guarantor_id: string; effective_from: string; effective_until?: string; superseded_from?: string;
};
const payerName = (ref?: EpisodeCoverage) => ref?.pricing_status === "self_pay"
  ? "Umum" : ref?.guarantor_name || ref?.guarantor_id || "Belum ditentukan";

export function coverageSelection(data: FormData, confirming = false) {
  const mode = fv(data, "coverage_mode") || "pending";
  const guarantor = fv(data, "guarantor_id"), contract = fv(data, "contract_id");
  if (confirming && mode === "pending") throw new Error("Pilih cara bayar pasien.");
  if (mode === "payer" && !guarantor) throw new Error("Pilih penjamin atau tunda penetapan cara bayar.");
  if (confirming && mode === "payer" && !contract) throw new Error("Pilih kontrak yang berlaku saat registrasi.");
  return {
    mode,
    ...(mode === "payer" ? { guarantor_id: guarantor, contract_id: contract } : {}),
    ...(!confirming ? { service_class_id: fv(data, "service_class_id") } : {})
  };
}

function PayerFields({ day, fixed, confirming }: { day: string; fixed?: EpisodeCoverage; confirming: boolean }) {
  const [payer, setPayer] = useState(fixed?.guarantor_id ?? "");
  const [data, setData] = useState<{ payers: Reference[]; contracts: Contract[] } | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController(), signal = controller.signal;
    Promise.all([
      registrationRows<Reference>(episodeBase + "/references?kind=guarantor", { signal }),
      registrationRows<Contract>(episodeBase + "/references?kind=contract", { signal })
    ]).then(([payers, contracts]) => {
      if (!signal.aborted) setData({ payers, contracts });
    }).catch(() => {
      if (!signal.aborted) setError("Referensi penjamin gagal dimuat. Periksa koneksi dan coba lagi.");
    });
    return () => controller.abort();
  }, []);
  const contracts = data?.contracts.filter(c => c.guarantor_id === payer &&
    c.effective_from <= day && (!c.effective_until || c.effective_until >= day) &&
    (!c.superseded_from || c.superseded_from > day)) ?? [];
  return <>
    {fixed?.guarantor_id
      ? <input type="hidden" name="guarantor_id" value={fixed.guarantor_id} />
      : <Select name="guarantor_id" label="Penjamin" options={referenceOptions(data?.payers ?? [])}
          value={payer} onChange={setPayer} disabled={!data} />}
    <Select key={day + payer} name="contract_id" label="Kontrak pada tanggal registrasi"
      empty={confirming ? "Pilih kontrak…" : "Lengkapi nanti"} required={confirming}
      options={referenceOptions(contracts)} disabled={!payer || !data} />
    {error ? <Feedback error={error} /> : !data ? <Text role="status">Memuat penjamin…</Text> :
      payer && !contracts.length && <Text fontSize="sm">Belum ada kontrak yang berlaku pada tanggal ini.</Text>}
  </>;
}

export function CoverageFields({ day, origin, confirmation }: {
  day: string; origin?: EpisodeDetail; confirmation?: EpisodeDetail;
}) {
  const fixed = confirmation?.coverage?.guarantor_id ? confirmation.coverage : undefined;
  const [mode, setMode] = useState(fixed ? "payer" : origin ? "inherit" : "");
  const classes = useDetail<{ items: Reference[] }>("master/organization/service-classes?limit=100", 0,
    useSession().permissions.includes("master.read") && !confirmation);
  return <>
    <Grid templateColumns={{ base: "1fr", md: "repeat(2,minmax(0,1fr))" }} gap="4" my="4">
      {fixed ? <input type="hidden" name="coverage_mode" value="payer" /> :
        <Select label="Cara bayar" name="coverage_mode" value={mode} onChange={setMode}
          empty={confirmation ? "Pilih cara bayar…" : "Lengkapi setelah registrasi"} required={!!confirmation} options={[
            ...(origin ? [{ value: "inherit", label: "Ikuti IGD · " + payerName(origin.coverage) }] : []),
            { value: "self_pay", label: "Umum" }, { value: "payer", label: "BPJS, asuransi atau perusahaan" }
          ]} />}
      {!confirmation && <Select name="service_class_id" label="Kelas awal (opsional)" required={false}
        empty="Belum ditentukan" options={referenceOptions(classes.data?.items ?? [])} />}
      {mode === "payer" && <PayerFields day={day} fixed={fixed} confirming={!!confirmation} />}
    </Grid>
    {classes.error && <Text fontSize="sm">Kelas awal belum dapat dimuat. Registrasi dapat dilanjutkan.</Text>}
    <Text fontSize="xs" color="fg.muted" mb="4">
      {!confirmation && "Pelayanan dapat dimulai sebelum cara bayar lengkap. Penempatan dan transfer menentukan kelas berikutnya. "}
      Penjamin dan kontrak menjadi acuan tarif internal. Verifikasi kepesertaan dilakukan terpisah.
    </Text>
  </>;
}

export function EpisodeCoveragePanel({ detail, changed }: { detail: EpisodeDetail; changed: () => void }) {
  const [editing, setEditing] = useState(false);
  const command = useMutation(changed, true), canWrite = useSession().permissions.includes("episodes.write");
  const ref = detail.coverage;
  if (!ref) return null;
  const pending = ref.pricing_status === "not_selected" || ref.pricing_status === "pending_contract";
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      await command.run(episodeBase + "/" + detail.item.id + "/coverage", {
        ...patientContext(detail), coverage: coverageSelection(data, true),
        reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref")
      }, "Cara bayar sudah ditetapkan.");
    } catch (error) {
      command.setError(error instanceof Error ? error.message : "Periksa pilihan cara bayar.");
    }
  }
  return <Panel title="Penjamin dan kelas pelayanan">
    <Details>
      <Datum label="Cara bayar" value={payerName(ref)} />
      <Datum label="Kontrak" value={ref.contract_name ?? ref.contract_id ?? (pending ? "Menunggu konfirmasi" : "—")} />
      <Datum label="Kelas saat registrasi" value={ref.service_class_name || ref.service_class_id || "—"} />
      <Datum label="Kelas terakhir" value={detail.item.service_class_name || detail.item.service_class_id || "—"} />
    </Details>
    {pending && detail.item.status !== "cancelled" && <>
      <Text fontSize="sm" my="3">Pencatatan biaya tindakan menunggu penetapan cara bayar oleh petugas admisi.</Text>
      <Feedback error={command.error} message={command.message} />
      {canWrite && (editing ? <form onSubmit={save}>
        <fieldset disabled={command.busy}>
          <CoverageFields day={localTime(detail.item.registered_at).slice(0, 10)} confirmation={detail} />
          <Evidence />
          <Confirmation>Saya telah memeriksa identitas pasien dan bukti cara bayar. Penetapan ini hanya dapat dilakukan sekali.</Confirmation>
          <FormButtons busy={command.busy} label="Tetapkan cara bayar" cancel={() => { command.clear(); setEditing(false); }} />
        </fieldset>
      </form> : <Button size="sm" variant="outline" onClick={() => setEditing(true)}>Lengkapi cara bayar</Button>)}
    </>}
  </Panel>;
}
