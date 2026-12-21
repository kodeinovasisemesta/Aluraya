"use client";

import Link from "next/link";
import { Notice, useSession } from "@/components/platform/shell";
import { useState, type FormEvent, type ReactNode } from "react";
import { Box, Button, Grid, HStack, Text } from "@chakra-ui/react";
import {
  Confirmation,
  Evidence,
  Feedback,
  FormButtons,
  fv,
  jakartaInput,
  useFormDirty,
  Narrative,
  Panel,
  Select,
  TextField,
  timeLabel,
  type Option
} from "@/features/billing/shared";

export const careBase = "care";
export const marBase = "care/mar";
export type CareField = {
  name: string;
  label: string;
  type?: "text" | "datetime-local" | "select" | "narrative";
  initial?: string;
  required?: boolean;
  minLength?: number;
  maxLength?: number;
  hint?: string;
  options?: Option[];
  disabled?: boolean;
};
export const localTime = (value?: string | null) =>
  value ? new Date(new Date(value).getTime() + 7 * 3600000).toISOString().slice(0, -1) : "";
export const uuid = (value: string) => /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(value);
const labels: Record<string, string> = {
  active: "Aktif",
  revoked: "Dicabut",
  expired: "Berakhir",
  draft: "Draft",
  final: "Final",
  acknowledged: "Diterima dan ditelaah",
  pending: "Menunggu",
  pending_review: "Menunggu review",
  sent: "Dikirim",
  cancelled: "Dibatalkan",
  completed: "Selesai",
  stopped: "Dihentikan",
  due: "Terjadwal",
  scheduled: "Terjadwal",
  administered: "Diberikan",
  held: "Ditunda",
  refused: "Ditolak pasien",
  not_given: "Tidak diberikan",
  unavailable: "Tidak tersedia",
  emergency_recorded: "Kejadian darurat tercatat",
  reviewed: "Ditelaah",
  approved: "Disetujui",
  rejected: "Perlu tindak lanjut",
  reconciliation_required: "Perlu rekonsiliasi",
  open: "Terbuka",
  resolved: "Diselesaikan",
  escalated: "Dieskalasi",
  planned: "Direncanakan",
  deviated: "Deviasi dicatat",
  overdue: "Lewat jadwal",
  nurse: "Perawat",
  midwife: "Bidan",
  doctor: "Dokter",
  pharmacist: "Apoteker",
  routine: "Rutin",
  emergency: "Darurat",
  inpatient: "Rawat inap",
  outpatient: "Rawat jalan"
};
export const careLabel = (value?: string | null) => labels[value ?? ""] ?? value ?? "—";
export function CareStatus({ value }: { value?: string | null }) {
  const warning = [
    "pending",
    "pending_review",
    "held",
    "refused",
    "not_given",
    "unavailable",
    "emergency_recorded",
    "overdue",
    "escalated",
    "reconciliation_required",
    "rejected",
    "revoked"
  ].includes(value ?? "");
  return (
    <Text
      as="span"
      display="inline-block"
      borderRadius="full"
      px="3"
      py="1"
      fontSize="11px"
      bg={warning ? "#FEF3E2" : "#ECF0F3"}
      color={warning ? "#B42318" : "brand.700"}
    >
      {careLabel(value)}
    </Text>
  );
}
export function CareGate({
  children,
  permission = "care.read"
}: {
  children: ReactNode;
  permission?: "care.read" | "care.mar.review";
}) {
  const session = useSession();
  if (session.mfa_setup_required) return <Notice>Selesaikan verifikasi akun untuk melanjutkan.</Notice>;
  if (!session.permissions.includes(permission)) {
    return (
      <Notice>
        {permission === "care.mar.review"
          ? "Akun ini tidak memiliki izin untuk meninjau kejadian obat."
          : "Akun ini tidak memiliki akses ke Keperawatan & eMAR."}
      </Notice>
    );
  }
  return children;
}

const careLinks = [
  ["/care", "Keperawatan & eMAR", "care.read"],
  ["/care/papan", "Papan perawat", "care.read"],
  ["/acute", "IGD & rawat inap", "episodes.read"],
  ["/beds", "Bed & perpindahan", "adt.read"],
  ["/dispensing", "Farmasi", "pharmacy.dispensing.read"],
  ["/care/medication-review", "Review farmasi kejadian", "care.mar.review"]
] as const;

export function CareLinks() {
  const { permissions } = useSession();
  return (
    <HStack gap="3" flexWrap="wrap" mb="5">
      {careLinks
        .filter(([, , permission]) => permissions.includes(permission))
        .map(([href, label]) => (
          <Button key={href} asChild size="sm" variant="outline">
            <Link href={href}>{label}</Link>
          </Button>
        ))}
    </HStack>
  );
}

export function CareCard({
  id,
  title,
  status,
  at,
  children
}: {
  id: string;
  title: string;
  status?: string | null;
  at?: string | null;
  children?: ReactNode;
}) {
  return (
    <Box data-record-id={id} border="1px solid #DAE1E7" borderRadius="lg" p="4" my="4" minW="0">
      <HStack justify="space-between" gap="3" flexWrap="wrap">
        <Text fontSize="14px" fontWeight="600" overflowWrap="anywhere">
          {title}
        </Text>
        {status && <CareStatus value={status} />}
      </HStack>
      {at && (
        <Text fontSize="11px" color="fg.muted" mt="2">
          {timeLabel(at)}
        </Text>
      )}
      {children}
    </Box>
  );
}
export function CareForm({
  title,
  fields,
  save,
  cancel,
  busy,
  children,
  description,
  label = "Simpan catatan",
  disabled = false,
  onSelect,
  confirmation = "Saya telah mencocokkan identitas pasien, sumber, waktu kejadian dan kewenangan saya. Isian ini menggambarkan kejadian atau penelaahan yang sebenarnya."
}: {
  title: string;
  fields: CareField[];
  save: (values: Record<string, string>) => Promise<void>;
  cancel: () => void;
  busy: boolean;
  children?: ReactNode;
  description?: string;
  label?: string;
  disabled?: boolean;
  confirmation?: string;
  onSelect?: (name: string, value: string) => void;
}) {
  const markDirty = useFormDirty();
  const [selected, setSelected] = useState<Record<string, string>>(() =>
      Object.fromEntries(
        fields.filter(field => field.type === "select").map(field => [field.name, field.initial ?? ""])
      )
    ),
    [times] = useState<Record<string, string>>(() =>
      Object.fromEntries(
        fields
          .filter(field => field.type === "datetime-local")
          .map(field => [field.name, field.initial ?? jakartaInput()])
      )
    ),
    [error, setError] = useState("");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    try {
      const data = new FormData(event.currentTarget);
      for (const field of fields) {
        if ((field.required ?? true) && !fv(data, field.name)) throw new Error(`${field.label} wajib diisi.`);
      }
      await save(
        Object.fromEntries([
          ...fields.map(field => [field.name, fv(data, field.name)]),
          ["reason", fv(data, "reason")],
          ["evidence_ref", fv(data, "evidence_ref")]
        ])
      );
    } catch (error) {
      setError(error instanceof Error ? error.message : "Periksa kembali isian.");
    }
  }
  return (
    <Panel title={title}>
      {description && (
        <Text fontSize="12px" color="fg.muted" mb="4">
          {description}
        </Text>
      )}
      <Feedback error={error} />
      {children}
      <form onSubmit={submit} onChange={() => markDirty(true)}>
        <fieldset disabled={busy || disabled} style={{ border: 0, padding: 0, minWidth: 0 }}>
          <Grid templateColumns={{ base: "1fr", md: "repeat(2,minmax(0,1fr))" }} gap="4">
            {fields.map(field =>
              field.type === "select" ? (
                <Select
                  key={field.name}
                  name={field.name}
                  label={field.label}
                  value={selected[field.name] ?? ""}
                  onChange={value => {
                    setSelected(current => ({ ...current, [field.name]: value }));
                    onSelect?.(field.name, value);
                  }}
                  options={field.options ?? []}
                  required={field.required ?? true}
                  disabled={field.disabled}
                />
              ) : field.type === "narrative" ? (
                <Box key={field.name} gridColumn={{ base: "auto", md: "1 / -1" }}>
                  <Narrative
                    name={field.name}
                    label={field.label}
                    initial={field.initial}
                    required={field.required ?? true}
                    minLength={field.minLength ?? 0}
                    maxLength={field.maxLength ?? 4000}
                    hint={field.hint}
                  />
                </Box>
              ) : (
                <TextField
                  key={field.name}
                  name={field.name}
                  label={field.label}
                  type={field.type}
                  initial={field.type === "datetime-local" ? times[field.name] : field.initial}
                  required={field.required ?? true}
                  maxLength={field.maxLength ?? 200}
                  hint={field.hint}
                  disabled={field.disabled}
                />
              )
            )}
          </Grid>
          <Evidence />
          <Confirmation>{confirmation}</Confirmation>
          <FormButtons busy={busy} label={label} cancel={cancel} disabled={disabled} />
        </fieldset>
      </form>
    </Panel>
  );
}
