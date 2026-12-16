// Memetakan warna hex hijau/abu hangat lama ke palet "Samudra dan perak".
// Pakai: node scripts/legacy-colors.mjs [--write]   (tanpa --write hanya menampilkan rencana)
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const NEW_BRAND = ["#E6F4FA", "#CCE9F5", "#99D2EA", "#5DB6DA", "#2A99C6", "#0A87BA", "#0077A8", "#005A80", "#0A4566", "#0A2E44", "#061C2A"];
const OLD_BRAND = ["#edf8f3", "#d3ece0", "#aed7c4", "#80b99f", "#4f987a", "#267458", "#185840", "#164b38", "#183d30", "#142e25", "#0b1c15"];

// Warna triase klinis, bahaya dan palet baru tidak boleh disentuh.
export const KEEP = new Set([
  "#b42318", "#e5484d", "#f5c542", "#3d2c00", "#4caf6a", "#8bc79a", "#123d1f", "#1f2321",
  "#0a2e44", "#b9c7d2", "#14405c", "#0077a8", "#005a80", "#0bb8e6", "#e6f4fa", "#a7adb3", "#f3f6f8", "#ffffff", "#e1e7ec",
  "#0f2537", "#5b6b7a", "#157a3a", "#e8f5ec", "#b45309", "#fef3e2", "#fef3f2", "#cde9f5",
  ...NEW_BRAND.map(hex => hex.toLowerCase()),
]);

export function hsl(hex) {
  const v = hex.replace("#", ""), [r, g, b] = [0, 2, 4].map(i => parseInt(v.slice(i, i + 2), 16) / 255);
  const max = Math.max(r, g, b), min = Math.min(r, g, b), l = (max + min) / 2, d = max - min;
  let h = 0, s = 0;
  if (d) {
    s = d / (1 - Math.abs(2 * l - 1));
    h = max === r ? ((g - b) / d) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
    h = (h * 60 + 360) % 360;
  }
  return { h: Math.round(h), s: Math.round(s * 100), l: Math.round(l * 100) };
}

function fromHsl(h, s, l) {
  s /= 100; l /= 100;
  const k = n => (n + h / 30) % 12, a = s * Math.min(l, 1 - l);
  const f = n => Math.round(255 * (l - a * Math.max(-1, Math.min(k(n) - 3, 9 - k(n), 1))));
  return "#" + [f(0), f(8), f(4)].map(x => x.toString(16).padStart(2, "0")).join("").toUpperCase();
}

/** Padanan baru untuk satu hex lama, atau null bila warna itu dipertahankan. */
export function legacyHexMap(hex) {
  const key = hex.toLowerCase();
  if (KEEP.has(key)) return null;
  const old = OLD_BRAND.indexOf(key);
  if (old >= 0) return NEW_BRAND[old];
  const { h, s, l } = hsl(key);
  if (h >= 40 && h <= 170 && s > 35) {
    // Hijau merek lain: anak tangga ramp biru dengan lightness terdekat.
    return NEW_BRAND.reduce((best, c) => Math.abs(hsl(c).l - l) < Math.abs(hsl(best).l - l) ? c : best);
  }
  if (h >= 40 && h <= 170 && s > 3) return fromHsl(205, Math.min(s, 22), l);
  if (h < 40 && s > 25) {
    // Oranye/cokelat lama untuk status gagal dan peringatan.
    if (l < 50) return h < 22 ? "#B42318" : "#B45309";
    if (l >= 85) return h < 22 ? "#FEF3F2" : "#FEF3E2";
  }
  return null;
}

function tsxFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap(e => e.isDirectory() ? tsxFiles(join(dir, e.name)) : e.name.endsWith(".tsx") ? [join(dir, e.name)] : []);
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  const write = process.argv.includes("--write"), root = fileURLToPath(new URL("../src", import.meta.url));
  let total = 0;
  for (const file of tsxFiles(root)) {
    const text = readFileSync(file, "utf8");
    let count = 0;
    const next = text.replace(/#[0-9a-fA-F]{6}\b/g, hex => { const mapped = legacyHexMap(hex); if (!mapped) return hex; count++; return mapped; });
    if (count) { total += count; console.log(`${count}\t${file}`); if (write) writeFileSync(file, next); }
  }
  console.log(`${write ? "Diganti" : "Akan diganti"}: ${total}`);
}
