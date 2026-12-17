import { randomBytes } from "node:crypto";

// Sandi akun demo baru. Tidak ada sandi bawaan tetap: repo ini publik, sehingga
// sandi yang tertulis di kode sama saja dengan sandi yang diketahui semua orang.
export function resolveDemoPassword(env = process.env) {
  const chosen = (env.DEMO_PASSWORD ?? "").trim();
  if (chosen) return { password: chosen, generated: false };
  return { password: randomBytes(18).toString("base64url"), generated: true };
}
