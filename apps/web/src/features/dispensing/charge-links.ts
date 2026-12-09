import type { Line, Preparation } from "./types";

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;

/** Only an issued line of a committed preparation can be handed off as a charge. */
export function dispensingChargeLinks(preparation: Pick<Preparation, "id" | "status">, line: Pick<Line, "preparation_id" | "issue_movement_id" | "charge_snapshot">, permissions: readonly string[]) {
  const chargeID = line.charge_snapshot?.charge_id ?? "";
  const committed = preparation.status === "committed" && line.preparation_id === preparation.id &&
    uuid.test(line.issue_movement_id ?? "") && uuid.test(chargeID);
  return {
    charge: committed && permissions.includes("revenue.read") ? `/revenue/charges/${chargeID}` : null,
    billing: committed && permissions.includes("billing.read") ? "/billing" : null,
  };
}
