// Fondasi cetak (B1): kop RS dari master dan penanda cetak / cetak ulang.
export type Letterhead = { name: string; address: string; phone: string; email: string; website: string; license: string };
export type PrintReceipt = { sequence: number; copies?: number; reprint: boolean; printed_at: string; printed_by: string };

// Baris di bawah nama RS. Baris kosong dilewati.
export function letterheadLines(l: Letterhead): string[] {
  const contact = [l.phone && `Telp. ${l.phone}`, l.email, l.website].filter(Boolean).join(" · ");
  return [l.address, contact, l.license && `Izin operasional ${l.license}`].filter((line): line is string => !!line);
}

export function receiptLabel(r: PrintReceipt): string {
  return r.reprint ? `Cetak ulang ke-${r.sequence}` : "Cetak pertama";
}

// Isian kop pada master fasilitas, sama dengan batas di server.
export const letterheadFields = [
  { name: "attributes.letterhead_address", label: "Alamat (kop cetak)", max: 300 },
  { name: "attributes.letterhead_phone", label: "Telepon (kop cetak)", max: 60 },
  { name: "attributes.letterhead_email", label: "Email (kop cetak)", max: 120 },
  { name: "attributes.letterhead_website", label: "Situs web (kop cetak)", max: 120 },
  { name: "attributes.letterhead_license", label: "Nomor izin operasional (kop cetak)", max: 120 },
] as const;
