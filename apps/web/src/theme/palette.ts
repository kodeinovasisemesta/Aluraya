// Palet "Samudra dan perak", diturunkan dari logo RS klien (biru cyan ke biru tua, aksen perak).
export const palette = {
  sidebar: "#0A2E44",
  sidebarFg: "#B9C7D2",
  sidebarHover: "#14405C",
  primary: "#0077A8",
  primaryStrong: "#005A80",
  accent: "#0BB8E6", // dekoratif saja di atas putih; aman sebagai teks di atas sidebar
  tint: "#E6F4FA",
  silver: "#A7ADB3",
  page: "#F3F6F8",
  card: "#FFFFFF",
  line: "#E1E7EC",
  text: "#0F2537",
  textMuted: "#5B6B7A",
  success: "#157A3A",
  successBg: "#E8F5EC",
  warning: "#B45309",
  warningBg: "#FEF3E2",
  danger: "#B42318",
  dangerBg: "#FEF3F2",
} as const;

function luminance(hex: string) {
  const value = hex.replace("#", "");
  const [r, g, b] = [0, 2, 4].map(index => {
    const channel = parseInt(value.slice(index, index + 2), 16) / 255;
    return channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** Rasio kontras WCAG 2.x antara dua warna hex 6 digit, dibulatkan 2 desimal. */
export function contrastRatio(foreground: string, background: string): number {
  const a = luminance(foreground), b = luminance(background);
  return Math.round(((Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)) * 100) / 100;
}
