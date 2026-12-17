"use client";

import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { Badge, Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { Plus, RefreshCw } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { columns, fv, shortID, timeLabel, useList } from "@/features/billing/shared";
import { Datum, Panel, SelectField } from "@/features/revenue/shared";
import { CommandForm, Evidence, Results, StaffGate } from "./shared";
import { shiftTimes, uuid, wibInput } from "./operations";

const states = {
  requested: "Menunggu persetujuan shift", published: "Terbit", pending: "Menunggu pemeriksaan presensi",
  approved: "Presensi disetujui", rejected: "Shift ditolak",
};
const attendance = { pending: "Belum dicatat", present: "Hadir", leave: "Izin / cuti", absent: "Tidak hadir" };
const actions = { request: "Ajukan shift", record: "Ajukan presensi", approve: "Setujui", reject: "Tolak" };
const options = (map: Record<string, string>) => Object.entries(map).map(([value, label]) => ({ value, label }));
type Staff = { staff_id: string; employee_code: string; staff_name: string; unit_name: string; assignment_id: string };
type Assignment = Staff & { effective_from: string; effective_until?: string };
type RecordData = {
  version: number; attendance_status: keyof typeof attendance; clock_in?: string; clock_out?: string;
  paid_minutes: number; overtime_minutes: number; reason: string; evidence_ref: string;
};
type Shift = Staff & RecordData & {
  id: string; starts_at: string; ends_at: string; status: keyof typeof states; created_by: string;
  submitted_by?: string; can_review: boolean; can_record: boolean; locked: boolean;
};
type Revision = RecordData & { action: keyof typeof actions; actor_id: string; created_at: string };
type Edit = { action: "request"; staff: Assignment } | { action: "record" | "approve" | "reject"; row: Shift };
const path = "people/shifts";

function Person({ row }: { row: Staff }) {
  return <Box minW="0"><Text fontWeight="semibold">{row.staff_name}</Text>
    <Text fontSize="xs" color="fg.muted">{row.employee_code} · {row.unit_name}</Text></Box>;
}

function SelectStaff({ choose }: { choose: (staff: Assignment) => void }) {
  const [term, setTerm] = useState("");
  const list = useList<Assignment>("people/attendance-assignments", "&q=" + encodeURIComponent(term.trim()));
  return <Panel title="Pilih penugasan staf">
    <Input maxW="420px" placeholder="Cari staf atau unit" aria-label="Cari staf atau unit" value={term} mb="3" maxLength={60}
      onChange={e => { list.setOffset(0); setTerm(e.target.value); }} />
    <Results page={list} empty="Tidak ada penugasan yang sesuai. Periksa data staf dan masa penempatan.">
      {list.items.map(row => <HStack key={row.assignment_id} py="4" gap="3" justify="space-between" wrap="wrap" borderTopWidth="1px">
        <Person row={row} />
        <Text fontSize="sm">{timeLabel(row.effective_from)} – {row.effective_until ? timeLabel(row.effective_until) : "Tanpa batas"}</Text>
        <Button colorPalette="brand" variant="outline" onClick={() => choose(row)}>Pilih staf</Button>
      </HStack>)}
    </Results>
  </Panel>;
}

function Recorded({ value }: { value: RecordData }) {
  return <Grid templateColumns={columns} gap="3" my="3">
    <Datum label="Kehadiran" value={attendance[value.attendance_status]} />
    {value.attendance_status === "present" && <>
      <Datum label="Masuk dan pulang" value={timeLabel(value.clock_in) + " – " + timeLabel(value.clock_out)} />
      <Datum label="Kerja / lembur" value={value.paid_minutes + " / " + value.overtime_minutes + " menit"} />
    </>}
    <Datum label="Alasan" value={value.reason} />
    <Datum label="Bukti" value={value.evidence_ref} />
  </Grid>;
}

function History({ id }: { id: string }) {
  const history = useList<Revision>(path + "/" + id + "/history");
  return <Box mt="4" bg="gray.50" p="4" rounded="md">
    <Text fontWeight="medium">Riwayat shift dan koreksi</Text>
    <Results page={history} empty="Tidak ada riwayat pada halaman ini.">
    {history.items.map(v => <Box key={v.version} mt="4" pt="3" borderTopWidth="1px">
      <Text fontSize="sm" fontWeight="medium">Versi {v.version} · {actions[v.action]} · {timeLabel(v.created_at)} · {shortID(v.actor_id)}</Text>
      <Recorded value={v} />
    </Box>)}
    </Results>
  </Box>;
}

function ShiftInfo({ row }: { row: Shift }) {
  return <>
    <HStack wrap="wrap" justify="space-between">
      <Person row={row} />
      <HStack wrap="wrap">
        {row.locked && <Badge colorPalette="gray">Periode terkunci</Badge>}
        <Badge whiteSpace="normal" colorPalette={row.status === "approved" ? "green" : row.status === "rejected" ? "gray" : "blue"}>
          {states[row.status]}
        </Badge>
      </HStack>
    </HStack>
    <Text mt="2" fontSize="sm" fontWeight="medium">{timeLabel(row.starts_at)} – {timeLabel(row.ends_at)}</Text>
    <Recorded value={row} />
  </>;
}

function ShiftEditor({ edit, close, saved }: { edit: Edit; close: () => void; saved: (row: Shift) => void }) {
  const row = edit.action === "request" ? undefined : edit.row;
  const [kind, setKind] = useState(row?.attendance_status && row.attendance_status !== "pending" ? row.attendance_status : "");
  const recording = edit.action === "record";
  const review = edit.action === "approve" || edit.action === "reject";
  const label = review ? actions[edit.action] + (row?.status === "requested" ? " shift" : " presensi") :
    recording && row?.status === "approved" ? "Ajukan koreksi" : actions[edit.action];
  const times = !row || (recording && kind === "present");
  return <Panel title={label}>
    {edit.action === "request" ? <Person row={edit.staff} /> : <ShiftInfo row={edit.row} />}
    {row && review && <History id={row.id} />}
    <CommandForm<Shift> label={label} attendance cancel={close} saved={saved} confirm="Saya sudah memeriksa staf, penempatan, jadwal dan bukti."
      build={data => {
        const body = { reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref") };
        const [start, end] = times ? shiftTimes(fv(data, "start"), fv(data, "end"), row) : [];
        if (edit.action === "request") return { path, body: { ...body, assignment_id: edit.staff.assignment_id, starts_at: start, ends_at: end } };
        if (recording && !kind) throw new Error("Pilih kehadiran staf.");
        const recorded = recording ? { attendance_status: kind, ...(times ? { clock_in: start, clock_out: end } : {}) } : {};
        return { path: path + "/" + edit.row.id + "/" + edit.action, body: { ...body, ...recorded, version: edit.row.version } };
      }}>
      {!review && <Text my="4" color="fg.muted" fontSize="sm">{recording ?
        "Masukkan waktu aktual. Waktu kerja di luar shift dihitung sebagai lembur. Izin dan tidak hadir dicatat nol menit." :
        "Gunakan waktu WIB. Untuk shift malam, pilih tanggal berikutnya sebagai akhir shift."}</Text>}
      <Grid templateColumns={columns} gap="4" mt="4">
        {recording && <SelectField name="status" label="Kehadiran" options={options(attendance).filter(v => v.value !== "pending")}
          initial={kind} onValueChange={setKind} required />}
        {times && ["start", "end"].map((name, i) => <Field.Root key={name} required minW="0">
          <Field.Label>{(recording ? ["Masuk", "Pulang"] : ["Mulai shift", "Selesai shift"])[i]} (WIB)</Field.Label>
          <Input type="datetime-local" name={name} required step={60} defaultValue={wibInput(i ? row?.clock_out : row?.clock_in)} />
        </Field.Root>)}
        <Evidence name="reason" label={review ? "Alasan keputusan" : "Alasan pencatatan"} /><Evidence />
      </Grid>
    </CommandForm>
  </Panel>;
}

function ShiftCard({ row, change }: { row: Shift; change: (edit: Edit) => void }) {
  const [history, setHistory] = useState(false);
  const { permissions } = useSession();
  const review = !row.locked && row.can_review && permissions.includes("people.attendance.review");
  return <Box as="article" py="5" borderTopWidth="1px">
    <ShiftInfo row={row} />
    <HStack wrap="wrap">
      {review && <>
        <Button colorPalette="brand" onClick={() => change({ action: "approve", row })}>{row.status === "requested" ? "Setujui shift" : "Setujui presensi"}</Button>
        <Button variant="outline" onClick={() => change({ action: "reject", row })}>Tolak</Button>
      </>}
      {!row.locked && row.can_record && permissions.includes("people.attendance.write") &&
        <Button colorPalette="brand" onClick={() => change({ action: "record", row })}>{row.status === "approved" ? "Ajukan koreksi" : "Catat presensi"}</Button>}
      <Button variant="outline" aria-expanded={history} onClick={() => setHistory(!history)}>{history ? "Tutup riwayat" : "Riwayat"}</Button>
    </HStack>
    {history && <History id={row.id} />}
  </Box>;
}

function Shifts() {
  const { permissions } = useSession(), params = useSearchParams();
  const requested = params.get("shift") ?? "";
  const [focus, setFocus] = useState(uuid.test(requested) ? requested : "");
  const [month, setMonth] = useState(/^\d{4}-\d\d$/.test(params.get("month") ?? "") ? params.get("month")! : "");
  const [term, setTerm] = useState("");
  const initialStatus = params.get("status") ?? "";
  const [status, setStatus] = useState(Object.hasOwn(states, initialStatus) ? initialStatus : "");
  const [mode, setMode] = useState<"staff" | Edit | null>(null);
  const [success, setSuccess] = useState("");
  const query = focus ? "&id=" + focus : "&month=" + month + "&status=" + status + "&q=" + encodeURIComponent(term.trim());
  const results = useList<Shift>(path, query, !mode);
  const reset = () => { setSuccess(""); results.setOffset(0); };
  function save(row: Shift) {
    reset(); setMode(null); setFocus(row.id); setSuccess("Perubahan shift disimpan. " + states[row.status] + ".");
    results.reload();
  }
  return <>
    <PageIntro title="Roster & presensi" description="Kelola shift per unit dan periksa kehadiran, izin, koreksi serta lembur sebelum penggajian."
      action={!mode && permissions.includes("people.attendance.write") &&
        <Button colorPalette="brand" onClick={() => { reset(); setMode("staff"); }}><Plus /> Ajukan shift</Button>} />
    {mode === "staff" ? <>
      <Button variant="outline" mb="4" onClick={() => setMode(null)}>Kembali ke daftar</Button>
      <SelectStaff choose={staff => setMode({ action: "request", staff })} />
    </> : mode ? <ShiftEditor edit={mode} close={() => setMode(null)} saved={save} /> :
      <Panel>
        {success && <Notice>{success}</Notice>}
        <HStack wrap="wrap" mb="5" align="end">
          {focus ? <Button variant="outline" onClick={() => { reset(); setFocus(""); }}>Semua shift</Button> : <>
            <Field.Root maxW="200px"><Field.Label>Bulan mulai shift</Field.Label>
              <Input type="month" value={month} onChange={e => { reset(); setMonth(e.target.value); }} /></Field.Root>
            <Box maxW="100%"><SelectField label="Status" name="state" options={options(states)} initial={status} emptyLabel="Semua status"
              onValueChange={v => { reset(); setStatus(v); }} /></Box>
            <Field.Root flex="1" minW="180px"><Field.Label>Cari staf atau unit</Field.Label>
              <Input value={term} maxLength={60} onChange={e => { reset(); setTerm(e.target.value); }} /></Field.Root>
          </>}
          <Button variant="outline" onClick={results.reload}><RefreshCw /> Perbarui</Button>
        </HStack>
        <Results page={results} empty="Tidak ada shift pada pilihan ini.">
          {results.items.map(row => <ShiftCard key={row.id} row={row} change={setMode} />)}
        </Results>
      </Panel>}
  </>;
}

export function Attendance() {
  const params = useSearchParams();
  return <StaffGate area="attendance"><Shifts key={params.toString()} /></StaffGate>;
}
