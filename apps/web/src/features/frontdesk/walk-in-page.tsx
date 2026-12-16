"use client";

import { Text } from "@chakra-ui/react";
import { useRouter } from "next/navigation";
import { Notice, useSession } from "@/components/platform/shell";
import { FrontdeskGate } from "./shared";
import { Registration } from "./registration";

export function WalkInPage() {
  const router = useRouter();
  const { permissions } = useSession();
  return <FrontdeskGate permission="frontdesk.write">
    <Text as="h1" fontSize={{ base: "2xl", md: "3xl" }} fontWeight="700" letterSpacing="-.4px" mb="5">Daftarkan pasien rawat jalan</Text>
    {permissions.includes("mpi.read")
      ? <Registration onCancel={() => router.push("/frontdesk")} onBooked={booking => {
          const target = booking.encounter_id
            ? `/frontdesk/encounters/${booking.encounter_id}/tiket`
            : `/frontdesk/bookings/${booking.id}/check-in`;
          router.replace(target);
        }} />
      : <Notice>Akses identitas pasien diperlukan untuk mendaftarkan pasien.</Notice>}
  </FrontdeskGate>;
}
