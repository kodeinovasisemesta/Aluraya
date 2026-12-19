import { notFound } from "next/navigation";
import { PatientLabelPage } from "@/features/mpi/patient-label";
export const metadata = { title: "Cetak label pasien" };
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(id)) notFound();
  return <PatientLabelPage key={id} patientID={id} />;
}
