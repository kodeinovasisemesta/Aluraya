"use client";

import { useState } from "react";
import { Button, HStack } from "@chakra-ui/react";
import { PageIntro, useSession } from "@/components/platform/shell";
import { choices, mapping, useReferences, Workbench, type Definition } from "./workbench";

export function GovernancePanel(){
  const [kind,setKind]=useState("sop"),labels:Record<string,string>={sop:"SOP",clinical_template:"Template klinis",configuration:"Konfigurasi"};
  const definition:Definition={title:labels[kind],description:"Konten draft ditinjau oleh pengguna lain, lalu diterbitkan saat tanggal efektif tercapai. Snapshot versi terbit menyertakan SHA-256. Revisi membentuk versi baru tanpa mengubah konten terbit sebelumnya.",endpoint:`governance/documents?type=${kind}`,fields:[{name:"type",label:"Jenis",type:"select",defaultValue:kind,required:true,immutable:true,options:[{value:kind,label:labels[kind]}]},{name:"code",label:"Kode dokumen",required:true,immutable:true},{name:"title",label:"Judul",required:true},{name:"content_type",label:"Format",type:"select",required:true,defaultValue:"text/plain",options:[{value:"text/plain",label:"Teks"},{value:"application/json",label:"JSON"}]},{name:"body",label:"Isi dokumen",type:"textarea",required:true},{name:"effective_at",label:"Efektif mulai (opsional)",type:"datetime-local",hint:"Kosong berarti waktu pembuatan draft. Publikasi ditolak sebelum waktu efektif."}],columns:[{key:"code",label:"Kode"},{key:"title",label:"Judul"},{key:"revision",label:"Revisi"},{key:"effective_at",label:"Efektif"}],readPermission:"governance.read",writePermission:"governance.write",transitions:[
    {action:"submit",label:"Ajukan review",states:["draft"],permission:"governance.write"},
    {action:"approve",label:"Setujui",states:["submitted"],permission:"governance.review"},
    {action:"publish",label:"Terbitkan",states:["approved"],permission:"governance.review"},
    {action:"revisions",label:"Buat revisi",states:["active","retired"],permission:"governance.write"},
    {action:"snapshot",label:"Lihat snapshot",states:["active","retired"],permission:"governance.read",method:"GET"},
    {action:"retire",label:"Nonaktifkan dokumen",states:["active"],permission:"governance.review"}
  ]};
  return <><PageIntro eyebrow="QUALITY / KONTROL DOKUMEN" title="Standar kerja yang terlacak." description="Simpan SOP, template dan konfigurasi dalam alur draft, review, persetujuan dan publikasi. Template belum menjadi formulir rekam medis pasien pada tahap ini."/><HStack mb="7" flexWrap="wrap">{Object.entries(labels).map(([value,label])=><Button key={value} colorPalette="brand" size="sm" variant={kind===value?"solid":"outline"} onClick={()=>setKind(value)}>{label}</Button>)}</HStack><Workbench key={kind} definition={definition}/></>;
}

export function QualityPanel() {
  const { permissions, mfa_setup_required, user } = useSession();
  const can = (permission: string) => !mfa_setup_required && permissions.includes(permission);
  const read = can("quality.read"), report = can("quality.report");
  const assign = read && can("quality.manage") && can("identity.users.read");
  const refs = useReferences({
    ...(report && can("master.read") ? { units: "master/organization/units?limit=100" } : {}),
    ...(assign ? { users: "admin/users" } : {}),
  });
  const description = !read
    ? "Anda dapat mengirim laporan ke tim mutu. Daftar laporan hanya tersedia bagi petugas dengan izin baca."
    : can("quality.manage")
      ? "Tetapkan penanggung jawab dan tutup laporan setelah tindak lanjut selesai. Setiap perubahan dicatat di audit."
      : "Tinjau laporan sesuai hak akses Anda. Tim mutu mengelola penanggung jawab dan tindak lanjut.";
  const definition: Definition = {
    title: "Laporan & keluhan", description, endpoint: "quality/cases",
    edit: false, readPermission: "quality.read", writePermission: "quality.report", allowCreateWithoutList: true,
    fields: [
      { name: "type", label: "Jenis", type: "select", required: true,
        options: [{ value: "incident", label: "Insiden" }, { value: "complaint", label: "Keluhan" }] },
      { name: "unit_id", label: "Unit terkait", type: "select", required: true,
        options: can("master.read") ? choices(refs.units) : [{ value: user.unit_id, label: "Unit saya" }] },
      { name: "title", label: "Judul", required: true },
      { name: "priority", label: "Prioritas", type: "select", required: true, defaultValue: "normal",
        options: [{ value: "low", label: "Rendah" }, { value: "normal", label: "Normal" }, { value: "high", label: "Tinggi" }] },
      { name: "occurred_at", label: "Waktu kejadian", type: "datetime-local", required: true },
      { name: "description", label: "Uraian kejadian / keluhan", type: "textarea", required: true },
    ],
    columns: [
      { key: "title", label: "Laporan" }, { key: "type", label: "Jenis" },
      { key: "priority", label: "Prioritas" }, { key: "assigned_to", label: "PIC", references: mapping(refs.users) },
    ],
    transitions: [
      ...(assign ? [{ action: "assign", label: "Tetapkan PIC", states: ["open", "assigned"], permission: "quality.manage",
        fields: [{ name: "assigned_to", label: "Penanggung jawab", required: true, type: "select" as const,
          options: choices(refs.users?.filter(r => r.active !== false)) }] }] : []),
      { action: "", label: "Tutup laporan", states: ["assigned"], permission: "quality.manage", method: "PATCH", payload: { status: "closed" } },
    ],
  };
  return <>
    <PageIntro title="Laporan mutu dan insiden" description="Catat insiden atau keluhan operasional untuk ditindaklanjuti oleh tim mutu." />
    <Workbench key={user.id} definition={definition} />
  </>;
}
