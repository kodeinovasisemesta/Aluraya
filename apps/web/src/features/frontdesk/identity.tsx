"use client";
import { Box, Grid, Text } from "@chakra-ui/react";
import { Datum, dateLabel } from "./shared";
import type { IdentitySnapshot } from "./types";
export function SnapshotIdentity({ snapshot, title = "Identitas saat pencatatan" }: { snapshot: IdentitySnapshot; title?: string }) {
  return <Box mb="5"><Text fontWeight="600" fontSize="13px" mb="3">{title}</Text><Grid templateColumns={{ base: "1fr", md: "1fr 1fr" }} gap="4">{[["Referensi asal", snapshot.original], ["Kanonis saat dicatat", snapshot.canonical]].map(([label, value]) => {
    const patient = value as IdentitySnapshot["original"];
    return <Box key={String(label)} border="1px solid #D7DFE5" bg="#F9FAFB" p="4" borderRadius="lg" minW="0"><Text color="brand.700" fontSize="10px" fontWeight="700" mb="2">{String(label).toUpperCase()}</Text><Text fontWeight="600" overflowWrap="anywhere">{patient.name}</Text><Text fontSize="12px" mb="4">MRN {patient.mrn}</Text><Grid templateColumns="1fr 1fr" gap="3"><Datum label="Tanggal lahir" value={dateLabel(patient.birth_date)} /><Datum label="Versi identitas" value={patient.version} /></Grid></Box>;
  })}</Grid></Box>;
}
