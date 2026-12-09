"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Button, Field, Grid, HStack, Input, NativeSelect, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import type { MasterRow, Reference } from "@/features/revenue/types";
import { registrationRows } from "./registration-data";
import { errorMessage, Panel, type Option } from "./shared";
import type { Referral, Verification } from "./types";

export const payerLabels = {
  self_pay: "Umum", insurance: "Asuransi", corporate: "Perusahaan", bpjs: "BPJS"
};
type PayerKind = keyof typeof payerLabels;
export type CoverageForm = {
  kind: PayerKind;
  guarantorID: string; guarantorName: string;
  contractID: string; contractName: string;
  classID: string; className: string;
  referral: Referral;
  verification: Verification;
};
export const emptyCoverage: CoverageForm = {
  kind: "self_pay", guarantorID: "", guarantorName: "", contractID: "", contractName: "",
  classID: "", className: "", referral: { kind: "self", reference: "", source: "" },
  verification: { status: "pending", source: "Loket rawat jalan", reference: "", reason: "" }
};

function Dropdown({ label, name, value, options, change, empty, required }: {
  label: string; name: string; value: string; options: Option[]; change: (value: string) => void;
  empty?: string; required?: boolean;
}) {
  return <Field.Root required={required}>
    <Field.Label htmlFor={"reg-" + name}>{label}</Field.Label>
    <NativeSelect.Root>
      <NativeSelect.Field id={"reg-" + name} name={name} value={value} onChange={event => change(event.target.value)}>
        {empty && <option value="">{empty}</option>}
        {options.map(row => <option key={row.value} value={row.value}>{row.label}</option>)}
      </NativeSelect.Field>
      <NativeSelect.Indicator />
    </NativeSelect.Root>
  </Field.Root>;
}

function Entry({ label, name, value, change, min = 0, max = 200 }: {
  label: string; name: string; value: string; change: (value: string) => void; min?: number; max?: number;
}) {
  return <Field.Root required={min > 0}>
    <Field.Label htmlFor={"reg-" + name}>{label}</Field.Label>
    <Input id={"reg-" + name} name={name} value={value} onChange={e => change(e.target.value)} required={min > 0}
      minLength={min || undefined} maxLength={max} autoComplete="off" />
  </Field.Root>;
}

export const verificationLabels = {
  pending: "Menunggu pemeriksaan", manual: "Bukti ditinjau manual",
  failed: "Perlu tindak lanjut", override: "Override administratif"
};
export const referralLabels = { self: "Datang sendiri", internal: "Rujukan internal", external: "Rujukan eksternal" };
const options = (labels: Record<string, string>): Option[] => Object.entries(labels).map(([value, label]) => ({ value, label }));
const referenceOptions = (rows: Reference[]) => rows.map(row => ({ value: row.id, label: row.name + " · " + row.code }));

export function RegistrationCoverage({ value, change, date, next, back }: {
  value: CoverageForm; change: (value: CoverageForm) => void; date: string; next: () => void; back: () => void;
}) {
  const session = useSession();
  const canReadPayers = session.permissions.includes("revenue.read");
  const canReadClasses = session.permissions.includes("master.read");
  const needsPayer = value.kind !== "self_pay";
  const [payers, setPayers] = useState<MasterRow[] | null>(null);
  const [contracts, setContracts] = useState<MasterRow[]>([]);
  const [classes, setClasses] = useState<Reference[]>([]);
  const [payerError, setPayerError] = useState("");
  const [classError, setClassError] = useState("");
  const [revision, setRevision] = useState(0);
  const [validation, setValidation] = useState("");

  useEffect(() => {
    if (!canReadClasses) return;
    const controller = new AbortController();
    registrationRows<Reference>("master/organization/service-classes", { signal: controller.signal })
      .then(rows => { if (!controller.signal.aborted) { setClasses(rows.filter(row => row.active)); setClassError(""); } })
      .catch(error => { if (!controller.signal.aborted) setClassError(errorMessage(error)); });
    return () => controller.abort();
  }, [canReadClasses, revision]);
  useEffect(() => {
    if (!needsPayer || !canReadPayers) return;
    const controller = new AbortController();
    Promise.all([
      registrationRows<MasterRow>("revenue/guarantors", { signal: controller.signal }),
      registrationRows<MasterRow>("revenue/contracts", { signal: controller.signal })
    ]).then(([guarantors, versions]) => {
      if (!controller.signal.aborted) { setPayers(guarantors); setContracts(versions); setPayerError(""); }
    }).catch(error => { if (!controller.signal.aborted) setPayerError(errorMessage(error)); });
    return () => controller.abort();
  }, [canReadPayers, needsPayer, revision]);

  const availablePayers = (payers ?? []).filter(row => row.active && row.kind === value.kind);
  const availableContracts = contracts.filter(row => row.guarantor_id === value.guarantorID &&
    (row.status === "active" || row.status === "retired") && !!row.effective_from && row.effective_from.slice(0, 10) <= date &&
    (!row.effective_until || row.effective_until.slice(0, 10) >= date) &&
    (!row.superseded_from || date < row.superseded_from.slice(0, 10)));
  function edit(patch: Partial<CoverageForm>) { change({ ...value, ...patch }); setValidation(""); }
  function verify(patch: Partial<Verification>) { edit({ verification: { ...value.verification, ...patch } }); }
  function submit(event: FormEvent) {
    event.preventDefault();
    if (needsPayer && (!availablePayers.some(row => row.id === value.guarantorID) ||
      (value.contractID && !availableContracts.some(row => row.id === value.contractID)))) {
      setValidation("Pilih penjamin aktif dan periksa kembali kontraknya."); return;
    }
    if (value.classID && !classes.some(row => row.id === value.classID)) {
      setValidation("Pilih kembali kelas layanan yang tersedia."); return;
    }
    if (value.referral.kind !== "self" && (value.referral.source.trim().length < 3 || value.referral.reference.trim().length < 3)) {
      setValidation("Isi sumber dan referensi rujukan masing-masing minimal 3 karakter."); return;
    }
    if (needsPayer && value.verification.status !== "pending" && (value.verification.source.trim().length < 3 ||
        (value.verification.status === "manual" ? value.verification.reference.trim().length < 3 : value.verification.reason.trim().length < 10))) {
      setValidation("Lengkapi sumber pemeriksaan dan referensi bukti atau alasan tindak lanjut."); return;
    }
    next();
  }

  return <Panel title="Penjamin dan rujukan">
    <form onSubmit={submit}>
      <Grid gap="4" templateColumns={{ base: "1fr", md: "repeat(2, minmax(0, 1fr))" }}>
        <Dropdown label="Jenis penjamin" name="payer_kind" value={value.kind} options={options(payerLabels)} change={kind =>
          edit({ kind: kind as PayerKind, guarantorID: "", guarantorName: "", contractID: "", contractName: "", verification: { ...emptyCoverage.verification } })} />
        {canReadClasses && <Dropdown label="Kelas layanan" name="service_class_id" empty="Tidak ditentukan" value={value.classID}
          options={referenceOptions(classes)} change={id => edit({ classID: id, className: classes.find(row => row.id === id)?.name ?? "" })} />}
        {needsPayer && <>
          <Dropdown label="Penjamin" name="guarantor_id" required empty="Pilih penjamin aktif" value={value.guarantorID}
            options={referenceOptions(availablePayers)} change={id => edit({ guarantorID: id, guarantorName: availablePayers.find(row => row.id === id)?.name ?? "", contractID: "", contractName: "" })} />
          <Dropdown label="Kontrak penjamin" name="contract_id" empty="Tanpa kontrak / perlu tindak lanjut" value={value.contractID}
            options={referenceOptions(availableContracts)} change={id => edit({ contractID: id, contractName: availableContracts.find(row => row.id === id)?.name ?? "" })} />
          <Dropdown label="Status pemeriksaan administratif" name="verification_status" value={value.verification.status}
            options={options(verificationLabels)} change={status => verify({ status: status as Verification["status"], reason: ["failed", "override"].includes(status) ? value.verification.reason : "" })} />
          <Entry label="Sumber pemeriksaan" name="verification_source" value={value.verification.source} change={source => verify({ source })} min={value.verification.status === "pending" ? 0 : 3} />
          <Entry label={value.kind === "bpjs" ? "Referensi bukti / SEP manual" : "Referensi bukti jaminan"} name="verification_reference"
            value={value.verification.reference} change={reference => verify({ reference })} min={value.verification.status === "manual" ? 3 : 0} />
          {["override", "failed"].includes(value.verification.status) && <Entry label="Alasan dan tindak lanjut" name="verification_reason" min={10} max={1000}
            value={value.verification.reason} change={reason => verify({ reason })} />}
        </>}
        <Dropdown label="Jenis rujukan" name="referral_kind" value={value.referral.kind} options={options(referralLabels)}
          change={kind => edit({ referral: { kind: kind as Referral["kind"], reference: "", source: "" } })} />
        {value.referral.kind !== "self" && <>
          <Entry label="Asal rujukan" name="referral_source" min={3} value={value.referral.source} change={source => edit({ referral: { ...value.referral, source } })} />
          <Entry label="Referensi surat rujukan / kontrol" name="referral_reference" min={3} value={value.referral.reference} change={reference => edit({ referral: { ...value.referral, reference } })} />
        </>}
      </Grid>
      {needsPayer && <Text mt="4" color="fg.muted" fontSize="sm">Pemeriksaan penjamin dicatat di RS. {value.kind === "bpjs" ? "VClaim dan Antrean JKN belum terhubung." : "Bukti jaminan diperiksa oleh petugas."}</Text>}
      {needsPayer && canReadPayers && !payerError && (!payers
        ? <Text role="status" mt="3" fontSize="sm">Memuat penjamin dan kontrak…</Text>
        : !availablePayers.length && <Notice>Belum ada penjamin aktif untuk jenis {payerLabels[value.kind]}.</Notice>)}
      {needsPayer && !canReadPayers && <Notice error>Izin membaca master penjamin diperlukan untuk jalur ini.</Notice>}
      {(classError || needsPayer && payerError) && <Notice error>{classError || payerError} <Button type="button" size="xs" variant="outline" onClick={() => setRevision(v => v + 1)}>Muat ulang referensi</Button></Notice>}
      {validation && <Notice error>{validation}</Notice>}
      <HStack gap="3" mt="6" flexWrap="wrap">
        <Button type="button" variant="outline" onClick={back}>Kembali ke layanan</Button>
        <Button type="submit" colorPalette="brand">Periksa pendaftaran</Button>
      </HStack>
    </form>
  </Panel>;
}
