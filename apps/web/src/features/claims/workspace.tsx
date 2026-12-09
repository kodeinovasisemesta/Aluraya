"use client";
import Link from "next/link";
import { useState } from "react";
import { InvoiceClaimCase } from "./invoice-case";
import { invoiceSelectionMatches } from "./invoice-selection";
import { PatientLookup } from "@/features/billing/patient";
import { hasPositiveAmount, type Invoice, type InvoiceContext, type Patient } from "@/features/billing/types";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { Datum, Details, Feedback, ModuleLinks, Money, Pagination, Panel, Select, Status, TextField, useDetail, useList, WorkspaceState } from "@/features/billing/shared";
import { Profiles } from "./profiles";
import type { ClaimCase } from "./types";

function Cases({ worklist = false }: { worklist?: boolean }) { const [status, setStatus] = useState(""), list = useList<ClaimCase & { deficiencies?: { code: string; message: string }[] }>(worklist ? "revenue/claims/worklist" : "revenue/claims/cases", status ? `&status=${status}` : ""); return <Panel title={worklist ? "Kelengkapan dan tindak lanjut klaim" : "Kasus klaim"}><HStack gap="4" align="end" flexWrap="wrap"><Select name="claim_status" label="Status kasus" value={status} onChange={value => { list.setOffset(0); setStatus(value); }} required={false} options={["draft", "ready", "reviewed", "pending", "unknown", "rejected", "accepted", "paid"].map(value => ({ value, label: value }))} /><Button size="sm" variant="outline" onClick={list.reload}>Muat ulang kasus klaim</Button></HStack><Feedback error={list.error} />{list.loading ? <Text mt="4">Memuat kasus klaim…</Text> : !list.items.length ? <Text fontSize="12px" mt="4">Belum ada kasus pada halaman dan filter ini.</Text> : list.items.map(row => <Box key={row.id} py="4" mt="4" borderTop="1px solid #e1e7dc"><HStack justify="space-between" gap="3" flexWrap="wrap"><Text fontWeight="600">{row.patient_snapshot?.canonical?.name ?? "Kasus klaim"} · {row.patient_snapshot?.canonical?.mrn}</Text><Status value={row.status} /></HStack><Details><Datum label="Profil" value={row.profile_snapshot?.name} /><Datum label="Jumlah diterima mitra"><Money value={row.accepted_amount} /></Datum><Datum label="Versi kasus" value={row.version} /></Details>{row.deficiencies?.map(d => <Text key={d.code} fontSize="12px" color="#9a5934" mb="2">{d.message}</Text>)}<Button asChild size="sm" variant="outline"><Link href={`/claims/cases/${row.id}`}>Buka coding dan paket klaim</Link></Button></Box>)}<Pagination offset={list.offset} count={list.items.length} loading={list.loading} change={list.setOffset} hasMore={list.hasMore} /></Panel>; }
function CreateCase() {
  const session = useSession();
  const [invoiceID, setInvoiceID] = useState(""), [lookupID, setLookupID] = useState("");
  const [patient, setPatient] = useState<Patient | null>(null);
  const canReadBilling = session.permissions.includes("billing.read");
  const canReadMPI = session.permissions.includes("mpi.read");
  const invoices = useList<Invoice>("revenue/billing/invoices", patient ? `&status=issued&patient_id=${encodeURIComponent(patient.id)}` : "", !!patient && canReadBilling && canReadMPI);
  const context = useDetail<InvoiceContext>(`revenue/billing/invoices/${lookupID}/context`, 0, !!lookupID && canReadBilling);
  const matchesSelection = invoiceSelectionMatches(context.data, lookupID, patient);
  if (!canReadBilling) return <Notice>Akses baca invoice diperlukan untuk memilih sumber kasus.</Notice>;
  return <Panel title="Buat kasus dari invoice">
    {canReadMPI ? <>
      <Text fontSize="sm" mb="3">Pilih pasien untuk melihat invoice terbit dengan bagian penjamin. Pemilihan ini belum memverifikasi kepesertaan atau klaim.</Text>
      <PatientLookup selected={patient} change={value => { setPatient(value); setInvoiceID(""); setLookupID(""); invoices.setOffset(0); }} />
      {patient && <Box mt="4">
        <HStack gap="3" flexWrap="wrap"><Text fontWeight="600" fontSize="sm">Invoice terbit pada halaman ini</Text><Button size="xs" variant="outline" loading={invoices.loading} onClick={invoices.reload}>Muat ulang invoice</Button></HStack>
        <Feedback error={invoices.error} />
        {invoices.loading ? <Text fontSize="sm" mt="3">Memuat invoice pasien…</Text> : invoices.items.filter(row => row.status === "issued" && hasPositiveAmount(row.payer_amount)).length === 0 ? <Text fontSize="sm" mt="3">Tidak ada invoice dengan bagian penjamin pada halaman ini. Periksa halaman lain bila tersedia.</Text> : invoices.items.filter(row => row.status === "issued" && hasPositiveAmount(row.payer_amount)).map(row => <Box key={row.id} borderTop="1px solid #e1e7dc" py="4" mt="3">
          <Details><Datum label="Invoice" value={row.number} /><Datum label="Bagian penjamin"><Money value={row.payer_amount} /></Datum><Datum label="Tanggal jatuh tempo" value={row.due_date} /><Datum label="Status"><Status value={row.status} /></Datum></Details>
          <Button size="sm" variant="outline" onClick={() => { setInvoiceID(row.id); setLookupID(row.id); }}>Periksa invoice ini</Button>
        </Box>)}
        <Pagination offset={invoices.offset} count={invoices.items.length} hasMore={invoices.hasMore} loading={invoices.loading} change={page => { setLookupID(""); setInvoiceID(""); invoices.setOffset(page); }} />
      </Box>}
    </> : <Notice>Pencarian pasien memerlukan izin baca MPI. Anda dapat memakai ID invoice bila memiliki izin baca invoice.</Notice>}
    <Text fontSize="sm" fontWeight="600" mt="5">Atau periksa dengan ID invoice</Text>
    <HStack gap="3" align="end" flexWrap="wrap">
      <TextField name="lookup_invoice_id" label="ID invoice" value={invoiceID} onChange={value => { setInvoiceID(value); setLookupID(""); setPatient(null); invoices.setOffset(0); }} required />
      <Button size="sm" variant="outline" disabled={!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(invoiceID)} onClick={() => { setPatient(null); setLookupID(invoiceID); }}>Periksa invoice untuk klaim</Button>
      <Button asChild size="sm" variant="outline"><Link href="/billing">Pilih dari daftar invoice</Link></Button>
    </HStack>
    <Feedback error={context.error} />
    {context.loading && <Text mt="4">Memeriksa konteks invoice…</Text>}
    {context.data && !matchesSelection && <Notice>Identitas pasien atau invoice berubah. Pilih kembali pasien dan periksa konteks terbaru sebelum menyiapkan klaim.</Notice>}
    {context.data && matchesSelection && <>
      <Details>
        <Datum label="Pasien / MRN" value={`${context.data.patient.canonical.name} · ${context.data.patient.canonical.mrn}`} />
        <Datum label="Invoice" value={context.data.item.number} />
        <Datum label="Bagian penjamin"><Money value={context.data.item.payer_amount} /></Datum>
        <Datum label="Status invoice"><Status value={context.data.item.status} /></Datum>
      </Details>
      <InvoiceClaimCase context={context.data} />
    </>}
  </Panel>;
}
function Workspace() { const [tab, setTab] = useState("worklist"); return <WorkspaceState>{state => <><PageIntro eyebrow="REVENUE / CASEMIX DAN KLAIM" title="Kelengkapan yang dapat ditelaah, hasil klaim yang dapat ditelusuri." description="Coding, bukti sumber, versi paket dan penerimaan pembayaran tetap terhubung ke invoice. Handoff manual, respons mitra dan settlement dicatat sebagai tahap berbeda." /><ModuleLinks /><HStack as="nav" aria-label="Modul klaim" gap="3" flexWrap="wrap" mb="6">{[["worklist", "Kelengkapan klaim"], ["cases", "Kasus klaim"], ["create", "Buat kasus"], ["profiles", "Profil skema"]].map(([value, label]) => <Button key={value} size="sm" variant={tab === value ? "solid" : "outline"} colorPalette="brand" disabled={state.busy} onClick={() => { if (state.canLeave()) { state.clearDirty(); setTab(value); } }}>{label}</Button>)}</HStack>{tab === "worklist" && <Cases worklist />}{tab === "cases" && <Cases />}{tab === "create" && <CreateCase />}{tab === "profiles" && <Profiles />}<Text fontSize="11px" color="fg.muted" lineHeight="1.8" mt="6">VClaim, E-Klaim dan grouper mempunyai kontrak terpisah. Ekspor dan bukti handoff manual belum membuktikan pengiriman API atau penerimaan uang. Status lunas klaim harus mengikuti receipt penjamin yang direkonsiliasi.</Text></>}</WorkspaceState>; }
export function ClaimsWorkspace() { return useSession().permissions.includes("claims.read") ? <Workspace /> : <Notice>Akses casemix dan klaim belum diberikan untuk akun ini.</Notice>; }
