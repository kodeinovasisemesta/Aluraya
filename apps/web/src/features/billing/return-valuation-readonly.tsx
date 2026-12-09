"use client";

import { useState } from "react";
import { Box, Button, Text } from "@chakra-ui/react";
import { Datum, Details, Feedback, Money, useDetail } from "./shared";

type Valuation = {
  patient_amount: string;
  payer_amount: string;
  manual_valuation_required: boolean;
  maximum_patient_amount?: string;
  maximum_payer_amount?: string;
};

/** A preview of the current owner valuation; no financial action is submitted. */
export function ReturnValuationReadonly({ invoiceID, returnID }: { invoiceID: string; returnID: string }) {
  const [requested, setRequested] = useState(false);
  const [revision, setRevision] = useState(0);
  const valuation = useDetail<Valuation>(`revenue/billing/invoices/${invoiceID}/return-valuation?return_id=${returnID}`, revision, requested);
  return <Box mt="4" p="4" borderWidth="1px" borderRadius="md">
    <Text fontSize="sm" fontWeight="600">Pemeriksaan valuasi retur</Text>
    <Text fontSize="xs" color="fg.muted" mt="2">Hasil hanya berlaku saat diperiksa. Petugas berwenang tetap harus memeriksa ulang sebelum mengajukan kredit.</Text>
    <Button type="button" size="sm" variant="outline" mt="3" loading={valuation.loading} onClick={() => { setRequested(true); setRevision(value => value + 1); }}>Periksa valuasi retur</Button>
    <Feedback error={valuation.error} />
    {valuation.data && <Box mt="3" aria-live="polite">
      {valuation.data.manual_valuation_required ? <><Text fontSize="sm">Retur ini merupakan komponen paket dan memerlukan penilaian manual oleh petugas berwenang.</Text><Details><Datum label="Batas pasien"><Money value={valuation.data.maximum_patient_amount} /></Datum><Datum label="Batas penjamin"><Money value={valuation.data.maximum_payer_amount} /></Datum></Details></> : <Details><Datum label="Nilai pasien"><Money value={valuation.data.patient_amount} /></Datum><Datum label="Nilai penjamin"><Money value={valuation.data.payer_amount} /></Datum></Details>}
      <Text fontSize="xs" color="fg.muted">Pemeriksaan tidak membuat kredit atau refund.</Text>
    </Box>}
  </Box>;
}
