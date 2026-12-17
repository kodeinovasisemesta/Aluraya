"use client";

import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { Box, Field, Input, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { useTasks } from "@/features/platform/task-feed";
import { Confirmation, FormButtons, Pagination, messageOf } from "@/features/billing/shared";
import { DemoVerificationNotice } from "@/features/revenue/shared";
import { apiRequest } from "@/lib/api/client";
import { peopleAccess } from "./operations";

export function StaffGate({ area, children }: { area: "attendance" | "payroll"; children: ReactNode }) {
  const session = useSession();
  if (!peopleAccess(session.user.role, session.permissions, area)) return <Notice>Akun ini tidak memiliki akses ke halaman SDM tersebut.</Notice>;
  if (session.local_demo_password_only) return <DemoVerificationNotice />;
  if (session.mfa_setup_required || !session.user.mfa_enabled) return <Notice>Aktifkan autentikasi dua langkah di Keamanan akun untuk membuka halaman ini.</Notice>;
  return <Box key={session.user.id} minW="0" overflowWrap="anywhere">{children}</Box>;
}

type Page = { offset: number; loading: boolean; error: string; items: unknown[]; setOffset: (n: number) => void; hasMore?: boolean };
export function Results({ page, empty, children }: { page: Page; empty: string; children: ReactNode }) {
  const { loading, error, offset, items, hasMore } = page;
  return <>
    {loading ? <Text role="status" my="4">Memuat data…</Text> : error ? <Notice error>{error}</Notice> :
      !items.length ? <Text my="5" color="fg.muted" fontSize="sm">{empty}</Text> : children}
    {(offset > 0 || (hasMore ?? items.length === 20)) && <Pagination offset={offset} loading={loading} count={items.length}
      hasMore={hasMore} change={page.setOffset} />}
  </>;
}

export function Evidence({ name = "evidence_ref", label = "Referensi bukti" }: { name?: string; label?: string }) {
  return <Field.Root required><Field.Label>{label}</Field.Label>
    <Input name={name} required minLength={10} maxLength={200} autoComplete="off" />
    <Field.HelperText>10–200 karakter tanpa data pasien atau rekening pribadi.</Field.HelperText>
  </Field.Root>;
}

export type FinanceGuard = { onBusy: (value: boolean) => void; onDirty: (value: boolean) => void };
type Command = { path: string; body: Record<string, unknown> };
type FormProps<T> = {
  label: string; confirm: string; children: ReactNode; cancel: () => void;
  build: (data: FormData) => Command; saved: (row: T) => void;
  guard?: FinanceGuard; attendance?: boolean; disabled?: boolean;
};

// Keep one key per unchanged submission, only in memory and only for this form.
export function CommandForm<T>({ label, confirm, children, cancel, build, saved, guard, attendance, disabled }: FormProps<T>) {
  const session = useSession(), feed = useTasks();
  const [error, setError] = useState(""), [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const previous = useRef<{ signature: string; key: string } | null>(null), active = useRef(false);
  useEffect(() => {
    if (guard || (!dirty && !busy)) return;
    const unload = (event: BeforeUnloadEvent) => event.preventDefault();
    const click = (event: MouseEvent) => {
      const link = event.target instanceof Element && event.target.closest("a");
      if (link && !event.defaultPrevented && !event.metaKey && !event.ctrlKey && !link.target &&
          (busy || !window.confirm("Tinggalkan isian yang belum disimpan?"))) {
        event.preventDefault(); event.stopPropagation();
      }
    };
    window.addEventListener("beforeunload", unload);
    document.addEventListener("click", click, true);
    return () => { window.removeEventListener("beforeunload", unload); document.removeEventListener("click", click, true); };
  }, [dirty, busy, guard]);
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (active.current || disabled) return;
    active.current = true;
    setError("");
    try {
      const command = build(new FormData(e.currentTarget));
      const signature = JSON.stringify(command);
      if (previous.current?.signature !== signature) previous.current = { signature, key: crypto.randomUUID() };
      setBusy(true); guard?.onBusy(true);
      const result = await apiRequest<{ item: T }>(command.path, { method: "POST", body: JSON.stringify({
        ...command.body, [attendance ? "idempotency_key" : "request_key"]: previous.current.key,
      }) }, session.csrf_token);
      setDirty(false); guard?.onDirty(false);
      feed?.refresh();
      saved(result.item);
    } catch (problem) { setError(messageOf(problem)); }
    finally { setBusy(false); guard?.onBusy(false); active.current = false; }
  }
  return <form onSubmit={submit} autoComplete="off" onChange={() => { setDirty(true); guard?.onDirty(true); }}>
    <fieldset disabled={busy} style={{ minWidth: 0, padding: 0, border: 0 }}>
      {children}
      <Confirmation>{confirm}</Confirmation>
      {error && <Notice error>{error}</Notice>}
      <FormButtons label={label} busy={busy} disabled={disabled} cancel={() => { guard?.onDirty(false); cancel(); }} />
    </fieldset>
  </form>;
}
