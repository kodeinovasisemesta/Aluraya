"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";

type Grant={id:string;user_id:string;patient_id:string;unit_id:string;reason:string;review_status:string;expires_at:string};
export function BreakGlassPanel(){
  const { user, permissions, mfa_setup_required } = useSession();
  const canRequest = permissions.includes("break_glass.request");
  const canReview = permissions.includes("break_glass.review");
  if (mfa_setup_required || !permissions.includes("scope.read") || !(canRequest || canReview)) return null;
  return <BreakGlass key={user.id} canRequest={canRequest} canReview={canReview} />;
}

function BreakGlass({ canRequest, canReview }: { canRequest: boolean; canReview: boolean }) {
  const session=useSession();const[grants,setGrants]=useState<Grant[]>([]);const[error,setError]=useState("");const[message,setMessage]=useState("");const[review,setReview]=useState("");
  const load=useCallback(()=>apiRequest<{grants:Grant[]}>("break-glass").then(r=>{setGrants(r.grants??[]);setError("");}).catch(e=>setError(e instanceof Error?e.message:"Data akses darurat belum tersedia.")),[]);
  useEffect(()=>{void load();},[load]);
  async function submit(e:FormEvent<HTMLFormElement>, reviewID?:string){e.preventDefault();const form=e.currentTarget;const d=new FormData(form);setError("");try{
    if(reviewID){await apiRequest(`break-glass/${reviewID}/review`,{method:"POST",body:JSON.stringify({decision:d.get("decision"),note:d.get("note")})},session.csrf_token);setReview("");setMessage("Review akses darurat tersimpan.");}
    else{await apiRequest("break-glass",{method:"POST",body:JSON.stringify({patient_id:d.get("patient_id"),unit_id:d.get("unit_id"),reason:d.get("reason"),duration_minutes:15})},session.csrf_token);setMessage("Grant terbatas dibuat. Aktivitas tetap diaudit dan memerlukan review.");}
    form.reset();await load();
  }catch(err){setError(err instanceof Error?err.message:"Permintaan belum berhasil.");}}
  return <Box mt="8" p="7" bg="white" border="1px solid #D7DFE5" borderRadius="xl">
    <Text as="h2" fontSize="16px" fontWeight="600" mb="3">Akses darurat & review</Text><Text color="fg.muted" fontSize="12px" lineHeight="1.9" mb="5">Akses darurat pada tahap ini dipakai untuk pengujian scope dan review. Grant ini tidak membuka MPI atau rekam medis; kewenangan klinis dan hubungan pelayanan tetap memerlukan pemeriksaan tersendiri.</Text>
    {error&&<Notice error>{error}</Notice>}{message&&<Notice>{message}</Notice>}
    {canRequest&&<form onSubmit={e=>submit(e)}><Grid templateColumns={{base:"1fr",md:"1fr 1fr"}} gap="4"><Field.Root required><Field.Label>ID pasien sintetis (UUID)</Field.Label><Input name="patient_id" required/></Field.Root><Field.Root required><Field.Label>ID unit tujuan (UUID)</Field.Label><Input name="unit_id" required/></Field.Root></Grid><Field.Root required mt="4"><Field.Label>Alasan akses (minimal 10 karakter)</Field.Label><Textarea name="reason" minLength={10} maxLength={500} required/></Field.Root><Button mt="4" type="submit" size="sm" colorPalette="brand">Minta akses 15 menit</Button></form>}
    {canReview&&review&&<form onSubmit={e=>submit(e,review)}><Field.Root required><Field.Label>Keputusan review</Field.Label><NativeSelect.Root><NativeSelect.Field name="decision"><option value="accepted">Diterima</option><option value="rejected">Ditolak dan dicabut</option></NativeSelect.Field><NativeSelect.Indicator/></NativeSelect.Root></Field.Root><Field.Root mt="4" required><Field.Label>Catatan review</Field.Label><Textarea name="note" minLength={5} maxLength={500} required/></Field.Root><Button type="submit" size="sm" mt="4" colorPalette="brand">Simpan review</Button></form>}
    <Box overflowX="auto" mt="6"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Pasien sintetis</Table.ColumnHeader><Table.ColumnHeader>Alasan</Table.ColumnHeader><Table.ColumnHeader>Review</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{grants.map(g=><Table.Row key={g.id}><Table.Cell fontFamily="mono" fontSize="10px">{g.patient_id}</Table.Cell><Table.Cell>{g.reason}</Table.Cell><Table.Cell>{g.review_status}</Table.Cell><Table.Cell>{canReview&&g.user_id!==session.user.id&&g.review_status==="pending"&&<Button variant="outline" size="xs" onClick={()=>setReview(g.id)}>Tinjau</Button>}</Table.Cell></Table.Row>)}{!grants.length&&<Table.Row><Table.Cell colSpan={4} color="fg.muted" py="7" textAlign="center">Belum ada grant yang dapat ditampilkan.</Table.Cell></Table.Row>}</Table.Body></Table.Root></Box>
  </Box>;
}
