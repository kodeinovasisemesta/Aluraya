"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Box, Button, Field, HStack, Input, NativeSelect, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { formatIDR, decimalPattern } from "./decimal";

export function DemoVerificationNotice() {
  return <Notice>Sesi demo ini memakai kata sandi saja. Untuk tindakan yang memerlukan verifikasi dua langkah, masuk kembali melalui <Link href="/security" style={{ textDecoration: "underline" }}>Keamanan akun</Link>.</Notice>;
}

export function RevenueGate({ children, permission = "revenue.read" }: { children: React.ReactNode; permission?: string }) {
  const session = useSession();
  return !session.mfa_setup_required && session.permissions.includes(permission) ? children : <Notice>Akses Revenue / Finance belum diberikan untuk akun ini.</Notice>;
}

export function FinanceGate({ children }: { children: React.ReactNode }) {
  const session = useSession();
  if (session.mfa_setup_required) return <Notice>Aktifkan autentikasi dua langkah di Keamanan akun sebelum membuka Finance.</Notice>;
  return session.permissions.includes("finance.read") ? children : <Notice>Akses Finance belum diberikan untuk akun ini.</Notice>;
}

export function RevenueNav() {
  const path = usePathname(), session = useSession();
  return <HStack mb="6" gap="2" flexWrap="wrap">{[["/revenue", "Penjamin & tarif", "revenue.read"], ["/revenue/quote", "Simulasi biaya", "revenue.quote"], ["/revenue/charges", "Ledger charge", "revenue.read"], ["/revenue/accounting", "Mapping & akuntansi", "finance.read"], ["/revenue/cash-bank", "Cash & Bank", "finance.read"]].filter(([, , permission]) => session.permissions.includes(permission)).map(([href, label]) => <Button key={href} asChild size="sm" colorPalette="brand" variant={path === href ? "solid" : "outline"}><Link href={href}>{label}</Link></Button>)}</HStack>;
}

export function Panel({ title, children }: { title?: string; children: React.ReactNode }) {
  return <Box bg="white" border="1px solid #DAE1E7" borderRadius="xl" p={{ base: "4", md: "6" }} mb="5">{title && <Text as="h2" fontSize="17px" fontWeight="600" mb="5">{title}</Text>}{children}</Box>;
}

export function Datum({ label, value }: { label: string; value?: string | number | null }) {
  return <Box minW="0"><Text fontSize="10px" color="fg.muted" mb="1">{label}</Text><Text fontSize="13px" whiteSpace="pre-wrap" overflowWrap="anywhere">{value === "" || value === null || value === undefined ? "—" : value}</Text></Box>;
}

export function Money({ value }: { value?: string | null }) { return <Text as="span" fontVariantNumeric="tabular-nums" whiteSpace="nowrap">{formatIDR(value)}</Text>; }
export const errorMessage = (error: unknown) => error instanceof Error ? error.message : "Permintaan belum berhasil. Coba lagi.";
export const dayLabel = (day?: string | null) => day ? day.slice(0, 10).split("-").reverse().join("/") : "Tanpa batas";
export const timeLabel = (date?: string | null) => date ? new Date(date).toLocaleString("id-ID") : "—";
export const shortID = (id?: string | null) => id ? `${id.slice(0, 8)}…` : "—";
export const stateLabels: Record<string, string> = { draft: "Draft", submitted: "Menunggu review", active: "Aktif", retired: "Versi sebelumnya", accounting_pending: "Menunggu pencatatan akuntansi", pending_mapping: "Menunggu mapping", captured: "Charge tercatat", reversed: "Dibalik", reversal: "Pembalikan penuh" };
export const guarantorLabels: Record<string, string> = { self_pay: "Pasien umum", bpjs: "BPJS", insurance: "Asuransi", corporate: "Korporat" };
export type Option = { value: string; label: string };

export function TextField({ name, label, initial, required, hint, maxLength = 200 }: { name: string; label: string; initial?: string | null; required?: boolean; hint?: string; maxLength?: number }) {
  return <Field.Root required={required}><Field.Label>{label}</Field.Label><Input name={name} defaultValue={initial ?? ""} required={required} maxLength={maxLength} autoComplete="off" />{hint && <Field.HelperText>{hint}</Field.HelperText>}</Field.Root>;
}

export function DecimalField({ name, label, initial = "0", required = true, hint }: { name: string; label: string; initial?: string | null; required?: boolean; hint?: string }) {
  const example = name.endsWith("_percent") ? "12.50" : name.endsWith("_cap") ? "125000" : "125000.50";
  return <Field.Root required={required}><Field.Label>{label}</Field.Label><Input name={name} type="text" inputMode="decimal" pattern={decimalPattern} defaultValue={initial ?? ""} required={required} maxLength={40} autoComplete="off" /><Field.HelperText>{hint && `${hint} `}Tanpa pemisah ribuan; titik hanya untuk pecahan, contoh {example}. Maksimal 4 angka pecahan.</Field.HelperText></Field.Root>;
}

export function SelectField({ name, label, options, initial, required = false, emptyLabel = "Pilih…", onValueChange, disabled }: { name: string; label: string; options: Option[]; initial?: string | null; required?: boolean; emptyLabel?: string; onValueChange?: (value: string) => void; disabled?: boolean }) {
  return <Field.Root required={required}><Field.Label>{label}</Field.Label><NativeSelect.Root disabled={disabled}><NativeSelect.Field name={name} defaultValue={initial ?? ""} onChange={event => onValueChange?.(event.target.value)}><option value="">{emptyLabel}</option>{initial && !options.some(o => o.value === initial) && <option value={initial}>Referensi {shortID(initial)}</option>}{options.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}</NativeSelect.Field><NativeSelect.Indicator /></NativeSelect.Root></Field.Root>;
}

export function Pagination({ offset, count, limit = 20, busy, change }: { offset: number; count: number; limit?: number; busy: boolean; change: (offset: number) => void }) {
  return <HStack justify="space-between" mt="5" flexWrap="wrap"><Button size="sm" variant="outline" disabled={busy || offset === 0} onClick={() => change(Math.max(0, offset - limit))}>Sebelumnya</Button><Text color="fg.muted" fontSize="11px">Halaman {offset / limit + 1}</Text><Button size="sm" variant="outline" disabled={busy || count < limit} onClick={() => change(offset + limit)}>Berikutnya</Button></HStack>;
}
