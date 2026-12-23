"use client";

import { useState } from "react";
import { Button } from "@chakra-ui/react";
import { useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { errorMessage, useIdempotency } from "./shared";

/** Mencatat jam pasien datang (I2). Jam diambil dari server saat tombol ditekan. */
export function useArrive() {
  const { csrf_token } = useSession();
  const key = useIdempotency();
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  async function arrive(booking: { id: string; version: number }, done: () => void) {
    if (busy) return;
    const payload = { version: booking.version, reason: "" };
    setBusy(booking.id);
    setError("");
    try {
      await apiRequest(
        `frontdesk/bookings/${booking.id}/arrive`,
        {
          method: "POST",
          body: JSON.stringify({
            ...payload,
            idempotency_key: key({ booking: booking.id, action: "arrive", ...payload })
          })
        },
        csrf_token
      );
    } catch (problem) {
      setError(errorMessage(problem));
    } finally {
      setBusy("");
      done();
    }
  }
  return { arrive, busy, error };
}

export function ArriveButton({ busy, onClick }: { busy: boolean; onClick: () => void }) {
  return (
    <Button size="sm" colorPalette="brand" loading={busy} onClick={onClick}>
      Pasien datang
    </Button>
  );
}
