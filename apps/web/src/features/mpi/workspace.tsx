"use client";

import { useState } from "react";
import { Button, HStack } from "@chakra-ui/react";
import { PageIntro, useSession } from "@/components/platform/shell";
import { PatientRegistration } from "./registration";
import { PatientSearch } from "./search";
import { MpiGate, MpiNav } from "./shared";

function Workspace() {
  const [tab, setTab] = useState<"search" | "register">("search");
  const session = useSession();
  return <><PageIntro eyebrow="CORE / MPI" title="Kenali pasien dengan tepat." description="Cari dan cocokkan identitas pasien sebelum melanjutkan pelayanan. Koreksi dan penggabungan identitas melalui review petugas berwenang." /><MpiNav /><HStack mb="6" flexWrap="wrap"><Button size="sm" colorPalette="brand" variant={tab === "search" ? "solid" : "outline"} onClick={() => setTab("search")}>Cari pasien</Button>{session.permissions.includes("mpi.write") && <Button size="sm" colorPalette="brand" variant={tab === "register" ? "solid" : "outline"} onClick={() => setTab("register")}>Pendaftaran baru</Button>}</HStack>{tab === "search" ? <PatientSearch /> : <PatientRegistration />}</>;
}

export function PatientsWorkspace() { return <MpiGate><Workspace /></MpiGate>; }
