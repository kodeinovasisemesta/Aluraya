"use client";

import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { Badge, Box, Button, chakra, Field, Flex, Grid, HStack, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { KeyRound, Pencil, Plus, RefreshCw, ShieldCheck, Users, X } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { roleLabel } from "@/lib/role-navigation";
import { validInitialPassword } from "@/lib/password";
import { menusOf, permissionGroups, permissionLabel } from "@/lib/permission-catalog";
import type { User } from "@/lib/api/types";

type Role = { code: string; name: string; description: string; base_role: string; permissions: string[]; system: boolean; active: boolean; editable: boolean; users: number };
const baseLabels: Record<string, string> = { admin: "Petugas operasional (akses fasilitas)", clinician: "Tenaga klinis (dokter/perawat)", viewer: "Hanya lihat" };

function errorText(e: unknown, fallback: string) { return e instanceof Error ? e.message : fallback; }

/** Checklist hak akses, dikelompokkan per menu. Hanya kode di `available` yang ditampilkan. */
function PermissionPicker({ available, value, onChange }: { available: string[]; value: Set<string>; onChange: (next: Set<string>) => void }) {
  const avail = new Set(available);
  const known = new Set(permissionGroups.flatMap(g => g.items.map(([c]) => c)));
  const groups = permissionGroups.map(g => ({ ...g, items: g.items.filter(([c]) => avail.has(c)) })).filter(g => g.items.length);
  const others = available.filter(c => !known.has(c) && c !== "scope.read");
  if (others.length) groups.push({ key: "other", menu: "Lainnya", items: others.map(c => [c, c] as [string, string]) });
  function set(codes: string[], on: boolean) { const next = new Set(value); codes.forEach(c => on ? next.add(c) : next.delete(c)); onChange(next); }
  return <Grid templateColumns={{ base: "1fr", md: "1fr 1fr", xl: "1fr 1fr 1fr" }} gap="3">
    {groups.map(group => {
      const codes = group.items.map(([c]) => c), count = codes.filter(c => value.has(c)).length;
      return <Box key={group.key} border="1px solid" borderColor={count ? "#B7C7D1" : "#DEE4E7"} bg={count ? "#E6F4FA" : "white"} borderRadius="lg" p="3">
        <chakra.label display="flex" alignItems="center" gap="2" fontWeight="600" fontSize="13px" mb="2" cursor="pointer">
          <input type="checkbox" checked={count === codes.length} ref={el => { if (el) el.indeterminate = count > 0 && count < codes.length; }} onChange={e => set(codes, e.target.checked)} />
          {group.menu}<Text as="span" ml="auto" fontSize="11px" color="#838B91" fontWeight="400">{count}/{codes.length}</Text>
        </chakra.label>
        {group.items.map(([code, label]) => <chakra.label key={code} display="flex" alignItems="center" gap="2" fontSize="12px" py="1" pl="5" cursor="pointer" title={code}>
          <input type="checkbox" checked={value.has(code)} onChange={e => set([code], e.target.checked)} />{label}
        </chakra.label>)}
      </Box>;
    })}
  </Grid>;
}

function RoleEditor({ role, assignable, onClose, onSaved }: { role: Role | null; assignable: string[]; onClose: () => void; onSaved: (msg: string) => void }) {
  const session = useSession();
  const creating = !role;
  const [code, setCode] = useState(""), [name, setName] = useState(role?.name ?? ""), [description, setDescription] = useState(role?.description ?? "");
  const [base, setBase] = useState(role?.base_role ?? "admin"), [perms, setPerms] = useState(new Set(role?.permissions ?? ["scope.read"])), [active, setActive] = useState(role?.active ?? true);
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  const locked = !!role && !role.editable;
  async function save() {
    setBusy(true); setError("");
    try {
      if (creating) await apiRequest("admin/roles", { method: "POST", body: JSON.stringify({ code, name, description, base_role: base, permissions: [...perms] }) }, session.csrf_token);
      else await apiRequest(`admin/roles/${role!.code}`, { method: "PATCH", body: JSON.stringify(locked ? { name, description } : { name, description, base_role: base, permissions: [...perms], active }) }, session.csrf_token);
      onSaved(creating ? `Role "${name}" dibuat.` : `Role "${name}" disimpan. Akun dengan role ini perlu masuk ulang agar menu baru berlaku.`);
    } catch (e) { setError(errorText(e, "Role belum dapat disimpan.")); }
    finally { setBusy(false); }
  }
  return <Box as="section" p="6" bg="white" border="1px solid #CBD5DD" borderRadius="xl" mb="6" boxShadow="0 8px 24px rgba(15,37,55,.06)">
    <Flex justify="space-between" align="center" mb="5"><Text fontWeight="600">{creating ? "Role baru" : `Ubah role: ${role!.name}`}</Text><Button size="xs" variant="ghost" onClick={onClose} aria-label="Tutup"><X size={16} /></Button></Flex>
    {error && <Notice error>{error}</Notice>}
    {locked && <Notice>Role bawaan sistem: hak aksesnya dikunci di kode demi pemisahan tugas (maker–checker). Hanya nama dan deskripsi yang dapat diubah. Untuk membatasi menu, atur per akun.</Notice>}
    <Grid templateColumns={{ base: "1fr", md: creating ? "1fr 1fr 1fr" : "1fr 1fr" }} gap="4" mb="4">
      {creating && <Field.Root required><Field.Label>Kode role</Field.Label><Input value={code} onChange={e => setCode(e.target.value.toLowerCase().replace(/[^a-z0-9_]/g, "_"))} placeholder="mis. kepala_ruangan" maxLength={41} /><Field.HelperText>Huruf kecil, angka, garis bawah. Tidak dapat diubah.</Field.HelperText></Field.Root>}
      <Field.Root required><Field.Label>Nama role</Field.Label><Input value={name} onChange={e => setName(e.target.value)} maxLength={80} /></Field.Root>
      <Field.Root><Field.Label>Jenis dasar</Field.Label><NativeSelect.Root disabled={locked}><NativeSelect.Field value={base} onChange={e => setBase(e.target.value)}>
        {locked ? <option value={base}>{roleLabel(base)}</option> : Object.entries(baseLabels).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
      </NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root><Field.HelperText>Menentukan perlakuan akun pada pemeriksaan petugas di modul.</Field.HelperText></Field.Root>
    </Grid>
    <Field.Root mb="4"><Field.Label>Deskripsi tugas</Field.Label><Textarea value={description} onChange={e => setDescription(e.target.value)} maxLength={300} rows={2} /></Field.Root>
    {!creating && !locked && <chakra.label display="flex" gap="2" alignItems="center" fontSize="13px" mb="4"><input type="checkbox" checked={active} onChange={e => setActive(e.target.checked)} /> Role aktif (nonaktif = akun dengan role ini tidak dapat membuka menu apa pun)</chakra.label>}
    <Text fontWeight="600" fontSize="13px" mb="1">Menu & hak akses</Text>
    <Text fontSize="12px" color="#6C747A" mb="3">Centang judul menu untuk memberi semua aksesnya, atau pilih per tindakan.</Text>
    {locked ? <PermissionPicker available={role!.permissions} value={new Set(role!.permissions)} onChange={() => {}} /> : <PermissionPicker available={assignable} value={perms} onChange={setPerms} />}
    <HStack mt="5"><Button colorPalette="brand" size="sm" loading={busy} onClick={save} disabled={name.trim().length < 2 || (creating && code.length < 3)}>Simpan role</Button><Button size="sm" variant="ghost" onClick={onClose}>Batal</Button></HStack>
  </Box>;
}

function AccountEditor({ user, roles, onClose, onSaved }: { user: User | null; roles: Role[]; onClose: () => void; onSaved: (msg: string) => void }) {
  const session = useSession();
  const creating = !user;
  const self = user?.id === session.user.id;
  const usable = roles.filter(r => r.active || r.code === user?.role);
  const [role, setRole] = useState(user?.role ?? usable.find(r => !r.system)?.code ?? "viewer");
  const roleDef = roles.find(r => r.code === role);
  const rolePerms = useMemo(() => roleDef?.permissions ?? [], [roleDef]);
  const [limit, setLimit] = useState(!!user?.permissions);
  const [perms, setPerms] = useState(new Set(user?.permissions ?? rolePerms));
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  function changeRole(next: string) { setRole(next); setPerms(new Set(roles.find(r => r.code === next)?.permissions ?? [])); }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); const data = new FormData(event.currentTarget); setError("");
    const chosen = limit ? [...perms].filter(p => rolePerms.includes(p)) : null;
    if (creating && !validInitialPassword(String(data.get("password") ?? ""))) { setError("Kata sandi awal harus 14–72 byte."); return; }
    setBusy(true);
    try {
      if (creating) await apiRequest("admin/users", { method: "POST", body: JSON.stringify({ name: data.get("name"), email: data.get("email"), password: data.get("password"), role, facility_id: session.user.facility_id, unit_id: data.get("unit_id"), permissions: chosen }) }, session.csrf_token);
      else {
        const body: Record<string, unknown> = { name: data.get("name") };
        if (!self) {
          body.permissions = chosen;
          if (role !== user!.role) body.role = role;
          if (data.get("unit_id") !== user!.unit_id) body.unit_id = data.get("unit_id");
        }
        await apiRequest(`admin/users/${user!.id}`, { method: "PATCH", body: JSON.stringify(body) }, session.csrf_token);
      }
      onSaved(creating ? "Akun dibuat. Sampaikan kata sandi awal melalui kanal yang aman." : "Akun diperbarui. Pengguna perlu masuk ulang.");
    } catch (e) { setError(errorText(e, "Akun belum dapat disimpan.")); }
    finally { setBusy(false); }
  }
  return <Box as="section" p="6" bg="white" border="1px solid #CBD5DD" borderRadius="xl" mb="6" boxShadow="0 8px 24px rgba(15,37,55,.06)">
    <Flex justify="space-between" align="center" mb="5"><Text fontWeight="600">{creating ? "Daftarkan akun staf" : `Ubah akun: ${user!.name}`}</Text><Button size="xs" variant="ghost" onClick={onClose} aria-label="Tutup"><X size={16} /></Button></Flex>
    {error && <Notice error>{error}</Notice>}
    {self && <Notice>Role dan menu akun Anda sendiri hanya dapat diubah oleh superadmin lain.</Notice>}
    <form onSubmit={submit}>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4" mb="5">
        <Field.Root required><Field.Label>Nama lengkap</Field.Label><Input name="name" defaultValue={user?.name} required maxLength={120} /></Field.Root>
        {creating && <Field.Root required><Field.Label>Email (untuk login)</Field.Label><Input name="email" type="email" autoComplete="off" required /></Field.Root>}
        {creating && <Field.Root required><Field.Label>Kata sandi awal</Field.Label><Input name="password" type="password" autoComplete="new-password" maxLength={72} required /><Field.HelperText>14–72 karakter.</Field.HelperText></Field.Root>}
        <Field.Root required><Field.Label>Role</Field.Label><NativeSelect.Root disabled={self}><NativeSelect.Field value={role} onChange={e => changeRole(e.target.value)}>
          {usable.map(r => <option key={r.code} value={r.code}>{r.name}{r.system && r.code !== "admin" ? " (bawaan)" : ""}</option>)}
        </NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root>{roleDef?.description && <Field.HelperText>{roleDef.description}</Field.HelperText>}</Field.Root>
        <Field.Root required><Field.Label>ID unit kerja (UUID)</Field.Label><Input name="unit_id" defaultValue={user?.unit_id ?? session.user.unit_id} required disabled={self} /></Field.Root>
      </Grid>
      <Box border="1px solid #DEE4E7" borderRadius="lg" p="4" mb="5" bg="#F9FAFB">
        <Text fontWeight="600" fontSize="13px" mb="2">Menu yang boleh dibuka akun ini</Text>
        <chakra.label display="flex" gap="2" alignItems="center" fontSize="13px" mb="1"><input type="radio" name="limit" checked={!limit} disabled={self} onChange={() => setLimit(false)} /> Semua menu dari role <b>{roleDef?.name ?? role}</b> ({menusOf(rolePerms).length} menu)</chakra.label>
        <chakra.label display="flex" gap="2" alignItems="center" fontSize="13px" mb={limit ? "4" : "0"}><input type="radio" name="limit" checked={limit} disabled={self} onChange={() => { setLimit(true); if (!user?.permissions) setPerms(new Set(rolePerms)); }} /> Pilih sendiri (batasi menu untuk akun ini)</chakra.label>
        {limit && !self && <PermissionPicker available={rolePerms} value={perms} onChange={setPerms} />}
      </Box>
      <HStack><Button type="submit" colorPalette="brand" size="sm" loading={busy}>{creating ? "Buat akun" : "Simpan perubahan"}</Button><Button size="sm" variant="ghost" onClick={onClose}>Batal</Button></HStack>
    </form>
  </Box>;
}

export function UsersPanel() {
  const session = useSession();
  if (session.mfa_setup_required || !session.permissions.includes("identity.users.read")) {
    return <Notice>Akses pengguna dan role belum tersedia untuk sesi ini.</Notice>;
  }
  return <UserDirectory key={session.user.id} />;
}

function UserDirectory() {
  const session = useSession();
  const canWrite = session.permissions.includes("identity.users.write");
  const [tab, setTab] = useState<"users" | "roles">("users");
  const [users, setUsers] = useState<User[]>([]), [roles, setRoles] = useState<Role[]>([]), [assignable, setAssignable] = useState<string[]>([]);
  const [error, setError] = useState(""), [message, setMessage] = useState(""), [filter, setFilter] = useState("");
  const [editUser, setEditUser] = useState<User | null | undefined>(undefined), [editRole, setEditRole] = useState<Role | null | undefined>(undefined);
  const load = useCallback(() => Promise.all([apiRequest<{ users: User[] }>("admin/users"), apiRequest<{ roles: Role[]; assignable: string[] }>("admin/roles")])
    .then(([u, r]) => { setError(""); setUsers(u.users ?? []); setRoles(r.roles ?? []); setAssignable(r.assignable ?? []); })
    .catch(e => setError(errorText(e, "Data belum dapat dimuat."))), []);
  useEffect(() => { void load(); }, [load]);
  const roleName = (code: string) => roles.find(r => r.code === code)?.name ?? roleLabel(code);
  async function toggle(user: User) {
    setError("");
    try { await apiRequest(`admin/users/${user.id}`, { method: "PATCH", body: JSON.stringify({ active: !user.active }) }, session.csrf_token); await load(); }
    catch (e) { setError(errorText(e, "Perubahan belum berhasil.")); }
  }
  function saved(msg: string) { setMessage(msg); setEditUser(undefined); setEditRole(undefined); void load(); }
  const q = filter.trim().toLowerCase();
  const shownUsers = users.filter(u => !q || `${u.name} ${u.email} ${roleName(u.role)}`.toLowerCase().includes(q));
  const hospitalRoles = roles.filter(r => !r.system || r.code === "admin"), builtinRoles = roles.filter(r => r.system && r.code !== "admin");
  const tabButton = (key: "users" | "roles", label: string, Icon: typeof Users, count: number) => <chakra.button type="button" onClick={() => setTab(key)} display="flex" alignItems="center" gap="2" px="4" py="2.5" fontSize="14px" fontWeight={tab === key ? "600" : "500"} color={tab === key ? "brand.800" : "#6C747A"} borderBottom="2px solid" borderColor={tab === key ? "brand.600" : "transparent"} mb="-1px"><Icon size={16} />{label}<Badge size="sm" variant="subtle">{count}</Badge></chakra.button>;
  const roleCard = (r: Role) => <Box key={r.code} p="5" bg="white" border="1px solid #DEE4E7" borderRadius="xl" opacity={r.active ? 1 : .6}>
    <Flex justify="space-between" gap="3" mb="2"><Box><Text fontWeight="600" fontSize="14px">{r.name}</Text><Text fontSize="11px" color="#838B91">{r.code} · {baseLabels[r.base_role] ?? "bawaan sistem"}</Text></Box>
      {canWrite && <Button size="xs" variant="outline" onClick={() => { setEditUser(undefined); setEditRole(r); window.scrollTo({ top: 0, behavior: "smooth" }); }}><Pencil size={13} />{r.editable ? "Ubah" : "Lihat"}</Button>}</Flex>
    {r.description && <Text fontSize="12px" color="#6C747A" mb="3" lineHeight="1.6">{r.description}</Text>}
    <Flex gap="1.5" flexWrap="wrap" mb="3">{menusOf(r.permissions).map(m => <Badge key={m} size="sm" variant="subtle" colorPalette="green">{m}</Badge>)}</Flex>
    <HStack fontSize="11px" color="#838B91" gap="3"><Text>{r.users} akun</Text><Text>{r.permissions.length} hak akses</Text>{r.system && <Badge size="xs">bawaan</Badge>}{!r.active && <Badge size="xs" colorPalette="red">nonaktif</Badge>}</HStack>
  </Box>;
  return <>
    <PageIntro eyebrow="ADMINISTRASI / PENGGUNA" title="Akun, role & hak akses." description="Superadmin mendaftarkan akun staf, memilih role-nya, dan menentukan menu yang boleh dibuka. Tautkan akun ke data staf pada menu Staf & privilege untuk kewenangan klinis."
      action={<HStack><Button variant="outline" bg="white" size="sm" onClick={() => void load()}><RefreshCw size={14} />Muat ulang</Button>
        {canWrite && (tab === "users" ? <Button colorPalette="brand" size="sm" onClick={() => { setEditRole(undefined); setEditUser(null); }}><Plus size={14} />Akun baru</Button> : <Button colorPalette="brand" size="sm" onClick={() => { setEditUser(undefined); setEditRole(null); }}><Plus size={14} />Role baru</Button>)}</HStack>} />
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}
    <HStack borderBottom="1px solid #DBE1E6" mb="6" gap="1">{tabButton("users", "Akun", Users, users.length)}{tabButton("roles", "Role & hak akses", ShieldCheck, roles.length)}</HStack>
    {canWrite && editUser !== undefined && <AccountEditor key={editUser?.id ?? "new"} user={editUser} roles={roles} onClose={() => setEditUser(undefined)} onSaved={saved} />}
    {canWrite && editRole !== undefined && <RoleEditor key={editRole?.code ?? "new"} role={editRole} assignable={assignable} onClose={() => setEditRole(undefined)} onSaved={saved} />}
    {tab === "users" ? <>
      <Input placeholder="Cari nama, email atau role…" value={filter} onChange={e => setFilter(e.target.value)} bg="white" size="sm" maxW="360px" mb="4" />
      <Box bg="white" border="1px solid #DBE1E6" borderRadius="xl" overflowX="auto"><Table.Root size="md"><Table.Header><Table.Row bg="#F3F5F7">
        <Table.ColumnHeader>Pengguna</Table.ColumnHeader><Table.ColumnHeader>Role</Table.ColumnHeader><Table.ColumnHeader>Menu</Table.ColumnHeader><Table.ColumnHeader>MFA</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader textAlign="right">Tindakan</Table.ColumnHeader>
      </Table.Row></Table.Header><Table.Body>
        {shownUsers.map(user => <Table.Row key={user.id}>
          <Table.Cell><Text fontWeight="500" fontSize="13px">{user.name}</Text><Text fontSize="11px" color="fg.muted">{user.email}</Text></Table.Cell>
          <Table.Cell fontSize="13px">{roleName(user.role)}</Table.Cell>
          <Table.Cell fontSize="12px">{user.permissions ? <Badge size="sm" colorPalette="orange" variant="subtle" title={user.permissions.map(permissionLabel).join(", ")}><KeyRound size={11} />Dibatasi · {menusOf(user.permissions).length} menu</Badge> : <Text color="#838B91">Ikut role</Text>}</Table.Cell>
          <Table.Cell fontSize="12px">{user.mfa_enabled ? "Aktif" : "—"}</Table.Cell>
          <Table.Cell><Badge size="sm" colorPalette={user.active ? "green" : "gray"}>{user.active ? "Aktif" : "Nonaktif"}</Badge></Table.Cell>
          <Table.Cell textAlign="right">{canWrite && <HStack justify="end" gap="1">
            <Button size="xs" variant="outline" onClick={() => { setEditRole(undefined); setEditUser(user); window.scrollTo({ top: 0, behavior: "smooth" }); }}><Pencil size={13} />Ubah</Button>
            {user.id !== session.user.id && <Button size="xs" variant="ghost" onClick={() => void toggle(user)}>{user.active ? "Nonaktifkan" : "Aktifkan"}</Button>}
          </HStack>}</Table.Cell>
        </Table.Row>)}
        {!shownUsers.length && <Table.Row><Table.Cell colSpan={6} color="fg.muted" py="10" textAlign="center">{error ? "Daftar pengguna belum tersedia untuk akses ini." : "Tidak ada akun yang cocok."}</Table.Cell></Table.Row>}
      </Table.Body></Table.Root></Box>
    </> : <>
      <Text fontSize="11px" fontWeight="700" letterSpacing="1.4px" color="#7B838A" mb="3">ROLE RUMAH SAKIT</Text>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr", xl: "repeat(3, 1fr)" }} gap="4" mb="8">{hospitalRoles.map(roleCard)}</Grid>
      <Text fontSize="11px" fontWeight="700" letterSpacing="1.4px" color="#7B838A" mb="3">ROLE BAWAAN KEUANGAN & BILLING (dikunci)</Text>
      <Grid templateColumns={{ base: "1fr", md: "1fr 1fr", xl: "repeat(3, 1fr)" }} gap="4">{builtinRoles.map(roleCard)}</Grid>
    </>}
  </>;
}
