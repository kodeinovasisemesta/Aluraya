import type { Case } from "./types";

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

/** The charge belongs to the case only after its first result has been released. */
export function diagnosticChargeLinks(row: Pick<Case, "status" | "released_at" | "charge_snapshot">, permissions: readonly string[]) {
  const id = row.charge_snapshot?.charge_id ?? "";
  const released = row.status === "released" && Boolean(row.released_at) && uuid.test(id);
  return {
    charge: released && permissions.includes("revenue.read") ? `/revenue/charges/${id}` : null,
    billing: released && permissions.includes("billing.read") ? "/billing" : null,
  };
}
