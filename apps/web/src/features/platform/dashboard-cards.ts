export type DashboardCard = "bookings" | "queue" | "acute" | "untriaged";

const required: [DashboardCard, string][] = [
  ["bookings", "frontdesk.read"], ["queue", "frontdesk.read"],
  ["acute", "episodes.read"], ["untriaged", "episodes.read"],
];

/** Kartu statistik Ringkasan yang boleh dimuat untuk izin sesi ini; kartu lain tidak memanggil API. */
export function dashboardCards(permissions: string[]): DashboardCard[] {
  return required.filter(([, permission]) => permissions.includes(permission)).map(([card]) => card);
}
