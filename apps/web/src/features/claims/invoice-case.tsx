"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { Button, Text } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { Confirmation, Datum, Details, Evidence, Feedback, FormButtons, fv, Money, Pagination, Select, shortID, Status, subtractMoney, useDetail, useList, useMutation } from "@/features/billing/shared";
import { TransactionDialog } from "@/features/billing/transaction-dialog";
import { hasPositiveAmount, type InvoiceContext } from "@/features/billing/types";
import type { ClaimCase, ClaimProfile } from "./types";

export function InvoiceClaimCase({ context, fromVisit = false }: { context: InvoiceContext; fromVisit?: boolean }) {
  const session = useSession();
  if (!session.permissions.includes("claims.read") || !hasPositiveAmount(context.item.payer_amount)) return null;
  return <CaseAction key={context.item.id} context={context} fromVisit={fromVisit} canWrite={session.permissions.includes("claims.write")} />;
}

function CaseAction({ context, canWrite, fromVisit }: { context: InvoiceContext; canWrite: boolean; fromVisit: boolean }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [revision, setRevision] = useState(0);
  const invoice = context.item;
  const returnQuery = fromVisit ? "?from=visit" : "";
  const query = `invoice_id=${encodeURIComponent(invoice.id)}`;
  const cases = useDetail<{ items: ClaimCase[] }>(`revenue/claims/cases?${query}&limit=1`, revision);
  const profiles = useList<ClaimProfile>("revenue/claims/profiles", `&status=active&${query}`, open);
  const [profileID, setProfileID] = useState("");
  const command = useMutation(() => {});
  const existing = cases.data?.items[0];
  const refresh = () => setRevision(value => value + 1);
  const close = () => { setOpen(false); setProfileID(""); profiles.setOffset(0); command.clear(); };
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canWrite || !cases.data || existing || !profiles.items.some(row => row.id === profileID)) return;
    const data = new FormData(event.currentTarget);
    const result = await command.run<{ item: ClaimCase }>("revenue/claims/cases", {
      invoice_id: invoice.id, profile_id: profileID, patient_id: context.patient.canonical.id,
      patient_version: context.patient.resolution.version, encounter_version: context.encounter.version,
      identity_confirmed: true, reason: fv(data, "reason"), evidence_ref: fv(data, "evidence_ref"),
    }, "Kasus klaim tersimpan.");
    if (result) {
      close();
      router.push(`/claims/cases/${result.item.id}${returnQuery}`);
    } else {
      // A timeout or another operator may have created this invoice's case.
      refresh();
    }
  }
  const liability = subtractMoney(invoice.payer_amount, context.balance.payer_credit);
  const caseLink = existing && (
    <Button asChild variant="outline" size="sm">
      <Link href={`/claims/cases/${existing.id}${returnQuery}`}>Buka kasus</Link>
    </Button>
  );
  if (!open && !cases.data) {
    if (cases.error) return <><Feedback error={cases.error} /><Button size="sm" onClick={refresh}>Periksa ulang kasus</Button></>;
    return <Text fontSize="sm" role="status">Memeriksa kasus klaim…</Text>;
  }
  if (!open && existing) return caseLink;
  if (!canWrite || !hasPositiveAmount(liability) || !["issued", "partially_paid", "paid"].includes(invoice.status)) return null;
  return <>
    <Button size="sm" variant="outline" onClick={() => setOpen(true)}>Siapkan klaim</Button>
    <TransactionDialog open={open} title="Siapkan klaim" close={close}>
      <Details>
        <Datum label="Pasien / No. RM" value={`${context.patient.canonical.name} · ${context.patient.canonical.mrn}`} />
        <Datum label="Invoice" value={invoice.number} />
        <Datum label="Kunjungan" value={shortID(invoice.encounter_id)} />
        <Datum label="Bagian penjamin"><Money value={liability} /></Datum>
        <Datum label="Status invoice"><Status value={invoice.status} /></Datum>
      </Details>
      {existing ? <>
        <Text mb="3">Kasus untuk invoice ini sudah tersedia.</Text>
        {caseLink}
        <Button size="sm" variant="ghost" onClick={close}>Tutup</Button>
      </> : <form onSubmit={create}>
        <Feedback error={cases.error || profiles.error || command.error} />
        {cases.error && <Button type="button" size="sm" onClick={refresh}>Periksa ulang kasus</Button>}
        {profiles.error && <Button type="button" size="sm" onClick={profiles.reload}>Muat ulang profil</Button>}
        <fieldset disabled={command.busy} style={{ border: 0, padding: 0, minWidth: 0 }}>
          <Select name="profile_id" label="Profil klaim aktif" value={profileID} onChange={setProfileID}
            disabled={profiles.loading || !profiles.items.length}
            options={profiles.items.map(row => ({ value: row.id, label: `${row.code} · ${row.name} · ${row.payer_kind} · ${row.schema_version}` }))} />
          {!profiles.loading && !profiles.error && !profiles.items.length && <Text mt="2" fontSize="sm">Belum ada profil aktif yang sesuai dengan penjamin invoice. Periksa profil skema di Casemix.</Text>}
          {(profiles.offset > 0 || (profiles.hasMore ?? profiles.items.length >= 20)) &&
            <Pagination offset={profiles.offset} count={profiles.items.length} hasMore={profiles.hasMore}
              loading={profiles.loading} change={value => { setProfileID(""); profiles.setOffset(value); }} />}
          <Evidence />
          <Confirmation>Saya sudah mencocokkan identitas pasien, nomor RM, kunjungan, invoice, dan profil penjamin.</Confirmation>
          <FormButtons busy={command.busy} disabled={!cases.data || !profiles.items.some(row => row.id === profileID)}
            label="Buat kasus klaim" cancel={close} />
        </fieldset>
      </form>}
    </TransactionDialog>
  </>;
}
