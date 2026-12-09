"use client";

import { useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { useDetail, useList } from "@/features/billing/shared";
import { Datum, errorMessage, Pagination, Panel, shortID, timeLabel } from "./shared";

type Account = {
  id: string; code: string; name: string; category: string; normal_balance: string;
  status: "draft" | "submitted" | "active" | "retired"; version: number;
  created_by: string; last_edited_by: string; submitted_by?: string | null;
  reviewed_by?: string | null; reviewed_at?: string | null;
  retired_by?: string | null; retired_at?: string | null; retire_reason?: string | null;
};
type AccountEvent = { id: string; version: number; action: string; actor_id: string; reason?: string | null; created_at: string };

const categories = [
  { value: "asset", label: "Aset" }, { value: "liability", label: "Liabilitas" },
  { value: "equity", label: "Ekuitas" }, { value: "revenue", label: "Pendapatan" },
  { value: "expense", label: "Beban" },
];
const balances = [{ value: "debit", label: "Debit" }, { value: "credit", label: "Kredit" }];
const statuses: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", active: "Aktif", retired: "Dinonaktifkan" };
const actions: Record<string, string> = { created: "Draft dibuat", updated: "Draft diperbarui", submit: "Diajukan untuk review", approve: "Disetujui", return: "Dikembalikan untuk perbaikan", retire: "Dinonaktifkan" };
const labelOf = (items: { value: string; label: string }[], value: string) => items.find(item => item.value === value)?.label ?? value;
type Mode = { kind: "create" } | { kind: "edit"; account: Account } | { kind: "submit" | "approve" | "return" | "retire"; account: Account };

/** Daftar akun ini belum merupakan buku besar, dan tidak mengubah mapping yang ada. */
export function Accounts({ onDirty, onBusy }: { onDirty: (dirty: boolean) => void; onBusy: (busy: boolean) => void }) {
  const session = useSession();
  const canWrite = session.permissions.includes("finance.write"), canReview = session.permissions.includes("finance.review"), canRetire = session.permissions.includes("finance.account.retire");
  const [search, setSearch] = useState(""), [query, setQuery] = useState(""), [status, setStatus] = useState("");
  const [selectedID, setSelectedID] = useState(""), [revision, setRevision] = useState(0);
  const [mode, setMode] = useState<Mode | null>(null), [dirty, setDirtyState] = useState(false), [busy, setBusyState] = useState(false);
  const [error, setError] = useState(""), [message, setMessage] = useState("");
  const inFlight = useRef(false);
  const list = useList<Account>("finance/accounts", `&q=${encodeURIComponent(query)}${status ? `&status=${encodeURIComponent(status)}` : ""}`);
  const detail = useDetail<{ item: Account }>(`finance/accounts/${selectedID}`, revision, !!selectedID);
  const history = useList<AccountEvent>(`finance/accounts/${selectedID}/history`, "", !!selectedID);
  const row = detail.data?.item;
  const selfReview = row && [row.created_by, row.last_edited_by, row.submitted_by].includes(session.user.id);

  function setDirty(value: boolean) { setDirtyState(value); onDirty(value); }
  function setBusy(value: boolean) { setBusyState(value); onBusy(value); }
  function discard(): boolean {
    if (busy || inFlight.current) return false;
    if (dirty && !window.confirm("Ada isian akun yang belum disimpan. Abaikan perubahan ini?")) return false;
    setDirty(false); setMode(null); setError(""); return true;
  }
  function inspect(id: string) {
    if (!discard()) return;
    setMessage(""); setSelectedID(id); setRevision(value => value + 1); history.setOffset(0);
  }
  function begin(next: Mode) {
    if (!discard()) return;
    setMessage(""); setMode(next);
  }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!mode || inFlight.current) return;
    const data = new FormData(event.currentTarget);
    const text = (key: string) => String(data.get(key) ?? "").trim();
    let path = "finance/accounts", method = "POST";
    let payload: Record<string, string | number>;
    if (mode.kind === "create" || mode.kind === "edit") {
      const code = mode.kind === "create" ? text("code") : mode.account.code;
      const name = text("name"), category = text("category"), normalBalance = text("normal_balance");
      if (!/^[A-Za-z0-9_.-]{1,64}$/.test(code) || name.length < 2 || name.length > 200 ||
          !categories.some(item => item.value === category) || !balances.some(item => item.value === normalBalance)) {
        setError("Periksa kode akun, nama, jenis akun dan saldo normal sebelum menyimpan."); return;
      }
      if (mode.kind === "create") payload = { code, name, category, normal_balance: normalBalance };
      else { path += `/${mode.account.id}`; method = "PATCH"; payload = { version: mode.account.version, name, category, normal_balance: normalBalance }; }
    } else {
      path += `/${mode.account.id}/${mode.kind}`;
      payload = { version: mode.account.version };
      if (mode.kind === "retire" || mode.kind === "return") {
        const reason = text("reason");
        if (reason.length < 10 || reason.length > 1000) { setError("Alasan harus 10–1000 karakter."); return; }
        payload.reason = reason;
      }
    }
    inFlight.current = true; setBusy(true); setError("");
    try {
      const result = await apiRequest<{ item: Account }>(path, { method, body: JSON.stringify(payload) }, session.csrf_token);
      setDirty(false); setMode(null); setSelectedID(result.item.id); setRevision(value => value + 1); list.reload(); history.setOffset(0); history.reload();
      setMessage(mode.kind === "create" ? "Draft akun tersimpan." : mode.kind === "edit" ? "Draft akun diperbarui." : mode.kind === "submit" ? "Akun diajukan untuk review independen." : mode.kind === "approve" ? "Akun disetujui dan aktif." : mode.kind === "return" ? "Akun dikembalikan ke draft untuk diperbaiki." : "Akun dinonaktifkan dengan alasan dan riwayat.");
    } catch (problem) {
      setError(errorMessage(problem) + " Periksa versi akun dan hasil tersimpan sebelum mencoba lagi.");
    } finally { inFlight.current = false; setBusy(false); }
  }

  return <>
    <Panel title="Daftar akun / COA">
      <Text fontSize="sm" color="fg.muted" mb="4">Kelola akun sesuai kebijakan Finance. Akun ini belum mengubah mapping atau membukukan jurnal.</Text>
      <HStack gap="3" flexWrap="wrap" mb="4">
        {canWrite && <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => { if (discard()) { setSelectedID(""); setMessage(""); setMode({ kind: "create" }); } }}>Tambah akun</Button>}
        <Button size="sm" variant="outline" disabled={busy} loading={list.loading} onClick={() => { if (discard()) { setSelectedID(""); list.reload(); } }}>Muat ulang daftar</Button>
      </HStack>
      <form data-navigation-safe onSubmit={event => { event.preventDefault(); if (!discard()) return; setSelectedID(""); list.setOffset(0); if (query === search.trim()) list.reload(); else setQuery(search.trim()); }}>
        <HStack gap="3" align="end" flexWrap="wrap">
          <Field.Root maxW="300px"><Field.Label>Cari kode atau nama akun</Field.Label><Input name="account_search" value={search} onChange={event => setSearch(event.target.value)} maxLength={100} disabled={busy} /></Field.Root>
          <Field.Root maxW="220px"><Field.Label>Status akun</Field.Label><NativeSelect.Root disabled={busy}><NativeSelect.Field name="account_status" value={status} onChange={event => { if (!discard()) return; setSelectedID(""); list.setOffset(0); setStatus(event.target.value); }}><option value="">Semua status</option>{Object.entries(statuses).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
          <Button type="submit" size="sm" variant="outline" disabled={busy}>Cari akun</Button>
        </HStack>
      </form>
      {list.error && <Notice error>{list.error}</Notice>}
      {list.loading ? <Text role="status" fontSize="sm" py="4">Memuat akun…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="4">Belum ada akun pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Kode / nama</Table.ColumnHeader><Table.ColumnHeader>Jenis</Table.ColumnHeader><Table.ColumnHeader>Saldo normal</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{list.items.map(item => <Table.Row key={item.id}><Table.Cell>{item.code} · {item.name}</Table.Cell><Table.Cell>{labelOf(categories, item.category)}</Table.Cell><Table.Cell>{labelOf(balances, item.normal_balance)}</Table.Cell><Table.Cell>{statuses[item.status] ?? item.status}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={busy} onClick={() => inspect(item.id)}>Lihat akun</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}
      <Pagination offset={list.offset} count={list.items.length} busy={list.loading || busy} change={next => { if (discard()) { setSelectedID(""); list.setOffset(next); } }} />
    </Panel>
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}
    {detail.error && <Notice error>{detail.error}</Notice>}{detail.loading && <Text role="status" fontSize="sm" mb="4">Memuat rincian akun…</Text>}
    {row && <Panel title="Rincian akun">
      <Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4">
        <Datum label="Kode akun" value={row.code} /><Datum label="Nama akun" value={row.name} /><Datum label="Jenis akun" value={labelOf(categories, row.category)} />
        <Datum label="Saldo normal" value={labelOf(balances, row.normal_balance)} /><Datum label="Status / versi" value={`${statuses[row.status] ?? row.status} · v${row.version}`} /><Datum label="Waktu review" value={timeLabel(row.reviewed_at)} />
        {row.retired_at && <><Datum label="Waktu dinonaktifkan" value={timeLabel(row.retired_at)} /><Datum label="Alasan penonaktifan" value={row.retire_reason} /></>}
      </Grid>
      {row.status === "submitted" && selfReview && <Notice>Persetujuan memerlukan reviewer berbeda dari pembuat, editor dan pengaju.</Notice>}
      <HStack mt="5" gap="3" flexWrap="wrap">
        {row.status === "draft" && canWrite && <><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "edit", account: row })}>Ubah draft</Button><Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin({ kind: "submit", account: row })}>Ajukan review</Button></>}
        {row.status === "submitted" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfReview} onClick={() => begin({ kind: "approve", account: row })}>Tinjau persetujuan</Button><Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin({ kind: "return", account: row })}>Kembalikan untuk perbaikan</Button></>}
        {row.status === "active" && canRetire && <Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "retire", account: row })}>Tinjau penonaktifan</Button>}
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => { if (discard()) setSelectedID(""); }}>Tutup rincian</Button>
      </HStack>
    </Panel>}
    {row && <Panel title="Riwayat akun"><Text fontSize="sm" color="fg.muted" mb="4">Perubahan dan keputusan tetap tersimpan per versi.</Text>{history.error && <Notice error>{history.error}</Notice>}{history.loading ? <Text role="status" fontSize="sm">Memuat riwayat…</Text> : !history.items.length ? <Text fontSize="sm">Belum ada riwayat pada halaman ini.</Text> : history.items.map(item => <Box key={item.id} borderTopWidth="1px" py="3"><Text fontSize="sm">v{item.version} · {actions[item.action] ?? item.action} · {timeLabel(item.created_at)}</Text><Text fontSize="xs" color="fg.muted">Petugas {shortID(item.actor_id)}</Text>{item.reason && <Text fontSize="sm" mt="1">{item.reason}</Text>}</Box>)}<Pagination offset={history.offset} count={history.items.length} busy={history.loading || busy} change={next => { if (discard()) history.setOffset(next); }} /></Panel>}
    {mode && <Panel title={mode.kind === "create" ? "Akun baru" : mode.kind === "edit" ? "Ubah draft akun" : mode.kind === "submit" ? "Ajukan akun untuk review" : mode.kind === "approve" ? "Persetujuan akun" : mode.kind === "return" ? "Kembalikan akun untuk perbaikan" : "Nonaktifkan akun"}>
      <form key={`${mode.kind}:${mode.kind === "create" ? "new" : `${mode.account.id}:${mode.account.version}`}`} onSubmit={save} onChange={() => setDirty(true)}>
        <fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
          {(mode.kind === "create" || mode.kind === "edit") ? <Grid templateColumns={{ base: "1fr", md: "repeat(2,1fr)" }} gap="4">
            <Field.Root required><Field.Label>Kode akun</Field.Label><Input name="code" defaultValue={mode.kind === "edit" ? mode.account.code : ""} readOnly={mode.kind === "edit"} required pattern="[A-Za-z0-9_.-]{1,64}" maxLength={64} autoComplete="off" /><Field.HelperText>Kode tetap setelah disimpan; huruf, angka, titik, garis bawah atau tanda hubung.</Field.HelperText></Field.Root>
            <Field.Root required><Field.Label>Nama akun</Field.Label><Input name="name" defaultValue={mode.kind === "edit" ? mode.account.name : ""} required minLength={2} maxLength={200} autoComplete="off" /></Field.Root>
            <Field.Root required><Field.Label>Jenis akun</Field.Label><NativeSelect.Root><NativeSelect.Field name="category" aria-required="true" defaultValue={mode.kind === "edit" ? mode.account.category : ""}><option value="">Pilih jenis akun</option>{categories.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
            <Field.Root required><Field.Label>Saldo normal</Field.Label><NativeSelect.Root><NativeSelect.Field name="normal_balance" aria-required="true" defaultValue={mode.kind === "edit" ? mode.account.normal_balance : ""}><option value="">Pilih saldo normal</option>{balances.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root><Field.HelperText>Pilih sesuai kebijakan akun, termasuk akun kontra.</Field.HelperText></Field.Root>
          </Grid> : <>
            <Text fontSize="sm" mb="4">{mode.account.code} · {mode.account.name} · v{mode.account.version}</Text>
            {(mode.kind === "retire" || mode.kind === "return") && <Field.Root required><Field.Label>{mode.kind === "return" ? "Alasan pengembalian" : "Alasan penonaktifan"}</Field.Label><Textarea name="reason" required minLength={10} maxLength={1000} autoComplete="off" /><Field.HelperText>Minimal 10 karakter. Riwayat akun tetap tersimpan.</Field.HelperText></Field.Root>}
            <Box as="label" display="flex" gap="3" alignItems="start" my="5" fontSize="sm"><input type="checkbox" required /><span>Saya telah memeriksa akun, status, versi dan kewenangan tindakan ini.</span></Box>
          </>}
          <HStack mt="5" gap="3" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>{mode.kind === "create" || mode.kind === "edit" ? "Simpan draft akun" : mode.kind === "submit" ? "Konfirmasi pengajuan" : mode.kind === "approve" ? "Konfirmasi persetujuan" : mode.kind === "return" ? "Konfirmasi pengembalian" : "Konfirmasi penonaktifan"}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={discard}>Batal</Button></HStack>
        </fieldset>
      </form>
    </Panel>}
  </>;
}
