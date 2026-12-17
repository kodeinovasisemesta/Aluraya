"use client";

import { useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Badge, Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { LockKeyhole, Plus, RefreshCw } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { columns, fv, timeLabel, useDetail, useList } from "@/features/billing/shared";
import { Datum, Panel } from "@/features/revenue/shared";
import { formatIDR } from "@/features/revenue/decimal";
import { CommandForm, Evidence, Results, StaffGate } from "./shared";
import { lastPeriod, payFields, payPreview, payRequest, uuid, type Hours, type Pay, type PayKey, type Payslip } from "./operations";

const path = "people/payroll-runs";
const runStatus = { draft: "Menunggu pemeriksaan", returned: "Perlu koreksi", approved: "Disahkan", superseded: "Versi lama" };
type Amounts = { gross: string; deductions: string; net: string };
type Run = Amounts & {
  id: string; period: string; version: number; status: keyof typeof runStatus; run_number: string;
  staff_count: number; evidence_ref: string; review_ref?: string; created_at: string; approved_at?: string;
  mine: boolean; formula_version: string;
};
type Detail = { item: Run; lines: Payslip[] };
type Inputs = { items: Hours[]; locked: boolean; input_hash: string };
type Decision = "approve" | "return";
const names = Object.keys(payFields) as PayKey[];
const blank: Pay = { base_pay: "", minute_rate: "0", overtime_rate: "0", service_fee: "0", deductions: "0", service_ref: "" };

function Totals({ value }: { value: Amounts }) {
  return <Grid templateColumns={columns} px="4" py="3" mt="3" gap="3" bg="brand.50" rounded="lg">
    <Datum label="Bruto" value={formatIDR(value.gross)} /><Datum label="Potongan" value={formatIDR(value.deductions)} />
    <Box><Text color="brand.700" fontSize="xs">Gaji bersih</Text>
      <Text fontVariantNumeric="tabular-nums" fontWeight="semibold">{formatIDR(value.net)}</Text></Box>
  </Grid>;
}

function StaffHours({ hours }: { hours: Hours }) {
  return <Box minW="0">
    <Text fontWeight="semibold" fontSize="sm">{hours.staff_name} · {hours.employee_code}</Text>
    <Text fontSize="sm" color="fg.muted">{hours.shift_count} shift · {hours.paid_minutes} menit kerja · {hours.overtime_minutes} menit lembur</Text>
  </Box>;
}

function RunHeading({ run }: { run: Run }) {
  return <>
    <HStack justify="space-between" wrap="wrap" gap="3">
      <Box><Text fontWeight="semibold" fontSize="md">{run.run_number}</Text>
        <Text fontSize="sm" color="fg.muted">{run.period} · Versi {run.version} · {run.staff_count} staf</Text></Box>
      <Badge colorPalette={run.status === "approved" ? "green" : run.status === "returned" ? "orange" : "blue"}>{runStatus[run.status]}</Badge>
    </HStack>
    <Totals value={run} />
  </>;
}

function Preview({ hours, pay }: { hours: Hours; pay: Pay }) {
  if (!pay.base_pay) return <Text mt="2" fontSize="sm" color="fg.muted">Isi gaji pokok untuk melihat hasil.</Text>;
  let v;
  try { v = payPreview(hours, pay); }
  catch (error) {
    return <Text mt="3" fontSize="sm" color="fg.error">{error instanceof Error ? error.message : "Periksa komponen."}</Text>;
  }
  return <Text mt="3" fontSize="sm" color="brand.700">Pratinjau bruto {formatIDR(v.gross)} · Bersih {formatIDR(v.net)}</Text>;
}

function PayEditor({ inputs, period, previous, close, saved }: {
  inputs: Inputs; period: string; previous?: Detail; close: () => void; saved: (run: Run) => void;
}) {
  const [entries, setEntries] = useState<Record<string, Pay>>(() => {
    const old = new Map(previous?.lines.map(v => [v.staff_id, v]));
    return Object.fromEntries(inputs.items.map(h => {
      const item = old.get(h.staff_id);
      const pay = { ...blank, service_ref: item?.service_ref ?? "" };
      if (item) for (const name of names) pay[name] = item[name].replace(/\.0+$/, "");
      return [h.staff_id, pay];
    }));
  });
  const [offset, setOffset] = useState(0);
  const open = inputs.items.filter(v => v.open_count > 0);
  const more = inputs.items.length > offset + 10;
  if (open.length || !inputs.items.length || !inputs.input_hash) return <Notice>
    {open.length ? "Selesaikan presensi " + open.map(v => v.employee_code).join(", ") + " sebelum menghitung gaji." :
      "Belum ada rekap yang siap dihitung untuk bulan ini."} <Link href={"/people/attendance?month=" + period}><u>Buka daftar shift</u></Link>
  </Notice>;
  if (inputs.locked && previous?.item.status !== "draft") return <Notice>Periode terkunci. Buka dokumen yang sudah ada untuk meninjau versinya.</Notice>;
  function update(staff: string, field: keyof Pay, value: string) {
    setEntries(old => ({ ...old, [staff]: { ...old[staff], [field]: value } }));
  }
  return <CommandForm<Run> label={previous ? "Ajukan versi baru" : "Kunci presensi & ajukan"} cancel={close} saved={saved}
    confirm={"Saya sudah memeriksa presensi dan seluruh komponen " + inputs.items.length + " staf untuk " + period + ". Pengajuan ini mengunci input presensi."}
    build={form => ({
      path, body: { period, version: previous?.item.version ?? 0, evidence_ref: fv(form, "evidence_ref"),
        input_hash: inputs.input_hash, lines: payRequest(inputs.items, entries) },
    })}>
    <Text fontSize="sm" color="fg.muted">Gunakan rupiah utuh. Gaji bruto mencakup gaji pokok, menit kerja dan lembur dikalikan tarif masing-masing, serta jasa medis berdasarkan rekap yang disahkan.</Text>
    {previous && <Notice>Periksa kembali komponen versi {previous.item.version} terhadap jam terbaru.
      {previous.item.review_ref && " Catatan pemeriksa · " + previous.item.review_ref}</Notice>}
    {inputs.items.slice(offset, offset + 10).map(h => {
      const p = entries[h.staff_id];
      return <Box key={h.staff_id} borderTopWidth="1px" mt="5" pt="4" as="section">
        <StaffHours hours={h} />
        <Grid templateColumns={columns} gap="3" mt="4">
          {names.map(k => <Field.Root key={k} required>
            <Field.Label>{payFields[k]} (Rp)</Field.Label>
            <Input inputMode="numeric" required maxLength={16} pattern="[0-9]+" value={p[k]}
              onChange={e => update(h.staff_id, k, e.target.value)} />
          </Field.Root>)}
          <Field.Root required={/[1-9]/.test(p.service_fee)}>
            <Field.Label>Kode rekap jasa medis</Field.Label>
            <Input required={/[1-9]/.test(p.service_fee)} placeholder="Tanpa data pasien" value={p.service_ref}
              onChange={e => update(h.staff_id, "service_ref", e.target.value)} maxLength={64} />
          </Field.Root>
        </Grid>
        <Preview hours={h} pay={p} />
      </Box>;
    })}
    {(offset > 0 || more) && <HStack my="4" wrap="wrap" justify="space-between">
      <Button variant="outline" type="button" disabled={!offset} onClick={() => setOffset(offset - 10)}>Sebelumnya</Button>
      <Text fontSize="sm">Staf {offset + 1}–{Math.min(offset + 10, inputs.items.length)} dari {inputs.items.length}</Text>
      <Button variant="outline" type="button" disabled={!more} onClick={() => setOffset(offset + 10)}>Berikutnya</Button>
    </HStack>}
    <Box mt="5"><Evidence label="Referensi persetujuan komponen gaji" /></Box>
  </CommandForm>;
}

function Create({ previous, close, saved }: { previous?: Detail; close: () => void; saved: (v: Run) => void }) {
  const [period, setPeriod] = useState(previous?.item.period ?? lastPeriod());
  const [version, reload] = useState(0);
  const ready = /^\d{4}-\d{2}$/.test(period) && period <= lastPeriod();
  const data = useDetail<Inputs>(path + "/inputs?period=" + period, version, ready);
  return <Panel title={previous ? "Hitung ulang penggajian" : "Siapkan penggajian bulanan"}>
    <HStack gap="4" align="end" wrap="wrap" mb="4">
      <Field.Root maxW="210px"><Field.Label>Periode selesai (WIB)</Field.Label>
        <Input type="month" required disabled={!!previous} max={lastPeriod()} value={period}
          onChange={e => { if (!data.data || window.confirm("Ganti periode dan hapus isian saat ini?")) setPeriod(e.target.value); }} />
      </Field.Root>
      <Button variant="outline" onClick={close}>Kembali</Button>
      {!ready ? <Text fontSize="sm">Pilih bulan yang sudah selesai.</Text> :
        <Button variant="outline" onClick={() => {
          if (!data.data || window.confirm("Muat ulang presensi dan hapus isian saat ini?")) reload(n => n + 1);
        }}><RefreshCw /> Perbarui rekap</Button>}
    </HStack>
    {data.loading && <Text role="status">Memuat rekap presensi…</Text>}
    {data.error && <Notice error>{data.error}</Notice>}
    {data.data && <PayEditor key={period + version} inputs={data.data} previous={previous} period={period} saved={saved} close={close} />}
  </Panel>;
}

function Slip({ line, run }: { line: Payslip; run: Run }) {
  const [open, setOpen] = useState(false);
  const approved = run.status === "approved";
  return <Box as="article" borderTopWidth="1px" py="4">
    <HStack justify="space-between" wrap="wrap">
      <StaffHours hours={line} />
      <Text fontWeight="semibold" fontSize="sm">{formatIDR(line.net)}</Text>
      <Button size="sm" variant="outline" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? "Tutup rincian" : approved ? "Lihat slip" : "Rincian komponen"}
      </Button>
    </HStack>
    {open && <Box mt="4" p="4" borderWidth="1px" rounded="lg">
      <Text fontWeight="semibold" mb="3">{approved ? "Slip gaji" : "Rincian penggajian"} · {run.period} · {line.employee_code}</Text>
      <Grid templateColumns={columns} gap="3">
        {names.map(k => <Datum key={k} label={payFields[k]} value={formatIDR(line[k])} />)}
        <Datum label="Referensi jasa medis" value={line.service_ref} />
      </Grid>
      <Totals value={line} />
      {approved && <Text fontSize="xs" mt="3">Disahkan {timeLabel(run.approved_at)} · Status pembayaran diperiksa terpisah oleh Keuangan.</Text>}
    </Box>}
  </Box>;
}

function Review({ run, action, cancel, saved }: { run: Run; action: Decision; cancel: () => void; saved: (run: Run) => void }) {
  const accepting = action === "approve";
  return <CommandForm<Run> cancel={cancel} saved={saved} label={accepting ? "Sahkan penggajian" : "Kembalikan untuk koreksi"}
    confirm={accepting ? "Saya telah mencocokkan semua komponen dan setuju menerbitkan slip serta rekap untuk Keuangan." :
      "Saya sudah mencatat alasan pengembalian. Presensi dapat diperbaiki setelah pengembalian."}
    build={form => ({ path: path + "/" + run.id + "/" + action, body: { version: run.version, review_ref: fv(form, "review_ref") } })}>
    <Evidence name="review_ref" label={accepting ? "Referensi pemeriksaan" : "Alasan pengembalian"} />
  </CommandForm>;
}

function RunDetail({ detail, edit, saved }: { detail: Detail; edit: () => void; saved: (run: Run) => void }) {
  const run = detail.item, { permissions } = useSession();
  const [decision, setDecision] = useState<Decision | null>(null);
  const canReview = !run.mine && run.status === "draft" && permissions.includes("people.payroll.review");
  const canEdit = (run.status === "draft" || run.status === "returned") && permissions.includes("people.payroll.write");
  return <Panel>
    <RunHeading run={run} />
    <Grid templateColumns={columns} my="4" gap="4">
      <Datum label="Versi rumus" value={run.formula_version} /><Datum label="Referensi bukti" value={run.evidence_ref} />
      <Datum label="Diajukan" value={timeLabel(run.created_at)} />
      {run.review_ref && <Datum label="Pemeriksaan" value={run.review_ref} />}
    </Grid>
    <Text my="3" color="fg.muted" fontSize="sm">Bruto = gaji pokok + tarif reguler × menit kerja + tarif lembur × menit lembur + jasa medis. Gaji bersih = bruto − potongan.</Text>
    {detail.lines.map(line => <Slip key={line.staff_id} run={run} line={line} />)}
    {decision && canReview ? <Review run={run} action={decision} cancel={() => setDecision(null)} saved={saved} /> :
      <HStack mt="3" wrap="wrap">
        {canEdit && <Button colorPalette="brand" onClick={edit}>Hitung ulang</Button>}
        {canReview && <>
          <Button colorPalette="brand" onClick={() => setDecision("approve")}>Periksa & sahkan</Button>
          <Button variant="outline" onClick={() => setDecision("return")}>Kembalikan</Button>
        </>}
        <Button asChild variant="outline"><Link href={"/people/attendance?month=" + run.period}>Lihat presensi</Link></Button>
      </HStack>}
  </Panel>;
}

function PayrollList() {
  const params = useSearchParams(), { permissions } = useSession();
  const requested = params.get("run") ?? "";
  const [id, setID] = useState(uuid.test(requested) ? requested : "");
  const [revision, reload] = useState(0), [editing, setEditing] = useState(false);
  const [message, setMessage] = useState("");
  const list = useList<Run>(path, "", !id && !editing);
  const data = useDetail<Detail>(path + "/" + id, revision, !!id);
  function saved(run: Run) {
    setEditing(false); setID(run.id); reload(n => n + 1); list.reload();
    setMessage("Penggajian " + run.period + " disimpan. " + runStatus[run.status] + ".");
  }
  return <>
    <PageIntro title="Payroll & slip" description="Siapkan komponen gaji dari presensi yang telah disetujui. Hanya petugas penggajian berwenang yang dapat membuka slip."
      action={!editing && !id && permissions.includes("people.payroll.write") &&
        <Button colorPalette="brand" onClick={() => { setMessage(""); setEditing(true); }}><Plus /> Hitung gaji</Button>} />
    {message && <Notice>{message}</Notice>}
    {editing ? <Create previous={data.data ?? undefined} close={() => setEditing(false)} saved={saved} /> :
      id ? <>
        <Button mb="4" variant="outline" onClick={() => { setID(""); setMessage(""); list.reload(); }}>Daftar penggajian</Button>
        {data.loading && <Text role="status">Memuat dokumen…</Text>}
        {data.error && <Notice error>{data.error}</Notice>}
        {data.data && <RunDetail detail={data.data} edit={() => { setMessage(""); setEditing(true); }} saved={saved} />}
      </> : <Panel>
        <HStack wrap="wrap" justify="space-between" mb="4">
          <HStack><LockKeyhole size={17} /><Text fontWeight="semibold">Riwayat per periode</Text></HStack>
          <Button variant="outline" onClick={list.reload}><RefreshCw /> Perbarui</Button>
        </HStack>
        <Results page={list} empty="Belum ada penggajian di halaman ini.">
          {list.items.map(row => <Box key={row.id} as="article" borderTopWidth="1px" py="5">
            <RunHeading run={row} />
            <Button mt="3" variant="outline" onClick={() => { setID(row.id); setMessage(""); reload(n => n + 1); }}>
              {row.status === "approved" ? "Buka daftar slip" : "Lihat penggajian"}
            </Button>
          </Box>)}
        </Results>
      </Panel>}
  </>;
}

export function Payroll() {
  const params = useSearchParams();
  return <StaffGate area="payroll"><PayrollList key={params.toString()} /></StaffGate>;
}
