import type { Result } from "./types";

// Hasil lab/radiologi (B4): hanya versi rilis terbaru yang dicetak. Draft dan
// hasil yang baru divalidasi belum menjadi laporan klinis; versi lama yang
// sudah diamandemen digantikan versi rilis berikutnya. Server memeriksa ulang.
export function latestReleased(results: readonly Result[]): Result | null {
  return results.filter(r => r.status === "released").reduce<Result | null>((best, r) => !best || r.revision > best.revision ? r : best, null);
}

export const resultTitles: Record<string, string> = { lab: "Hasil pemeriksaan laboratorium", radiology: "Hasil pemeriksaan radiologi" };

export function sexLabel(sex?: string): string {
  return ({ male: "Laki-laki", female: "Perempuan" } as Record<string, string>)[sex ?? ""] ?? "Tidak diketahui";
}
