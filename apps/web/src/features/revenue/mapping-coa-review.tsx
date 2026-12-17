"use client";

import { useState } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, useSession } from "@/components/platform/shell";
import { useDetail } from "@/features/billing/shared";
import { reviewMatchesMapping } from "./mapping-coa-identity";

type MatchStatus = "active" | "draft" | "submitted" | "retired" | "missing";
type Account = { id: string; code: string; name: string; category: string; normal_balance: string; status: string; version: number };
type Review = { mapping: { id: string; kind: "ar" | "cash"; code: string; name: string; status: string; version: number }; accounts: { field: string; code: string; match_status: MatchStatus; account?: Account | null; issue?: string }[] };

const fieldLabels: Record<string, string> = {
  patient_ar_account: "Piutang pasien", payer_ar_account: "Piutang penjamin",
  unbilled_revenue_account: "Pendapatan belum ditagihkan", cash_account: "Kas",
  bank_account: "Bank", deposit_liability_account: "Kewajiban deposit", discount_account: "Diskon / kredit",
};
const statusLabels: Record<MatchStatus, string> = {
  active: "Akun aktif", draft: "Akun masih draft", submitted: "Akun menunggu review",
  retired: "Akun dinonaktifkan", missing: "Kode belum ditemukan di COA",
};
const categoryLabels: Record<string, string> = { asset: "Aset", liability: "Liabilitas", equity: "Ekuitas", revenue: "Pendapatan", expense: "Beban" };
const balanceLabels: Record<string, string> = { debit: "Debit", credit: "Kredit" };

/** Pemeriksaan pemetaan saat ini. Snapshot transaksi historis tetap utuh. */
export function MappingCoaReview({ kind, mappingID, version, disabled = false }: { kind: "ar" | "cash"; mappingID: string; version: number; disabled?: boolean }) {
  const session = useSession();
  const [open, setOpen] = useState(false), [revision, setRevision] = useState(0);
  const allowed = session.permissions.includes("finance.read");
  const resource = kind === "ar" ? "mappings" : "cash-mappings";
  const review = useDetail<Review>(`finance/${resource}/${mappingID}/coa-review`, revision, open && allowed);
  const current = reviewMatchesMapping(review.data?.mapping, { id: mappingID, kind, version });
  if (!allowed) return null;
  return <Box mt="5" p="4" borderWidth="1px" borderRadius="lg" bg="#F6F8F9">
    <HStack justify="space-between" gap="3" flexWrap="wrap">
      <Text fontWeight="600" fontSize="sm">Pemeriksaan akun COA saat ini</Text>
      <HStack>
        <Button type="button" size="xs" variant="outline" disabled={disabled || review.loading} onClick={() => { setRevision(value => value + 1); setOpen(true); }}>{open ? "Perbarui pemeriksaan" : "Periksa COA"}</Button>
        {open && <Button type="button" size="xs" variant="ghost" disabled={disabled || review.loading} onClick={() => setOpen(false)}>Tutup pemeriksaan</Button>}
      </HStack>
    </HStack>
    <Text fontSize="xs" color="fg.muted" lineHeight="1.7" mt="2">Saat pengajuan dan persetujuan, sistem memeriksa kode, status aktif, kategori, dan saldo normal. Gunakan kode yang berbeda untuk setiap fungsi akun piutang dan kas.</Text>
    {review.loading && <Text fontSize="sm" role="status" mt="3">Memeriksa akun pada COA…</Text>}
    {review.error && <Notice error>{review.error}</Notice>}
    {review.data && !current && <Notice error>Versi mapping berubah sejak dibuka. Tutup rincian mapping dan buka kembali sebelum memeriksa COA.</Notice>}
    {review.data && current && <Box mt="3">
      {review.data.accounts.map(row => <Box key={row.field} borderTopWidth="1px" py="3">
        <HStack justify="space-between" gap="3" flexWrap="wrap"><Text fontWeight="600" fontSize="sm">{fieldLabels[row.field] ?? row.field} · {row.code}</Text><Text fontSize="xs" color={row.match_status === "active" ? "brand.700" : "#B45309"}>{statusLabels[row.match_status] ?? "Status belum diketahui"}</Text></HStack>
        {row.account && <Text fontSize="xs" color="fg.muted" mt="1">{row.account.code} · {row.account.name} · {categoryLabels[row.account.category] ?? row.account.category} · saldo normal {balanceLabels[row.account.normal_balance] ?? row.account.normal_balance} · v{row.account.version}</Text>}
        {row.issue && <Text fontSize="xs" color="#B45309" mt="1">{row.issue}</Text>}
      </Box>)}
    </Box>}
  </Box>;
}
