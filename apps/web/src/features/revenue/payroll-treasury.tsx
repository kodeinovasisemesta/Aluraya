"use client";

import Link from "next/link";
import { useState } from "react";
import { Badge, Box, Button, Field, Grid, HStack, Input, Text } from "@chakra-ui/react";
import { RefreshCw } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import { columns, fv, useList } from "@/features/billing/shared";
import { CommandForm, Evidence, Results, type FinanceGuard } from "@/features/people/shared";
import { AccountPicker } from "./finance-account-picker";
import { formatIDR } from "./decimal";
import { journalStatuses } from "./inventory-valuation";
import { dayLabel, Datum, DemoVerificationNotice, Panel, SelectField } from "./shared";

const endpoint = "finance/payroll";
const stages = {
  accrual_due: "Siapkan beban gaji", accrual_submitted: "Periksa beban gaji", accrual_approved: "Bukukan beban gaji",
  payment_due: "Cocokkan mutasi bank", payment_submitted: "Periksa pembayaran", payment_approved: "Bukukan pembayaran",
  paid: "Pembayaran dibukukan",
};
const types = {
  expense_account: { label: "Beban gaji", category: "expense", normal: "debit" },
  payable_account: { label: "Utang gaji", category: "liability", normal: "credit" },
  deduction_account: { label: "Utang potongan", category: "liability", normal: "credit" },
} as const;
const commands = { accrue: "Ajukan beban gaji", pay: "Ajukan pembayaran", approve: "Setujui", return: "Kembalikan" };
type Doc = {
  status: "submitted" | "approved" | "returned"; evidence_ref: string; review_ref?: string;
  expense_account?: string; payable_account: string; deduction_account?: string; accounting_date: string;
  cash_account_code?: string; cash_account_id?: string; statement_id?: string; bank_account?: string;
  reference?: string; booked_date?: string; settlement_id?: string; journal_status?: keyof typeof journalStatuses;
};
type Run = {
  id: string; run_number: string; period_start: string; period_end: string; gross: string; deductions: string;
  net: string; status: keyof typeof stages; version: number; can_submit: boolean; can_review: boolean;
  accrual?: Doc; payment?: Doc;
};
type Edit = { action: keyof typeof commands; row: Run };
type Fund = { code: string; name: string; coa_code: string; statement_id: string; reference: string; booked_date: string; amount: string };
type Source = { onSource?: (id: string) => void };
type Props = FinanceGuard & Required<Source> & { statementID?: string; runID?: string };

function Document({ doc, title, onSource }: { doc: Doc; title: string } & Source) {
  return <Box px="4" py="3" mt="3" borderWidth="1px" rounded="lg">
    <Text fontWeight="semibold" fontSize="sm">{title} · {doc.status === "submitted" ? "Diajukan" : doc.status === "approved" ? "Disetujui" : "Dikembalikan"}</Text>
    <Grid templateColumns={columns} gap="3" my="3">
      {doc.expense_account && <Datum label="Beban gaji" value={doc.expense_account} />}
      <Datum label="Utang gaji" value={doc.payable_account} />
      {doc.deduction_account && <Datum label="Utang potongan" value={doc.deduction_account} />}
      {doc.reference && <>
        <Datum label="Bukti mutasi" value={doc.reference} />
        <Datum label="Rekening / COA" value={doc.cash_account_code + " / " + doc.bank_account} />
      </>}
      <Datum label="Tanggal akuntansi" value={dayLabel(doc.accounting_date)} />
      <Datum label="Bukti" value={doc.evidence_ref} />
      {doc.review_ref && <Datum label="Pemeriksaan" value={doc.review_ref} />}
    </Grid>
    <HStack wrap="wrap">
      {doc.settlement_id && <Text fontSize="sm">{doc.journal_status ? journalStatuses[doc.journal_status] ?? doc.journal_status : "Menunggu jurnal"}</Text>}
      {onSource && doc.settlement_id && <Button size="sm" variant="outline" onClick={() => onSource(doc.settlement_id!)}>
        Buka sumber jurnal
      </Button>}
      {onSource && doc.cash_account_id && doc.statement_id && <Button asChild size="sm" variant="outline">
        <Link href={"/revenue/cash-bank?account=" + doc.cash_account_id + "&statement=" + doc.statement_id}>Buka mutasi bank</Link>
      </Button>}
    </HStack>
  </Box>;
}

function Details({ row, onSource }: { row: Run } & Source) {
  return <>
    <HStack wrap="wrap" justify="space-between">
      <Box><Text fontWeight="semibold">{row.run_number}</Text>
        <Text fontSize="sm" color="fg.muted">{dayLabel(row.period_start)} – {dayLabel(row.period_end)}</Text></Box>
      <Badge colorPalette={row.status === "paid" ? "green" : "blue"}>{stages[row.status]}</Badge>
    </HStack>
    <Grid my="4" bg="brand.50" p="4" rounded="lg" templateColumns={columns} gap="4">
      <Datum label="Beban bruto" value={formatIDR(row.gross)} />
      <Datum label="Potongan" value={formatIDR(row.deductions)} />
      <Datum label="Gaji bersih" value={formatIDR(row.net)} />
    </Grid>
    {row.accrual && <Document title="Beban dan utang gaji" doc={row.accrual} onSource={onSource} />}
    {row.payment && <Document title="Pembayaran gaji" doc={row.payment} onSource={onSource} />}
  </>;
}

function Funds({ id, choose }: { id: string; choose: (fund: Fund) => void }) {
  const [q, search] = useState("");
  const list = useList<Fund>(endpoint + "/" + id + "/funds", "&q=" + encodeURIComponent(q.trim()));
  return <Box mb="4">
    <Field.Root><Field.Label>Cari rekening atau bukti mutasi</Field.Label>
      <Input maxLength={80} value={q} onChange={e => { list.setOffset(0); search(e.target.value); }}
        onKeyDown={e => { if (e.key === "Enter") e.preventDefault(); }} /></Field.Root>
    <Results page={list} empty="Tidak ada bukti yang cocok. Periksa persetujuan, saldo awal, tanggal dan nominal debit di Kas & bank.">
      {list.items.map(v => <HStack justify="space-between" wrap="wrap" key={v.statement_id} py="3" borderBottomWidth="1px">
        <Box><Text fontSize="sm" fontWeight="medium">{v.code} · {v.name} · {v.reference}</Text>
          <Text fontSize="xs">{dayLabel(v.booked_date)} · {formatIDR(v.amount)} · COA {v.coa_code}</Text></Box>
        <Button type="button" variant="outline" size="sm" onClick={() => choose(v)}>Pilih mutasi</Button>
      </HStack>)}
    </Results>
  </Box>;
}

type Accounts = Record<keyof typeof types, { code: string; name?: string }>;
function Action({ edit, guard, close, saved }: { edit: Edit; guard: FinanceGuard; close: () => void; saved: (row: Run) => void }) {
  const { action, row } = edit;
  const [accounts, select] = useState<Accounts>({ expense_account: { code: "" }, payable_account: { code: "" }, deduction_account: { code: "" } });
  const [fund, choose] = useState<Fund>();
  const deduction = /[1-9]/.test(row.deductions);
  const keys = (Object.keys(types) as (keyof typeof types)[]).filter(k => deduction || k !== "deduction_account");
  const review = action === "approve" || action === "return";
  const payment = row.status.startsWith("payment");
  return <Panel title={commands[action] + (review ? payment ? " pembayaran gaji" : " beban gaji" : "")}>
    <Details row={row} />
    <CommandForm<Run> guard={guard} cancel={close} label={commands[action]} saved={saved}
      confirm={action === "return" ? "Saya telah mencatat alasan pengembalian." :
        payment ? "Saya telah mencocokkan nilai bersih, rekening dan mutasi keluar." :
          "Saya sudah memeriksa jumlah, akun beban, utang dan potongan."}
      build={form => {
        const body: Record<string, unknown> = { version: row.version };
        if (review) body.review_ref = fv(form, "review_ref");
        else body.evidence_ref = fv(form, "evidence_ref");
        if (action === "accrue") {
          for (const k of keys) {
            if (!accounts[k].code) throw new Error("Pilih akun " + types[k].label.toLowerCase() + ".");
            body[k] = accounts[k].code;
          }
          if (deduction && body.payable_account === body.deduction_account) throw new Error("Gunakan akun terpisah untuk utang gaji dan potongan.");
        }
        if (action === "pay") {
          if (!fund) throw new Error("Pilih bukti mutasi keluar.");
          body.statement_id = fund.statement_id;
        }
        return { path: endpoint + "/" + row.id + "/" + action, body };
      }}>
      {payment && <Notice>Gunakan satu mutasi keluar yang telah disetujui senilai gaji bersih. Pencatatan ini tidak mengirim dana ke bank.</Notice>}
      {action === "accrue" && <Grid templateColumns={columns} gap="3" my="4">
        {keys.map(k => <AccountPicker key={k} rule={types[k]} label={"akun " + types[k].label.toLowerCase()}
          value={accounts[k]} choose={a => { select({ ...accounts, [k]: a }); guard.onDirty(true); }} />)}
      </Grid>}
      {action === "pay" && (fund ? <HStack justify="space-between" wrap="wrap" my="4">
        <Text fontSize="sm">{fund.code} · {fund.reference} · {dayLabel(fund.booked_date)} · {formatIDR(fund.amount)}</Text>
        <Button type="button" variant="outline" onClick={() => choose(undefined)}>Ganti mutasi</Button>
      </HStack> : <Funds id={row.id} choose={v => { choose(v); guard.onDirty(true); }} />)}
      {action === "approve" && <Notice>Persetujuan mengunci dokumen dan membuat sumber jurnal. Pembukuan jurnal dilakukan terpisah.</Notice>}
      <Box mt="4">{review ? <Evidence name="review_ref" label={action === "approve" ? "Referensi pemeriksaan" : "Alasan pengembalian"} /> : <Evidence />}</Box>
    </CommandForm>
  </Panel>;
}

export function PayrollTreasury({ onBusy, onDirty, onSource, runID, statementID }: Props) {
  const session = useSession();
  const verified = session.user.mfa_enabled && !session.local_demo_password_only;
  const [focus, setFocus] = useState(runID ? "&run_id=" + runID : statementID ? "&statement_id=" + statementID : "");
  const [term, setTerm] = useState(""), [status, setStatus] = useState("");
  const [edit, change] = useState<Edit | null>(null);
  const [message, success] = useState("");
  const list = useList<Run>(endpoint, focus || "&status=" + status + "&q=" + encodeURIComponent(term.trim()), !edit && verified);
  function reset() { list.setOffset(0); success(""); }
  function saved(row: Run) {
    reset(); setFocus("&run_id=" + row.id); change(null); list.reload();
    success("Dokumen disimpan. " + stages[row.status] + ".");
  }
  if (session.local_demo_password_only) return <DemoVerificationNotice />;
  if (!verified) return <Notice>Gunakan sesi terverifikasi dua langkah untuk membuka penggajian Keuangan.</Notice>;
  if (edit) return <Action edit={edit} guard={{ onDirty, onBusy }} close={() => change(null)} saved={saved} />;
  return <Panel title="Penggajian">
    <Text fontSize="sm" mb="4">Rekap yang sudah disahkan petugas penggajian. Bukukan beban dan utang terlebih dahulu, lalu cocokkan pembayaran dengan mutasi bank.</Text>
    {message && <Notice>{message}</Notice>}
    <HStack wrap="wrap" align="end" mb="4">
      {focus ? <Button variant="outline" onClick={() => { reset(); setFocus(""); }}>Semua periode</Button> : <>
        <Box maxW="100%"><SelectField name="stage" label="Tahap" emptyLabel="Semua tahap" initial={status}
          options={Object.entries(stages).map(([value, label]) => ({ value, label }))} onValueChange={v => { reset(); setStatus(v); }} /></Box>
        <Field.Root flex="1" minW="180px"><Field.Label>Nomor penggajian</Field.Label>
          <Input value={term} maxLength={64} onChange={e => { reset(); setTerm(e.target.value); }} /></Field.Root>
      </>}
      <Button variant="outline" onClick={list.reload}><RefreshCw /> Perbarui</Button>
      <Button variant="outline" asChild><Link href="/revenue/cash-bank">Kas & bank</Link></Button>
    </HStack>
    <Results page={list} empty="Tidak ada penggajian yang sesuai di halaman ini.">
      {list.items.map(row => <Box key={row.id} py="5" borderTopWidth="1px" overflowWrap="anywhere" as="article">
        <Details row={row} onSource={onSource} />
        <HStack wrap="wrap" mt="4">
          {verified && row.can_submit && session.permissions.includes("finance.write") &&
            <Button colorPalette="brand" onClick={() => change({ row, action: row.status === "accrual_due" ? "accrue" : "pay" })}>
              {row.status === "accrual_due" ? "Ajukan beban gaji" : "Cocokkan pembayaran"}
            </Button>}
          {verified && row.can_review && session.permissions.includes("finance.review") && <>
            <Button colorPalette="brand" onClick={() => change({ row, action: "approve" })}>Periksa & setujui</Button>
            <Button variant="outline" onClick={() => change({ row, action: "return" })}>Kembalikan</Button>
          </>}
        </HStack>
      </Box>)}
    </Results>
  </Panel>;
}
