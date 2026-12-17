"use client";

import { useState, type FormEvent } from "react";
import { Box, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { documentCode, orderID, proof } from "./purchase";
import { Evidence } from "./purchase-forms";
import {
  actionLabels, allowedActions, checkDowntime, equipmentAccess, testOutcome, upcomingDate, workLabels,
  type Action, type Candidate, type Equipment,
} from "./equipment";
import {
  Confirmation, Datum, Feedback, FormButtons, jakartaInput, messageOf, Pagination,
  Panel, Select, TextField, utcInput, type useMutation, useList,
} from "./shared";
import type { Location } from "./types";

export type Edit = { action: "register"; asset: Candidate } | { action: Action; row: Equipment };

const reasons = {
  reassign: "Alasan perubahan", damage: "Kerusakan yang dilaporkan", plan: "Ruang lingkup pekerjaan",
  reschedule: "Alasan perubahan jadwal", start: "Kondisi awal dan tindakan", complete: "Pekerjaan dan hasil uji",
  review: "Alasan keputusan",
};
const confirmations = {
  register: "Saya sudah memeriksa kartu aset, nomor seri, penempatan, jadwal dan bukti kelayakan awal.",
  reassign: "Lokasi dan penanggung jawab sesuai bukti penempatan.",
  damage: "Kerusakan sudah diverifikasi. Pelaporan memblokir alat dan menghentikan perintah kerja aktif.",
  plan: "Teknisi dan waktu henti sudah dikonfirmasi dengan unit pemilik.",
  reschedule: "Perubahan jadwal dan teknisi sudah dikonfirmasi dengan unit pemilik.",
  start: "Alat tidak digunakan untuk layanan dan pekerjaan siap dimulai.",
  complete: "Saya telah memeriksa hasil pengujian dan mencantumkan bukti penyelesaian.",
  review: "Saya telah meninjau kondisi alat serta bukti pengujian dan berwenang mengambil keputusan.",
};
const columns = { base: "1fr", md: "repeat(2, minmax(0, 1fr))" };
const todayWIB = () => jakartaInput().slice(0, 10);
const dateInput = (value?: string | null) => value
  ? new Date(Date.parse(value) + 7 * 3600000).toISOString().slice(0, 16) : "";

function Placement({ row }: { row?: Equipment }) {
  const list = useList<Location>("locations");
  const [selected, setSelected] = useState(row ? { value: row.location_id, label: row.location_code } : undefined);
  const options = list.items.filter(item => item.active).map(item => ({ value: item.id, label: item.code + " · " + item.name }));
  if (selected && !options.some(item => item.value === selected.value)) options.unshift(selected);
  return <>
    <Box>
      <Select name="location_id" label="Lokasi aktif" options={options} value={selected?.value ?? ""}
        onChange={id => setSelected(options.find(item => item.value === id))} />
      <Feedback error={list.error} />
      {list.loading && <Text fontSize="xs" role="status">Memuat lokasi…</Text>}
      {!list.loading && !list.error && !options.length && <Text fontSize="xs">Tidak ada lokasi aktif di halaman ini.</Text>}
      {(list.offset > 0 || list.items.length === 20) &&
        <Pagination count={list.items.length} offset={list.offset} loading={list.loading} change={list.setOffset} />}
    </Box>
    <TextField name="responsible" label="Penanggung jawab" initial={row?.responsible} maxLength={120} required />
  </>;
}

function RegisterFields({ asset }: { asset: Candidate }) {
  return <>
    <Text color="fg.muted" mb="4" fontSize="sm">Gunakan tanggal jatuh tempo sesuai dokumen teknis. Alat menunggu pemeriksaan terpisah sebelum bisa dijadwalkan.</Text>
    <Grid templateColumns={columns} gap="4">
      {asset.serial_number
        ? <Datum label="Nomor seri dari penerimaan PO" value={asset.serial_number} />
        : <TextField name="serial_number" label="Nomor seri" required maxLength={100} />}
      <TextField name="modality" label="Kode modalitas radiologi" maxLength={64}
        hint="Khusus radiologi, misalnya CT. Beberapa alat boleh memakai kode yang sama. Setelah alat radiologi pertama terdaftar, jadwal radiologi memerlukan alat dari register." />
      <Placement />
      <TextField name="maintenance_due" type="date" label="Jatuh tempo pemeliharaan" required />
      <TextField name="calibration_due" type="date" label="Jatuh tempo kalibrasi" required />
      <Evidence />
    </Grid>
  </>;
}

function WorkFields({ action, row }: { action: Action; row: Equipment }) {
  const [outcome, setOutcome] = useState("");
  const repair = row.status === "damaged";
  const change = action === "reschedule";
  return <>
    {(action === "start" || change) && <Text color="fg.muted" mb="4" fontSize="sm">
      Catat waktu dalam WIB. Alat tetap diblokir selama pekerjaan dan pemeriksaan hasil.
    </Text>}
    {action === "damage" && <Text color="fg.muted" mb="4" fontSize="sm">
      Segera periksa kembali layanan yang sudah terjadwal pada alat ini bersama unit terkait.
    </Text>}
    <Grid templateColumns={columns} gap="4">
      {action === "reassign" && <Placement row={row} />}
      {action === "damage" && <TextField name="ticket_number" label="Nomor tiket kerusakan" maxLength={64} required />}
      {action === "plan" && <>
        <TextField name="work_number" label="Nomor perintah kerja" maxLength={64} required />
        {repair ? <Datum label="Jenis pekerjaan" value={workLabels.repair} /> :
          <Select name="work_kind" label="Jenis pekerjaan" options={[
            { label: workLabels.maintenance, value: "maintenance" }, { label: workLabels.calibration, value: "calibration" },
          ]} />}
      </>}
      {(action === "plan" || change) && <>
        <TextField name="technician" label="Teknisi" required maxLength={120} initial={change ? row.technician : undefined} />
        <TextField name="starts_at" label="Mulai terjadwal (WIB)" type="datetime-local" required
          initial={change ? dateInput(row.starts_at) : jakartaInput().slice(0, 16)} />
        <TextField name="ends_at" label="Selesai terjadwal (WIB)" type="datetime-local" required
          initial={change ? dateInput(row.ends_at) : undefined} />
      </>}
      {action === "complete" && <>
        <Select name="outcome" label="Hasil pengujian" value={outcome} onChange={setOutcome} options={[
          { label: "Lulus · ajukan pemeriksaan", value: "passed" },
          { label: "Gagal · perlu perbaikan", value: "failed" },
        ]} />
        {outcome === "passed" && row.work_kind && row.work_kind !== "repair" &&
          <TextField name="next_due" label={"Jatuh tempo " + workLabels[row.work_kind].toLowerCase() + " berikutnya"} type="date" required />}
      </>}
      {action === "review" && <Select name="decision" label="Keputusan pemeriksa" options={[
        { label: "Setujui hasil pemeriksaan", value: "approve" },
        { label: "Tidak laik · perlu perbaikan", value: "reject" },
      ]} />}
      <Field.Root required>
        <Field.Label>{reasons[action]}</Field.Label>
        <Input name="reason" required minLength={10} maxLength={200} autoComplete="off" />
        <Field.HelperText>10–200 karakter tanpa identitas pasien.</Field.HelperText>
      </Field.Root>
      <Evidence />
    </Grid>
  </>;
}

function fields(edit: Edit, data: FormData) {
  const value = (key: string) => String(data.get(key) ?? "").trim();
  const assignment = () => {
    const location_id = orderID(value("location_id")), responsible = value("responsible");
    if (!location_id || responsible.length < 2) throw new Error("Pilih lokasi dan isi nama penanggung jawab minimal dua karakter.");
    return { location_id, responsible };
  };
  const evidence_ref = proof(value("evidence_ref"));
  const today = todayWIB();
  if (edit.action === "register") {
    const { asset } = edit;
    return {
      asset_id: asset.asset_id, serial_number: asset.serial_number || value("serial_number"),
      modality: value("modality") ? documentCode(value("modality")).toUpperCase() : "",
      ...assignment(), maintenance_due: upcomingDate(value("maintenance_due"), today),
      calibration_due: upcomingDate(value("calibration_due"), today), evidence_ref,
    };
  }
  const { action, row } = edit;
  const base = { version: row.version, reason: proof(value("reason")), evidence_ref };
  switch (action) {
    case "reassign": return { ...base, ...assignment() };
    case "damage": return { ...base, ticket_number: documentCode(value("ticket_number")) };
    case "plan":
    case "reschedule": {
      const technician = value("technician");
      if (technician.length < 2) throw new Error("Isi nama teknisi minimal dua karakter.");
      const interval = checkDowntime(utcInput(value("starts_at")), utcInput(value("ends_at")), today);
      if (action === "reschedule") return { ...base, technician, ...interval };
      const work_kind = row.status === "damaged" ? "repair" : value("work_kind");
      if (!work_kind) throw new Error("Pilih pemeliharaan atau kalibrasi.");
      return { ...base, work_kind, work_number: documentCode(value("work_number")), technician, ...interval };
    }
    case "complete": return { ...base, ...testOutcome(row.work_kind, value("outcome"), value("next_due"), today) };
    case "review": {
      const decision = value("decision");
      if (!["approve", "reject"].includes(decision)) throw new Error("Pilih keputusan pemeriksa.");
      return { ...base, approved: decision === "approve" };
    }
    case "start": return base;
  }
}

export function EquipmentForm({ edit, command, cancel, saved }: {
  edit: Edit; command: ReturnType<typeof useMutation>; cancel: () => void; saved: (id: string) => void;
}) {
  const { permissions } = useSession();
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (command.busy) return;
    try {
      const register = edit.action === "register";
      if (register ? !equipmentAccess(permissions).write : !allowedActions(edit.row, permissions).includes(edit.action)) {
        throw new Error("Tindakan tidak tersedia. Muat ulang dan periksa status alat.");
      }
      const path = register ? "equipment" : "equipment/" + edit.row.id + "/" + edit.action;
      const body = fields(edit, new FormData(event.currentTarget));
      const result = await command.run<{ item: Equipment }>(path, body, "Perubahan tersimpan dalam riwayat alat.");
      if (result) saved(result.item.id);
    } catch (error) { command.setError(messageOf(error)); }
  }
  return <Panel title={actionLabels[edit.action]}><form onSubmit={submit}>
    <fieldset disabled={command.busy} style={{ border: 0, minWidth: 0, padding: 0 }}>
      {edit.action === "register" ? <>
        <HStack wrap="wrap" mb="4" align="start" gap="5">
          <Datum label="Kartu aset" value={edit.asset.code + " · " + edit.asset.name} />
          {edit.asset.po_number && <Datum label="PO dan penerimaan" value={edit.asset.po_number + " · " + edit.asset.receipt_number} />}
        </HStack>
        <RegisterFields asset={edit.asset} />
      </> : <WorkFields action={edit.action} row={edit.row} />}
      <Confirmation>{confirmations[edit.action]}</Confirmation>
      <Feedback error={command.error} />
      <FormButtons label={edit.action === "review" ? "Simpan keputusan" : actionLabels[edit.action]}
        busy={command.busy} cancel={cancel} />
    </fieldset>
  </form></Panel>;
}
