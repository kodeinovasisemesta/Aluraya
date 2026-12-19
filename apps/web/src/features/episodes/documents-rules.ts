import type { Episode } from "./types";

// G7. The server checks access, file ownership and the virus scan again; these
// rules only shape the form.
export const documentKindLabels: Record<string, string> = {
  referral: "Surat rujukan",
  external_result: "Hasil penunjang dari luar",
  coverage: "Berkas penjamin/asuransi",
  consent: "Persetujuan/penolakan tindakan",
  identity: "Identitas pasien/keluarga",
  other: "Lainnya",
};

export const documentAccept = "application/pdf,image/jpeg,image/png,text/plain";
export const documentMaxBytes = 10 * 1024 * 1024;

export function documentsOpen(item: Pick<Episode, "status" | "administrative_status">) {
  return item.status !== "cancelled" && item.administrative_status === "registered";
}

export function canAttachDocuments(item: Pick<Episode, "status" | "administrative_status">, permissions: readonly string[]) {
  return documentsOpen(item) && permissions.includes("files.write");
}

/** Pesan kesalahan berkas sebelum diunggah, atau "" bila boleh. */
export function fileProblem(file: { size: number; type: string } | null) {
  if (!file || !file.size) return "Pilih berkas yang akan diunggah.";
  if (file.size > documentMaxBytes) return "Ukuran maksimal berkas adalah 10 MB.";
  if (!documentAccept.split(",").includes(file.type)) return "Hanya PDF, JPEG, PNG atau teks biasa.";
  return "";
}

export function fileSize(bytes: number) {
  return bytes >= 1024 * 1024 ? `${(bytes / 1024 / 1024).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`;
}
