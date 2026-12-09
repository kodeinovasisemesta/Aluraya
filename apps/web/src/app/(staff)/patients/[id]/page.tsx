import { notFound } from "next/navigation";
import { PatientDetail } from "@/features/mpi/detail";

export const metadata = { title: "Identitas pasien" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <PatientDetail patientID={id} />;
}
