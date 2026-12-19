// Invoice dan kuitansi (B3).
export const paymentMethodLabels: Record<string, string> = { cash: "Tunai", digital: "Non-tunai (digital)", bank_transfer: "Transfer bank" };
export const paymentPartyLabels: Record<string, string> = { patient: "Pasien", payer: "Penjamin" };

// Hanya invoice terbit yang boleh dicetak; server memeriksa hal yang sama.
export function canPrintInvoice(status: string, permissions: readonly string[]): boolean {
  return status === "issued" && permissions.includes("billing.read");
}

// Kuitansi tersedia bila pembayaran sudah punya nomor kuitansi.
export function canPrintReceipt(receipt: { id?: string } | null | undefined, permissions: readonly string[]): boolean {
  return !!receipt?.id && permissions.includes("billing.read");
}

// Tanggal kalender (YYYY-MM-DD) ditulis panjang, tanpa pergeseran zona waktu.
export function longDate(date?: string | null): string {
  if (!date || !/^\d{4}-\d{2}-\d{2}$/.test(date)) return "—";
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("id-ID", { timeZone: "UTC", dateStyle: "long" });
}

export function receiptPurpose(kind: string, invoiceNumber?: string): string {
  if (kind === "deposit") return "Deposit / uang muka layanan";
  return invoiceNumber ? `Pembayaran invoice ${invoiceNumber}` : "Pembayaran invoice";
}
