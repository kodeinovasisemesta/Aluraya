// Formatting only. Amounts remain decimal strings; rounding and arithmetic are
// performed by Revenue on the server using its versioned pricing policy.
export function formatIDR(value: string | null | undefined): string {
  if (typeof value !== "string") return "—";
  const match = /^(-?)(\d+)(?:\.(\d+))?$/.exec(value);
  if (!match) return "—";
  const integer = match[2].replace(/^0+(?=\d)/, "").replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  const fraction = (match[3] ?? "").replace(/0+$/, "");
  return `${match[1]}Rp ${integer}${fraction ? `,${fraction}` : ""}`;
}

export const decimalPattern = "[0-9]+([.][0-9]{1,4})?";
export const isDecimal = (value: string) => /^[0-9]+(?:\.[0-9]{1,4})?$/.test(value);
export const isWholeIDR = (value: string) => /^[0-9]+(?:\.0{1,4})?$/.test(value);
