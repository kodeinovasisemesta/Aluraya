import type { ListResult, MasterRow, Reference, RevenueReferences, ServiceKind } from "./types";

export function revenueReferenceAccess(permissions: readonly string[]) {
  const catalog = permissions.includes("catalog.read");
  const formulary = permissions.includes("pharmacy.read");
  const organization = permissions.includes("master.read");
  return {
    revenue: permissions.includes("revenue.read"),
    catalog, formulary, organization,
    service: (kind: ServiceKind) => kind === "consumable" ? false : kind === "drug" ? formulary : kind === "room" ? organization : catalog,
  };
}

export async function loadRevenueReferences(permissions: readonly string[], request: <T>(path: string) => Promise<T>) {
  const access = revenueReferenceAccess(permissions);
  let failed = false;
  async function list<T extends Reference = Reference>(allowed: boolean, path: string): Promise<T[]> {
    if (!allowed) return [];
    try {
      const result = await request<ListResult<T>>(`${path}${path.includes("?") ? "&" : "?"}limit=100&offset=0`);
      return result.items ?? [];
    } catch {
      failed = true;
      return [];
    }
  }

  const [guarantors, contracts, tariffs, packages, procedures, examinations, classes, drugs, rooms] = await Promise.all([
    list<MasterRow>(access.revenue, "revenue/guarantors"),
    list<MasterRow>(access.revenue, "revenue/contracts"),
    list<MasterRow>(access.revenue, "revenue/tariffs"),
    list<MasterRow>(access.revenue, "revenue/packages"),
    list(access.catalog, "master/catalogs?kind=procedure"),
    list(access.catalog, "master/catalogs?kind=examination"),
    list(access.organization, "master/organization/service-classes"),
    list(access.formulary, "pharmacy/formulary"),
    list(access.organization, "master/organization/rooms"),
  ]);
  const references: RevenueReferences = {
    guarantors, contracts, tariffs, packages, classes,
    services: [...procedures, ...examinations, ...drugs.map(row => ({ ...row, kind: "drug" })), ...rooms.map(row => ({ ...row, kind: "room" }))],
  };
  return { references, failed };
}
