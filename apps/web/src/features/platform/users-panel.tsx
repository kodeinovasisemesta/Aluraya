"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Table, Text } from "@chakra-ui/react";
import { Plus, RefreshCw } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { roleLabel } from "@/lib/role-navigation";
import { validInitialPassword } from "@/lib/password";
import type { User } from "@/lib/api/types";

export function UsersPanel() {
  const session = useSession();
  const [users, setUsers] = useState<User[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [showForm, setShowForm] = useState(false);
  const load = useCallback(() => apiRequest<{ users: User[] }>("admin/users")
    .then(result => { setError(""); setUsers(result.users ?? []); })
    .catch(e => { setError(e instanceof Error ? e.message : "Data belum dapat dimuat."); }), []);
  useEffect(() => { void load(); }, [load]);
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const form = event.currentTarget; const data = new FormData(form);
    setError(""); setMessage("");
    const password = String(data.get("password") ?? "");
    if (!validInitialPassword(password)) { setError("Kata sandi awal harus berukuran 14–72 byte UTF-8."); return; }
    setBusy(true);
    try {
      await apiRequest("admin/users", { method: "POST", body: JSON.stringify({ name: data.get("name"), email: data.get("email"), password: data.get("password"), role: data.get("role"), facility_id: session.user.facility_id, unit_id: data.get("unit_id") }) }, session.csrf_token);
      form.reset(); setShowForm(false); setMessage("Akun berhasil dibuat. Sampaikan kata sandi awal melalui kanal yang aman."); await load();
    } catch (e) { setError(e instanceof Error ? e.message : "Akun belum berhasil dibuat."); }
    finally { setBusy(false); }
  }
  async function toggle(user: User) {
    setError("");
    try { await apiRequest(`admin/users/${user.id}`, { method: "PATCH", body: JSON.stringify({ active: !user.active }) }, session.csrf_token); await load(); }
    catch (e) { setError(e instanceof Error ? e.message : "Perubahan belum berhasil."); }
  }
  return <>
    <PageIntro eyebrow="PLATFORM / PENGGUNA" title="Akses sesuai penugasan." description="Kelola akun pada fasilitas Anda. Tautkan akun dengan staf pada menu Staf & privilege untuk penugasan dan kewenangan klinis. Akses terhadap pasien dikembangkan pada modul terkait." action={<HStack><Button variant="outline" size="sm" onClick={load}><RefreshCw size={14} />Muat ulang</Button><Button colorPalette="brand" size="sm" onClick={() => setShowForm(!showForm)}><Plus size={14} />Tambah pengguna</Button></HStack>} />
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}
    {showForm && <Box as="section" p="6" bg="white" border="1px solid #e0e7dc" borderRadius="xl" mb="6"><Text fontWeight="600" mb="5">Akun staf baru</Text><form onSubmit={create}><Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="5">
      <Field.Root required><Field.Label>Nama</Field.Label><Input name="name" required maxLength={120} /></Field.Root>
      <Field.Root required><Field.Label>Email</Field.Label><Input name="email" type="email" autoComplete="off" required /></Field.Root>
      <Field.Root required><Field.Label>Kata sandi awal</Field.Label><Input name="password" type="password" autoComplete="new-password" maxLength={72} required /><Field.HelperText>14–72 byte UTF-8; beberapa karakter menggunakan lebih dari satu byte.</Field.HelperText></Field.Root>
      <Field.Root required><Field.Label>Role</Field.Label><NativeSelect.Root><NativeSelect.Field name="role" defaultValue="viewer"><option value="viewer">Viewer</option><option value="finance_viewer">Peninjau Finance (baca saja)</option><option value="finance_maker">Petugas Finance (draft dan pengajuan)</option><option value="finance_reviewer">Reviewer Finance</option><option value="billing_viewer">Peninjau Billing (baca saja)</option><option value="billing_return_maker">Petugas pengajuan retur</option><option value="billing_return_reviewer">Reviewer kredit retur</option><option value="billing_cashier">Kasir tunai</option><option value="billing_shift_reviewer">Reviewer penutupan shift</option><option value="billing_invoice_officer">Petugas invoice</option><option value="billing_invoice_void_reviewer">Reviewer pembatalan draft invoice</option><option value="clinician">Clinician</option><option value="admin">Administrator</option></NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
      <Field.Root required><Field.Label>ID unit (UUID)</Field.Label><Input name="unit_id" defaultValue={session.user.unit_id} required /></Field.Root>
    </Grid><Button mt="6" type="submit" colorPalette="brand" size="sm" loading={busy}>Buat akun</Button></form></Box>}
    <Box bg="white" border="1px solid #e1e7dc" borderRadius="xl" overflowX="auto"><Table.Root size="md"><Table.Header><Table.Row bg="#f7f9f3"><Table.ColumnHeader>Pengguna</Table.ColumnHeader><Table.ColumnHeader>Role</Table.ColumnHeader><Table.ColumnHeader>MFA</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>
      {users.map(user => <Table.Row key={user.id}><Table.Cell><Text fontWeight="500" fontSize="13px">{user.name}</Text><Text fontSize="11px" color="fg.muted">{user.email}</Text></Table.Cell><Table.Cell>{roleLabel(user.role)}</Table.Cell><Table.Cell>{user.mfa_enabled ? "Aktif" : "Belum aktif"}</Table.Cell><Table.Cell>{user.active ? "Aktif" : "Nonaktif"}</Table.Cell><Table.Cell>{user.id !== session.user.id && <Button size="xs" variant="outline" onClick={() => toggle(user)}>{user.active ? "Nonaktifkan" : "Aktifkan"}</Button>}</Table.Cell></Table.Row>)}
      {!users.length && <Table.Row><Table.Cell colSpan={5} color="fg.muted" py="10" textAlign="center">{error ? "Daftar pengguna belum tersedia untuk akses ini." : "Belum ada pengguna yang dapat ditampilkan."}</Table.Cell></Table.Row>}
    </Table.Body></Table.Root></Box>
  </>;
}
