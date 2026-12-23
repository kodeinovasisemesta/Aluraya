export type PriceDirection = "up" | "down" | "same" | "first";

/** Perubahan harga terhadap pesanan sebelumnya, dari persen yang dihitung server. */
export function priceChange(percent: string | null | undefined): { direction: PriceDirection; label: string } {
  if (percent === null || percent === undefined) return { direction: "first", label: "Harga pertama" };
  const text = percent
    .replace("-", "")
    .replace(/\.?0+$/, "")
    .replace(".", ",");
  if (!text || text === "0") return { direction: "same", label: "Tetap" };
  return percent.startsWith("-")
    ? { direction: "down", label: `Turun ${text}%` }
    : { direction: "up", label: `Naik ${text}%` };
}
