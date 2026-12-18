"use client";

import { useState } from "react";
import { Button } from "@chakra-ui/react";
import { Plus, Search } from "lucide-react";
import { PageIntro, useSession } from "@/components/platform/shell";
import { PatientRegistration } from "./registration";
import { PatientSearch } from "./search";
import { MpiGate, MpiNav } from "./shared";

function Workspace() {
  const [tab, setTab] = useState<"search" | "register">("search");
  const session = useSession();
  const canWrite = session.permissions.includes("mpi.write");
  const action = canWrite ? (tab === "search"
    ? <Button size="sm" colorPalette="brand" onClick={() => setTab("register")}><Plus size={16} />Pasien baru</Button>
    : <Button size="sm" variant="outline" bg="white" onClick={() => setTab("search")}><Search size={15} />Kembali ke pencarian</Button>) : undefined;
  return <><PageIntro title="Data pasien" description="Cari dan cocokkan identitas pasien sebelum melanjutkan pelayanan. Koreksi dan penggabungan identitas melalui review petugas berwenang." action={action} /><MpiNav />{tab === "search" || !canWrite ? <PatientSearch showRecent /> : <PatientRegistration />}</>;
}

export function PatientsWorkspace() { return <MpiGate><Workspace /></MpiGate>; }
