"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { choices, mapping, useReferences, Workbench, type Definition, type FormField } from "./workbench";

const datetime=(name:string,label:string,required=true):FormField=>({name,label,type:"datetime-local",required});
const review=[
  {action:"submit",label:"Ajukan review",states:["draft"],permission:"people.write"},
  {action:"approve",label:"Setujui",states:["submitted"],permission:"people.review"},
  {action:"revoke",label:"Cabut",states:["approved"],permission:"people.review",reason:true}
];

function PeopleEditor({kind}:{kind:string}){
  const { permissions } = useSession();
  const canReadUsers = permissions.includes("identity.users.read");
  const refs = useReferences({
    ...(kind === "staff" && canReadUsers ? {users: "admin/users"} : {}),
    ...(kind !== "staff" ? {staff: "people/staff?limit=100"} : {}),
    ...(kind === "credentials" || kind === "privileges" ? {credentials: "people/credentials?limit=100"} : {}),
    ...((kind === "assignments" || kind === "privileges") && permissions.includes("master.read") ? {units: "master/organization/units?limit=100"} : {}),
    ...(kind === "privileges" && permissions.includes("catalog.read") ? {actions: "master/catalogs?kind=procedure&limit=100"} : {}),
  });
  const staff:FormField={name:"staff_id",label:"Staf",type:"select",required:true,options:choices(refs.staff),immutable:true};
  const unit:FormField={name:"unit_id",label:"Unit",type:"select",required:true,options:choices(refs.units)};
  const defs:Record<string,Definition>={
    staff:{title:"Staf & profesi",description:"Hubungkan staf dengan akun IAM pada fasilitas yang sama. Penonaktifan staf langsung mempengaruhi hasil pemeriksaan privilege.",endpoint:"people/staff",fields:[{name:"employee_code",label:"Kode pegawai",required:true,immutable:true},{name:"name",label:"Nama",required:true},{name:"profession",label:"Profesi",type:"select",required:true,options:[{value:"doctor",label:"Dokter"},{value:"nurse",label:"Perawat"},{value:"midwife",label:"Bidan"},{value:"pharmacist",label:"Apoteker"},{value:"allied_health",label:"Tenaga kesehatan lain"},{value:"administrative",label:"Administrasi"}]},{name:"user_id",label:"Akun IAM (opsional)",type:"select",options:choices(refs.users),nullable:true,hint:"Pilih Tidak ditautkan untuk melepas tautan akun."}],columns:[{key:"employee_code",label:"Kode"},{key:"name",label:"Nama"},{key:"profession",label:"Profesi"},{key:"user_id",label:"Akun IAM",references:mapping(refs.users)}],disable:true},
    assignments:{title:"Penugasan unit",description:"Masa penugasan menggunakan tanggal dan jam lokal yang dikirim sebagai waktu UTC. Staf dan unit harus aktif pada fasilitas yang sama.",endpoint:"people/assignments",search:false,fields:[staff,{...unit,immutable:true},datetime("effective_from","Mulai penugasan"),datetime("effective_until","Akhir penugasan (opsional)",false)],columns:[{key:"staff_id",label:"Staf",references:mapping(refs.staff)},{key:"unit_id",label:"Unit",references:mapping(refs.units)},{key:"effective_from",label:"Mulai"},{key:"effective_until",label:"Sampai"}],disable:true},
    credentials:{title:"Credential staf",description:"Bukti kewenangan memiliki masa berlaku dan persetujuan reviewer berbeda. Untuk mengganti credential yang sudah disetujui, buat draft baru dengan referensi penggantinya.",endpoint:"people/credentials",search:false,fields:[staff,{name:"supersedes_id",label:"Menggantikan credential (opsional)",immutable:true,type:"select",options:choices(refs.credentials)},{name:"document_type",label:"Jenis dokumen",required:true},{name:"number",label:"Nomor dokumen",required:true},{name:"issuer",label:"Penerbit",required:true},datetime("valid_from","Berlaku mulai"),datetime("valid_until","Berlaku sampai")],columns:[{key:"staff_id",label:"Staf",references:mapping(refs.staff)},{key:"document_type",label:"Dokumen"},{key:"number",label:"Nomor"},{key:"valid_until",label:"Berlaku sampai"}],transitions:review},
    privileges:{title:"Privilege klinis",description:"Izin spesifik untuk staf, unit dan kode tindakan aktif. Persetujuan membutuhkan credential dan penugasan yang sesuai; role administrator sendiri tidak memberikan privilege klinis.",endpoint:"people/privileges",search:false,fields:[staff,{name:"credential_id",label:"Credential",type:"select",required:true,options:choices(refs.credentials?.filter(r=>r.status==="approved"))},unit,{name:"action_code",label:"Kode tindakan",type:"select",required:true,options:(refs.actions??[]).filter(r=>r.status==="active").map(r=>({value:String(r.code),label:`${r.code} · ${r.name}`}))},datetime("effective_from","Berlaku mulai"),datetime("effective_until","Berlaku sampai")],columns:[{key:"staff_id",label:"Staf",references:mapping(refs.staff)},{key:"unit_id",label:"Unit",references:mapping(refs.units)},{key:"action_code",label:"Tindakan"},{key:"effective_until",label:"Berlaku sampai"}],transitions:review}
  };
  if (!canReadUsers) {
    defs.staff.fields = defs.staff.fields.filter(field => field.name !== "user_id");
    defs.staff.columns = defs.staff.columns.filter(column => column.key !== "user_id");
  }
  return <><Workbench definition={{...defs[kind],readPermission:"people.read",writePermission:"people.write"}}/><Text mt="5" fontSize="11px" color="fg.muted">Pilihan referensi memuat hingga 100 entri. Muat ulang halaman setelah menambah referensi; data lebih lanjut dapat dicari melalui daftar masing-masing.</Text></>;
}

function PrivilegeCheck(){
  const session = useSession();
  const refs = useReferences(session.permissions.includes("master.read") ? {units:"master/organization/units?limit=100"} : {});
  const units = choices(refs.units);
  if (!units.some(unit => unit.value === session.user.unit_id)) {
    units.unshift({value: session.user.unit_id, label: "Unit akun saya"});
  }
  const [result,setResult]=useState<Record<string,unknown>|null>(null),[error,setError]=useState(""),[busy,setBusy]=useState(false);
  async function check(e:FormEvent<HTMLFormElement>){e.preventDefault();const values=new FormData(e.currentTarget);setError("");setBusy(true);try{setResult(await apiRequest(`people/privilege-check?unit_id=${encodeURIComponent(String(values.get("unit_id")))}&action_code=${encodeURIComponent(String(values.get("action_code")))}`));}catch(e){setError(e instanceof Error?e.message:"Pemeriksaan belum tersedia.");}finally{setBusy(false);}}
  return <Box bg="white" p="6" border="1px solid #DBE1E6" borderRadius="xl"><Text as="h2" fontWeight="600" mb="3">Periksa kewenangan akun saya</Text><Text fontSize="12px" color="fg.muted" mb="5">Hasil memeriksa tautan staf, penugasan, credential dan privilege yang berlaku sekarang. Akses data pasien akan ditambahkan pada modul layanan.</Text><form onSubmit={check}><Grid templateColumns={{base:"1fr",md:"1fr 1fr"}} gap="5"><Field.Root required><Field.Label>Unit</Field.Label><NativeSelect.Root><NativeSelect.Field name="unit_id" defaultValue={session.user.unit_id}><option value="">Pilih unit…</option>{units.map(o=><option key={o.value} value={o.value}>{o.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator/></NativeSelect.Root></Field.Root><Field.Root required><Field.Label>Kode tindakan</Field.Label><Input name="action_code" required maxLength={64}/></Field.Root></Grid><Button type="submit" colorPalette="brand" size="sm" mt="5" loading={busy}>Periksa privilege</Button></form>{error&&<Notice error>{error}</Notice>}{result&&<><Notice error={!result.allowed}>{result.allowed?"Privilege klinis akun ini berlaku untuk unit dan tindakan yang dipilih.":"Privilege belum memenuhi syarat. Periksa penugasan dan bukti kewenangan."}</Notice><Box as="pre" fontSize="11px" whiteSpace="pre-wrap">{JSON.stringify(result,null,2)}</Box></>}</Box>;
}

export function PeoplePanel(){
  const { permissions, mfa_setup_required } = useSession();
  const canRead = permissions.includes("people.read");
  const canCheck = permissions.includes("clinical.privilege.check");
  const [tab, setKind] = useState(canRead ? "staff" : "check");
  const names: Record<string, string> = {};
  if (canRead) Object.assign(names, {staff:"Staf", assignments:"Penugasan", credentials:"Credential", privileges:"Privilege"});
  if (canCheck) names.check = "Periksa akun saya";
  if (mfa_setup_required || !(canRead || canCheck)) return <Notice>Akses staf dan privilege belum tersedia untuk sesi ini.</Notice>;
  const kind = names[tab] ? tab : canRead ? "staff" : "check";
  return <><PageIntro eyebrow="PEOPLE / KEWENANGAN" title="Penugasan yang dapat dibuktikan." description={canRead ? "Tinjau staf, penugasan, credential dan kewenangan klinis sesuai akses Anda." : "Periksa kewenangan klinis untuk akun Anda."}/><HStack mb="7" flexWrap="wrap">{Object.entries(names).map(([value,label])=><Button key={value} size="sm" colorPalette="brand" variant={kind===value?"solid":"outline"} onClick={()=>setKind(value)}>{label}</Button>)}</HStack>{kind==="check"?<PrivilegeCheck/>:<PeopleEditor key={kind} kind={kind}/>}</>;
}
