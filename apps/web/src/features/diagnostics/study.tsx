"use client";

import { useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { canDiagnostics } from "@/lib/diagnostic-access";
import {
  Confirmation, Datum, Details, Feedback, FormButtons, fv, jakartaInput, messageOf, Pagination,
  Panel, Reason, Select, Status, TextField, timeLabel, useList, useMutation, utcInput,
} from "./shared";
import { caseContext, type CaseContext, type CaseDetail } from "./types";
import { type Device, equipmentIssue, studyResource } from "./study-equipment";

const grid = { base: "1fr", md: "repeat(2,minmax(0,1fr))" };

function DeviceOptions({ detail, filters }: { detail: CaseDetail; filters: string }) {
  const list = useList<Device>("cases/" + detail.item.id + "/equipment", filters);
  if (list.loading) return <Text role="status">Memeriksa ketersediaan alat…</Text>;
  if (list.error) return <Feedback error={list.error} />;
  if (!list.offset && !list.items.length) {
    return <TextField name="modality" label="Modalitas / sumber daya jadwal"
      initial={detail.study?.modality ?? detail.item.profile_snapshot.method} required maxLength={64}
      hint="Belum ada alat radiologi di register IPSRS fasilitas ini. Konfirmasikan ketersediaan alat sesuai SOP unit." />;
  }
  return <Box as="fieldset" border="0" minW="0" p="0">
    <Text as="legend" fontSize="sm" fontWeight="medium" mb="2">Pilih alat radiologi</Text>
    {list.items.map(row => <Box key={row.id} as="label" display="flex" gap="3" alignItems="start"
      borderTopWidth="1px" py="3" fontSize="sm" overflowWrap="anywhere">
      <input type="radio" name="equipment_id" value={row.id} required disabled={row.issue !== ""}
        style={{ marginTop: 4 }} />
      <Box>
        <Text fontWeight="medium">{row.modality} · {row.code} · {row.name}</Text>
        <Text fontSize="xs" color="fg.muted">Lokasi {row.location_code}</Text>
        <Text fontSize="xs" color={row.issue ? "#92400E" : "brand.700"}>{equipmentIssue(row.issue) || "Tersedia"}</Text>
      </Box>
    </Box>)}
    {list.items.every(row => !!row.issue) && <Text fontSize="sm">Tidak ada alat tersedia di halaman ini. Periksa jadwal atau konfirmasi ke IPSRS.</Text>}
    {!!(list.offset || list.items.length === 20) &&
      <Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} />}
    <Button size="xs" variant="outline" type="button" onClick={list.reload}>Periksa ulang alat</Button>
  </Box>;
}

function ScheduleFields({ detail }: { detail: CaseDetail }) {
  const [start, setStart] = useState(() => jakartaInput().slice(0, 16));
  const [end, setEnd] = useState("");
  const duration = Date.parse(end + "+07:00") - Date.parse(start + "+07:00");
  const valid = duration > 0 && duration <= 24 * 3600000;
  const filters = valid ? "&" + new URLSearchParams({ starts_at: utcInput(start), ends_at: utcInput(end) }) : "";
  return <>
    <Grid templateColumns={grid} gap="4" mb="4">
      <Field.Root required><Field.Label>Mulai jadwal (WIB)</Field.Label>
        <Input name="starts_at" type="datetime-local" required value={start} onChange={e => setStart(e.target.value)} />
      </Field.Root>
      <Field.Root required><Field.Label>Akhir jadwal (WIB)</Field.Label>
        <Input name="ends_at" type="datetime-local" required value={end} onChange={e => setEnd(e.target.value)} />
      </Field.Root>
    </Grid>
    {valid ? <DeviceOptions detail={detail} filters={filters} key={filters} /> :
      <Text fontSize="sm" role="status">Pilih rentang waktu hingga 24 jam untuk memeriksa alat yang tersedia.</Text>}
  </>;
}

export function RadiologyStudy({ context, detail, changed }: { context: CaseContext; detail: CaseDetail; changed: () => void }) {
  const { item: row, study } = detail;
  const session = useSession();
  const [form, setForm] = useState<"schedule" | "study" | null>(null);
  const [status, setStatus] = useState("manual_reference");
  const [viewerError, setViewerError] = useState("");
  const [viewerBusy, setViewerBusy] = useState(false);
  const command = useMutation(changed);
  const writable = canDiagnostics(session.permissions, "write", "radiology") && row.status !== "cancelled" && row.status !== "released" && !row.blocked;
  const canSchedule = writable && row.status === "accepted" && (!study || study.status === "scheduled");
  const canReference = writable && study && (!study.equipment_id || row.status !== "accepted");

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      const fields = form === "schedule" ? {
        ...studyResource(fv(data, "equipment_id"), fv(data, "modality"), study?.version),
        starts_at: utcInput(fv(data, "starts_at")), ends_at: utcInput(fv(data, "ends_at")),
      } : {
        study_instance_uid: status === "manual_reference" ? fv(data, "study_instance_uid") : "",
        archive_code: status === "manual_reference" ? fv(data, "archive_code") : "", status,
      };
      if (await command.run(`cases/${row.id}/${form}`, {
        ...caseContext(context), version: row.version, ...fields, reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref"),
      }, form === "schedule" ? "Jadwal studi tersimpan." : "Referensi studi atau gangguan PACS dicatat.")) setForm(null);
    } catch (error) { command.setError(messageOf(error)); }
  }
  async function viewer() {
    setViewerBusy(true); setViewerError("");
    try {
      await apiRequest(`diagnostics/cases/${row.id}/viewer`);
      setViewerError("Respons viewer belum menyediakan tampilan studi terverifikasi. Hubungi pengelola integrasi.");
    } catch (error) { setViewerError(messageOf(error)); }
    finally { setViewerBusy(false); }
  }
  return <>
    <Feedback error={command.error || viewerError} message={command.message} />
    <Panel title="Jadwal dan referensi studi radiologi">
      <Text fontSize="sm" color="fg.muted" mb="5">Nomor akses menghubungkan order dengan studi pasien. Citra tetap berada di PACS.</Text>
      {study ? <>
        <Status value={study.status} />
        <Details>
          <Datum label="Modalitas" value={study.modality} />
          {study.equipment_code && <Datum label="Alat dan lokasi" value={study.equipment_code + " · " + study.equipment_location} />}
          <Datum label="Mulai jadwal" value={timeLabel(study.starts_at)} />
          <Datum label="Akhir jadwal" value={timeLabel(study.ends_at)} />
          <Datum label="Study Instance UID" value={study.study_instance_uid} />
          <Datum label="Kode arsip" value={study.archive_code} />
          <Datum label="Bukti / alasan" value={`${study.evidence_ref ?? "—"} · ${study.reason ?? "—"}`} />
        </Details>
        {!!study.equipment_issue && <Feedback error={equipmentIssue(study.equipment_issue) + " Periksa kembali jadwal sebelum memulai."} />}
        {study.equipment_id && row.status === "accepted" && <Text fontSize="sm" mb="4">
          Pindai dan mulai pemeriksaan dalam slot alat. Ketersediaan diperiksa lagi saat pemindaian. Catat referensi studi sesudahnya.
        </Text>}
      </> : <Text fontSize="sm" color="fg.muted" mb="5">Belum ada jadwal atau referensi studi.</Text>}
      <HStack gap="3" flexWrap="wrap">
        {canSchedule && <Button size="sm" variant="outline" disabled={!!form} onClick={() => { command.clear(); setForm("schedule"); }}>
          {study ? "Jadwalkan ulang" : "Jadwalkan studi"}
        </Button>}
        {canReference && <Button size="sm" variant="outline" disabled={!!form} onClick={() => { command.clear(); setForm("study"); }}>
          Catat referensi / gangguan PACS
        </Button>}
        <Button size="sm" variant="outline" loading={viewerBusy} disabled={command.busy} onClick={() => void viewer()}>Periksa viewer terotorisasi</Button>
      </HStack>
    </Panel>
    {form && <Panel title={form === "schedule" ? (study ? "Jadwalkan ulang studi" : "Jadwalkan modalitas") : "Catat referensi studi atau downtime"}>
      <form onSubmit={save}><fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
        {form === "schedule" ? <ScheduleFields detail={detail} /> : <Grid templateColumns={grid} gap="4">
          <Select name="status" label="Status sumber PACS" value={status} onChange={setStatus} options={[
            { value: "manual_reference", label: "Referensi manual yang diperiksa" }, { value: "unavailable", label: "Tidak tersedia / downtime" }]} />
          {status === "manual_reference" && <>
            <TextField name="archive_code" label="Kode arsip / sumber" initial={study?.archive_code} required />
            <TextField name="study_instance_uid" label="DICOM Study Instance UID" initial={study?.study_instance_uid} required
              hint="Masukkan pengenal numerik bertitik dari arsip yang diperiksa." maxLength={64} />
          </>}
        </Grid>}
        <Box mt="4"><TextField name="evidence_ref" label="Referensi bukti jadwal / studi / downtime" required maxLength={500} /></Box>
        <Reason label="Alasan dan sumber yang ditelaah" />
        <Confirmation>Saya telah mencocokkan pasien {context.patient.canonical.name} / {context.patient.canonical.mrn}, nomor akses dan bukti sumber. Pencatatan ini tidak menyatakan PACS atau citra sudah dapat diakses.</Confirmation>
        <FormButtons busy={command.busy} label={form === "schedule" ? "Simpan jadwal" : "Simpan referensi sumber"} cancel={() => setForm(null)} />
      </fieldset></form>
    </Panel>}
  </>;
}
