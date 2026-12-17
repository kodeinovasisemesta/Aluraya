import { FrontdeskSchedules } from "@/features/frontdesk/schedules";
export const metadata = { title: "Frontdesk — Jadwal & cuti" };
export default async function Page({ searchParams }: { searchParams: Promise<{equipment?:string}> }) {
  const blocked = (await searchParams).equipment === "blocked";
  return <FrontdeskSchedules key={String(blocked)} blocked={blocked} />;
}
