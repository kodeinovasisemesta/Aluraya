"use client";

import { useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Table, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { useDetail, useList } from "@/features/billing/shared";
import { Datum, errorMessage, Pagination, Panel, shortID, timeLabel } from "./shared";
import { validPeriodRange } from "./period-date";

type Period = {
  id: string; code: string; name: string; start_date: string; end_date: string;
  status: "draft" | "submitted" | "open" | "closed" | "cancelled"; book_requested_by?: string | null; version: number;
  created_by: string; last_edited_by: string; submitted_by?: string | null;
  reviewed_by?: string | null; reviewed_at?: string | null;
  cancelled_by?: string | null; cancelled_at?: string | null; cancel_reason?: string | null;
};
type PeriodEvent = { id: string; version: number; action: string; actor_id: string; reason?: string | null; created_at: string };
type Mode = { kind: "create" } | { kind: "edit"; period: Period } | { kind: "submit" | "approve" | "return" | "cancel"; period: Period };
const statuses: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", open: "Terbuka", closed: "Tertutup", cancelled: "Penetapan dibatalkan" };
const actions: Record<string, string> = { created: "Draft dibuat", updated: "Draft diperbarui", submit: "Diajukan untuk review", approve: "Disetujui", return: "Dikembalikan untuk perbaikan", cancel: "Penetapan dibatalkan",
  "close-request": "Penutupan diajukan", "close-approve": "Buku ditutup", "close-return": "Penutupan dikembalikan",
  "reopen-request": "Pembukaan kembali diajukan", "reopen-approve": "Buku dibuka kembali", "reopen-return": "Pembukaan kembali dikembalikan" };

/** Definisi periode hanya metadata, belum membuat jurnal atau menutup buku. */
export function Periods({ onDirty, onBusy }: { onDirty: (dirty: boolean) => void; onBusy: (busy: boolean) => void }) {
  const session = useSession();
  const canWrite = session.permissions.includes("finance.write"), canReview = session.permissions.includes("finance.review");
  const [search, setSearch] = useState(""), [query, setQuery] = useState(""), [status, setStatus] = useState("");
  const [selectedID, setSelectedID] = useState(""), [revision, setRevision] = useState(0);
  const [mode, setMode] = useState<Mode | null>(null), [dirty, setDirtyState] = useState(false), [busy, setBusyState] = useState(false);
  const [error, setError] = useState(""), [message, setMessage] = useState("");
  const inFlight = useRef(false);
  const list = useList<Period>("finance/periods", `&q=${encodeURIComponent(query)}${status ? `&status=${encodeURIComponent(status)}` : ""}`);
  const detail = useDetail<{ item: Period }>(`finance/periods/${selectedID}`, revision, !!selectedID);
  const history = useList<PeriodEvent>(`finance/periods/${selectedID}/history`, "", !!selectedID);
  const row = detail.data?.item;
  const selfReview = row && [row.created_by, row.last_edited_by, row.submitted_by].includes(session.user.id);

  function setDirty(value: boolean) { setDirtyState(value); onDirty(value); }
  function setBusy(value: boolean) { setBusyState(value); onBusy(value); }
  function discard(): boolean {
    if (busy || inFlight.current) return false;
    if (dirty && !window.confirm("Ada isian periode yang belum disimpan. Abaikan perubahan ini?")) return false;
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
    let path = "finance/periods", method = "POST";
    let payload: Record<string, string | number>;
    if (mode.kind === "create" || mode.kind === "edit") {
      const code = mode.kind === "create" ? text("code") : mode.period.code;
      const name = text("name"), start = text("start_date"), end = text("end_date");
      if (!/^[A-Za-z0-9_.-]{1,64}$/.test(code) || name.length < 2 || name.length > 200 || !validPeriodRange(start, end)) {
        setError("Periksa kode, nama, tanggal mulai dan tanggal akhir periode. Akhir tidak boleh sebelum awal."); return;
      }
      if (mode.kind === "create") payload = { code, name, start_date: start, end_date: end };
      else { path += `/${mode.period.id}`; method = "PATCH"; payload = { version: mode.period.version, name, start_date: start, end_date: end }; }
    } else {
      path += `/${mode.period.id}/${mode.kind}`;
      payload = { version: mode.period.version };
      if (mode.kind === "cancel" || mode.kind === "return") {
        const reason = text("reason");
        if (reason.length < 10 || reason.length > 1000) { setError("Alasan harus 10–1000 karakter."); return; }
        payload.reason = reason;
      }
    }
    inFlight.current = true; setBusy(true); setError("");
    try {
      const result = await apiRequest<{ item: Period }>(path, { method, body: JSON.stringify(payload) }, session.csrf_token);
      setDirty(false); setMode(null); setSelectedID(result.item.id); setRevision(value => value + 1); list.reload(); history.setOffset(0); history.reload();
      setMessage(mode.kind === "create" ? "Draft periode tersimpan." : mode.kind === "edit" ? "Draft periode diperbarui." : mode.kind === "submit" ? "Periode diajukan untuk review independen." : mode.kind === "approve" ? "Periode disetujui dan terbuka sebagai metadata." : mode.kind === "return" ? "Periode dikembalikan ke draft untuk diperbaiki." : "Penetapan periode dibatalkan dengan alasan dan riwayat.");
    } catch (problem) {
      setError(errorMessage(problem) + " Periksa tanggal, versi dan hasil tersimpan sebelum mencoba lagi.");
    } finally { inFlight.current = false; setBusy(false); }
  }

  return <>
    <Panel title="Periode akuntansi">
      <Text fontSize="sm" color="fg.muted" mb="4">Periode disimpan sebagai tanggal kalender WIB, dengan hari mulai dan akhir termasuk. Kelola penutupan dan pembukaan kembali melalui menu Tutup buku.</Text>
      <HStack gap="3" flexWrap="wrap" mb="4">
        {canWrite && <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => { if (discard()) { setSelectedID(""); setMessage(""); setMode({ kind: "create" }); } }}>Tambah periode</Button>}
        <Button size="sm" variant="outline" disabled={busy} loading={list.loading} onClick={() => { if (discard()) { setSelectedID(""); list.reload(); } }}>Muat ulang daftar</Button>
      </HStack>
      <form data-navigation-safe onSubmit={event => { event.preventDefault(); if (!discard()) return; setSelectedID(""); list.setOffset(0); if (query === search.trim()) list.reload(); else setQuery(search.trim()); }}>
        <HStack gap="3" align="end" flexWrap="wrap">
          <Field.Root maxW="300px"><Field.Label>Cari kode atau nama periode</Field.Label><Input name="period_search" value={search} onChange={event => setSearch(event.target.value)} maxLength={100} disabled={busy} /></Field.Root>
          <Field.Root maxW="220px"><Field.Label>Status periode</Field.Label><NativeSelect.Root disabled={busy}><NativeSelect.Field name="period_status" value={status} onChange={event => { if (!discard()) return; setSelectedID(""); list.setOffset(0); setStatus(event.target.value); }}><option value="">Semua status</option>{Object.entries(statuses).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>
          <Button type="submit" size="sm" variant="outline" disabled={busy}>Cari periode</Button>
        </HStack>
      </form>
      {list.error && <Notice error>{list.error}</Notice>}
      {list.loading ? <Text role="status" fontSize="sm" py="4">Memuat periode…</Text> : !list.error && !list.items.length ? <Text fontSize="sm" py="4">Belum ada periode pada halaman ini.</Text> : <Box overflowX="auto" mt="4"><Table.Root size="sm"><Table.Header><Table.Row><Table.ColumnHeader>Kode / nama</Table.ColumnHeader><Table.ColumnHeader>Mulai (WIB)</Table.ColumnHeader><Table.ColumnHeader>Akhir (WIB)</Table.ColumnHeader><Table.ColumnHeader>Status</Table.ColumnHeader><Table.ColumnHeader>Aksi</Table.ColumnHeader></Table.Row></Table.Header><Table.Body>{list.items.map(item => <Table.Row key={item.id}><Table.Cell>{item.code} · {item.name}</Table.Cell><Table.Cell>{item.start_date}</Table.Cell><Table.Cell>{item.end_date}</Table.Cell><Table.Cell>{statuses[item.status] ?? item.status}</Table.Cell><Table.Cell><Button size="xs" variant="outline" disabled={busy} onClick={() => inspect(item.id)}>Lihat periode</Button></Table.Cell></Table.Row>)}</Table.Body></Table.Root></Box>}
      <Pagination offset={list.offset} count={list.items.length} busy={list.loading || busy} change={next => { if (discard()) { setSelectedID(""); list.setOffset(next); } }} />
    </Panel>
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}
    {detail.error && <Notice error>{detail.error}</Notice>}{detail.loading && <Text role="status" fontSize="sm" mb="4">Memuat rincian periode…</Text>}
    {row && <Panel title="Rincian periode">
      <Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4">
        <Datum label="Kode periode" value={row.code} /><Datum label="Nama periode" value={row.name} />
        <Datum label="Tanggal mulai (WIB)" value={row.start_date} /><Datum label="Tanggal akhir (WIB)" value={row.end_date} />
        <Datum label="Status / versi" value={`${statuses[row.status] ?? row.status} · v${row.version}`} /><Datum label="Waktu review" value={timeLabel(row.reviewed_at)} />
        {row.cancelled_at && <><Datum label="Waktu pembatalan penetapan" value={timeLabel(row.cancelled_at)} /><Datum label="Alasan pembatalan" value={row.cancel_reason} /></>}
      </Grid>
      {row.status === "submitted" && selfReview && <Notice>Review memerlukan reviewer berbeda dari pembuat, editor dan pengaju.</Notice>}
      <HStack mt="5" gap="3" flexWrap="wrap">
        {row.status === "draft" && canWrite && <><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "edit", period: row })}>Ubah draft</Button><Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin({ kind: "submit", period: row })}>Ajukan review</Button></>}
        {row.status === "submitted" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfReview} onClick={() => begin({ kind: "approve", period: row })}>Tinjau persetujuan</Button><Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin({ kind: "return", period: row })}>Kembalikan untuk perbaikan</Button></>}
        {row.status === "open" && !row.book_requested_by && canReview && <Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin({ kind: "cancel", period: row })}>Tinjau pembatalan penetapan</Button>}
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => { if (discard()) setSelectedID(""); }}>Tutup rincian</Button>
      </HStack>
    </Panel>}
    {row && <Panel title="Riwayat periode"><Text fontSize="sm" color="fg.muted" mb="4">Perubahan dan keputusan tersimpan per versi.</Text>{history.error && <Notice error>{history.error}</Notice>}{history.loading ? <Text role="status" fontSize="sm">Memuat riwayat…</Text> : !history.items.length ? <Text fontSize="sm">Belum ada riwayat pada halaman ini.</Text> : history.items.map(item => <Box key={item.id} borderTopWidth="1px" py="3"><Text fontSize="sm">v{item.version} · {actions[item.action] ?? item.action} · {timeLabel(item.created_at)}</Text><Text fontSize="xs" color="fg.muted">Petugas {shortID(item.actor_id)}</Text>{item.reason && <Text fontSize="sm" mt="1">{item.reason}</Text>}</Box>)}<Pagination offset={history.offset} count={history.items.length} busy={history.loading || busy} change={next => { if (discard()) history.setOffset(next); }} /></Panel>}
    {mode && <Panel title={mode.kind === "create" ? "Periode baru" : mode.kind === "edit" ? "Ubah draft periode" : mode.kind === "submit" ? "Ajukan periode untuk review" : mode.kind === "approve" ? "Persetujuan periode" : mode.kind === "return" ? "Kembalikan periode untuk perbaikan" : "Batalkan penetapan periode"}>
      <form key={`${mode.kind}:${mode.kind === "create" ? "new" : `${mode.period.id}:${mode.period.version}`}`} onSubmit={save} onChange={() => setDirty(true)}>
        <fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
          {(mode.kind === "create" || mode.kind === "edit") ? <Grid templateColumns={{ base: "1fr", md: "repeat(2,1fr)" }} gap="4">
            <Field.Root required><Field.Label>Kode periode</Field.Label><Input name="code" defaultValue={mode.kind === "edit" ? mode.period.code : ""} readOnly={mode.kind === "edit"} required pattern="[A-Za-z0-9_.-]{1,64}" maxLength={64} autoComplete="off" /><Field.HelperText>Kode tetap setelah disimpan.</Field.HelperText></Field.Root>
            <Field.Root required><Field.Label>Nama periode</Field.Label><Input name="name" defaultValue={mode.kind === "edit" ? mode.period.name : ""} required minLength={2} maxLength={200} autoComplete="off" /></Field.Root>
            <Field.Root required><Field.Label>Tanggal mulai (WIB)</Field.Label><Input name="start_date" type="date" min="1900-01-01" max="9998-12-31" defaultValue={mode.kind === "edit" ? mode.period.start_date : ""} required /></Field.Root>
            <Field.Root required><Field.Label>Tanggal akhir (WIB)</Field.Label><Input name="end_date" type="date" min="1900-01-01" max="9998-12-31" defaultValue={mode.kind === "edit" ? mode.period.end_date : ""} required /><Field.HelperText>Hari akhir termasuk dalam periode.</Field.HelperText></Field.Root>
          </Grid> : <>
            <Text fontSize="sm" mb="4">{mode.period.code} · {mode.period.name} · {mode.period.start_date}–{mode.period.end_date} · v{mode.period.version}</Text>
            {(mode.kind === "cancel" || mode.kind === "return") && <Field.Root required><Field.Label>{mode.kind === "return" ? "Alasan pengembalian" : "Alasan pembatalan penetapan"}</Field.Label><Textarea name="reason" required minLength={10} maxLength={1000} autoComplete="off" /><Field.HelperText>Minimal 10 karakter. Riwayat periode tetap tersimpan.</Field.HelperText></Field.Root>}
            {mode.kind === "approve" && <Text fontSize="sm" mb="3">Periode terbuka tidak boleh bertumpang tindih dengan periode lain; server memeriksa kembali saat persetujuan.</Text>}
            <Box as="label" display="flex" gap="3" alignItems="start" my="5" fontSize="sm"><input type="checkbox" required /><span>Saya telah memeriksa periode, status, versi dan kewenangan tindakan ini.</span></Box>
          </>}
          <HStack mt="5" gap="3" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>{mode.kind === "create" || mode.kind === "edit" ? "Simpan draft periode" : mode.kind === "submit" ? "Konfirmasi pengajuan" : mode.kind === "approve" ? "Konfirmasi persetujuan" : mode.kind === "return" ? "Konfirmasi pengembalian" : "Konfirmasi pembatalan penetapan"}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={discard}>Batal</Button></HStack>
        </fieldset>
      </form>
    </Panel>}
  </>;
}
