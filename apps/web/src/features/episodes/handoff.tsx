"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { Datum, Details, Feedback, Panel, timeLabel, useDetail, useWorkspaceNavigation, WorkspaceState } from "@/features/billing/shared";
import { AcuteStatus, episodeBase } from "./shared";
import { Registration } from "./workspace";
import type { EpisodeDetail } from "./types";

function acceptsHandoff(detail: EpisodeDetail) {
  const childStatus = detail.linked_inpatient?.status;
  return detail.item.kind === "emergency" && detail.item.status === "active"
    && detail.item.clinical_outcome === "pending" && childStatus !== "waiting" && childStatus !== "active";
}

export function InpatientHandoffPanel({ detail, canWrite }: { detail: EpisodeDetail; canWrite: boolean }) {
  const child = detail.linked_inpatient;
  return <Panel title="Tujuan rawat inap">
    {child && <Details>
      <Datum label="Nomor episode rawat inap" value={child.id} />
      <Datum label="Status tujuan"><AcuteStatus value={child.status} /></Datum>
      <Datum label="Waktu registrasi" value={timeLabel(child.registered_at)} />
    </Details>}
    {!child && <Text fontSize="sm" mb="4">Belum ada episode rawat inap yang terhubung.</Text>}
    <HStack gap="3" flexWrap="wrap">
      {child?.can_open && <Button asChild size="sm" variant="outline"><Link href={`/acute/episodes/${child.id}`}>Buka episode rawat inap</Link></Button>}
      {canWrite && acceptsHandoff(detail) && <Button asChild size="sm" colorPalette="brand"><Link href={`/acute/episodes/${detail.item.id}/admisi`}>Ajukan rawat inap</Link></Button>}
    </HStack>
  </Panel>;
}

export function InpatientAdmission({ detail }: { detail: EpisodeDetail }) {
  const session = useSession();
  const origin = detail.can_open_emergency_parent && detail.item.parent_encounter_id;
  const canReadAdmissions = session.permissions.includes("adt.read");
  if (!origin && !canReadAdmissions) return null;
  return <Panel title="Asal dan tujuan admisi">
    <HStack gap="3" flexWrap="wrap">
      {origin && <Button asChild size="sm" variant="outline"><Link href={`/acute/episodes/${origin}`}>Kembali ke episode IGD asal</Link></Button>}
      {canReadAdmissions && <Button asChild size="sm" colorPalette="brand"><Link href={`/beds?episode=${detail.item.id}`}>Buka admisi episode ini</Link></Button>}
    </HStack>
  </Panel>;
}

function RequestForm({ episodeID }: { episodeID: string }) {
  const navigation = useWorkspaceNavigation();
  const router = useRouter();
  const [revision, setRevision] = useState(0);
  const origin = useDetail<EpisodeDetail>(`${episodeBase}/${episodeID}`, revision);
  const { data } = origin;
  return <>
    <PageIntro eyebrow="IGD / ADMISI" title="Permintaan rawat inap" description="Pilih unit dan dokter tujuan untuk pasien pada episode IGD ini." />
    <HStack gap="3" mb="5" flexWrap="wrap">
      <Button asChild size="sm" variant="outline"><Link href={`/acute/episodes/${episodeID}`}>Kembali ke episode asal</Link></Button>
      <Button size="sm" variant="outline" disabled={origin.loading || navigation.busy} onClick={() => {
        if (navigation.canLeave()) { navigation.clearDirty(); setRevision(value => value + 1); }
      }}>Periksa ulang episode</Button>
    </HStack>
    <Feedback error={origin.error} />
    {origin.loading && <Text>Memuat episode asal…</Text>}
    {data && (acceptsHandoff(data)
      ? <Registration key={`${data.item.id}:${data.item.version}:${data.patient.canonical.version}`} origin={data} cancel={() => {
        navigation.clearDirty(); router.push(`/acute/episodes/${episodeID}`);
      }} />
      : data.item.kind === "emergency"
        ? <><Notice>Permintaan baru tidak tersedia untuk keadaan episode ini.</Notice><InpatientHandoffPanel detail={data} canWrite={false} /></>
        : <Notice>Permintaan ini hanya tersedia dari episode IGD.</Notice>)}
  </>;
}

export function EmergencyAdmissionRequest({ episodeID }: { episodeID: string }) {
  const session = useSession();
  if (!["episodes.read", "episodes.write"].every(permission => session.permissions.includes(permission))) {
    return <Notice>Akses pengajuan rawat inap belum diberikan pada akun ini.</Notice>;
  }
  return <WorkspaceState>{() => <RequestForm episodeID={episodeID} />}</WorkspaceState>;
}
