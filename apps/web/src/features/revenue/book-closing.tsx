"use client";

import { useRef, useState, type FormEvent } from "react";
import { Box, Button, Field, Grid, HStack, NativeSelect, Text, Textarea } from "@chakra-ui/react";
import { CheckCircle2, LockKeyhole, LockKeyholeOpen, RefreshCw } from "lucide-react";
import { Notice, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { useDetail, useList } from "@/features/billing/shared";
import { DemoVerificationNotice, errorMessage, Money, Pagination, Panel, timeLabel } from "./shared";

type Period = {
  id: string; version: number; status: "open" | "closed"; code: string; name: string;
  start_date: string; end_date: string; book_requested_by: string | null;
  book_requested_at: string | null; book_reason: string;
};
const checks = [
  ["other_periods", "Periode sebelumnya terbuka"],
  ["missing_journals", "Sumber tanpa jurnal"],
  ["unposted", "Jurnal belum dibukukan"],
  ["pending_reversals", "Usulan pembalikan"],
  ["pending_suppliers", "Dokumen pemasok"],
  ["pending_payroll", "Penggajian belum selesai"],
  ["pending_purchase_receipts", "Penerimaan PO atau retur yang belum selesai"],
  ["pending_assets", "Dokumen aset"],
  ["depreciation_due", "Aset perlu disusutkan"],
] as const;
type Review = {
  period: Period; blockers: string[]; check_hash: string;
  summary: Record<typeof checks[number][0], number> & {
    document_count: number; totals: {total_dr: string; total_cr: string; net_income: string};
  };
};
type Decision = "request" | "approve" | "return";
type Props = { onDirty: (dirty: boolean) => void; onBusy: (busy: boolean) => void };

export function BookClosing({ onDirty, onBusy, reviewQueue }: Props & { reviewQueue: boolean }) {
  const session = useSession();
  const [pendingOnly, showPending] = useState(reviewQueue && session.permissions.includes("finance.review"));
  const periods = useList<Period>("finance/periods", pendingOnly ? "&status=book-review" : "&status=reportable");
  const [selected, select] = useState("");
  const [revision, refresh] = useState(0);
  const [decision, choose] = useState<Decision | null>(null);
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const result = useDetail<{ item: Review }>(`finance/periods/${selected}/book-check`, revision, !!selected);
  const check = result.data?.item;
  const period = check?.period;
  const closed = period?.status === "closed";
  const requested = !!period?.book_requested_by;
  const changing = session.permissions.includes(requested ? "finance.review" : "finance.write");
  const verified = session.user.mfa_enabled && !session.local_demo_password_only;
  const self = period?.book_requested_by === session.user.id;
  const title = closed ? "pembukaan kembali" : "penutupan";
  const actions: Record<Decision, string> = {
    request: "Ajukan " + title, approve: closed ? "Buka kembali periode" : "Tutup periode", return: "Kembalikan permintaan",
  };
  function edit(next: Decision | null) {
    choose(next); onDirty(!!next); setError(""); setMessage("");
  }
  function reload(id: string) {
    select(id); refresh(n => n + 1); periods.reload(); edit(null);
  }
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!period || !check || !decision || sending.current) return;
    const reason = String(new FormData(e.currentTarget).get("reason") || "").trim();
    if (reason.length < 10) { setError("Tuliskan alasan minimal 10 karakter."); return; }
    sending.current = true; setBusy(true); onBusy(true); setError("");
    try {
      await apiRequest(`finance/periods/${period.id}/${closed ? "reopen" : "close"}-${decision}`, {
        method: "POST", body: JSON.stringify({ version: period.version, reason, check_hash: check.check_hash }),
      }, session.csrf_token);
      reload(pendingOnly ? "" : period.id);
      setMessage(decision === "request" ? "Permintaan menunggu pemeriksa lain." :
        decision === "return" ? "Permintaan dikembalikan." : closed ? "Periode dibuka kembali." : "Periode ditutup.");
    } catch (err) {
      setError(errorMessage(err) + " Batalkan formulir dan perbarui pemeriksaan sebelum mencoba lagi.");
    } finally {
      sending.current = false; setBusy(false); onBusy(false);
    }
  }

  return <Panel title="Tutup buku">
    <Text mb="4" color="fg.muted" fontSize="sm">Penutupan mengunci periode untuk jurnal dan pembalikan baru. Laporan tetap tersedia. Saldo laba tidak dipindahkan otomatis.</Text>
    {session.permissions.includes("finance.review") && <Box as="label" display="flex" gap="2" fontSize="sm" mb="3">
      <input type="checkbox" checked={pendingOnly} disabled={!!decision} onChange={e => {
        showPending(e.target.checked); select(""); periods.setOffset(0); edit(null);
      }} />Hanya permintaan yang perlu saya periksa
    </Box>}
    <HStack gap="3" wrap="wrap" align="end" mb="4">
      <Field.Root maxW="460px">
        <Field.Label>Periode pembukuan</Field.Label>
        <NativeSelect.Root disabled={periods.loading || !!decision}>
          <NativeSelect.Field value={selected} onChange={e => { select(e.target.value); edit(null); }}>
            <option value="">Pilih periode</option>
            {periods.items.map(p => <option key={p.id} value={p.id}>{p.code} · {p.name} · {p.status === "closed" ? "Tertutup" : "Terbuka"}{p.book_requested_by ? " · Menunggu review" : ""}</option>)}
          </NativeSelect.Field>
          <NativeSelect.Indicator />
        </NativeSelect.Root>
      </Field.Root>
      <Button size="sm" variant="outline" disabled={!!decision || periods.loading || result.loading} onClick={() => reload(selected)}>
        <RefreshCw size={15} />Perbarui pemeriksaan
      </Button>
    </HStack>
    {(periods.offset > 0 || periods.items.length === 20) && <Pagination offset={periods.offset} count={periods.items.length}
      busy={periods.loading || !!decision} change={offset => { select(""); periods.setOffset(offset); edit(null); }} />}
    {(periods.error || result.error) && <Notice error>{periods.error || result.error}</Notice>}
    {!periods.error && !periods.loading && !periods.items.length && !periods.offset && <Notice>{pendingOnly ? "Tidak ada permintaan yang perlu diperiksa." : "Belum ada periode yang disetujui."}</Notice>}
    {result.loading && <Text role="status">Memeriksa buku besar dan pekerjaan tertunda…</Text>}
    {message && <Box role="status" mb="3"><Notice>{message}</Notice></Box>}
    {period && check && period.id === selected && <>
      <Box bg="#EFF3F5" borderRadius="lg" p="4" mb="4">
        <HStack justify="space-between" wrap="wrap" color="brand.800">
          <HStack fontWeight="600">{closed ? <LockKeyhole size={17} /> : <LockKeyholeOpen size={17} />}
            <Text>{period.code} · {closed ? "Tertutup" : "Terbuka"}</Text>
          </HStack>
          <Text fontSize="sm">{period.start_date} – {period.end_date} WIB</Text>
        </HStack>
        <Grid mt="4" gap="3" templateColumns={{ base: "1fr", sm: "repeat(3,minmax(0,1fr))" }}>
          {([["Mutasi debit", "total_dr"], ["Mutasi kredit", "total_cr"], ["Laba / rugi", "net_income"]] as const).map(([label, key]) =>
            <Box key={key} overflowX="auto"><Text fontSize="xs" color="fg.muted">{label}</Text>
              <Text fontWeight="600"><Money value={check.summary.totals[key]} /></Text></Box>)}
        </Grid>
        <Text mt="3" fontSize="xs">Neraca saldo seimbang · {check.summary.document_count} dokumen hingga akhir periode</Text>
      </Box>
      <Text fontSize="sm" fontWeight="600">{closed ? "Syarat pembukaan kembali" : "Pemeriksaan sebelum tutup buku"}</Text>
      <Grid mt="2" mb="4" columnGap="7" templateColumns={{ base: "1fr", lg: "repeat(2,minmax(0,1fr))" }}>
        {checks.filter(([key]) => !closed || key === "other_periods").map(([key, label]) =>
          <HStack key={key} py="2" borderBottomWidth="1px" borderColor="#DBE1E6" fontSize="sm" justify="space-between">
            <Text>{closed ? "Periode berikutnya yang tertutup" : label}</Text>
            <Text color={check.summary[key] ? "#974117" : "brand.700"} fontWeight="600">{check.summary[key]}</Text>
          </HStack>)}
      </Grid>
      {check.blockers.length ? <Box bg="#fff5e7" p="3" borderRadius="md" color="#793a17" fontSize="sm" mb="4">
        {check.blockers.map(text => <Text key={text}>{text}</Text>)}</Box> :
        <HStack fontSize="sm" color="brand.700" mb="4"><CheckCircle2 size={16} />Pemeriksaan {title} selesai tanpa kendala.</HStack>}
      {requested && <Box mb="4" borderLeftWidth="3px" borderColor="brand.600" pl="3">
        <Text fontSize="sm" fontWeight="600">Menunggu persetujuan {title} · {timeLabel(period.book_requested_at)}</Text>
        <Text fontSize="sm" overflowWrap="anywhere">{period.book_reason}</Text>
      </Box>}
      {self && <Notice>Pemeriksaan harus dilakukan oleh petugas lain.</Notice>}
      {changing && !verified && (session.local_demo_password_only ? <DemoVerificationNotice /> : <Notice>Aktifkan verifikasi dua langkah untuk mengubah status buku.</Notice>)}
      {changing && verified && !self && !decision && <HStack gap="2" wrap="wrap">
        <Button size="sm" colorPalette="brand" disabled={check.blockers.length > 0}
          onClick={() => edit(requested ? "approve" : "request")}>{actions[requested ? "approve" : "request"]}</Button>
        {requested && <Button size="sm" variant="outline" onClick={() => edit("return")}>{actions.return}</Button>}
      </HStack>}
      {decision && <form data-navigation-safe onSubmit={submit}>
        <fieldset disabled={busy}>
          <Field.Root required>
            <Field.Label>Alasan dan referensi pemeriksaan</Field.Label>
            <Textarea name="reason" minLength={10} maxLength={1000} required rows={3} />
          </Field.Root>
          <Box as="label" display="flex" gap="2" alignItems="start" my="4" fontSize="sm">
            <input type="checkbox" required />Saya telah memeriksa periode {period.code}, saldo dan keputusan ini.
          </Box>
          {error && <Notice error>{error}</Notice>}
          <HStack wrap="wrap" mt="3">
            <Button type="submit" colorPalette="brand" size="sm" loading={busy}>{actions[decision]}</Button>
            <Button type="button" variant="outline" size="sm" onClick={() => edit(null)}>Batal</Button>
          </HStack>
        </fieldset>
      </form>}
    </>}
  </Panel>;
}
