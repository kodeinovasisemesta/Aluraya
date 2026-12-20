import type { Metadata } from "next";
import { Provider } from "@/components/ui/provider";
import localFont from "next/font/local";
import "./globals.css";

// Inter 4.1 resmi (rsms/inter, OFL), disimpan di repo agar build tidak butuh internet.
// File lengkap ini memuat fitur cv05/cv08/zero/tnum yang dipakai di theme/system.ts.
const inter = localFont({
  src: "./fonts/InterVariable.woff2",
  weight: "100 900",
  style: "normal",
  variable: "--font-inter",
  display: "swap"
});

export const metadata: Metadata = {
  title: { default: "Aluraya · Ruang kerja", template: "%s · Aluraya" },
  description: "Menyatukan alur layanan kesehatan.",
  robots: { index: false, follow: false }
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id" className={inter.variable}><body><Provider>{children}</Provider></body></html>;
}
