export type Device = {
  id: string; code: string; name: string; location_code: string; modality: string; issue: string;
};

export function equipmentIssue(issue: string) {
  switch (issue) {
    case "": return "";
    case "required": return "Pilih alat terdaftar untuk menggantikan jadwal manual.";
    case "booked": return "Slot sudah digunakan.";
    case "unavailable": return "Alat tidak laik atau masa pemeliharaan atau kalibrasinya tidak mencakup jadwal ini.";
    default: return "Ketersediaan alat belum dapat dipastikan.";
  }
}

export function studyResource(equipmentID: string, modality: string, version?: number) {
  if (!equipmentID && !modality.trim()) throw new Error("Pilih alat tersedia atau isi modalitas manual bila belum ada register.");
  if (equipmentID && modality) throw new Error("Gunakan modalitas alat yang dipilih.");
  return {
    ...(equipmentID ? { equipment_id: equipmentID } : { modality: modality.trim() }),
    ...(version ? { study_version: version } : {}),
  };
}
