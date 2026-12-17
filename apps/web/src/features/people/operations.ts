export const uuid = /^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/i;
export const peopleAccess = (role: string, permissions: string[], area: "attendance" | "payroll") =>
  (["payroll_maker", "payroll_reviewer"].includes(role) ||
    (area === "attendance" && ["hr_maker", "hr_reviewer"].includes(role))) &&
  permissions.includes("people." + area + ".read");

export function wibInput(value?: string | null) {
  if (!value) return "";
  const t = Date.parse(value);
  return Number.isFinite(t) ? new Date(t + 7 * 3600000).toISOString().slice(0, 16) : "";
}
export function lastPeriod(now = new Date()) {
  const [year, month] = wibInput(now.toISOString()).split("-");
  return new Date(Date.UTC(Number(year), Number(month) - 2, 1)).toISOString().slice(0, 7);
}

export function shiftTimes(start: string, end: string, scheduled?: { starts_at: string; ends_at: string }) {
  const from = Date.parse(start + ":00+07:00"), to = Date.parse(end + ":00+07:00");
  if (!Number.isFinite(from) || !Number.isFinite(to) || to <= from || to - from > 86400000) {
    throw new Error("Periksa tanggal dan jam WIB. Satu shift atau presensi harus lebih dari nol dan maksimal 24 jam.");
  }
  if (scheduled && (to <= Date.parse(scheduled.starts_at) || from >= Date.parse(scheduled.ends_at))) {
    throw new Error("Waktu kehadiran harus beririsan dengan shift.");
  }
  return [new Date(from).toISOString(), new Date(to).toISOString()];
}

export type Hours = {
  staff_id: string; employee_code: string; staff_name: string; shift_count: number;
  open_count: number; paid_minutes: number; overtime_minutes: number;
};
export type Pay = {
  base_pay: string; minute_rate: string; overtime_rate: string; service_fee: string; deductions: string; service_ref: string;
};
export type Payslip = Hours & Pay & { gross: string; net: string };
export const payFields = {
  base_pay: "Gaji pokok", minute_rate: "Tarif per menit", overtime_rate: "Lembur per menit",
  service_fee: "Jasa medis", deductions: "Potongan",
};
export type PayKey = keyof typeof payFields;
const whole = (value: string) => {
  if (!/^\d{1,16}$/.test(value)) throw new Error("Isi rupiah utuh tanpa titik atau koma.");
  return BigInt(value);
};
export function payPreview(hours: Hours, p: Pay) {
  const regular = whole(p.minute_rate) * BigInt(hours.paid_minutes);
  const overtime = whole(p.overtime_rate) * BigInt(hours.overtime_minutes);
  const gross = whole(p.base_pay) + regular + overtime + whole(p.service_fee);
  const net = gross - whole(p.deductions);
  if (gross > 9999999999999999n) throw new Error("Nilai gaji melampaui batas.");
  if (net <= 0n) throw new Error("Gaji bersih harus positif.");
  return { gross: String(gross), net: String(net), regular: String(regular), overtime: String(overtime) };
}
export function payRequest(hours: Hours[], entries: Record<string, Pay>) {
  const refs = new Set<string>();
  return hours.map(h => {
    const pay = entries[h.staff_id];
    try {
      if (!pay || h.open_count) throw new Error("Lengkapi presensi dan komponen gaji.");
      payPreview(h, pay);
      const service_ref = pay.service_ref.trim();
      if (whole(pay.service_fee) > 0n) {
        if (!/^[A-Za-z0-9][A-Za-z0-9._/-]{2,63}$/.test(service_ref)) throw new Error("Isi kode rekap jasa 3–64 karakter.");
        if (refs.has(service_ref.toUpperCase())) throw new Error("Kode rekap jasa digunakan dua kali.");
        refs.add(service_ref.toUpperCase());
      } else if (service_ref) throw new Error("Hapus kode rekap jika jasa medis nol.");
      return { staff_id: h.staff_id, ...pay, service_ref };
    } catch (error) {
      throw new Error(h.employee_code + " · " + (error instanceof Error ? error.message : "Periksa komponen gaji."));
    }
  });
}
