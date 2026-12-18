"use client";

import { useCallback, useEffect, useState } from "react";
import { Box, Button, Input, Table, Text } from "@chakra-ui/react";
import { RefreshCw } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import type { AuditEvent } from "@/lib/api/types";

export function AuditPanel() {
  const session = useSession();
  if (session.mfa_setup_required || !session.permissions.includes("audit.read")) {
    return <Notice>Akses jejak audit belum tersedia untuk sesi ini.</Notice>;
  }
  return <AuditEvents key={session.user.id} />;
}

function AuditEvents() {
  const [events,setEvents]=useState<AuditEvent[]>([]);
  const [error,setError]=useState("");
  const [query,setQuery]=useState("");
  const load=useCallback(()=>apiRequest<{events:AuditEvent[]}>("audit/events").then(r=>{setError("");setEvents(r.events??[]);}).catch(e=>setError(e instanceof Error?e.message:"Audit belum dapat dimuat.")),[]);
  useEffect(()=>{void load();},[load]);
  const filtered=events.filter(e=>`${e.action} ${e.outcome??""} ${e.actor_id??""}`.toLowerCase().includes(query.toLowerCase()));
  return <><PageIntro eyebrow="PLATFORM / AUDIT" title="Setiap aktivitas punya jejak." description="Riwayat keamanan dari layanan yang aktif. Audit hanya dapat dibaca melalui akses yang sesuai dan tidak dapat diedit dari aplikasi." action={<Button size="sm" variant="outline" onClick={load}><RefreshCw size={14}/>Muat ulang</Button>}/>{error&&<Notice error>{error}</Notice>}
    <Input aria-label="Cari aksi audit" placeholder="Cari aksi, status, atau ID pelaku…" bg="white" value={query} onChange={e=>setQuery(e.target.value)} maxW="400px" mb="5"/>
    <Box bg="white" border="1px solid #DBE1E6" borderRadius="xl" overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row bg="#F3F5F7"><Table.ColumnHeader>Waktu</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader><Table.ColumnHeader>Pelaku</Table.ColumnHeader><Table.ColumnHeader>Hasil</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{filtered.map(e=><Table.Row key={e.id}><Table.Cell whiteSpace="nowrap">{e.occurred_at||e.created_at?new Date(e.occurred_at||e.created_at||"").toLocaleString("id-ID",{timeZone:"Asia/Jakarta"}):"—"}</Table.Cell><Table.Cell fontWeight="500">{e.action}</Table.Cell><Table.Cell fontFamily="mono" fontSize="10px">{e.actor_id||"Sistem"}</Table.Cell><Table.Cell>{e.outcome||"—"}</Table.Cell></Table.Row>)}{!filtered.length&&<Table.Row><Table.Cell colSpan={4} py="10" textAlign="center" color="fg.muted">Belum ada aktivitas yang dapat ditampilkan untuk filter dan akses ini.</Table.Cell></Table.Row>}</Table.Body></Table.Root></Box><Text fontSize="11px" color="fg.muted" mt="4">Waktu ditampilkan dalam zona Asia/Jakarta. Tampilan ini memuat riwayat terbaru yang diberikan API.</Text>
  </>;
}
