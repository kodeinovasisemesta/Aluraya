"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, HStack, Input, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, Panel, shortID, timeLabel } from "./shared";

type Cutoff = { id: string; account_id: string; cutoff_at: string; evidence_ref: string; status: "draft" | "submitted" | "approved"; version: number; created_by: string; last_edited_by: string; submitted_by?: string | null; reviewed_by?: string | null; reviewed_at?: string | null };
type History = { id: string; version: number; action: string; actor_id: string; reason?: string | null; created_at: string };
type Mode = "create" | "edit" | "submit" | "approve" | "return" | "cancel";
const timePattern = /^(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](?:\.[0-9]{1,6})?$/;
const datePattern = /^\d{4}-\d{2}-\d{2}$/;
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const statusLabels: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", approved: "Disetujui" };
const actionLabels: Record<string, string> = { created: "Draft dibuat", updated: "Draft diperbarui", submit: "Diajukan", approve: "Disetujui", return: "Dikembalikan", cancel: "Dibatalkan" };

// Preserve fractional seconds when an existing timestamp was entered via another client.
function clockWIB(value: string): string {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  const parts = new Intl.DateTimeFormat("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23" }).format(date);
  const fraction = value.match(/\.(\d{1,6})(?:Z|[+-]\d\d:\d\d)$/i)?.[1];
  return parts + (fraction && /[1-9]/.test(fraction) ? `.${fraction}` : "");
}

export function CashBankCutoff({ accountID, accountKind, openingDate, onDirty, onBusy, onChanged }: { accountID: string; accountKind: "cash" | "bank"; openingDate: string; onDirty: (value: boolean) => void; onBusy: (value: boolean) => void; onChanged: () => void }) {
  const session = useSession(), canWrite = session.permissions.includes("finance.write"), canReview = session.permissions.includes("finance.review");
  const [revision, setRevision] = useState(0), [offset, setOffset] = useState(0), [mode, setMode] = useState<Mode | null>(null), [dirty, setDirty] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState("");
  const [result, setResult] = useState<{ key: string; item?: Cutoff | null; error?: string }>({ key: "" });
  const [history, setHistory] = useState<{ key: string; items?: History[]; error?: string }>({ key: "" });
  const [clock, setClock] = useState(""), [evidence, setEvidence] = useState(""), [reason, setReason] = useState("");
  const inFlight = useRef(false), pending = useRef<{ signature: string; key: string } | null>(null);
  const key = `${accountID}:${revision}`, historyKey = `${key}:${offset}`;
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<{ item: Cutoff | null }>(`finance/cash-bank-accounts/${accountID}/cutoff`, { signal: controller.signal }).then(data => { if (controller.signal.aborted) return; const row = data?.item; if (row === null) { setResult({ key, item: null }); return; } if (!row || !uuid.test(row.id) || row.account_id !== accountID || !["draft", "submitted", "approved"].includes(row.status) || !Number.isInteger(row.version) || row.version < 1 || !Number.isFinite(Date.parse(row.cutoff_at)) || !uuid.test(row.created_by) || !uuid.test(row.last_edited_by) || typeof row.evidence_ref !== "string") { setResult({ key, error: "Data cutoff tidak lengkap atau tidak cocok. Perbarui sebelum bertindak." }); return; } setResult({ key, item: row }); }).catch(problem => { if (!controller.signal.aborted) setResult({ key, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [accountID, key]);
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<{ items: History[] }>(`finance/cash-bank-accounts/${accountID}/cutoff/history?limit=20&offset=${offset}`, { signal: controller.signal }).then(data => { if (!controller.signal.aborted) setHistory({ key: historyKey, items: data.items }); }).catch(problem => { if (!controller.signal.aborted) setHistory({ key: historyKey, error: errorMessage(problem) }); });
    return () => controller.abort();
  }, [accountID, historyKey, offset]);
  useEffect(() => { onDirty(dirty); return () => onDirty(false); }, [dirty, onDirty]);
  useEffect(() => { onBusy(busy); return () => onBusy(false); }, [busy, onBusy]);
  const loading = result.key !== key, item = loading ? undefined : result.item, events = history.key === historyKey ? history.items ?? [] : [], selfReview = item && [item.created_by, item.last_edited_by, item.submitted_by].includes(session.user.id);
  function close() { if (busy || inFlight.current) return false; if (dirty && !window.confirm("Abaikan isian cutoff yang belum disimpan?")) return false; setMode(null); setDirty(false); setError(""); return true; }
  function begin(next: Mode) { if (!close()) return; setMessage(""); setClock(next === "edit" && item ? clockWIB(item.cutoff_at) : ""); setEvidence(next === "edit" && item ? item.evidence_ref : ""); setReason(""); if (next === "create") pending.current = null; setMode(next); }
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!mode || inFlight.current) return;
    let path = `finance/cash-bank-accounts/${accountID}/cutoff`, method = "POST", payload: Record<string, string | number>;
    if (mode === "create" || mode === "edit") {
      const day = openingDate.slice(0, 10), evidenceText = evidence.trim();
      if (!datePattern.test(day) || !timePattern.test(clock) || evidenceText.length < 10 || evidenceText.length > 1000) { setError("Isi jam WIB dengan format jam:menit:detik dan referensi bukti 10–1000 karakter."); return; }
      payload = { cutoff_at: `${day}T${clock}+07:00`, evidence_ref: evidenceText };
      if (mode === "create") { const signature = JSON.stringify(payload); if (!pending.current || pending.current.signature !== signature) pending.current = { signature, key: crypto.randomUUID() }; payload.request_key = pending.current.key; }
      else { if (!item) return; method = "PATCH"; payload.version = item.version; }
    } else { if (!item) return; path += `/${mode}`; const trimmed = reason.trim(); if ((mode === "return" || mode === "cancel") && (trimmed.length < 10 || trimmed.length > 1000)) { setError("Alasan harus 10–1000 karakter."); return; } payload = { version: item.version, reason: mode === "return" || mode === "cancel" ? trimmed : "" }; }
    inFlight.current = true; setBusy(true); setError("");
    try { await apiRequest(path, { method, body: JSON.stringify(payload) }, session.csrf_token); pending.current = null; setMode(null); setDirty(false); setMessage("Tindakan cutoff tersimpan. Periksa status dan riwayat."); setRevision(v => v + 1); onChanged(); }
    catch (problem) { setError(`${errorMessage(problem)} Periksa status sebelum mencoba lagi; permintaan yang sama memakai kunci yang sama.`); }
    finally { inFlight.current = false; setBusy(false); }
  }
  return <Panel title={accountKind === "bank" ? "Cutoff saldo awal rekening bank" : "Cutoff saldo awal kas"}>
    <Notice>Tentukan batas waktu berdasarkan bukti saldo awal tanggal {openingDate.slice(0, 10)} WIB. Kejadian tepat pada batas digolongkan pada/setelah cutoff. Kejadian sebelum cutoff tidak otomatis terbukti tercakup dalam saldo awal. Penetapan tidak menghitung saldo atau membukukan jurnal.{accountKind === "bank" && " Waktu yang dibandingkan adalah waktu kejadian atau konfirmasi sumber provider, bukan waktu mutasi atau settlement rekening koran. Cutoff tidak membuktikan dana sudah masuk bank."}</Notice>
    {loading ? <Text role="status" mt="4">Memuat cutoff…</Text> : result.error ? <Notice error>{result.error}</Notice> : item ? <Box mt="4"><Text fontWeight="600">{statusLabels[item.status] ?? "Status tidak dikenal"} · v{item.version}</Text><Text fontSize="sm">Waktu cutoff: {openingDate.slice(0, 10)} {clockWIB(item.cutoff_at) || "tidak dapat dibaca"} WIB</Text><Text fontSize="sm">Referensi bukti: {item.evidence_ref}</Text>{item.status === "submitted" && selfReview && <Notice>Reviewer harus berbeda dari pembuat, editor terakhir dan pengaju.</Notice>}<HStack mt="3" flexWrap="wrap">{item.status === "draft" && canWrite && <><Button size="sm" variant="outline" disabled={busy} onClick={() => begin("edit")}>Ubah cutoff</Button><Button size="sm" colorPalette="brand" disabled={busy} onClick={() => begin("submit")}>Ajukan cutoff</Button></>}{item.status === "submitted" && canReview && <><Button size="sm" colorPalette="brand" disabled={busy || !!selfReview} onClick={() => begin("approve")}>Tinjau cutoff</Button><Button size="sm" variant="outline" disabled={busy || !!selfReview} onClick={() => begin("return")}>Kembalikan cutoff</Button></>}{item.status === "draft" && canWrite && <Button size="sm" variant="outline" disabled={busy} onClick={() => begin("cancel")}>Batalkan draft cutoff</Button>}</HStack>{item.status === "approved" && <Text mt="3" fontSize="sm">Cutoff yang disetujui belum dapat diubah atau dibatalkan pada tahap ini.</Text>}</Box> : canWrite ? <Button size="sm" colorPalette="brand" mt="4" disabled={busy} onClick={() => begin("create")}>Tetapkan cutoff</Button> : <Text mt="4" fontSize="sm">Belum ada cutoff aktif.</Text>}
    {message && <Notice>{message}</Notice>}{error && <Notice error>{error}</Notice>}
    {mode && <Box mt="4" borderWidth="1px" borderRadius="md" p="4"><form onSubmit={save} onChange={() => setDirty(true)}><fieldset disabled={busy} style={{ border: 0, padding: 0 }}>
      {mode === "create" || mode === "edit" ? <><Field.Root required><Field.Label>Jam cutoff pada {openingDate.slice(0, 10)} WIB</Field.Label><Input value={clock} onChange={event => setClock(event.target.value)} placeholder="00:00:00" required pattern="(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](?:\.[0-9]{1,6})?" /><Field.HelperText>Jam:menit:detik, hingga enam angka desimal detik; waktu kejadian tepat sama termasuk pada/setelah cutoff.</Field.HelperText></Field.Root><Field.Root required mt="3"><Field.Label>Referensi bukti cutoff</Field.Label><Textarea value={evidence} onChange={event => setEvidence(event.target.value)} minLength={10} maxLength={1000} required /><Field.HelperText>Jangan masukkan kredensial atau nomor rekening lengkap.</Field.HelperText></Field.Root></> : <><Text fontSize="sm">Cutoff v{item?.version} · {item && clockWIB(item.cutoff_at)} WIB</Text>{(mode === "return" || mode === "cancel") && <Field.Root required mt="3"><Field.Label>Alasan {mode === "cancel" ? "pembatalan" : "pengembalian"}</Field.Label><Textarea value={reason} onChange={event => setReason(event.target.value)} minLength={10} maxLength={1000} required /></Field.Root>}<Box as="label" display="flex" gap="3" my="4" fontSize="sm"><input type="checkbox" required /><span>Saya memeriksa waktu WIB, batas inklusif, bukti dan kewenangan tindakan.</span></Box></>}
      <HStack mt="4"><Button type="submit" size="sm" colorPalette="brand" loading={busy}>Konfirmasi</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={close}>Batal</Button></HStack>
    </fieldset></form></Box>}
    <Text mt="5" fontWeight="600" fontSize="sm">Riwayat cutoff</Text>{history.key !== historyKey ? <Text role="status" fontSize="sm">Memuat riwayat…</Text> : history.error ? <Notice error>{history.error}</Notice> : !events.length ? <Text fontSize="sm">Belum ada riwayat pada halaman ini.</Text> : events.map(entry => <Box key={entry.id} borderTopWidth="1px" py="2"><Text fontSize="sm">v{entry.version} · {actionLabels[entry.action] ?? entry.action} · {timeLabel(entry.created_at)}</Text><Text fontSize="xs">Petugas {shortID(entry.actor_id)}</Text>{entry.reason && <Text fontSize="sm">{entry.reason}</Text>}</Box>)}
    <HStack mt="3"><Button size="xs" variant="outline" disabled={busy || offset === 0} onClick={() => { if (close()) setOffset(Math.max(0, offset - 20)); }}>Sebelumnya</Button><Text fontSize="xs">Halaman {Math.floor(offset / 20) + 1}</Text><Button size="xs" variant="outline" disabled={busy || events.length < 20} onClick={() => { if (close()) setOffset(offset + 20); }}>Berikutnya</Button></HStack>
  </Panel>;
}
