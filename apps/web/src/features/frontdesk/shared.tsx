"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useRef } from "react";
import { Box, Button, Field, HStack, Input, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";

export function FrontdeskGate({
  children,
  permission = "frontdesk.read"
}: {
  children: React.ReactNode;
  permission?: string;
}) {
  const session = useSession();
  return session.permissions.includes(permission) ? (
    children
  ) : (
    <Notice>Akses Frontdesk belum diberikan untuk akun ini.</Notice>
  );
}

export function FrontdeskNav() {
  const path = usePathname(),
    session = useSession();
  const links = [
    ["/frontdesk", "Loket hari ini", "frontdesk.read"],
    ["/frontdesk/papan", "Papan rawat jalan", "frontdesk.read"],
    ["/frontdesk/bookings", "Kelola booking", "frontdesk.read"],
    ["/frontdesk/encounters", "Kunjungan", "frontdesk.read"],
    ["/frontdesk/queue", "Antrean petugas", "frontdesk.read"],
    ["/frontdesk/display", "Display terbatas", "frontdesk.display"],
    ["/frontdesk/schedules", "Jadwal & cuti", "frontdesk.read"],
    ["/frontdesk/laporan", "Laporan harian", "frontdesk.report"]
  ];
  return (
    <HStack as="nav" aria-label="Menu pendaftaran" mb="6" gap="2" flexWrap="wrap">
      {links
        .filter(([, , permission]) => session.permissions.includes(permission))
        .map(([href, label]) => (
          <Button key={href} asChild size="sm" colorPalette="brand" variant={path === href ? "solid" : "outline"}>
            <Link href={href} aria-current={path === href ? "page" : undefined}>
              {label}
            </Link>
          </Button>
        ))}
    </HStack>
  );
}

export function Panel({ title, children }: { title?: string; children: React.ReactNode }) {
  return (
    <Box bg="white" border="1px solid #DAE1E7" borderRadius="xl" p={{ base: "4", md: "6" }} mb="5" minW="0">
      {title && (
        <Text as="h2" fontSize="17px" fontWeight="600" mb="5">
          {title}
        </Text>
      )}
      {children}
    </Box>
  );
}
export function Datum({ label, value }: { label: string; value?: string | number | null }) {
  return (
    <Box minW="0">
      <Text fontSize="10px" color="fg.muted" mb="1">
        {label}
      </Text>
      <Text fontSize="13px" whiteSpace="pre-wrap" overflowWrap="anywhere">
        {value === "" || value === null || value === undefined ? "—" : value}
      </Text>
    </Box>
  );
}
export function TextField({
  name,
  label,
  initial,
  required = false,
  type = "text",
  hint,
  maxLength = 200
}: {
  name: string;
  label: string;
  initial?: string | null;
  required?: boolean;
  type?: string;
  hint?: string;
  maxLength?: number;
}) {
  return (
    <Field.Root required={required}>
      <Field.Label>{label}</Field.Label>
      <Input
        name={name}
        type={type}
        defaultValue={initial ?? ""}
        required={required}
        maxLength={maxLength}
        autoComplete="off"
      />
      {hint && <Field.HelperText>{hint}</Field.HelperText>}
    </Field.Root>
  );
}
export function ReasonField({
  label = "Alasan",
  name = "reason",
  required = true
}: {
  label?: string;
  name?: string;
  required?: boolean;
}) {
  return (
    <Field.Root required={required}>
      <Field.Label>{label}</Field.Label>
      <Textarea
        name={name}
        required={required}
        minLength={required ? 10 : undefined}
        maxLength={1000}
        autoComplete="off"
      />
      <Field.HelperText>
        Jelaskan perubahan secara administratif. Hindari menulis diagnosis atau data identitas tambahan.
      </Field.HelperText>
    </Field.Root>
  );
}
export type Option = { value: string; label: string };
export function SelectField({
  name,
  label,
  options,
  initial,
  required = false,
  emptyLabel = "Pilih…",
  onChange
}: {
  name: string;
  label: string;
  options: Option[];
  initial?: string | null;
  required?: boolean;
  emptyLabel?: string;
  onChange?: (value: string) => void;
}) {
  return (
    <Field.Root required={required}>
      <Field.Label>{label}</Field.Label>
      <NativeSelect.Root>
        <NativeSelect.Field name={name} defaultValue={initial ?? ""} onChange={event => onChange?.(event.target.value)}>
          <option value="">{emptyLabel}</option>
          {initial && !options.some(row => row.value === initial) && (
            <option value={initial}>Referensi {shortID(initial)}</option>
          )}
          {options.map(row => (
            <option key={row.value} value={row.value}>
              {row.label}
            </option>
          ))}
        </NativeSelect.Field>
        <NativeSelect.Indicator />
      </NativeSelect.Root>
    </Field.Root>
  );
}
export function Confirmation({ children }: { children: React.ReactNode }) {
  return (
    <Box as="label" display="flex" alignItems="start" gap="3" fontSize="12px" my="5">
      <input type="checkbox" required />
      <span>{children}</span>
    </Box>
  );
}
export function Pagination({
  offset,
  count,
  limit = 20,
  busy,
  change
}: {
  offset: number;
  count: number;
  limit?: number;
  busy: boolean;
  change: (offset: number) => void;
}) {
  return (
    <HStack justify="space-between" mt="5" flexWrap="wrap">
      <Button
        size="sm"
        variant="outline"
        disabled={busy || offset === 0}
        onClick={() => change(Math.max(0, offset - limit))}
      >
        Sebelumnya
      </Button>
      <Text fontSize="11px" color="fg.muted">
        Halaman {offset / limit + 1}
      </Text>
      <Button size="sm" variant="outline" disabled={busy || count < limit} onClick={() => change(offset + limit)}>
        Berikutnya
      </Button>
    </HStack>
  );
}

export const errorMessage = (error: unknown) =>
  error instanceof Error ? error.message : "Permintaan belum berhasil. Muat ulang sebelum mencoba kembali.";
export const shortID = (id?: string | null) => (id ? `${id.slice(0, 8)}…` : "—");
export const timeLabel = (date?: string | null) =>
  date
    ? new Date(date).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", dateStyle: "medium", timeStyle: "short" }) +
      " WIB"
    : "—";
export const dateLabel = (date?: string | null) =>
  date ? date.slice(0, 10).split("-").reverse().join("/") : "Belum diketahui";
export const jakartaInput = (date?: string | null) =>
  date
    ? new Intl.DateTimeFormat("sv-SE", {
        timeZone: "Asia/Jakarta",
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        hour12: false
      })
        .format(new Date(date))
        .replace(" ", "T")
    : "";
export function utcInput(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)) throw new Error("Isi tanggal dan jam WIB secara lengkap.");
  const date = new Date(`${value}:00+07:00`);
  if (Number.isNaN(date.getTime())) throw new Error("Tanggal/jam tidak valid.");
  return date.toISOString();
}
export const formValue = (form: FormData, name: string) => String(form.get(name) ?? "").trim();
export function useIdempotency() {
  const last = useRef<{ body: string; key: string } | null>(null);
  return (body: unknown) => {
    const serialized = JSON.stringify(body);
    if (!last.current || last.current.body !== serialized)
      last.current = { body: serialized, key: crypto.randomUUID() };
    return last.current.key;
  };
}
export const statusLabels: Record<string, string> = {
  draft: "Draft",
  published: "Dipublikasikan",
  suspended: "Ditangguhkan",
  cancelled: "Dibatalkan",
  booked: "Dipesan",
  confirmed: "Dikonfirmasi",
  checked_in: "Sudah check-in",
  no_show: "Tidak hadir",
  needs_reschedule: "Perlu dijadwalkan ulang",
  active: "Aktif",
  revoked: "Dicabut",
  registered: "Terdaftar",
  waiting: "Menunggu",
  called: "Dipanggil",
  serving: "Dilayani",
  skipped: "Dilewati",
  finished: "Selesai",
  completed: "Selesai administratif",
  pending: "Menunggu verifikasi",
  failed: "Verifikasi gagal",
  manual: "Bukti ditinjau manual",
  override: "Override administratif",
  self_pay: "Pasien umum"
};
export function Status({ value }: { value: string }) {
  return (
    <Text
      as="span"
      display="inline-block"
      bg={value === "cancelled" || value === "failed" || value === "needs_reschedule" ? "#FEF3E2" : "#ECF0F3"}
      color={value === "cancelled" || value === "failed" || value === "needs_reschedule" ? "#B45309" : "brand.700"}
      fontSize="11px"
      px="2"
      py="1"
      borderRadius="full"
    >
      {statusLabels[value] ?? value}
    </Text>
  );
}
