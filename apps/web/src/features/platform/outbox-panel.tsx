"use client";

import { useCallback, useEffect, useState } from "react";
import { Box, Button, HStack, Table, Text } from "@chakra-ui/react";
import { Plus, RefreshCw } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";

type Event={id:string;kind:string;status:string;attempts:number;created_at:string;last_error?:string};
export function OutboxPanel(){
  const session = useSession();
  if (session.mfa_setup_required || !session.permissions.includes("integrations.read")) {
    return <Notice>Akses antrean integrasi belum tersedia untuk sesi ini.</Notice>;
  }
  return <Outbox key={session.user.id} canManage={session.permissions.includes("integrations.manage")} />;
}

function Outbox({ canManage }: { canManage: boolean }) {
  const session=useSession();const[events,setEvents]=useState<Event[]>([]);const[error,setError]=useState("");const[message,setMessage]=useState("");
  const load=useCallback(()=>apiRequest<{events:Event[]}>("platform/outbox").then(r=>{setError("");setEvents(r.events??[]);}).catch(e=>setError(e instanceof Error?e.message:"Antrean belum dapat dimuat.")),[]);
  useEffect(()=>{void load();},[load]);
  async function create(){setError("");try{await apiRequest("platform/outbox/test",{method:"POST",body:"{}",headers:{"Idempotency-Key":crypto.randomUUID()}},session.csrf_token);setMessage("Event uji internal dibuat. Worker akan memprosesnya; muat ulang untuk memeriksa hasil.");await load();}catch(e){setError(e instanceof Error?e.message:"Event belum dapat dibuat.");}}
  return <><PageIntro eyebrow="PLATFORM / INTEGRASI" title="Alur data yang bisa dipantau." description="Pantau antrean worker dan uji pemrosesan internal. Status pengiriman registrasi SATUSEHAT dapat dibaca di ringkasan kunjungan rawat jalan." action={<HStack><Button size="sm" variant="outline" onClick={load}><RefreshCw size={14}/>Muat ulang</Button>{canManage && <Button size="sm" colorPalette="brand" onClick={create}><Plus size={14}/>Buat event uji</Button>}</HStack>}/>{error&&<Notice error>{error}</Notice>}{message&&<Notice>{message}</Notice>}
    <Box bg="white" border="1px solid #DBE1E6" borderRadius="xl" overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row bg="#F3F5F7"><Table.ColumnHeader>Event</Table.ColumnHeader><Table.ColumnHeader>Jenis</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Percobaan</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{events.map(e=><Table.Row key={e.id}><Table.Cell fontFamily="mono" fontSize="10px">{e.id}</Table.Cell><Table.Cell>{e.kind}</Table.Cell><Table.Cell>{e.status}</Table.Cell><Table.Cell>{e.attempts}</Table.Cell></Table.Row>)}{!events.length&&<Table.Row><Table.Cell colSpan={4} py="12" textAlign="center" color="fg.muted">Antrean kosong. Belum ada event yang perlu diproses.</Table.Cell></Table.Row>}</Table.Body></Table.Root></Box><Text color="fg.muted" fontSize="11px" mt="4">Event uji hanya memeriksa outbox dan inbox internal. Keberhasilannya tidak menyatakan koneksi mitra sudah tersedia.</Text>
  </>;
}
