import type { Metadata } from "next";
import { Provider } from "@/components/ui/provider";
import { Plus_Jakarta_Sans } from "next/font/google";
import "./globals.css";

const jakarta = Plus_Jakarta_Sans({ subsets: ["latin"], weight: ["400", "500", "600", "700"], variable: "--font-jakarta", display: "swap" });

export const metadata: Metadata = {
  title: { default: "Aluraya · Ruang kerja", template: "%s · Aluraya" },
  description: "Menyatukan alur layanan kesehatan.",
  robots: { index: false, follow: false }
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id" className={jakarta.variable}><body><Provider>{children}</Provider></body></html>;
}
