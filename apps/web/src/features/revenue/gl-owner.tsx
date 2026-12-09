"use client";

import { useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { useDetail, useList } from "@/features/billing/shared";
import { Datum, errorMessage, Pagination, Panel, shortID, timeLabel } from "./shared";

type Owner = {
  id: string; mode: "native" | "erp"; reason: string; evidence_ref: string;
  status: "draft" | "submitted" | "approved"; version: number;
  created_by: string; last_edited_by: string; submitted_by?: string | null;
  reviewed_by?: string | null; reviewed_at?: string | null;
};
type OwnerEvent = { id: string; version: number; action: string; actor_id: string; reason?: string | null; snapshot?: { mode?: string; evidence_ref?: string; reason?: string } | null; created_at: string };
type OwnerGuard = { locked: boolean; binding_count: number; checked_at: string };
type OwnerDetail = { item: Owner | null; guard: OwnerGuard };
type Mode = { kind: "create" } | { kind: "edit" | "submit" | "approve" | "return" | "reopen"; owner: Owner };
const statuses: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", approved: "Disetujui" };
const actions: Record<string, string> = { created: "Draft dibuat", updated: "Draft diperbarui", submit: "Diajukan untuk review", approve: "Disetujui", return: "Dikembalikan untuk perbaikan", reopen: "Dibuka kembali sebagai draft" };
const modes: Record<string, string> = { native: "Aluraya native", erp: "ERP eksternal" };
const length = (text: string) => Array.from(text).length;

export function GLOwner({ onDirty, onBusy }: { onDirty: (dirty: boolean) => void; onBusy: (busy: boolean) => void }) {
  const session = useSession(), canWrite = session.permissions.includes("finance.write"), canReview = session.permissions.includes("finance.review");
  const [revision, setRevision] = useState(0), [mode, setMode] = useState<Mode | null>(null);
  const [dirty, setDirtyState] = useState(false), [busy, setBusyState] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState("");
  const inFlight = useRef(false);
  const detail = useDetail<OwnerDetail>("finance/gl-owner", revision);
  const owner = detail.data?.item ?? null;
  const rawGuard = detail.data?.guard;
  // Missing or malformed guard data must never enable a state-changing action.
  const guard = rawGuard && typeof rawGuard.locked === "boolean" && Number.isSafeInteger(rawGuard.binding_count) && rawGuard.binding_count >= 0 && typeof rawGuard.checked_at === "string" && Number.isFinite(Date.parse(rawGuard.checked_at)) && rawGuard.locked === (rawGuard.binding_count > 0) ? rawGuard : null;
  const history = useList<OwnerEvent>("finance/gl-owner/history", "", !!owner);
  const selfReview = owner && [owner.created_by, owner.last_edited_by, owner.submitted_by].includes(session.user.id);
  const selfReopen = owner && owner.reviewed_by === session.user.id;
  function setDirty(value: boolean) { setDirtyState(value); onDirty(value); }
  function setBusy(value: boolean) { setBusyState(value); onBusy(value); }
  function discard() {
    if (busy || inFlight.current) return false;
    if (dirty && !window.confirm("Ada isian keputusan yang belum disimpan. Abaikan perubahan ini?")) return false;
    setDirty(false); setMode(null); setError(""); return true;
  }
  function begin(next: Mode) { if (!discard()) return; setMessage(""); setMode(next); }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!mode || inFlight.current) return;
    const data = new FormData(event.currentTarget), text = (key: string) => String(data.get(key) ?? "").trim();
    let path = "finance/gl-owner", method = "POST", payload: Record<string, string | number>;
    if (mode.kind === "create" || mode.kind === "edit") {
      const choice = text("mode"), reason = text("reason"), evidence = text("evidence_ref");
      if ((choice !== "native" && choice !== "erp") || length(reason) < 10 || length(reason) > 1000 || length(evidence) < 1 || length(evidence) > 200) {
        setError("Pilih pemilik, isi alasan 10–1000 karakter dan referensi bukti 1–200 karakter."); return;
      }
      payload = { mode: choice, reason, evidence_ref: evidence };
      if (mode.kind === "edit") { method = "PATCH"; payload.version = mode.owner.version; }
    } else {
      path += `/${mode.kind}`; payload = { version: mode.owner.version };
      if (mode.kind === "return" || mode.kind === "reopen") {
        const reason = text("reason");
        if (length(reason) < 10 || length(reason) > 1000) { setError("Alasan harus 10–1000 karakter."); return; }
        payload.reason = reason;
      }
    }
    inFlight.current = true; setBusy(true); setError("");
    try {
      await apiRequest<{ item: Owner }>(path, { method, body: JSON.stringify(payload) }, session.csrf_token);
      setDirty(false); setMode(null); setRevision(value => value + 1); history.setOffset(0); history.reload();
      setMessage(mode.kind === "create" ? "Draft keputusan tersimpan." : mode.kind === "edit" ? "Draft keputusan diperbarui." : mode.kind === "submit" ? "Keputusan diajukan untuk review independen." : mode.kind === "approve" ? "Keputusan dicatat sebagai disetujui; posting dan integrasi tetap belum aktif." : mode.kind === "return" ? "Keputusan dikembalikan untuk perbaikan." : "Persetujuan dicabut dan keputusan dibuka kembali sebagai draft.");
    } catch (problem) {
      setError(errorMessage(problem) + " Periksa versi dan hasil tersimpan sebelum mencoba lagi.");
    } finally { inFlight.current = false; setBusy(false); }
  }
  return <>
    <Panel title="Pemilik buku besar">
      <Notice>Keputusan ini hanya mencatat pilihan pemilik buku besar untuk fasilitas. Persetujuan tidak mengaktifkan posting, buku besar, atau koneksi ERP.</Notice>
      {detail.error && <Notice error>{detail.error}</Notice>}
      {detail.loading ? <Text role="status" fontSize="sm" mt="4">Memuat keputusan…</Text> : detail.data && !owner ? <><Text mt="4" fontWeight="600">Belum ditetapkan</Text><Text fontSize="sm" color="fg.muted">Belum ada keputusan pemilik buku besar untuk fasilitas ini.</Text></> : null}
      {detail.data && (guard ? <Box mt="4" p="4" borderWidth="1px" borderRadius="lg" aria-live="polite"><Text fontWeight="600" fontSize="sm">{guard.locked ? "Pemilik terikat" : "Belum ada ikatan pencatatan"}</Text><Text fontSize="sm" mt="1">{guard.locked ? `${guard.binding_count} catatan ikatan pencatatan. Keputusan tidak dapat dibuka kembali selama ikatan tersebut ada.` : "Belum ada ikatan pencatatan untuk fasilitas ini."}</Text><Text fontSize="xs" color="fg.muted" mt="2">Diperiksa {timeLabel(guard.checked_at)}. Kondisi dapat berubah; sistem memeriksa ulang saat tindakan dilakukan. Catatan ikatan perlu dicocokkan dengan transaksi sebenarnya dan bukan bukti posting atau pengiriman ERP.</Text></Box> : <Notice error>Status pengikat tidak tersedia. Muat ulang sebelum membuka kembali keputusan.</Notice>)}
      {owner && <><Grid templateColumns={{ base: "1fr", md: "repeat(3,1fr)" }} gap="4" mt="4"><Datum label="Pilihan pemilik" value={modes[owner.mode] ?? owner.mode} /><Datum label="Status / versi" value={`${statuses[owner.status] ?? owner.status} · v${owner.version}`} /><Datum label="Waktu review" value={timeLabel(owner.reviewed_at)} /><Datum label="Alasan" value={owner.reason} /><Datum label="Referensi bukti" value={owner.evidence_ref} /></Grid>
        {owner.status !== "approved" && <Text fontSize="sm" mt="4">Pemilik belum ditetapkan; pilihan ini masih dalam proses review.</Text>}
        {owner.status === "submitted" && selfReview && <Notice>Review memerlukan petugas berbeda dari pembuat, editor terakhir dan pengaju.</Notice>}
        {owner.status === "approved" && selfReopen && <Notice>Pembukaan kembali memerlukan petugas berbeda dari reviewer keputusan terakhir.</Notice>}
      </>}
      <HStack mt="5" gap="3" flexWrap="wrap">
        {!detail.loading && !detail.error && !owner && canWrite && <Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin({ kind: "create" })}>Buat draft keputusan</Button>}
        {owner?.status === "draft" && canWrite && <><Button size="sm" variant="outline" disabled={busy} onClick={() => begin({ kind: "edit", owner })}>Ubah draft</Button><Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin({ kind: "submit", owner })}>Ajukan review</Button></>}
        {owner?.status === "submitted" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfReview} onClick={() => begin({ kind: "approve", owner })}>Tinjau persetujuan</Button><Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin({ kind: "return", owner })}>Kembalikan untuk perbaikan</Button></>}
        {owner?.status === "approved" && canReview && <Button size="sm" variant="outline" disabled={busy || !!selfReopen || !guard || guard.locked} onClick={() => begin({ kind: "reopen", owner })}>Buka kembali keputusan</Button>}
        <Button size="sm" variant="outline" disabled={busy} onClick={() => { if (discard()) { setMessage(""); setRevision(v => v + 1); history.reload(); } }}>Muat ulang</Button>
      </HStack>
    </Panel>
    {error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}
    {owner && <Panel title="Riwayat keputusan"><Text fontSize="sm" color="fg.muted" mb="4">Setiap perubahan dan keputusan tersimpan per versi.</Text>{history.error && <Notice error>{history.error}</Notice>}{history.loading ? <Text role="status" fontSize="sm">Memuat riwayat…</Text> : !history.items.length ? <Text fontSize="sm">Belum ada riwayat pada halaman ini.</Text> : history.items.map(item => <Box key={item.id} borderTopWidth="1px" py="3"><Text fontSize="sm">v{item.version} · {actions[item.action] ?? item.action} · {timeLabel(item.created_at)}</Text><Text fontSize="xs" color="fg.muted">Petugas {shortID(item.actor_id)}</Text>{item.snapshot && <><Text fontSize="sm" mt="1">Pemilik: {modes[item.snapshot.mode ?? ""] ?? item.snapshot.mode ?? "—"} · Bukti: {item.snapshot.evidence_ref || "—"}</Text>{item.snapshot.reason && <Text fontSize="sm">Alasan keputusan: {item.snapshot.reason}</Text>}</>}{item.reason && <Text fontSize="sm" mt="1">Alasan tindakan: {item.reason}</Text>}</Box>)}<Pagination offset={history.offset} count={history.items.length} busy={history.loading || busy} change={next => { if (discard()) history.setOffset(next); }} /></Panel>}
    {mode && <Panel title={mode.kind === "create" ? "Buat draft keputusan" : mode.kind === "edit" ? "Ubah draft keputusan" : mode.kind === "submit" ? "Ajukan keputusan untuk review" : mode.kind === "approve" ? "Review keputusan" : mode.kind === "return" ? "Kembalikan keputusan untuk perbaikan" : "Buka kembali keputusan"}>
      <form key={`${mode.kind}:${mode.kind === "create" ? "new" : `${mode.owner.id}:${mode.owner.version}`}`} onSubmit={save} onChange={() => setDirty(true)}><fieldset disabled={busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        {(mode.kind === "create" || mode.kind === "edit") ? <Grid templateColumns={{ base: "1fr", md: "repeat(2,1fr)" }} gap="4">
          <Field.Root required><Field.Label>Pemilik buku besar</Field.Label><NativeSelect.Root><NativeSelect.Field name="mode" defaultValue={mode.kind === "edit" ? mode.owner.mode : ""}><option value="">Pilih pemilik</option><option value="native">Aluraya native</option><option value="erp">ERP eksternal</option></NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root><Field.HelperText>Catatan pilihan, bukan aktivasi sistem.</Field.HelperText></Field.Root>
          <Field.Root required><Field.Label>Referensi bukti</Field.Label><Input name="evidence_ref" defaultValue={mode.kind === "edit" ? mode.owner.evidence_ref : ""} required minLength={1} maxLength={200} autoComplete="off" /><Field.HelperText>Nomor dokumen atau referensi persetujuan. Jangan masukkan kata sandi, token atau kredensial.</Field.HelperText></Field.Root>
          <Field.Root required gridColumn={{ base: "auto", md: "span 2" }}><Field.Label>Alasan keputusan</Field.Label><Textarea name="reason" defaultValue={mode.kind === "edit" ? mode.owner.reason : ""} required minLength={10} maxLength={1000} /><Field.HelperText>Jelaskan alasan pilihan (10–1000 karakter).</Field.HelperText></Field.Root>
        </Grid> : <><Text fontSize="sm" mb="4">{modes[mode.owner.mode]} · {statuses[mode.owner.status]} · versi {mode.owner.version}</Text><Text fontSize="sm" mb="3">Alasan: {mode.owner.reason}. Bukti: {mode.owner.evidence_ref}.</Text>{mode.kind === "reopen" && <Notice>Persetujuan dicabut dan keputusan menjadi draft. Pengajuan dan review independen perlu diulang.</Notice>}{(mode.kind === "return" || mode.kind === "reopen") && <Field.Root required><Field.Label>{mode.kind === "return" ? "Alasan pengembalian" : "Alasan membuka kembali"}</Field.Label><Textarea name="reason" required minLength={10} maxLength={1000} /><Field.HelperText>Isi 10–1000 karakter.</Field.HelperText></Field.Root>}<Box as="label" display="flex" gap="3" alignItems="start" my="5" fontSize="sm"><input type="checkbox" required /><span>Saya telah memeriksa pilihan, bukti, versi dan kewenangan tindakan ini.</span></Box></>}
        <HStack mt="5" gap="3" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>{mode.kind === "create" || mode.kind === "edit" ? "Simpan draft keputusan" : mode.kind === "submit" ? "Konfirmasi pengajuan" : mode.kind === "approve" ? "Konfirmasi persetujuan" : mode.kind === "return" ? "Konfirmasi pengembalian" : "Konfirmasi buka kembali"}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={discard}>Batal</Button></HStack>
      </fieldset></form>
    </Panel>}
  </>;
}
