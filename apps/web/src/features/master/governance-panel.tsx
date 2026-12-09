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

export function QualityPanel(){
  const session=useSession(),canManage=session.permissions.includes("quality.manage");
  const refs=useReferences({units:"master/organization/units?limit=100",...(canManage?{users:"admin/users"}:{})});
  const definition:Definition={title:"Laporan & keluhan",description:canManage?"Laporan baru berstatus open. Tetapkan PIC aktif pada fasilitas yang sama, kemudian tutup setelah tindak lanjut selesai. Setiap perubahan memeriksa versi dan dicatat di audit.":"Anda dapat mengirim dan melihat laporan yang Anda buat. Tim mutu mengelola PIC dan tindak lanjutnya.",endpoint:"quality/cases",fields:[{name:"type",label:"Jenis",type:"select",required:true,options:[{value:"incident",label:"Insiden"},{value:"complaint",label:"Keluhan"}]},{name:"unit_id",label:"Unit terkait",type:"select",required:true,options:choices(refs.units)},{name:"title",label:"Judul",required:true},{name:"priority",label:"Prioritas",type:"select",required:true,defaultValue:"normal",options:[{value:"low",label:"Rendah"},{value:"normal",label:"Normal"},{value:"high",label:"Tinggi"}]},{name:"occurred_at",label:"Waktu kejadian",type:"datetime-local",required:true},{name:"description",label:"Uraian kejadian / keluhan",type:"textarea",required:true}],columns:[{key:"title",label:"Laporan"},{key:"type",label:"Jenis"},{key:"priority",label:"Prioritas"},{key:"assigned_to",label:"PIC",references:mapping(refs.users)}],edit:false,readPermission:"quality.read",writePermission:"quality.report",transitions:[{action:"assign",label:"Tetapkan PIC",states:["open","assigned"],permission:"quality.manage",fields:[{name:"assigned_to",label:"Penanggung jawab",required:true,type:"select",options:choices(refs.users?.filter(r=>r.active!==false))}]},{action:"",label:"Tutup laporan",states:["assigned"],permission:"quality.manage",method:"PATCH",payload:{status:"closed"}}]};
  return <><PageIntro eyebrow="QUALITY / INTAKE" title="Tindak lanjut dimulai dari laporan." description="Intake awal untuk insiden dan keluhan operasional, dengan penanggung jawab, status dan jejak perubahan. Analisis insiden, PPI dan indikator mutu dikembangkan pada tahap Quality lanjutan."/><Workbench definition={definition}/></>;
}
