"use client";

import { useState } from "react";
import { Box, Button, Flex, HStack, Text, Textarea } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { useDeskRead } from "./desk-read";
import { errorMessage, useIdempotency } from "./shared";
import {
  complaintNoteMax,
  complaintPayload,
  complaintSummary,
  draftFrom,
  toggleComplaint,
  type ChiefComplaint,
  type ComplaintDraft,
  type ComplaintOption
} from "./chief-complaint-rules";

// A4. Checklist keluhan dari master (jenis "complaint") ditambah catatan bebas.
export function ComplaintPicker({
  value,
  onChange,
  disabled
}: {
  value: ComplaintDraft;
  onChange: (v: ComplaintDraft) => void;
  disabled?: boolean;
}) {
  const options = useDeskRead<{ items: ComplaintOption[] }>("frontdesk/chief-complaint-options");
  const items = options.data?.items ?? [];
  return (
    <Box data-testid="complaint-picker">
      <Text fontSize="xs" fontWeight="600" mb="2">
        Keluhan utama
      </Text>
      {options.error && <Notice error>{options.error}</Notice>}
      {!options.loading && !items.length && !options.error && (
        <Text fontSize="xs" color="fg.muted" mb="2">
          Daftar keluhan belum ada di master. Tulis keluhan di catatan.
        </Text>
      )}
      <Flex gap="2" flexWrap="wrap" mb="3" role="group" aria-label="Pilihan keluhan utama">
        {items.map(o => {
          const on = value.codes.includes(o.code);
          return (
            <Button
              key={o.id}
              size="xs"
              type="button"
              variant={on ? "solid" : "outline"}
              colorPalette="brand"
              bg={on ? undefined : "white"}
              aria-pressed={on}
              disabled={disabled}
              onClick={() => onChange(toggleComplaint(value, o.code))}
            >
              {o.name}
            </Button>
          );
        })}
      </Flex>
      <Textarea
        size="sm"
        bg="white"
        rows={2}
        maxLength={complaintNoteMax}
        value={value.note}
        disabled={disabled}
        onChange={e => onChange({ ...value, note: e.target.value })}
        placeholder="Catatan keluhan (opsional), misalnya sejak kapan"
        aria-label="Catatan keluhan utama"
      />
    </Box>
  );
}

// Panel baca keluhan untuk layar kunjungan, perawat dan dokter. Petugas pendaftaran
// (frontdesk.write) bisa memperbarui; setiap perubahan disimpan sebagai revisi baru.
export function ChiefComplaintPanel({ encounterId }: { encounterId: string }) {
  const session = useSession();
  const key = useIdempotency();
  const read = useDeskRead<{ latest: ChiefComplaint | null; history: ChiefComplaint[] }>(
    `frontdesk/encounters/${encounterId}/chief-complaint`
  );
  const [draft, setDraft] = useState<ComplaintDraft | null>(null);
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const canEdit = session.permissions.includes("frontdesk.write");
  const latest = read.data?.latest;
  async function save() {
    const body = draft && complaintPayload(draft);
    if (!body || busy) return;
    setBusy(true);
    setError("");
    try {
      await apiRequest(
        `frontdesk/encounters/${encounterId}/chief-complaint`,
        {
          method: "POST",
          body: JSON.stringify({ ...body, idempotency_key: key({ encounter: encounterId, ...body }) })
        },
        session.csrf_token
      );
      setDraft(null);
      read.reload();
    } catch (problem) {
      setError(errorMessage(problem));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Box bg="white" border="1px solid #DAE1E7" borderRadius="lg" p="4" mb="4" data-testid="chief-complaint">
      <HStack justify="space-between" align="start" mb="1">
        <Text fontSize="sm" fontWeight="650">
          Keluhan utama
        </Text>
        {canEdit && !draft && (
          <Button size="xs" variant="outline" onClick={() => setDraft(draftFrom(latest))}>
            {latest ? "Perbarui" : "Catat"}
          </Button>
        )}
      </HStack>
      {read.error && <Notice error>{read.error}</Notice>}
      {!draft && (
        <Text fontSize="sm" color={latest ? "fg" : "fg.muted"} overflowWrap="anywhere">
          {read.loading ? "Memuat…" : complaintSummary(latest)}
        </Text>
      )}
      {latest && !draft && latest.revision > 1 && (
        <Text fontSize="11px" color="fg.muted" mt="1">
          Revisi {latest.revision}
        </Text>
      )}
      {draft && (
        <>
          <ComplaintPicker value={draft} onChange={setDraft} disabled={busy} />
          {error && (
            <Box mt="2">
              <Notice error>{error}</Notice>
            </Box>
          )}
          <HStack mt="3">
            <Button size="sm" colorPalette="brand" loading={busy} disabled={!complaintPayload(draft)} onClick={save}>
              Simpan keluhan
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={busy}
              onClick={() => {
                setDraft(null);
                setError("");
              }}
            >
              Batal
            </Button>
          </HStack>
        </>
      )}
    </Box>
  );
}
