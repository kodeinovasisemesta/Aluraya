"use client";

import Link from "next/link";
import { useState } from "react";
import { Box, Button, Field, HStack, Input, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { Barcode } from "@/components/print/barcode-svg";
import { PrintPortal, receiptText, useLetterhead, usePrintRecord } from "@/components/print/print-document";
import { useDeskRead } from "@/features/frontdesk/desk-read";
import { labelBirth, labelCopies, labelSex } from "./label-rules";
import { MpiGate } from "./shared";
import type { Patient, PatientResult } from "./types";

// Satu label 50 x 30 mm: nama, No. RM, tanggal lahir, jenis kelamin, barcode No. RM.
function Label({ patient, facility }: { patient: Patient; facility?: string }) {
  return <Box w="50mm" h="30mm" px="2mm" py="1.5mm" bg="white" color="black" overflow="hidden" fontFamily="Arial, sans-serif" display="flex" flexDirection="column">
    <Text fontSize="6pt" lineHeight="1.1" truncate>{facility ?? ""}</Text>
    <Text fontSize="9pt" fontWeight="700" lineHeight="1.15" lineClamp={2}>{patient.name}</Text>
    <Text fontSize="7.5pt" lineHeight="1.2">RM {patient.mrn} · {labelSex(patient.sex)}</Text>
    <Text fontSize="7.5pt" lineHeight="1.2">Tgl. lahir {labelBirth(patient.birth_date)}</Text>
    <Box mt="auto"><Barcode value={patient.mrn} height={22} /></Box>
  </Box>;
}

function LabelSheet({ patientID }: { patientID: string }) {
  const session = useSession();
  const result = useDeskRead<PatientResult>(`mpi/patients/${patientID}`);
  const letterhead = useLetterhead();
  const patient = result.data?.canonical_patient;
  const printing = usePrintRecord(`mpi/patients/${patient?.id ?? patientID}/prints`, session.csrf_token);
  const [copies, setCopies] = useState("2");
  const count = labelCopies(copies);
  return <>
    <PageIntro backHref={`/patients/${patientID}`} title="Cetak label pasien" description="Label 50 x 30 mm berisi nama, nomor rekam medis, tanggal lahir dan barcode nomor rekam medis. Cocokkan identitas sebelum menempel label." />
    {result.error && <Notice error>{result.error}</Notice>}
    {printing.error && <Notice error>{printing.error}</Notice>}
    {result.loading && <Text role="status" fontSize="sm">Memuat identitas pasien…</Text>}
    {patient && <>
      {result.data?.redirected && <Notice>Pasien ini sudah digabung. Label memakai identitas utama {patient.mrn}.</Notice>}
      <HStack align="end" gap="3" mb="5" flexWrap="wrap">
        <Field.Root w="160px" invalid={count === null}>
          <Field.Label fontSize="12px">Jumlah label (1–20)</Field.Label>
          <Input type="number" min={1} max={20} value={copies} onChange={e => setCopies(e.target.value)} size="sm" bg="white" />
        </Field.Root>
        <Button size="sm" disabled={count === null || !patient.mrn} loading={printing.busy} onClick={() => count && printing.print({ copies: count })}>{printing.receipt ? "Cetak ulang" : "Cetak label"}</Button>
        <Button asChild size="sm" variant="outline"><Link href={`/patients/${patientID}`}>Kembali</Link></Button>
      </HStack>
      <Box display="inline-block" border="1px dashed #8A99A6" data-testid="label-preview"><Label patient={patient} facility={letterhead.data?.name} /></Box>
      <Text fontSize="11px" color="fg.muted" mt="2" data-testid="print-receipt">{receiptText(printing.receipt)}{printing.receipt?.copies ? ` · ${printing.receipt.copies} label` : ""}</Text>
      <PrintPortal page="label">
        {Array.from({ length: printing.receipt?.copies ?? count ?? 1 }, (_, i) => <Box key={i} className="print-break"><Label patient={patient} facility={letterhead.data?.name} /></Box>)}
      </PrintPortal>
    </>}
  </>;
}

export function PatientLabelPage({ patientID }: { patientID: string }) {
  return <MpiGate><LabelSheet patientID={patientID} /></MpiGate>;
}
