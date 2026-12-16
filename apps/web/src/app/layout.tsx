import type { Metadata } from "next";
import { Provider } from "@/components/ui/provider";
import { Inter } from "next/font/google";
import "./globals.css";

const inter = Inter({ subsets: ["latin"], variable: "--font-inter", display: "swap" });

export const metadata: Metadata = {
  title: { default: "Aluraya · Ruang kerja", template: "%s · Aluraya" },
  description: "Menyatukan alur layanan kesehatan.",
  robots: { index: false, follow: false }
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id" className={inter.variable}><body><Provider>{children}</Provider></body></html>;
}
