"use client";

import { useEffect, useState } from "react";
import { Box, Button, Field, HStack, Input, NativeSelect, Text } from "@chakra-ui/react";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, jakartaInput, utcInput } from "./shared";
import type { ListResult, Schedule } from "./types";

type Device = { id: string; code: string; name: string; location_code: string; available: boolean };

export function ScheduleEquipment({ row, detail }: { row: Schedule; detail?: boolean }) {
  if (!row.equipment_id) return null;
  return <Box mt="1">
    <Text fontSize={detail ? "sm" : "xs"}>{row.equipment_code} · {row.equipment_name} · {row.equipment_location}</Text>
    {row.equipment_blocked && row.status !== "cancelled" && <Text fontWeight="medium" color="orange.800" fontSize="xs">
      Alat tidak tersedia.{detail && (row.status === "published"
        ? " Tangguhkan sesi dan tindak lanjuti booking sebelum mengatur pengganti."
        : " Pilih alat atau waktu lain sebelum publikasi.")}
    </Text>}
  </Box>;
}

function interval(start: string, end: string) {
  try {
    const from = utcInput(start), until = utcInput(end);
    const duration = Date.parse(until) - Date.parse(from);
    if (duration > 0 && duration <= 86400000) return { starts_at: from, ends_at: until };
  } catch { /* A partially entered time is not a valid search interval yet. */ }
}

export function SessionTimes({ existing }: { existing: Schedule | null }) {
  const [start, setStart] = useState(jakartaInput(existing?.starts_at));
  const [end, setEnd] = useState(jakartaInput(existing?.ends_at));
  const [chosen, setChosen] = useState(existing?.equipment_id ?? "");
  const [label, setLabel] = useState([existing?.equipment_code, existing?.equipment_name, existing?.equipment_location].filter(Boolean).join(" · "));
  const [term, setTerm] = useState("");
  const [offset, setOffset] = useState(0);
  const [result, setResult] = useState<{ query: string; rows: Device[]; error?: string }>();
  const slot = interval(start, end);
  const query = slot ? new URLSearchParams({ ...slot, q: term.trim(), limit: "20", offset: String(offset),
    ...(existing ? { schedule_id: existing.id } : {}) }).toString() : "";
  const ready = result?.query === query;
  const rows = ready ? result.rows : [];
  const selected = rows.find(item => item.id === chosen);
  const mandatory = !!existing?.equipment_id && existing.status !== "draft";
  useEffect(() => {
    if (!query) return;
    const controller = new AbortController();
    const timeout = setTimeout(() => {
      apiRequest<ListResult<Device>>("frontdesk/schedule-equipment?" + query, { signal: controller.signal })
        .then(data => { if (!controller.signal.aborted) setResult({ query, rows: data.items }); })
        .catch(error => { if (!controller.signal.aborted) setResult({ query, rows: [], error: errorMessage(error) }); });
    }, 250);
    return () => { clearTimeout(timeout); controller.abort(); };
  }, [query]);

  const describe = (device: Device) => [device.code, device.name, device.location_code].join(" · ");
  return <>
    <Field.Root required><Field.Label>Mulai sesi (WIB)</Field.Label>
      <Input name="starts_at" type="datetime-local" value={start} onChange={e => { setStart(e.target.value); setOffset(0); }} required />
    </Field.Root>
    <Field.Root required><Field.Label>Akhir sesi (WIB)</Field.Label>
      <Input name="ends_at" type="datetime-local" value={end} onChange={e => { setEnd(e.target.value); setOffset(0); }} required />
    </Field.Root>
    <Box gridColumn="1 / -1" borderTopWidth="1px" pt="4" minW="0">
      <input type="hidden" name="equipment_id" value={chosen} />
      <HStack align="end" flexWrap="wrap" gap="3">
        <Field.Root flex="1 1 210px"><Field.Label>Cari alat IPSRS</Field.Label>
          <Input placeholder="Kode, nama, atau lokasi" maxLength={100} value={term} onChange={e => { setTerm(e.target.value); setOffset(0); }} />
        </Field.Root>
        <Field.Root flex="2 1 300px" minW="0" required={mandatory}><Field.Label>Alat untuk sesi ini</Field.Label>
          <NativeSelect.Root>
            <NativeSelect.Field aria-required={mandatory} value={chosen} onChange={e => {
              const id = e.target.value, device = rows.find(row => row.id === id);
              setChosen(id); setLabel(device ? describe(device) : "");
            }}>
              {!mandatory && <option value="">Tanpa alat</option>}
              {chosen && !selected && <option value={chosen}>{label} (pilihan saat ini)</option>}
              {rows.map(row => <option key={row.id} value={row.id} disabled={!row.available}>
                {describe(row)}{row.available ? "" : " — tidak tersedia"}
              </option>)}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
        </Field.Root>
      </HStack>
      <Text aria-live="polite" mt="2" fontSize="xs" color={ready && (result.error || selected?.available === false) ? "orange.800" : "fg.muted"}>
        {!slot ? "Isi waktu sesi hingga 24 jam untuk melihat ketersediaan alat." : !ready ? "Memeriksa jadwal alat…"
          : result.error || (selected?.available === false ? "Alat ini tidak tersedia. Pilih pengganti atau ubah waktu sesi."
            : !rows.length ? "Tidak ada alat yang cocok pada halaman ini."
            : "Pilih alat bila diperlukan. Jadwal poli dan radiologi diperiksa kembali saat disimpan.")}
      </Text>
      {(offset > 0 || rows.length === 20) && <HStack mt="2">
        <Button type="button" size="xs" variant="outline" disabled={!offset} onClick={() => setOffset(offset - 20)}>Alat sebelumnya</Button>
        <Button type="button" size="xs" variant="outline" disabled={rows.length !== 20} onClick={() => setOffset(offset + 20)}>Alat berikutnya</Button>
      </HStack>}
    </Box>
  </>;
}
