"use client";

import { useEffect, useRef } from "react";
import { Text } from "@chakra-ui/react";
import { useRouter } from "next/navigation";
import { Notice, useSession } from "@/components/platform/shell";
import { FrontdeskGate } from "./shared";
import type { DemoRegistration } from "./daily-demo";
import { Registration } from "./registration";

export function WalkInPage({ demo, cancelDemo }: { demo?: DemoRegistration; cancelDemo?: () => void }) {
  const router = useRouter();
  const { permissions } = useSession();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (demo) {
      heading.current?.focus({ preventScroll: true });
      heading.current?.scrollIntoView({ block: "start" });
    }
  }, [demo]);
  return <FrontdeskGate permission="frontdesk.write">
    <Text as="h1" ref={heading} scrollMarginTop="24" tabIndex={-1} fontSize={{ base: "2xl", md: "3xl" }} fontWeight="700" letterSpacing="-.4px" mb="5">Daftarkan pasien rawat jalan</Text>
    {demo && <Notice>Demo lokal · RM {demo.mrn}. Pilih Cari pasien dan cocokkan identitas sebelum melanjutkan ke sesi demo.</Notice>}
    {permissions.includes("mpi.read")
      ? <Registration demo={demo} onCancel={cancelDemo ?? (() => router.push("/frontdesk"))} onBooked={booking => {
          const target = booking.encounter_id
            ? `/frontdesk/encounters/${booking.encounter_id}/tiket`
            : `/frontdesk/bookings/${booking.id}/check-in`;
          router.replace(target);
        }} />
      : <Notice>Akses identitas pasien diperlukan untuk mendaftarkan pasien.</Notice>}
  </FrontdeskGate>;
}
