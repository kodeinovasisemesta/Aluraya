"use client";

import Link from "next/link";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { contextInput, type ClinicalContext } from "./types";
import { Confirmation, Datum, errorMessage, formValue, Pagination, Panel, SelectField, TextArea, TextField, timeLabel, useIdempotency } from "./shared";

type CareNote = { id: string; title: string; text: string; status: string; kind: string; event_at: string; sha256: string };
type MedicationEvent = { id: string; kind: string; status: string; drug_code: string; dose: string; dose_unit: string; route: string; actual_at: string; recorded_at: string; sha256: string; notes: string };
type MedicationSchedule = { id: string; drug_code: string; dose: string; dose_unit: string; route: string; status: string; scheduled_at: string };
type PrescriptionSource = { id: string; code: string; version: number; instruction_status: string; instruction_version: number; stopped_at?: string };
type Projection = { notes: CareNote[]; schedules: MedicationSchedule[]; events: MedicationEvent[]; review_states: Record<string,string>; has_more?: Record<string,boolean> };
const eventLabels: Record<string,string> = { administered: "Diberikan", held: "Ditunda", refused: "Ditolak pasien", not_given: "Tidak diberikan", unavailable: "Tidak tersedia", emergency_recorded: "Darurat tercatat", pending: "Menunggu", stopped: "Dihentikan" };

export function CareProjection({ context, dirty }: { context: ClinicalContext; dirty: (value:boolean)=>void }) {
  const { permissions, mfa_setup_required } = useSession();
  if (mfa_setup_required || !permissions.includes("care.read")) return <Notice>Akses asuhan dan eMAR belum diberikan.</Notice>;
  return <CareDetails context={context} dirty={dirty} />;
}

function CareDetails({ context, dirty }: { context: ClinicalContext; dirty: (value:boolean)=>void }) {
  const session = useSession(), requestKey = useIdempotency();
  const canStop = session.permissions.includes("emr.order") && context.encounter.doctor_user_id === session.user.id;
  const [data,setData] = useState<Projection|null>(null), [sources,setSources] = useState<PrescriptionSource[]>([]), [offset,setOffset] = useState(0), [busy,setBusy] = useState(false), [error,setError] = useState(""), [message,setMessage] = useState(""), [stopID,setStopID] = useState(""), [stopRevision,setStopRevision] = useState(0);
  const encounterID = context.encounter.id;
  const load = useCallback(async () => {
    setBusy(true);
    try {
      const [care,mar,source] = await Promise.all([
        apiRequest<{notes:CareNote[]}>(`care/encounters/${encounterID}`),
        apiRequest<Omit<Projection,"notes">>(`care/mar/encounters/${encounterID}?limit=20&offset=${offset}`),
        canStop ? apiRequest<{prescriptions:PrescriptionSource[]}>(`care/mar/encounters/${encounterID}/sources?limit=100&offset=0`) : null
      ]);
      setData({...mar,notes:care.notes??[]}); setSources(source?.prescriptions??[]); setError("");
    } catch(e) {setData(null);setSources([]);setStopID("");setError(errorMessage(e));}
    finally {setBusy(false);}
  },[encounterID,offset,canStop]);
  useEffect(()=>{void Promise.resolve().then(load);},[load]);
  async function stop(event:FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canStop) return;
    const form = new FormData(event.currentTarget), selected = sources.find(source=>source.id===formValue(form,"order_id")&&source.instruction_status==="active");
    if(!selected){setError("Pilih instruksi aktif dari sumber terbaru.");return;}
    const payload = {...contextInput(context),version:selected.version,reason:formValue(form,"reason"),evidence_ref:formValue(form,"evidence_ref")};
    setBusy(true);setError("");
    try {await apiRequest(`emr/orders/${selected.id}/stop`,{method:"POST",body:JSON.stringify({...payload,idempotency_key:requestKey(payload)})},session.csrf_token);setStopID("");setStopRevision(value=>value+1);dirty(false);setMessage("Penghentian instruksi tercatat. Telaah jadwal mendatang dan jalankan rekonsiliasi eMAR pada ruang kerja keperawatan.");await load();}
    catch(e){setError(errorMessage(e));}finally{setBusy(false);}
  }
  return <>
    <Panel title="Asuhan dan pemberian obat dari sumber Care">
      <Text fontSize="12px" color="fg.muted" mb="4">Catatan perawat, instruksi, penyerahan farmasi dan pemberian aktual mempunyai bukti masing-masing. Dokter melihat sumber sesuai hubungan pelayanan terkini.</Text>
      <HStack flexWrap="wrap" mb="5"><Button size="sm" variant="outline" loading={busy} onClick={()=>void load()}>Muat ulang asuhan dan eMAR</Button><Button asChild size="sm" variant="outline"><Link href={`/care/encounters/${encounterID}`}>Buka ruang kerja Care</Link></Button></HStack>
      {error&&<Notice error>{error}</Notice>}{message&&<Notice>{message}</Notice>}
      {!data&&!error&&<Text fontSize="12px">Memuat sumber asuhan dan pemberian…</Text>}
      {data&&<>
        <Text as="h3" fontSize="14px" fontWeight="600" mb="3">Catatan asuhan</Text>
        {data.notes.length?data.notes.map(note=><Box key={note.id} data-record-id={note.id} borderTop="1px solid #DDE4E9" py="4"><Text fontSize="13px" fontWeight="600">{note.title}</Text><Text fontSize="11px" color="fg.muted">{note.kind} · {note.status} · {timeLabel(note.event_at)}</Text><Text fontSize="12px" whiteSpace="pre-wrap" overflowWrap="anywhere" mt="3">{note.text}</Text>{note.sha256&&<Text fontSize="10px" overflowWrap="anywhere" mt="2">SHA-256 {note.sha256}</Text>}</Box>):<Text fontSize="12px">Belum ada catatan Care.</Text>}
        <Text as="h3" fontSize="14px" fontWeight="600" mt="6" mb="3">Jadwal pemberian</Text>
        {data.schedules.length?data.schedules.map(row=><Box key={row.id} borderTop="1px solid #DDE4E9" py="4"><Grid templateColumns={{base:"1fr",md:"1fr 1fr 1fr"}} gap="3"><Datum label="Obat / dosis / rute" value={`${row.drug_code} · ${row.dose} ${row.dose_unit} · ${row.route}`} /><Datum label="Jadwal" value={timeLabel(row.scheduled_at)}/><Datum label="Status sumber" value={eventLabels[row.status]??row.status}/></Grid></Box>):<Text fontSize="12px">Belum ada jadwal eMAR.</Text>}
        <Text as="h3" fontSize="14px" fontWeight="600" mt="6" mb="3">Kejadian pemberian aktual</Text>
        {data.events.length?data.events.map(row=><Box key={row.id} data-record-id={row.id} borderTop="1px solid #DDE4E9" py="4"><Text fontSize="13px" fontWeight="600">{row.drug_code} · {eventLabels[row.status]??row.status}</Text><Grid templateColumns={{base:"1fr",md:"1fr 1fr 1fr"}} gap="3" mt="3"><Datum label="Dosis dan rute tercatat" value={`${row.dose} ${row.dose_unit} · ${row.route}`}/><Datum label="Waktu kejadian" value={timeLabel(row.actual_at)}/><Datum label="Waktu input" value={timeLabel(row.recorded_at)}/>{row.kind==="emergency"&&<Datum label="Review susulan" value={data.review_states[row.id]??"pending"}/>}</Grid>{row.notes&&<Text fontSize="12px" mt="3" whiteSpace="pre-wrap" overflowWrap="anywhere">{row.notes}</Text>}<Text fontSize="10px" overflowWrap="anywhere" mt="3">SHA-256 {row.sha256}</Text></Box>):<Text fontSize="12px">Belum ada kejadian pemberian yang dicatat.</Text>}
        <Pagination offset={offset} count={data.has_more?.events||data.has_more?.schedules?20:Math.max(data.events.length,data.schedules.length)} busy={busy} change={setOffset}/>
      </>}
    </Panel>
    {canStop && <Panel title="Penghentian instruksi obat oleh DPJP">
      <Text fontSize="12px" color="fg.muted" mb="4">Penghentian berlaku untuk instruksi berikutnya. Riwayat penyerahan dan pemberian tetap tersimpan. Pilihan memuat maksimal100 sumber; sumber UUID lain dapat ditelaah pada ruang kerja Care.</Text>
      {sources.filter(source=>source.instruction_status==="active").length>0?<form key={stopRevision} onSubmit={stop} onChange={()=>dirty(true)}><SelectField name="order_id" label="Instruksi aktif yang ditelaah" required initial={stopID} onChange={setStopID} options={sources.filter(source=>source.instruction_status==="active").map(source=>({value:source.id,label:`${source.code} · instruksi v${source.instruction_version} · ${source.id}`}))}/><Box mt="4"><TextArea name="reason" label="Alasan penghentian instruksi" required minLength={10} maxLength={1000}/></Box><Box mt="4"><TextField name="evidence_ref" label="Referensi keputusan klinis" required hint="8–500 karakter." maxLength={500}/></Box><Confirmation>Saya telah menelaah pasien dan instruksi terbaru, serta memutuskan penghentian instruksi obat ini.</Confirmation><Button type="submit" size="sm" colorPalette="brand" loading={busy}>Catat penghentian instruksi</Button></form>:<Text fontSize="12px">Tidak ada instruksi aktif pada daftar sumber yang dimuat.</Text>}
    </Panel>}
  </>;
}
