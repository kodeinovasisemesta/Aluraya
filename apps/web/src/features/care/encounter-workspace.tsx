"use client";

import Link from "next/link";
import { useState } from "react";
import { Box, Button, HStack, Text } from "@chakra-ui/react";
import { PageIntro, useSession } from "@/components/platform/shell";
import { ChiefComplaintPanel } from "@/features/frontdesk/chief-complaint";
import { Datum, Details, Feedback, useDetail, useWorkspaceNavigation, WorkspaceState } from "@/features/billing/shared";
import { CareGate, CareLinks, careBase, CareStatus } from "./shared";
import type { CareDetail } from "./types";
import { NursingNotes } from "./notes";
import { CareHandovers, CarePlans, CriticalResults } from "./continuity";
import { MedicationWorkspace } from "./medication";
import { NursingProcedureWorkspace } from "./nursing-procedures";
import { FluidBalanceWorkspace } from "./fluids";
import { ConsumableWorkspace } from "./consumables";

export function CareEncounterWorkspace({ encounterID }: { encounterID: string }) {
  return (
    <CareGate>
      <WorkspaceState>{() => <Workspace encounterID={encounterID} />}</WorkspaceState>
    </CareGate>
  );
}
function Workspace({ encounterID }: { encounterID: string }) {
  const navigation = useWorkspaceNavigation(),
    [tab, setTab] = useState("notes"),
    [revision, setRevision] = useState(0),
    detail = useDetail<CareDetail>(`${careBase}/encounters/${encounterID}`, revision);
  function changed() {
    navigation.clearDirty();
    setRevision(value => value + 1);
  }
  const { permissions } = useSession();
  const context = detail.data?.context;
  return (
    <>
      <PageIntro
        eyebrow="CARE / ASUHAN DAN PEMBERIAN OBAT"
        title="Setiap pelaksanaan memiliki sumber dan pelaksana."
        description="Cocokkan pasien, unit dan hubungan pelayanan sebelum mencatat asuhan. Penyerahan farmasi tidak otomatis berarti obat sudah diberikan."
        action={
          <Button
            size="sm"
            variant="outline"
            disabled={navigation.busy}
            onClick={() => {
              if (navigation.canLeave()) changed();
            }}
          >
            Muat ulang konteks asuhan
          </Button>
        }
      />
      <CareLinks />
      <Feedback error={detail.error} />
      {detail.loading && (
        <Text fontSize="12px" my="4">
          Memuat identitas dan hubungan pelayanan saat ini…
        </Text>
      )}
      {detail.data && context && (
        <>
          <Box bg="#ECF0F3" border="1px solid #CDD8DF" borderRadius="xl" p={{ base: "4", md: "6" }} mb="6">
            <Details>
              <Datum
                label="Pasien aktif / MRN"
                value={`${context.patient.canonical.name} · ${context.patient.canonical.mrn}`}
              />
              <Datum label="Jenis pelayanan">
                <CareStatus value={context.encounter.encounter_kind} />
              </Datum>
              <Datum label="Unit saat ini" value={context.encounter.unit_id} />
              <Datum label="Profesi / petugas" value={`${context.profession} · ${context.staff_id}`} />
              <Datum
                label="Versi kunjungan / identitas"
                value={`${context.encounter.version} / ${context.patient.canonical.version}`}
              />
              <Datum label="Penugasan saat ini" value={context.assignment_id ?? "Dokter penanggung jawab"} />
            </Details>
            <HStack flexWrap="wrap" gap="3">
              {permissions.includes("scope.read") && context.encounter.encounter_kind === "outpatient" && (
                <Button asChild size="sm" variant="outline">
                  <Link
                    href={`/frontdesk/encounters/${encounterID}`}
                    aria-disabled={navigation.busy}
                    onNavigate={event => {
                      if (navigation.busy) event.preventDefault();
                    }}
                  >
                    Kembali ke ringkasan kunjungan
                  </Link>
                </Button>
              )}
              {permissions.includes("emr.read") && (
                <Button asChild size="xs" variant="outline">
                  <Link href={`/emr/encounters/${encounterID}`}>Buka RME sesuai kewenangan</Link>
                </Button>
              )}
              <Text fontSize="11px" color="fg.muted">
                Pergantian unit, shift atau kewenangan diperiksa kembali oleh server pada setiap tindakan.
              </Text>
            </HStack>
          </Box>
          <ChiefComplaintPanel encounterId={encounterID} />
          <HStack as="nav" aria-label="Asuhan pasien" gap="3" flexWrap="wrap" mb="6">
            {[
              ["notes", "Asesmen & observasi"],
              ["handover", "Handover"],
              ["plans", "Rencana & pathway"],
              ["medication", "Pemberian obat"],
              ...(["emergency", "inpatient"].includes(context.encounter.encounter_kind)
                ? [
                    ["procedures", "Tindakan & BHP"],
                    ["fluids", "Cairan"]
                  ]
                : []),
              ["critical", "Hasil kritis & eskalasi"]
            ].map(([value, label]) => (
              <Button
                key={value}
                size="sm"
                colorPalette="brand"
                variant={tab === value ? "solid" : "outline"}
                disabled={navigation.busy}
                onClick={() => {
                  if (navigation.canLeave()) {
                    navigation.clearDirty();
                    setTab(value);
                  }
                }}
              >
                {label}
              </Button>
            ))}
          </HStack>
          {tab === "notes" && <NursingNotes detail={detail.data} changed={changed} />}
          {tab === "handover" && <CareHandovers detail={detail.data} changed={changed} />}
          {tab === "plans" && <CarePlans detail={detail.data} changed={changed} />}
          {tab === "medication" && <MedicationWorkspace context={context} revision={revision} changed={changed} />}
          {tab === "procedures" && (
            <>
              <NursingProcedureWorkspace context={context} revision={revision} changed={changed} />
              <ConsumableWorkspace context={context} revision={revision} changed={changed} />
            </>
          )}
          {tab === "fluids" && <FluidBalanceWorkspace context={context} revision={revision} changed={changed} />}
          {tab === "critical" && <CriticalResults context={context} revision={revision} changed={changed} />}
        </>
      )}
    </>
  );
}
