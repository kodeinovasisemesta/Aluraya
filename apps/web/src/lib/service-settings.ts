// Jenis layanan unit. ICU/HCU termasuk rawat inap; penunjang dan lainnya memakai "other".
export const serviceSettingLabels: Record<string, string> = {
  outpatient: "Rawat jalan",
  emergency: "IGD",
  inpatient: "Rawat inap (termasuk ICU/HCU)",
  other: "Lainnya / penunjang",
};

// Isi satu kunci di dalam objek (misalnya "attributes.service_setting") tanpa membuang kunci lain.
// Nilai kosong menghapus kunci itu.
export function setNestedField(payload: Record<string, unknown>, current: Record<string, unknown> | null, path: string, value: string) {
  const [root, leaf] = path.split(".");
  const base = payload[root] ?? current?.[root] ?? {};
  const next = { ...(base && typeof base === "object" && !Array.isArray(base) ? base as Record<string, unknown> : {}) };
  if (value) next[leaf] = value; else delete next[leaf];
  payload[root] = next;
}
