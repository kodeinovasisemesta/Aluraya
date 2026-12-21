"use client";

import { useState } from "react";
import { letterheadFields } from "@/components/print/print-rules";
import Link from "next/link";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { usePathname } from "next/navigation";
import { PageIntro, useSession } from "@/components/platform/shell";
import { Workbench, useReferences, choices, mapping, type Definition, type FormField } from "./workbench";
import { serviceSettingLabels } from "@/lib/service-settings";

export function MasterNav() {
  const path = usePathname();
  return (
    <HStack mb="7" gap="2" flexWrap="wrap">
      {[
        ["/masters/organization", "Organisasi & lokasi"],
        ["/masters/catalogs", "Katalog klinis"],
        ["/masters/formulary", "Formularium"]
      ].map(([href, label]) => (
        <Button key={href} asChild size="sm" colorPalette="brand" variant={path === href ? "solid" : "outline"}>
          <Link href={href}>{label}</Link>
        </Button>
      ))}
    </HStack>
  );
}

const reviewTransitions = (prefix: string) => [
  { action: "submit", label: "Ajukan review", states: ["draft"], permission: `${prefix}.write` },
  { action: "approve", label: "Setujui & aktifkan", states: ["review"], permission: `${prefix}.review` },
  { action: "revise", label: "Buat revisi", states: ["active"], permission: `${prefix}.write` }
];

export function OrganizationPanel() {
  const session = useSession();
  const [kind, setKind] = useState("facilities");
  const refs = useReferences({
    facilities: "master/organization/facilities?limit=100",
    units: "master/organization/units?limit=100",
    rooms: "master/organization/rooms?limit=100"
  });
  const names: Record<string, string> = {
    facilities: "Fasilitas",
    units: "Unit / poli",
    rooms: "Ruang",
    beds: "Bed",
    warehouses: "Lokasi gudang",
    "service-classes": "Kelas layanan"
  };
  const fields: FormField[] = [
    { name: "code", label: "Kode", required: true, immutable: true },
    { name: "name", label: "Nama", required: true },
    {
      name: "attributes",
      label: "Atribut (JSON)",
      type: "json",
      defaultValue: "{}",
      hint: "Contoh konfigurasi lokasi atau zona waktu. Tidak menyimpan data pasien."
    }
  ];
  if (kind === "facilities")
    fields.splice(
      2,
      0,
      ...letterheadFields.map(f => ({
        name: f.name,
        label: f.label,
        hint: `Tampil di kop setiap dokumen cetak. Maksimal ${f.max} karakter.`
      }))
    );
  if (kind === "units")
    fields.splice(2, 0, {
      name: "attributes.service_setting",
      label: "Jenis layanan",
      type: "select",
      options: Object.entries(serviceSettingLabels).map(([value, label]) => ({ value, label })),
      hint: "Menentukan pasien layanan apa yang ditangani di unit ini. ICU/HCU termasuk rawat inap."
    });
  if (kind === "units")
    fields.unshift({
      name: "id",
      label: "Adopsi ID unit akun (opsional)",
      immutable: true,
      hint: `Untuk unit awal, gunakan ${session.user.unit_id}. Kosongkan untuk membuat unit tambahan.`
    });
  if (["units", "rooms", "beds", "warehouses", "service-classes"].includes(kind)) {
    const facilityParent = kind === "units" || kind === "service-classes";
    const parents =
      kind === "warehouses"
        ? [...(refs.facilities ?? []), ...(refs.units ?? [])]
        : refs[kind === "beds" ? "rooms" : facilityParent ? "facilities" : "units"];
    fields.splice(kind === "units" ? 3 : 2, 0, {
      name: "parent_id",
      label:
        kind === "beds"
          ? "Ruang induk"
          : facilityParent
            ? "Fasilitas induk"
            : kind === "warehouses"
              ? "Fasilitas / unit induk"
              : "Unit induk",
      type: "select",
      options: choices(parents?.filter(r => r.active !== false)),
      required: true,
      immutable: true,
      defaultValue: facilityParent ? session.user.facility_id : undefined
    });
  }
  const definition: Definition = {
    title: names[kind],
    description:
      "Kode unik pada fasilitas, lokasi induk yang sesuai dan penonaktifan terkontrol. Data yang sudah digunakan dipertahankan beserta historinya.",
    endpoint: `master/organization/${kind}`,
    fields,
    columns: [
      { key: "code", label: "Kode" },
      { key: "name", label: "Nama" },
      ...(kind === "units"
        ? [{ key: "attributes.service_setting", label: "Jenis layanan", references: serviceSettingLabels }]
        : []),
      {
        key: "parent_id",
        label: "Induk",
        references: mapping([...(refs.facilities ?? []), ...(refs.units ?? []), ...(refs.rooms ?? [])])
      }
    ],
    disable: true,
    readPermission: "master.read",
    writePermission: "master.write"
  };
  return (
    <>
      <PageIntro
        eyebrow="CORE / MASTER DATA"
        title="Susun fondasi layanan."
        description="Daftarkan profil fasilitas, unit dan lokasi sebelum membuat penugasan staf atau data layanan. Identitas fasilitas mengikuti scope akun Anda."
      />
      <MasterNav />
      <HStack mb="6" flexWrap="wrap">
        {Object.entries(names).map(([value, label]) => (
          <Button
            key={value}
            size="xs"
            variant={kind === value ? "subtle" : "ghost"}
            colorPalette="brand"
            onClick={() => setKind(value)}
          >
            {label}
          </Button>
        ))}
      </HStack>
      <Workbench key={kind} definition={definition} />
      <Text mt="6" fontSize="11px" color="fg.muted">
        Muat ulang halaman setelah menambah induk baru agar pilihan unit/ruang pada formulir ikut diperbarui.
      </Text>
    </>
  );
}

const codedFields: FormField[] = [
  { name: "code", label: "Kode", required: true, lockOnEdit: true },
  { name: "name", label: "Nama", required: true },
  { name: "code_system", label: "Code system / sumber", required: true },
  { name: "code_version", label: "Versi sumber", required: true },
  { name: "effective_from", label: "Berlaku mulai", type: "date", required: true },
  { name: "effective_to", label: "Berlaku sampai (opsional)", type: "date" },
  {
    name: "mapping",
    label: "Mapping eksternal (JSON)",
    type: "json",
    defaultValue: "{}",
    hint: 'Untuk tindakan: isi "consent_required": false bila cukup persetujuan umum saat masuk; true atau dikosongkan = wajib persetujuan khusus.'
  }
];

export function CatalogPanel() {
  const [kind, setKind] = useState("diagnosis");
  const labels: Record<string, string> = {
    diagnosis: "Diagnosis",
    procedure: "Tindakan",
    examination: "Pemeriksaan",
    unit: "Satuan",
    complaint: "Keluhan"
  };
  const definition: Definition = {
    title: labels[kind],
    description:
      "Reviewer harus berbeda dari pembuat dan editor draft. Entri aktif dikoreksi lewat revisi baru; transaksi berikutnya dapat merujuk versi yang tepat.",
    endpoint: `master/catalogs?kind=${kind}`,
    fields: [
      {
        name: "kind",
        label: "Jenis",
        type: "select",
        options: [{ value: kind, label: labels[kind] }],
        defaultValue: kind,
        required: true,
        lockOnEdit: true
      },
      ...codedFields
    ],
    columns: [
      { key: "code", label: "Kode" },
      { key: "name", label: "Nama" },
      { key: "code_system", label: "Sumber" },
      ...(kind === "procedure"
        ? [
            {
              key: "mapping.consent_required",
              label: "Persetujuan khusus",
              references: { Aktif: "Wajib", Nonaktif: "Cukup persetujuan umum", "—": "Wajib (bawaan)" }
            }
          ]
        : []),
      { key: "revision", label: "Revisi" }
    ],
    transitions: reviewTransitions("catalog"),
    readPermission: "catalog.read",
    writePermission: "catalog.write"
  };
  return (
    <>
      <PageIntro
        eyebrow="CORE / KATALOG"
        title="Referensi klinis yang terlacak."
        description="Kelola kode dan versi dari sumber yang diverifikasi pemilik proses RS. Data contoh bukan pengganti katalog resmi atau persetujuan klinis."
      />
      <MasterNav />
      <HStack mb="6" flexWrap="wrap">
        {Object.entries(labels).map(([value, label]) => (
          <Button
            key={value}
            size="sm"
            colorPalette="brand"
            variant={kind === value ? "subtle" : "ghost"}
            onClick={() => setKind(value)}
          >
            {label}
          </Button>
        ))}
      </HStack>
      <Workbench key={kind} definition={definition} />
    </>
  );
}

export function FormularyPanel() {
  const definition: Definition = {
    title: "Daftar formularium",
    description:
      "Master obat klinis dimiliki Pharmacy, terhubung stok Supply dan pelayanan farmasi. Klasifikasi pengawasan serta revisi membutuhkan reviewer berbeda.",
    endpoint: "pharmacy/formulary",
    fields: [
      ...codedFields,
      {
        name: "control_class",
        label: "Klasifikasi pengawasan",
        type: "select",
        required: true,
        defaultValue: "regular",
        options: [
          { value: "regular", label: "Reguler" },
          { value: "narcotic", label: "Narkotika" },
          { value: "psychotropic", label: "Psikotropika" },
          { value: "high_alert", label: "High alert" }
        ]
      },
      { name: "dosage_form", label: "Sediaan", required: true },
      { name: "strength", label: "Kekuatan / komposisi", required: true },
      { name: "base_unit", label: "Satuan dasar", required: true },
      { name: "dispense_unit", label: "Satuan penyerahan", required: true },
      {
        name: "conversion_factor",
        label: "Faktor konversi ke satuan dasar",
        required: true,
        defaultValue: "1",
        hint: "Nilai desimal positif sebagai teks; contoh data uji: 1 atau 10."
      }
    ],
    columns: [
      { key: "code", label: "Kode" },
      { key: "name", label: "Nama" },
      { key: "dosage_form", label: "Sediaan" },
      { key: "strength", label: "Kekuatan" },
      { key: "control_class", label: "Pengawasan" },
      { key: "revision", label: "Revisi" }
    ],
    transitions: reviewTransitions("pharmacy"),
    readPermission: "pharmacy.read",
    writePermission: "pharmacy.write"
  };
  return (
    <Box>
      <PageIntro
        eyebrow="PHARMACY / MASTER OBAT"
        title="Formularium, dalam satu referensi."
        description="Susun sediaan, kekuatan, satuan, mapping dan masa berlaku sebelum alur e-resep dan farmasi dikembangkan."
      />
      <MasterNav />
      <Workbench definition={definition} />
    </Box>
  );
}
