"use client";

import { useState } from "react";
import { Button, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { useWorkspaceNavigation, WorkspaceState } from "@/features/billing/shared";
import { AcuteLinks } from "@/features/episodes/shared";
import { Admissions } from "./admissions";
import { Allocations } from "./allocations";
import { BedBoard } from "./board";
import { RoomPolicies } from "./policies";
import { Transfers } from "./transfers";

function Content({ episodeID }: { episodeID?: string }) {
  const navigation = useWorkspaceNavigation(), [tab, setTab] = useState(episodeID ? "admissions" : "board"), [allocationID, setAllocationID] = useState("");
  function openAllocation(id: string) { if (navigation.canLeave()) { navigation.clearDirty(); setAllocationID(id); setTab("allocations"); } }
  return <><PageIntro eyebrow="FRONTDESK / ADT DAN BED" title="Setiap perpindahan mempunyai tempat dan waktu." description="Cocokkan sumber bed, identitas dan interval sebelum reservasi, penempatan atau transfer. Kesiapan kebersihan, keluar fisik serta biaya kamar ditelaah dari bukti yang berbeda." /><AcuteLinks /><HStack as="nav" aria-label="Ruang kerja ADT dan bed" gap="3" flexWrap="wrap" mb="6">{[["board", "Bed board & kesiapan"], ["admissions", "Admisi & daftar tunggu"], ["transfers", "Transfer bed"], ["allocations", "Penempatan & biaya kamar"], ["policies", "Kebijakan kamar"]].map(([value, label]) => <Button key={value} size="sm" colorPalette="brand" variant={tab === value ? "solid" : "outline"} disabled={navigation.busy} onClick={() => { if (navigation.canLeave()) { navigation.clearDirty(); setTab(value); } }}>{label}</Button>)}</HStack>{tab === "board" && <BedBoard openAllocation={openAllocation} />}{tab === "admissions" && <Admissions episodeID={episodeID} openAllocation={openAllocation} />}{tab === "transfers" && <Transfers openAllocation={openAllocation} />}{tab === "allocations" && <Allocations selected={allocationID} select={setAllocationID} />}{tab === "policies" && <RoomPolicies />}<Text fontSize="11px" color="fg.muted" lineHeight="1.8" mt="6">Alur ini mencatat episode, lokasi, kesiapan bed dan sumber biaya. Keperawatan/eMAR, tugas housekeeping lengkap, perangkat serta integrasi kapasitas mitra mengikuti kesiapan modul dan penerimaan pilot RS.</Text></>;
}
export function BedsWorkspace({ episodeID }: { episodeID?: string }) { return useSession().permissions.includes("adt.read") ? <WorkspaceState>{() => <Content key={episodeID ?? "all"} episodeID={episodeID} />}</WorkspaceState> : <Notice>Akses pengelolaan bed dan ADT belum diberikan pada akun ini.</Notice>; }
