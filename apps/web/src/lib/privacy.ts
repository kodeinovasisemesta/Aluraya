/** Menyamarkan nama untuk demo atau berbagi layar: "Andi Kurniawan" → "An** Ku*******". Gelar berakhiran titik dibiarkan. */
export function maskName(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (!words.length) return "—";
  return words.map(word => {
    if (word.endsWith(".")) return word;
    const keep = word.length <= 2 ? 1 : 2;
    return word.slice(0, keep) + "*".repeat(word.length - keep);
  }).join(" ");
}
