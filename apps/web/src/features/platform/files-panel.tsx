"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Field, HStack, Input, Table, Text } from "@chakra-ui/react";
import { Download, RefreshCw, Upload } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";

type PrivateFile={id:string;original_name:string;mime_type:string;byte_size:number;status:string;created_at:string};
export function FilesPanel(){
  const session = useSession();
  if (session.mfa_setup_required || !session.permissions.includes("files.read")) {
    return <Notice>Akses berkas privat belum tersedia untuk sesi ini.</Notice>;
  }
  return <Files key={session.user.id} canUpload={session.permissions.includes("files.write")} />;
}

function Files({ canUpload }: { canUpload: boolean }) {
  const session=useSession();const[files,setFiles]=useState<PrivateFile[]>([]);const[error,setError]=useState("");const[message,setMessage]=useState("");const[busy,setBusy]=useState(false);const[scanner,setScanner]=useState(false);
  const load=useCallback(()=>Promise.all([
    apiRequest<{items:PrivateFile[]|null}>("files").then(r=>{setFiles(r.items??[]);setError("");}).catch(e=>setError(e instanceof Error?e.message:"Berkas belum dapat dimuat.")),
    canUpload && apiRequest("files/scan-status").then(()=>setScanner(true)).catch(()=>setScanner(false))
  ]),[canUpload]);
  useEffect(()=>{void load();},[load]);
  async function upload(event:FormEvent<HTMLFormElement>){event.preventDefault();const form=event.currentTarget;const data=new FormData(form);const file=data.get("file");if(!(file instanceof File)||!file.size)return;
    if(file.size>10*1024*1024){setError("Ukuran maksimal berkas adalah 10 MB.");return;}
    setBusy(true);setError("");setMessage("");
    try{await apiRequest("files",{method:"POST",body:data},session.csrf_token);form.reset();setMessage("Berkas lolos pemindaian dan tersimpan secara privat.");await load();}
    catch(e){await load();setError(e instanceof Error?e.message:"Unggahan belum berhasil.");}
    finally{setBusy(false);}
  }
  return <><PageIntro eyebrow="PLATFORM / BERKAS" title="Dokumen berada di tempat yang tepat." description="Simpan berkas development secara privat. Setiap unggahan dikarantina dan dipindai sebelum dapat diunduh; data pasien nyata belum digunakan." action={<Button size="sm" variant="outline" onClick={load}><RefreshCw size={14}/>Muat ulang</Button>}/>
    {canUpload && <Box p="6" bg="white" border="1px solid #DBE1E6" borderRadius="xl" mb="6"><HStack justify="space-between" mb="4"><Text fontSize="13px" fontWeight="600">Unggah dokumen</Text><Text fontSize="11px" color={scanner?"brand.600":"#B45309"}>{scanner?"Pemindai terhubung":"Pemindai belum tersedia"}</Text></HStack><Text fontSize="12px" color="fg.muted" mb="4">PDF, JPEG, PNG atau teks biasa · maksimal 10 MB. Jika pemindai tidak tersedia, berkas tidak dapat dirilis.</Text>
      <form onSubmit={upload}><Field.Root required><Field.Label>Pilih berkas</Field.Label><Input name="file" type="file" accept="application/pdf,image/jpeg,image/png,text/plain" p="2" h="auto" required/></Field.Root><Button mt="4" type="submit" colorPalette="brand" size="sm" loading={busy} disabled={!scanner}><Upload size={15}/>Unggah & pindai</Button></form>
    </Box>}{error&&<Notice error>{error}</Notice>}{message&&<Notice>{message}</Notice>}
    <Box bg="white" border="1px solid #DBE1E6" borderRadius="xl" overflowX="auto"><Table.Root size="sm"><Table.Header><Table.Row bg="#F3F5F7"><Table.ColumnHeader>Nama berkas</Table.ColumnHeader><Table.ColumnHeader>Ukuran</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{files.map(file=><Table.Row key={file.id}><Table.Cell><Text fontWeight="500">{file.original_name}</Text><Text fontSize="10px" color="fg.muted">{file.mime_type}</Text></Table.Cell><Table.Cell>{(file.byte_size/1024).toFixed(1)} KB</Table.Cell><Table.Cell>{file.status}</Table.Cell><Table.Cell>{file.status==="clean"&&<Button asChild variant="outline" size="xs"><a href={`/api/backend/files/${file.id}/download`}><Download size={13}/>Unduh</a></Button>}</Table.Cell></Table.Row>)}{!files.length&&<Table.Row><Table.Cell colSpan={4} textAlign="center" color="fg.muted" py="10">Belum ada berkas untuk ruang lingkup akses ini.</Table.Cell></Table.Row>}</Table.Body></Table.Root></Box>
  </>;
}
