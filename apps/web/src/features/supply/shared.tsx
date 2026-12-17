"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { Box, Button, Field, Grid, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import type { ListResult, ReferenceData } from "./types";

export const emptyReferences: ReferenceData = { items: [], locations: [], batches: [], drugs: [], warehouses: [] };
export const SupplyActivity = createContext<(busy: boolean) => void>(() => {});
export const SupplyDirty = createContext<(dirty: boolean) => void>(() => {});
export const fv = (data: FormData, name: string) => String(data.get(name) ?? "").trim();
export const shortID = (id?: string | null) => id ? `${id.slice(0, 8)}…` : "—";
export const messageOf = (error: unknown) => error instanceof Error ? error.message : "Permintaan belum berhasil. Periksa data terbaru sebelum mencoba kembali.";
export const dateLabel = (value?: string | null) => value ? value.slice(0, 10).split("-").reverse().join("/") : "Tidak ditetapkan";
export const timeLabel = (value?: string | null) => value ? new Date(value).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", dateStyle: "medium", timeStyle: "short" }) + " WIB" : "—";
export function quantity(value: string, positive = true) {
  if (!/^\d+(?:\.\d{1,4})?$/.test(value) || (positive && !/[1-9]/.test(value))) throw new Error("Kuantitas harus angka desimal positif dalam satuan dasar, maksimal empat pecahan dengan titik.");
  return value;
}
export function factor(value: string) { if (!/^\d+(?:\.\d{1,6})?$/.test(value) || !/[1-9]/.test(value)) throw new Error("Faktor konversi harus desimal positif, maksimal enam pecahan."); return value; }
export function utcInput(value: string) { if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d{1,3})?)?$/.test(value)) throw new Error("Isi tanggal dan jam WIB secara lengkap."); const precise = value.length === 16 ? `${value}:00` : value; const date = new Date(`${precise}+07:00`); if (Number.isNaN(date.getTime())) throw new Error("Tanggal dan jam tidak valid."); return date.toISOString(); }
export const jakartaInput = () => new Date(Date.now() + 7 * 60 * 60 * 1000).toISOString().slice(0, -1);
export const gridColumns = { base: "1fr", md: "repeat(2,minmax(0,1fr))", xl: "repeat(3,minmax(0,1fr))" };
export const itemLabel = (refs: ReferenceData, id: string) => { const row = refs.items.find(item => item.id === id); return row ? `${row.code} · ${row.name}` : shortID(id); };
export const batchLabel = (refs: ReferenceData, id: string) => { const row = refs.batches.find(item => item.id === id); return row ? `${row.code}${row.serial_number ? ` · SN ${row.serial_number}` : ""}` : shortID(id); };
export const locationLabel = (refs: ReferenceData, id: string) => { const row = refs.locations.find(item => item.id === id); return row ? `${row.code} · ${row.name}` : shortID(id); };

export function Panel({ title, children }: { title?: string; children: ReactNode }) { return <Box bg="white" border="1px solid #DAE1E7" borderRadius="xl" p={{ base: "4", md: "6" }} mb="5" minW="0">{title && <Text as="h2" fontSize="17px" fontWeight="600" mb="5">{title}</Text>}{children}</Box>; }
export function Datum({ label, value }: { label: string; value?: string | number | null }) { return <Box minW="0"><Text fontSize="10px" color="fg.muted" mb="1">{label}</Text><Text fontSize="13px" whiteSpace="pre-wrap" overflowWrap="anywhere">{value ?? "—"}</Text></Box>; }
export function TextField({ name, label, initial, required = false, type = "text", hint, maxLength = 200 }: { name: string; label: string; initial?: string; required?: boolean; type?: string; hint?: string; maxLength?: number }) { return <Field.Root required={required}><Field.Label>{label}</Field.Label><Input name={name} type={type} step={type === "datetime-local" ? "0.001" : undefined} defaultValue={initial ?? ""} required={required} maxLength={maxLength} autoComplete="off" />{hint && <Field.HelperText>{hint}</Field.HelperText>}</Field.Root>; }
export function Reason({ label = "Alasan", name = "reason" }: { label?: string; name?: string }) { return <Field.Root required mt="5"><Field.Label>{label}</Field.Label><Textarea name={name} required minLength={10} maxLength={1000} autoComplete="off" /><Field.HelperText>Minimal 10 karakter. Gunakan bukti administratif persediaan tanpa identitas pasien.</Field.HelperText></Field.Root>; }
export type Option = { value: string; label: string };
export function Select({ name, label, options, value, initial, onChange, required = true, disabled = false }: { name: string; label: string; options: Option[]; value?: string; initial?: string; onChange?: (value: string) => void; required?: boolean; disabled?: boolean }) { return <Field.Root required={required} disabled={disabled}><Field.Label>{label}</Field.Label><NativeSelect.Root disabled={disabled}><NativeSelect.Field name={name} value={value} defaultValue={value === undefined ? initial ?? "" : undefined} onChange={event => onChange?.(event.target.value)} aria-required={required}><option value="">Pilih…</option>{options.map(row => <option key={row.value} value={row.value}>{row.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>; }
export function Confirmation({ children }: { children: ReactNode }) { return <Box as="label" display="flex" alignItems="start" gap="3" fontSize="12px" my="5"><input type="checkbox" required /><span>{children}</span></Box>; }
export function Check({ name, children, checked = false }: { name: string; children: ReactNode; checked?: boolean }) { return <Box as="label" display="flex" alignItems="start" gap="3" fontSize="12px" mt="4"><input type="checkbox" name={name} defaultChecked={checked} /><span>{children}</span></Box>; }
export function Pagination({ offset, count, loading, change }: { offset: number; count: number; loading: boolean; change: (offset: number) => void }) { return <HStack justify="space-between" mt="5"><Button size="sm" variant="outline" disabled={loading || offset === 0} onClick={() => change(Math.max(0, offset - 20))}>Sebelumnya</Button><Text fontSize="11px" color="fg.muted">Halaman {offset / 20 + 1}</Text><Button size="sm" variant="outline" disabled={loading || count < 20} onClick={() => change(offset + 20)}>Berikutnya</Button></HStack>; }
export const statusLabels: Record<string, string> = { released: "Dirilis", blocked: "Kelayakan diblokir", quarantine: "Karantina", recalled: "Recall", active: "Aktif", consumed: "Dikonsumsi sumber", pending: "Menunggu review", approved: "Disetujui", opening: "Saldo awal", receipt: "Penerimaan", transfer_out: "Transfer keluar", transfer_in: "Transfer masuk", destruction: "Pemusnahan", adjustment: "Penyesuaian", issue: "Pengeluaran sumber", return: "Retur karantina", expired: "Kedaluwarsa" };
export function Status({ value }: { value: string }) { const warning = ["quarantine", "recalled", "pending", "expired", "blocked"].includes(value); return <Text as="span" fontSize="11px" borderRadius="full" px="2" py="1" display="inline-block" bg={warning ? "#FEF3E2" : "#ECF0F3"} color={warning ? "#B45309" : "brand.700"}>{statusLabels[value] ?? value}</Text>; }
export function BaseHint() { return <Text fontSize="12px" color="fg.muted" my="4">Semua kuantitas memakai satuan dasar item, dengan titik untuk pecahan. Satuan dan faktor sumber ditampilkan untuk ditelaah; jumlah tidak dikonversi otomatis.</Text>; }
export function FormButtons({ busy, label = "Simpan", cancel, disabled = false }: { busy: boolean; label?: string; cancel: () => void; disabled?: boolean }) { const setDirty = useContext(SupplyDirty); return <HStack gap="3" flexWrap="wrap"><Button type="submit" size="sm" colorPalette="brand" loading={busy} disabled={disabled}>{label}</Button><Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => { cancel(); setDirty(false); }}>Batal</Button></HStack>; }
export function ObjectContext({ refs, batchID, locationID }: { refs: ReferenceData; batchID: string; locationID: string }) { const batch = refs.batches.find(row => row.id === batchID), item = refs.items.find(row => row.id === batch?.item_id); return <Grid templateColumns={gridColumns} gap="4" mb="5" p="4" bg="#EFF3F5" borderRadius="lg"><Datum label="Item / satuan dasar" value={item ? `${item.code} · ${item.name} / ${item.base_unit}` : shortID(batch?.item_id)} /><Datum label="Batch / status" value={batch ? `${batch.code} · ${statusLabels[batch.status] ?? batch.status}` : shortID(batchID)} /><Datum label="Lokasi" value={locationLabel(refs, locationID)} /></Grid>; }

export function useList<T>(resource: string, filters = "") {
  const [items, setItems] = useState<T[]>([]), [offset, setOffset] = useState(0), [loading, setLoading] = useState(true), [error, setError] = useState("");
  const [revision, setRevision] = useState(0), sequence = useRef(0);
  const reload = useCallback(() => setRevision(value => value + 1), []);
  useEffect(() => { const current = ++sequence.current, controller = new AbortController();
    apiRequest<ListResult<T>>(`supply/${resource}?limit=20&offset=${offset}${filters}`, { signal: controller.signal }).then(result => { if (current === sequence.current && !controller.signal.aborted) { setItems(result.items ?? []); setError(""); setLoading(false); } }).catch(error => { if (!controller.signal.aborted && current === sequence.current) { setError(messageOf(error)); setLoading(false); } });
    return () => { controller.abort(); };
  }, [resource, offset, filters, revision]);
  return { items, offset, loading, error, reload, setOffset: (value: number) => { setLoading(true); setOffset(value); } };
}
export function useMutation(onSuccess?: () => void) {
  const session = useSession(), [busy, setBusy] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState("");
  const activity = useContext(SupplyActivity);
  const previous = useRef<{ signature: string; key: string } | null>(null);
  async function run<T>(path: string, body: Record<string, unknown>, message: string, method = "POST"): Promise<T | null> {
    if (busy) return null;
    setBusy(true); activity(true); setError(""); setMessage("");
    try { const signature = JSON.stringify({ path, method, body }); if (!previous.current || previous.current.signature !== signature) previous.current = { signature, key: crypto.randomUUID() };
      const result = await apiRequest<T>(`supply/${path}`, { method, body: JSON.stringify({ ...body, idempotency_key: previous.current.key }) }, session.csrf_token); previous.current = null; setMessage(message); onSuccess?.(); return result;
    } catch (error) { setError(messageOf(error)); return null; } finally { setBusy(false); activity(false); }
  }
  return { run, busy, error, message, setError, clear: () => { setError(""); setMessage(""); } };
}
export function Feedback({ error, message }: { error: string; message?: string }) { return <>{error && <Notice error>{error}</Notice>}{message && <Notice>{message}</Notice>}</>; }
