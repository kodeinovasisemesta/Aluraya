export type CareAuthority = { unit_id: string; action_code: string; until: string };
export type ShiftStaff = { id: string; name?: string; authorities?: CareAuthority[] };
export type ShiftUnit = { id: string; name?: string; code?: string; service_setting?: string };
export type ShiftCheck = { tone: "info" | "warning"; text: string };

const unitName = (units: ShiftUnit[], id: string) => { const u = units.find(row => row.id.toLowerCase() === id.toLowerCase()); return u?.name ?? u?.code ?? id; };
const settingLabel = (labels: Record<string, string>, unit?: ShiftUnit) => unit?.service_setting ? labels[unit.service_setting] ?? unit.service_setting : "jenis layanan belum ditandai";

// Unit tempat petugas punya kewenangan aktif; dipakai untuk menandai pilihan unit.
export function authorizedUnits(staff?: ShiftStaff): Set<string> {
  return new Set((staff?.authorities ?? []).map(a => a.unit_id.toLowerCase()));
}

// Kode tindakan yang boleh dipilih untuk unit itu; kosong berarti tidak ada.
export function authorizedActions(staff: ShiftStaff | undefined, unitID: string): string[] {
  return [...new Set((staff?.authorities ?? []).filter(a => a.unit_id.toLowerCase() === unitID.toLowerCase()).map(a => a.action_code))];
}

// Pesan di formulir penugasan shift. Server tetap menjadi penentu akhir.
export function shiftCheck(staff: ShiftStaff | undefined, unitID: string, actionCode: string, units: ShiftUnit[], labels: Record<string, string>): ShiftCheck | null {
  if (!staff) return null;
  const owned = staff.authorities ?? [];
  if (!owned.length) return { tone: "warning", text: `${staff.name ?? "Petugas ini"} belum punya kewenangan yang disetujui pada unit mana pun. Ajukan kewenangan di menu Staf & kewenangan lebih dulu; shift akan ditolak.` };
  const places = [...new Set(owned.map(a => unitName(units, a.unit_id)))].join(", ");
  if (!unitID) return { tone: "info", text: `Kewenangan aktif di: ${places}.` };
  const unit = units.find(row => row.id.toLowerCase() === unitID.toLowerCase());
  const actions = authorizedActions(staff, unitID);
  if (!actions.length) return { tone: "warning", text: `${staff.name ?? "Petugas ini"} tidak punya kewenangan di ${unitName(units, unitID)}. Kewenangan aktif hanya di: ${places}. Shift ini akan ditolak.` };
  if (actionCode && !actions.some(code => code.toLowerCase() === actionCode.toLowerCase())) return { tone: "warning", text: `Kewenangan ${actionCode} belum disetujui di ${unitName(units, unitID)}. Pilih: ${actions.join(", ")}.` };
  const until = owned.filter(a => a.unit_id.toLowerCase() === unitID.toLowerCase()).map(a => a.until).sort()[0];
  return { tone: "info", text: `Shift ini membuka pasien ${settingLabel(labels, unit)} di ${unitName(units, unitID)}.${until ? ` Kewenangan berlaku sampai ${new Date(until).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", dateStyle: "medium", timeStyle: "short" })} WIB.` : ""}` };
}
