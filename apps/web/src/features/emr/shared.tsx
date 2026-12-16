"use client";

import { useEffect, useRef } from "react";
import { Box, Button, Field, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { SectionCard } from "@/components/platform/section-card";
import { StatusBadge, type Tone } from "@/components/platform/status-badge";

export function EmrGate({ children }: { children: React.ReactNode }) {
  const session = useSession();
  return session.permissions.includes("emr.read") ? children : <Notice>Akses RME belum diberikan untuk akun ini. Ruang kerja klinis memerlukan penugasan dan kewenangan yang sesuai.</Notice>;
}

export function Panel({ title, children }: { title?: string; children: React.ReactNode }) {
  return <SectionCard title={title}>{children}</SectionCard>;
}

export function Datum({ label, value }: { label: string; value?: string | number | null }) {
  return <Box minW="0"><Text fontSize="10px" color="fg.muted" mb="1">{label}</Text><Text fontSize="13px" whiteSpace="pre-wrap" overflowWrap="anywhere">{value === "" || value === null || value === undefined ? "—" : value}</Text></Box>;
}

export function TextField({ name, label, initial, required = false, type = "text", hint, maxLength = 500, onChange }: { name: string; label: string; initial?: string | null; required?: boolean; type?: string; hint?: string; maxLength?: number; onChange?: (value: string) => void }) {
  return <Field.Root required={required}><Field.Label>{label}</Field.Label><Input name={name} type={type} defaultValue={initial ?? ""} required={required} maxLength={maxLength} autoComplete="off" onChange={event => onChange?.(event.target.value)} />{hint && <Field.HelperText>{hint}</Field.HelperText>}</Field.Root>;
}

export function TextArea({ name, label, initial, required = false, hint, minLength, maxLength = 8000 }: { name: string; label: string; initial?: string; required?: boolean; hint?: string; minLength?: number; maxLength?: number }) {
  return <Field.Root required={required}><Field.Label>{label}</Field.Label><Textarea name={name} defaultValue={initial ?? ""} required={required} minLength={minLength} maxLength={maxLength} minH="112px" autoComplete="off" />{hint && <Field.HelperText>{hint}</Field.HelperText>}</Field.Root>;
}

export type Option = { value: string; label: string };
export function SelectField({ name, label, options, initial, required = false, disabled = false, emptyLabel = "Pilih…", onChange }: { name: string; label: string; options: Option[]; initial?: string | null; required?: boolean; disabled?: boolean; emptyLabel?: string; onChange?: (value: string) => void }) {
  return <Field.Root required={required} disabled={disabled}><Field.Label>{label}</Field.Label><NativeSelect.Root><NativeSelect.Field name={name} defaultValue={initial ?? ""} onChange={event => onChange?.(event.target.value)}><option value="">{emptyLabel}</option>{initial && !options.some(item => item.value === initial) && <option value={initial}>Referensi tersimpan {shortID(initial)}</option>}{options.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>;
}

export function Confirmation({ children }: { children: React.ReactNode }) { return <Box as="label" display="flex" alignItems="start" gap="3" fontSize="12px" my="5"><input type="checkbox" required /><span>{children}</span></Box>; }

export function Pagination({ offset, count, limit = 20, busy, change }: { offset: number; count: number; limit?: number; busy: boolean; change: (offset: number) => void }) { return <HStack justify="space-between" mt="5" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => change(Math.max(0, offset - limit))}>Sebelumnya</Button><Text fontSize="11px" color="fg.muted">Halaman {offset / limit + 1}</Text><Button size="sm" variant="outline" disabled={busy || count < limit} onClick={() => change(offset + limit)}>Berikutnya</Button></HStack>; }

export function useIdempotency() { const last = useRef<{ body: string; key: string } | null>(null); return (body: unknown) => { const serialized = JSON.stringify(body); if (!last.current || last.current.body !== serialized) last.current = { body: serialized, key: crypto.randomUUID() }; return last.current.key; }; }

export function useUnsavedChanges(dirty: boolean) {
  useEffect(() => {
    if (!dirty) return;
    const beforeUnload = (event: BeforeUnloadEvent) => { event.preventDefault(); };
    const linkNavigation = (event: MouseEvent) => {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const anchor = event.target instanceof Element ? event.target.closest("a") : null;
      if (!anchor || anchor.target === "_blank" || anchor.hasAttribute("download")) return;
      const next = new URL(anchor.href, location.href);
      if (next.href === location.href || (next.pathname === location.pathname && next.search === location.search)) return;
      if (!window.confirm("Ada perubahan RME yang belum disimpan. Tinggalkan halaman dan abaikan perubahan ini?")) { event.preventDefault(); event.stopPropagation(); }
    };
    window.addEventListener("beforeunload", beforeUnload);
    document.addEventListener("click", linkNavigation, true);
    return () => { window.removeEventListener("beforeunload", beforeUnload); document.removeEventListener("click", linkNavigation, true); };
  }, [dirty]);
}

export const errorMessage = (error: unknown) => error instanceof Error ? error.message : "Permintaan belum berhasil. Periksa konteks pasien dan muat ulang sebelum melanjutkan.";
export const formValue = (form: FormData, name: string) => String(form.get(name) ?? "").trim();
export const shortID = (id?: string | null) => id ? `${id.slice(0, 8)}…` : "—";
export const timeLabel = (date?: string | null) => date ? new Date(date).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", dateStyle: "medium", timeStyle: "short" }) + " WIB" : "—";
export const dateLabel = (date?: string | null) => date ? date.slice(0, 10).split("-").reverse().join("/") : "Belum diketahui";
export const jakartaInput = (date?: string | null) => date ? new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }).format(new Date(date)).replace(" ", "T") : "";
export function utcInput(value: string) { if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)) throw new Error("Isi tanggal dan jam WIB secara lengkap."); const date = new Date(`${value}:00+07:00`); if (Number.isNaN(date.getTime())) throw new Error("Tanggal/jam tidak valid."); return date.toISOString(); }
export function exactDecimal(value: string, positive = false) { if (!/^-?\d+(?:\.\d{1,4})?$/.test(value) || (positive && (!/[1-9]/.test(value) || value.startsWith("-")))) throw new Error("Gunakan angka desimal tepat tanpa pemisah ribuan, maksimal 4 angka pecahan; titik untuk pecahan."); return value; }

export const statusLabels: Record<string, string> = { draft: "Draft", final: "Final", finalized: "Final", submitted: "Diajukan", pending: "Menunggu", accepted: "Diterima", in_progress: "Sedang diproses", completed: "Selesai", cancelled: "Dibatalkan", correction_requested: "Perlu koreksi", unknown: "Belum ditinjau", none: "Tidak ditemukan saat ditinjau", reviewed_none: "Tidak ditemukan saat ditinjau", known: "Temuan tercatat", present: "Temuan alergi tercatat", registered: "Terdaftar", active: "Aktif", resolved: "Terselesaikan", granted: "Disetujui", refused: "Ditolak", revoked: "Dicabut", acknowledged: "Diakui penerima", escalated: "Dieskalasikan" };
const statusTones: Record<string, Tone> = { cancelled: "danger", refused: "danger", revoked: "danger", correction_requested: "warning", unknown: "warning", draft: "neutral", pending: "warning", submitted: "primary", in_progress: "primary", accepted: "primary", registered: "primary", escalated: "danger", present: "danger", known: "warning" };
export function Status({ value }: { value: string }) { return <StatusBadge tone={statusTones[value] ?? "success"}>{statusLabels[value] ?? value}</StatusBadge>; }
