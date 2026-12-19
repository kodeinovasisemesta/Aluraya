"use client";

import { useSession } from "@/components/platform/shell";
import { revenueReferenceAccess } from "./reference-access";
import { useState } from "react";
import { Field, Grid, Input, NativeSelect } from "@chakra-ui/react";
import { serviceOptions } from "./references";
import type { Reference, ServiceKind } from "./types";

export const serviceLabels: Record<ServiceKind, string> = { procedure: "Tindakan", examination: "Pemeriksaan", drug: "Obat", room: "Kamar", support: "Layanan pendukung", consumable: "BHP / alkes (kode barang Supply)" };

export function ServiceFields({ services, initialKind = "procedure", initialCode = "", prefix = "", locked = false }: { services: Reference[]; initialKind?: ServiceKind; initialCode?: string; prefix?: string; locked?: boolean }) {
  const [kind, setKind] = useState<ServiceKind>(initialKind), [code, setCode] = useState(initialCode);
  const access = revenueReferenceAccess(useSession().permissions);
  const options = serviceOptions(services.filter(row => row.kind === (kind === "support" ? "procedure" : kind)));
  return <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4"><Field.Root required><Field.Label>Jenis layanan</Field.Label><NativeSelect.Root disabled={locked}><NativeSelect.Field name={`${prefix}service_kind`} value={kind} onChange={event => { setKind(event.target.value as ServiceKind); setCode(""); }}>{Object.entries(serviceLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root><Field.Root required><Field.Label>Kode layanan</Field.Label><Input name={`${prefix}service_code`} value={code} readOnly={locked} onChange={event => setCode(event.target.value)} required maxLength={64} autoComplete="off" /><Field.HelperText>{kind === "support" ? "Layanan pendukung memakai katalog tindakan yang disahkan." : "Kode diverifikasi terhadap master pemilik layanan."}</Field.HelperText></Field.Root>
    {access.service(kind) && <Field.Root gridColumn={{ md: "1 / -1" }}><Field.Label>Pilih dari master yang dimuat</Field.Label><NativeSelect.Root disabled={locked}><NativeSelect.Field value={options.some(option => option.value === code) ? code : ""} onChange={event => { if (event.target.value) setCode(event.target.value); }}><option value="">Pilih referensi…</option>{options.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>}
  </Grid>;
}
