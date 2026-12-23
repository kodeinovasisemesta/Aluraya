"use client";

import { useCallback, useEffect, useState } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, Panel, SelectField, TextArea, timeLabel, useIdempotency } from "./shared";
import {
  canCancelVisit,
  rupiah,
  sameDayWarning,
  visitChargeLabel,
  visitTariffState,
  type DoctorVisit,
  type VisitOptions
} from "./visit-rules";

// F1. Pilihan kode visite pada formulir dokumen visite. Nilai dikirim lewat field
// visit_code dan visit_tariff_id; DocumentEditor memuat pilihan dan menyusun payload.
export function VisitPicker({
  options,
  initialCode,
  initialTariff
}: {
  options?: VisitOptions;
  initialCode?: string;
  initialTariff?: string;
}) {
  const [code, setCode] = useState(initialCode ?? "");
  const option = options?.items.find(item => item.code.toLowerCase() === code.toLowerCase()),
    state = visitTariffState(option),
    warning = sameDayWarning(options?.today_count ?? 0);
  return (
    <Box border="1px solid #DDE4E9" p="4" borderRadius="lg" mt="5" data-testid="visit-picker">
      <Text as="h3" fontWeight="600" fontSize="13px" mb="3">
        Kode dan biaya visite
      </Text>
      {!options && (
        <Text fontSize="12px" color="fg.muted">
          Memuat kode visite…
        </Text>
      )}
      {warning && <Notice>{warning}</Notice>}
      {options && !options.items.length && (
        <Notice>Belum ada kode visite aktif (kode tindakan berawalan {options.code_prefix}) di master katalog.</Notice>
      )}
      <SelectField
        name="visit_code"
        label="Kode visite"
        initial={initialCode}
        required
        options={(options?.items ?? []).map(item => ({ value: item.code, label: `${item.name} · ${item.code}` }))}
        onChange={setCode}
      />
      {state === "auto" && option?.auto_tariff && (
        <Text fontSize="12px" mt="2">
          Biaya otomatis dari master tarif: {rupiah(option.auto_tariff.net_amount)}.
        </Text>
      )}
      {state === "choose" && (
        <Box mt="3">
          <SelectField
            name="visit_tariff_id"
            label="Tarif visite"
            initial={initialTariff}
            required
            options={option!.tariffs.map(t => ({
              value: t.id,
              label: `${t.name ?? t.id}${t.price ? ` · ${rupiah(t.price)}` : ""}`
            }))}
          />
        </Box>
      )}
      {state === "pending" && (
        <Text fontSize="12px" mt="2" color="fg.muted">
          Tarif untuk kode ini belum tersedia pada penjamin dan kelas pasien. Visite tetap tercatat; kasir menetapkan
          tarif kemudian.
        </Text>
      )}
    </Box>
  );
}

// F1. Daftar visite episode dengan status biaya; dokter pencatat bisa membatalkan dengan alasan.
export function VisitList({ encounterID, revision = 0 }: { encounterID: string; revision?: number }) {
  const session = useSession(),
    key = useIdempotency();
  const [items, setItems] = useState<DoctorVisit[]>([]),
    [cancelling, setCancelling] = useState<DoctorVisit | null>(null),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const load = useCallback(async () => {
    const r = await apiRequest<{ items: DoctorVisit[] }>(`emr/encounters/${encounterID}/visits`);
    setItems(r.items ?? []);
  }, [encounterID]);
  useEffect(() => {
    void Promise.resolve()
      .then(load)
      .catch(e => setError(errorMessage(e)));
  }, [load, revision]);
  async function cancel(form: FormData) {
    if (!cancelling) return;
    setBusy(true);
    setError("");
    try {
      const payload = { version: cancelling.version, reason: String(form.get("reason") ?? "").trim() };
      await apiRequest(
        `emr/visits/${cancelling.id}/cancel`,
        {
          method: "POST",
          body: JSON.stringify({ ...payload, idempotency_key: key({ id: cancelling.id, ...payload }) })
        },
        session.csrf_token
      );
      setCancelling(null);
      await load();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Panel title="Visite dokter">
      {error && <Notice error>{error}</Notice>}
      <Text fontSize="12px" color="fg.muted" mb="3">
        Visite tercatat saat dokumen visite difinalkan. Biayanya diambil dari master tarif.
      </Text>
      {!items.length ? (
        <Text fontSize="12px" color="fg.muted">
          Belum ada visite tercatat.
        </Text>
      ) : (
        items.map(v => (
          <Box key={v.id} borderTop="1px solid" borderColor="border.line" py="3" data-testid="visit-row">
            <HStack justify="space-between" flexWrap="wrap" gap="2">
              <Box minW="0">
                <Text fontWeight="600" fontSize="13px">
                  {v.name}
                </Text>
                <Text fontSize="11px" color="fg.muted">
                  {timeLabel(v.occurred_at)} · {v.doctor_snapshot?.name ?? v.doctor_snapshot?.staff_name ?? "Dokter"} ·{" "}
                  {visitChargeLabel(v)}
                </Text>
                {v.cancel_reason && (
                  <Text fontSize="11px" color="fg.muted">
                    Alasan batal: {v.cancel_reason}
                  </Text>
                )}
              </Box>
              {canCancelVisit(v, session.user, session.permissions) && (
                <Button size="xs" variant="ghost" colorPalette="red" onClick={() => setCancelling(v)}>
                  Batalkan visite
                </Button>
              )}
            </HStack>
            {cancelling?.id === v.id && (
              <form
                onSubmit={e => {
                  e.preventDefault();
                  void cancel(new FormData(e.currentTarget));
                }}
              >
                <Box mt="3">
                  <TextArea name="reason" label="Alasan pembatalan" required minLength={10} maxLength={1000} />
                  <HStack mt="2">
                    <Button type="submit" size="xs" colorPalette="red" loading={busy}>
                      Konfirmasi batal
                    </Button>
                    <Button size="xs" variant="ghost" onClick={() => setCancelling(null)}>
                      Tutup
                    </Button>
                  </HStack>
                </Box>
              </form>
            )}
          </Box>
        ))
      )}
    </Panel>
  );
}
