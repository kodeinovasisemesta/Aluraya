"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Field, Flex, Grid, HStack, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { ChevronLeft, ChevronRight, Plus, RefreshCw, X } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { setNestedField } from "@/lib/service-settings";

export type Row = { id: string; version: number; status?: string; active?: boolean; [key: string]: unknown };
export type Choice = { value: string; label: string };
export type FormField = {
  name: string; label: string; type?: "text"|"textarea"|"json"|"date"|"datetime-local"|"number"|"select";
  required?: boolean; options?: Choice[]; defaultValue?: string; hint?: string; immutable?: boolean; lockOnEdit?: boolean; nullable?: boolean;
};
export type Definition = {
  title: string; description: string; endpoint: string; fields: FormField[];
  columns: { key: string; label: string; references?: Record<string,string> }[]; create?: boolean; edit?: boolean; disable?: boolean; search?: boolean;
  transitions?: Transition[];
  readPermission?: string; writePermission?: string;
  allowCreateWithoutList?: boolean;
};
type Transition = { action: string; label: string; states: string[]; permission: string; reason?: boolean; method?: "GET"|"POST"|"PATCH"; fields?: FormField[]; payload?: Record<string,unknown> };

// Supports dotted keys such as "mapping.consent_required" for nested JSON fields.
function cellValue(row: Record<string, unknown>, key: string): unknown {
  return key.split(".").reduce<unknown>((value, part) => value && typeof value === "object" ? (value as Record<string, unknown>)[part] : undefined, row);
}

function display(value: unknown): string {
  if(value===null||value===undefined||value==="")return "—";
  if(typeof value==="boolean")return value?"Aktif":"Nonaktif";
  if(typeof value==="object")return JSON.stringify(value);
  return String(value);
}

function referenceDisplay(value:unknown,references:Record<string,string>):string {
  const id=display(value);
  if(references[id])return references[id];
  return /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)?`${id.slice(0,8)}…`:id;
}

export function Workbench({ definition:d }: { definition:Definition }) {
  const session=useSession();
  const [rows,setRows]=useState<Row[]>([]),[offset,setOffset]=useState(0),[loading,setLoading]=useState(true);
  const [error,setError]=useState(""),[message,setMessage]=useState(""),[busy,setBusy]=useState(false);
  const [form,setForm]=useState<"new"|Row|null>(null),[detail,setDetail]=useState<Row|null>(null);
  const [query,setQuery]=useState("");
  const [transition,setTransition]=useState<(Transition&{row:Row})|null>(null);
  const canRead=!session.mfa_setup_required && (!d.readPermission || session.permissions.includes(d.readPermission));
  const canWrite=!session.mfa_setup_required && (!d.writePermission || session.permissions.includes(d.writePermission));
  const canCreate=d.create!==false && canWrite && (canRead || (d.allowCreateWithoutList && !!d.writePermission));
  const url=d.endpoint+(d.endpoint.includes("?")?"&":"?")+`limit=50&offset=${offset}${d.search===false?"":`&q=${encodeURIComponent(query)}`}`;
  const load=useCallback(()=>apiRequest<{items:Row[]|null}>(url).then(r=>{setRows(r.items??[]);setLoading(false);setError("");}).catch(e=>{setLoading(false);setError(e instanceof Error?e.message:"Data belum dapat dimuat.");}),[url]);
  useEffect(()=>{if(canRead){void load();}},[load,canRead]);
  const base=d.endpoint.split("?")[0];
  async function save(event:FormEvent<HTMLFormElement>){
    event.preventDefault(); if(!form || (form==="new" ? !canCreate : !canWrite || !canRead))return;
    const data=new FormData(event.currentTarget), payload:Record<string,unknown>={};
    setError("");setMessage("");setBusy(true);
    try{
      // Kolom bertitik (mis. "attributes.service_setting") diproses terakhir agar tidak tertimpa kolom JSON induknya.
      for(const f of [...d.fields.filter(x=>!x.name.includes(".")),...d.fields.filter(x=>x.name.includes("."))]){
        const value=String(form!=="new"&&f.lockOnEdit?form[f.name]??"":data.get(f.name)??"").trim();
        if(form!=="new"&&f.immutable)continue;
        if(f.name.includes(".")){setNestedField(payload,form==="new"?null:form,f.name,value);continue;}
        if(!value&&!f.required){if(f.nullable)payload[f.name]=null;continue;}
        payload[f.name]=f.type==="json"?JSON.parse(value||"{}"):f.type==="number"?Number(value):f.type==="datetime-local"?new Date(value).toISOString():value;
      }
      if(form!=="new")payload.version=form.version;
      await apiRequest(form==="new"?base:`${base}/${form.id}`,{method:form==="new"?"POST":"PATCH",body:JSON.stringify(payload)},session.csrf_token);
      setForm(null);
      if (canRead) await load();
      setMessage(canRead ? "Data tersimpan. Persetujuan/publikasi yang diperlukan tetap mengikuti status dokumen." : "Laporan terkirim ke tim mutu.");
    }catch(e){setError(e instanceof SyntaxError?"Kolom JSON belum valid.":e instanceof Error?e.message:"Perubahan belum berhasil.");}finally{setBusy(false);}
  }
  async function disable(row:Row){
    setError("");setBusy(true);
    try{await apiRequest(`${base}/${row.id}`,{method:"PATCH",body:JSON.stringify({version:row.version,active:!row.active})},session.csrf_token);await load();setMessage("Status master diperbarui; histori tetap disimpan.");}catch(e){setError(e instanceof Error?e.message:"Status belum dapat diubah.");}finally{setBusy(false);}
  }
  async function readSnapshot(row:Row,action:string){
    setBusy(true);setError("");
    try{const result=await apiRequest<{item:Row;sha256:string}>(`${base}/${row.id}/${action}`);setDetail({...result.item,sha256:result.sha256});setMessage("Snapshot versi terbit berhasil dimuat.");}catch(e){setError(e instanceof Error?e.message:"Snapshot belum dapat dimuat.");}finally{setBusy(false);}
  }
  async function applyTransition(event:FormEvent<HTMLFormElement>){
    event.preventDefault();if(!transition)return;
    const values=new FormData(event.currentTarget);setBusy(true);setError("");
    try{
      const method=transition.method??"POST",payload:Record<string,unknown>={version:transition.row.version,...transition.payload,...(transition.reason?{reason:values.get("reason")}:{})};
      for(const f of transition.fields??[])payload[f.name]=String(values.get(f.name)??"").trim();
      const result=await apiRequest<{item?:Row;sha256?:string}>(`${base}/${transition.row.id}${transition.action?`/${transition.action}`:""}`,{method,...(method==="GET"?{}:{body:JSON.stringify(payload)})},session.csrf_token);
      if(method==="GET"&&result.item){setDetail({...result.item,sha256:result.sha256});setMessage("Snapshot versi diterbitkan berhasil dimuat.");}else{await load();setMessage("Perubahan berhasil dicatat beserta penanggung jawab dan versinya.");}
      setTransition(null);
    }catch(e){setError(e instanceof Error?e.message:"Transisi belum dapat dilakukan.");}finally{setBusy(false);}
  }
  if(!canRead && !canCreate)return <Notice>Akses ke bagian ini belum diberikan untuk role Anda.</Notice>;
  return <Box>
    <Flex justify="space-between" align="start" gap="4" mb="5" flexWrap="wrap"><Box><Text as="h2" fontSize="19px" fontWeight="600" mb="2">{d.title}</Text><Text color="fg.muted" fontSize="12px" lineHeight="1.8" maxW="760px">{d.description}</Text></Box><HStack>{canRead&&<Button size="sm" variant="outline" onClick={load}><RefreshCw size={14}/>Muat ulang</Button>}{canCreate&&<Button size="sm" colorPalette="brand" onClick={()=>{setForm("new");setError("");setMessage("");}}><Plus size={14}/>Tambah</Button>}</HStack></Flex>
    {error&&<Notice error>{error}</Notice>}{message&&<Notice>{message}</Notice>}
    {canRead&&d.search!==false&&<form onSubmit={e=>{e.preventDefault();setOffset(0);setQuery(String(new FormData(e.currentTarget).get("q")??"").trim());}}><HStack mb="5"><Input name="q" aria-label="Cari kode atau nama" placeholder="Cari kode / nama…" bg="white" maxW="340px"/><Button type="submit" size="sm" variant="outline">Cari</Button></HStack></form>}
    {form&&(form==="new" ? canCreate : canRead && canWrite)&&<Box key={form==="new"?"new":form.id} bg="white" border="1px solid #D3DDE3" borderRadius="xl" p="6" mb="6"><HStack justify="space-between" mb="5"><Text fontWeight="600">{form==="new"?"Tambah data":"Ubah draft / master"}</Text><Button size="xs" variant="ghost" aria-label="Tutup formulir" onClick={()=>setForm(null)}><X size={16}/></Button></HStack><form onSubmit={save}><Grid templateColumns={{base:"1fr",md:"1fr 1fr"}} gap="5">{d.fields.map(f=>{
      if(form!=="new"&&f.immutable)return null;
      let value=form==="new"?(f.defaultValue??""):display(cellValue(form,f.name));if(value==="—")value="";
      if(f.type==="json"&&form!=="new")value=JSON.stringify(form[f.name]??{},null,2);
      if(f.type==="date"&&value)value=value.slice(0,10);
      if(f.type==="datetime-local"&&value){const date=new Date(value);if(!Number.isNaN(date.getTime()))value=new Date(date.getTime()-date.getTimezoneOffset()*60000).toISOString().slice(0,16);}
      return <Field.Root key={f.name} required={f.required} gridColumn={f.type==="textarea"||f.type==="json"?"1 / -1":undefined}><Field.Label fontSize="12px">{f.label}</Field.Label>{f.type==="textarea"||f.type==="json"?<Textarea name={f.name} defaultValue={value} required={f.required} rows={f.type==="json"?4:5} maxLength={30000}/>:f.type==="select"?<NativeSelect.Root disabled={form!=="new"&&f.lockOnEdit}><NativeSelect.Field name={f.name} defaultValue={value}><option value="">{f.nullable?"Tidak ditautkan":"Pilih…"}</option>{value&&!f.options?.some(o=>o.value===value)&&<option value={value}>{referenceDisplay(value,{})}</option>}{f.options?.map(o=><option key={o.value} value={o.value}>{o.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator/></NativeSelect.Root>:<Input name={f.name} type={f.type??"text"} defaultValue={value} readOnly={form!=="new"&&f.lockOnEdit} required={f.required} step={f.type==="number"?"any":undefined} maxLength={500}/>} {f.hint&&<Field.HelperText fontSize="11px">{f.hint}</Field.HelperText>}</Field.Root>;
    })}</Grid><HStack mt="6"><Button type="submit" colorPalette="brand" size="sm" loading={busy}>Simpan</Button><Button variant="ghost" size="sm" onClick={()=>setForm(null)}>Batal</Button></HStack></form></Box>}
    {canRead && <>
    {transition&&session.permissions.includes(transition.permission)&&<Box key={`${transition.row.id}:${transition.action}`} as="section" p="5" border="1px solid #CDD8DF" borderRadius="xl" bg="#E9EEF1" mb="5"><form onSubmit={applyTransition}><Text fontWeight="600" mb="3">{transition.label}: {display(transition.row.name??transition.row.title??transition.row.code??transition.row.id)}</Text><Text fontSize="12px" color="fg.muted" mb="4">Versi {transition.row.version}. Identitas penanggung jawab dan hasil perubahan akan dicatat dalam audit.</Text>{transition.reason&&<Field.Root required mb="4"><Field.Label>Alasan</Field.Label><Textarea name="reason" required minLength={10} maxLength={500}/></Field.Root>}{transition.fields?.map(f=><Field.Root key={f.name} required={f.required} mb="4"><Field.Label>{f.label}</Field.Label><NativeSelect.Root><NativeSelect.Field name={f.name}><option value="">Pilih…</option>{f.options?.map(o=><option value={o.value} key={o.value}>{o.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator/></NativeSelect.Root></Field.Root>)}<HStack><Button type="submit" colorPalette="brand" size="sm" loading={busy}>Konfirmasi {transition.label.toLowerCase()}</Button><Button size="sm" variant="ghost" onClick={()=>setTransition(null)}>Batal</Button></HStack></form></Box>}
    <Box bg="white" border="1px solid #DBE1E6" borderRadius="xl" overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row bg="#F3F5F7">{d.columns.map(c=><Table.ColumnHeader key={c.key}>{c.label}</Table.ColumnHeader>)}<Table.ColumnHeader>Status / versi</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{rows.map(row=><Table.Row key={row.id}>{d.columns.map(c=><Table.Cell key={c.key} maxW="260px" overflowWrap="anywhere" fontSize="12px">{c.references?referenceDisplay(cellValue(row as Record<string, unknown>,c.key),c.references):display(cellValue(row as Record<string, unknown>,c.key))}</Table.Cell>)}<Table.Cell whiteSpace="nowrap" fontSize="11px">{row.status??(row.active===false?"nonaktif":"aktif")} · v{row.version}</Table.Cell><Table.Cell><HStack flexWrap="wrap" gap="2"><Button size="xs" variant="ghost" onClick={()=>setDetail(row)}>Detail</Button>{canWrite&&d.edit!==false&&(!row.status||row.status==="draft")&&<Button size="xs" variant="outline" onClick={()=>setForm(row)}>Ubah</Button>}{canWrite&&d.disable&&<Button size="xs" variant="outline" disabled={busy} onClick={()=>disable(row)}>{row.active===false?"Aktifkan":"Nonaktifkan"}</Button>}{d.transitions?.filter(t=>t.states.includes(row.status??"")&&session.permissions.includes(t.permission)).map(t=><Button key={t.action} size="xs" variant="outline" disabled={busy} onClick={()=>t.method==="GET"?void readSnapshot(row,t.action):setTransition({row,...t})}>{t.label}</Button>)}</HStack></Table.Cell></Table.Row>)}{!rows.length&&<Table.Row><Table.Cell colSpan={d.columns.length+2} textAlign="center" color="fg.muted" py="12">{loading?"Memuat data…":"Belum ada data pada bagian ini."}</Table.Cell></Table.Row>}</Table.Body></Table.Root></Box>
    <HStack justify="space-between" mt="4"><Text fontSize="11px" color="fg.muted">Halaman {offset/50+1} · maksimal 50 item per permintaan</Text><HStack><Button size="xs" variant="ghost" disabled={offset===0} onClick={()=>setOffset(Math.max(0,offset-50))}><ChevronLeft size={14}/>Sebelumnya</Button><Button size="xs" variant="ghost" disabled={rows.length<50} onClick={()=>setOffset(offset+50)}>Berikutnya<ChevronRight size={14}/></Button></HStack></HStack>
    {detail&&<Box as="section" bg="white" border="1px solid #D3DDE3" borderRadius="xl" p="6" mt="5"><HStack justify="space-between" mb="4"><Text fontWeight="600">Detail dan referensi versi</Text><Button size="xs" variant="ghost" onClick={()=>setDetail(null)}>Tutup</Button></HStack><Box as="pre" fontSize="11px" whiteSpace="pre-wrap" overflowWrap="anywhere" lineHeight="1.8">{JSON.stringify(detail,null,2)}</Box></Box>}
    </>}
  </Box>;
}

export function useReferences(paths:Record<string,string>) {
  const [refs,setRefs]=useState<Record<string,Row[]>>({});
  const signature=JSON.stringify(paths);
  useEffect(()=>{
    let active=true;const entries=Object.entries(JSON.parse(signature) as Record<string,string>);
    void Promise.all(entries.map(async([key,path])=>{try{const response=await apiRequest<{items?:Row[];users?:Row[]}>(path);return [key,response.items??response.users??[]] as const;}catch{return [key,[]] as const;}})).then(values=>{if(active)setRefs(Object.fromEntries(values));});
    return()=>{active=false;};
  },[signature]);
  return refs;
}

export function choices(rows:Row[]|undefined):Choice[]{return(rows??[]).map(r=>({value:r.id,label:display(r.name??r.title??r.employee_code??r.number??r.code)+" · "+String(r.code??r.id).slice(0,12)}));}

export function mapping(rows:Row[]|undefined):Record<string,string>{return Object.fromEntries((rows??[]).map(r=>[r.id,display(r.name??r.title??r.employee_code??r.number??r.code??r.id)]));}
